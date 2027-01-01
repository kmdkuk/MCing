package e2e

import (
	_ "embed"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests

	"github.com/kmdkuk/mcing/pkg/constants"
)

//go:embed testdata/graceful-shutdown.yaml.tmpl
var gracefulShutdownYAML string

func testGracefulShutdown() {
	It("should save the world and stop the server before the Pod is replaced", func() {
		// The default terminationGracePeriodSeconds of 30 and a margin.
		const shutdownTimeout = time.Minute

		// Given: a running server, and its logs and container state followed in the background.
		stsName := "mcing-graceful-shutdown"
		podName := stsName + "-0"
		manifest := renderTemplate(gracefulShutdownYAML, nil)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		oldUID := string(kubectlSafe("get", "pod", podName, "-o", "jsonpath={.metadata.uid}"))

		serverLogs, _ := followLogs("default", podName, constants.MinecraftContainerName)
		agentLogs, _ := followLogs("default", podName, constants.AgentContainerName)
		// The Pod is deleted right after its containers end, so polling could miss their last state.
		// The watch also shows the new Pod, so each line starts with the UID.
		terminated := `{.status.containerStatuses[?(@.name=="` + constants.MinecraftContainerName + `")].state.terminated`
		states, _ := startKubectl("get", "pod", podName, "-w", "-o",
			`jsonpath={.metadata.uid} exitCode=`+terminated+`.exitCode} reason=`+terminated+`.reason}{"\n"}`)

		// When: the StatefulSet is restarted.
		By("Restarting the StatefulSet")
		kubectlSafe("rollout", "restart", "statefulset", stsName)

		// Then: the old server saves the world and stops, in this order.
		By("Checking the logs of the terminating Pod")
		// "Saved the game" is the reply to save-all. Paper writes "Saving" also when it starts.
		Eventually(serverLogs.String).WithTimeout(shutdownTimeout).
			Should(MatchRegexp(`(?s)Saved the game.*Stopping server`))
		Eventually(agentLogs.String).WithTimeout(shutdownTimeout).Should(MatchRegexp(
			`(?s)"msg":"saving the world".*"msg":"stopping the server".*"msg":"the server has stopped"`))

		// And: the server exits by itself instead of being killed.
		By("Checking the exit code of the server")
		Eventually(states.String).WithTimeout(shutdownTimeout).
			Should(MatchRegexp(oldUID + ` exitCode=\d+ reason=\w+\n`))
		Expect(states.String()).To(ContainSubstring(oldUID + " exitCode=0 reason=Completed\n"))

		// And: a new Pod takes over.
		By("Waiting for the new Pod")
		waitPodReplaced("default", stsName, oldUID)

		// Cleanup
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
	})
}
