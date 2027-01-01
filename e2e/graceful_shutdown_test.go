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

//go:embed testdata/graceful-shutdown-autopause.yaml.tmpl
var gracefulShutdownAutoPauseYAML string

// shutdownTimeout is the default terminationGracePeriodSeconds of 30 and a margin.
const shutdownTimeout = time.Minute

// watchServerExit returns a function that waits until the server container of the current Pod ends,
// and checks that it has exited by itself instead of being killed. Call watchServerExit before the restart.
func watchServerExit(podName, podUID string) func() {
	GinkgoHelper()
	// The Pod is deleted right after its containers end, so polling could miss their last state.
	// The watch also shows the new Pod, so each line starts with the UID.
	terminated := `{.status.containerStatuses[?(@.name=="` + constants.MinecraftContainerName + `")].state.terminated`
	states, _ := startKubectl("get", "pod", podName, "-w", "-o",
		`jsonpath={.metadata.uid} exitCode=`+terminated+`.exitCode} reason=`+terminated+`.reason}{"\n"}`)
	return func() {
		GinkgoHelper()
		Eventually(states.String).WithTimeout(shutdownTimeout).
			Should(MatchRegexp(podUID + ` exitCode=\d+ reason=\w+\n`))
		Expect(states.String()).To(ContainSubstring(podUID + " exitCode=0 reason=Completed\n"))
	}
}

func testGracefulShutdown() {
	It("should save the world and stop the server before the Pod is replaced", func() {
		// Given: a running server, and its logs and container state followed in the background.
		stsName := "mcing-graceful-shutdown"
		podName := stsName + "-0"
		manifest := renderTemplate(gracefulShutdownYAML, nil)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		oldUID := string(kubectlSafe("get", "pod", podName, "-o", "jsonpath={.metadata.uid}"))

		serverLogs, _ := followLogs(podName, constants.MinecraftContainerName)
		agentLogs, _ := followLogs(podName, constants.AgentContainerName)
		expectServerExited := watchServerExit(podName, oldUID)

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
		expectServerExited()

		// And: a new Pod takes over.
		By("Waiting for the new Pod")
		waitPodReplaced("default", stsName, oldUID)

		// Cleanup
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
	})

	It("should stop a running and a paused server with auto-pause", func() {
		// Given: a server that lazymc has started for a player.
		stsName := "mcing-graceful-shutdown-autopause"
		podName := stsName + "-0"
		manifest := renderTemplate(gracefulShutdownAutoPauseYAML, nil)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		localPort := forwardServerPort(podName)
		Eventually(func() error { return mcTriggerServerStart(localPort) }).Should(Succeed())
		waitForAutoPauseServerOnline(podName, 1, false)
		runningUID := string(kubectlSafe("get", "pod", podName, "-o", "jsonpath={.metadata.uid}"))
		serverLogs, _ := followLogs(podName, constants.MinecraftContainerName)
		expectRunningExited := watchServerExit(podName, runningUID)

		// When: the StatefulSet is restarted.
		By("Restarting the StatefulSet while the server is running")
		kubectlSafe("rollout", "restart", "statefulset", stsName)

		// Then: the server saves the world and stops, and lazymc exits before it is killed.
		Eventually(serverLogs.String).WithTimeout(shutdownTimeout).
			Should(MatchRegexp(`(?s)Saved the game.*Stopping server`))
		expectRunningExited()
		waitPodReplaced("default", stsName, runningUID)

		// Given: the new Pod, where no player has joined yet. lazymc has no other state for a server
		// that it has paused, so this saves waiting for the pause.
		pausedUID := string(kubectlSafe("get", "pod", podName, "-o", "jsonpath={.metadata.uid}"))
		agentLogs, _ := followLogs(podName, constants.AgentContainerName)
		expectPausedExited := watchServerExit(podName, pausedUID)

		// When: the StatefulSet is restarted again.
		By("Restarting the StatefulSet while the server is paused")
		kubectlSafe("rollout", "restart", "statefulset", stsName)

		// Then: lazymc exits before it is killed, and nothing reports a failure.
		Eventually(agentLogs.String).WithTimeout(shutdownTimeout).
			Should(ContainSubstring("no server accepts RCON, it is paused or still starting"))
		expectPausedExited()
		waitPodReplaced("default", stsName, pausedUID)
		events := kubectlSafe("get", "events", "--field-selector",
			"reason=FailedPreStopHook,involvedObject.name="+podName, "-o", "name")
		Expect(string(events)).To(BeEmpty())

		// Cleanup
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
	})
}
