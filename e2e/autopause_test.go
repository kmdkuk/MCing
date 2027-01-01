package e2e

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests

	"github.com/kmdkuk/mcing/pkg/constants"
)

//go:embed testdata/autopause.yaml.tmpl
var autopauseYAML string

//go:embed testdata/no-autopause.yaml.tmpl
var noAutopauseYAML string

const (
	lazymcServerOnlineLog   = "Server is now online"
	lazymcServerSleepingLog = "Server is now sleeping"
)

// forwardServerPort forwards a local port to the Minecraft port of the Pod until the spec ends,
// and waits until it accepts connections.
func forwardServerPort(podName string) int {
	GinkgoHelper()
	portForwardCmd, localPort, err := PortForwardCmd(
		context.Background(),
		"default",
		podName,
		int(constants.ServerPort),
	)
	Expect(err).ShouldNot(HaveOccurred())
	portForwardCmd.Stdout = GinkgoWriter
	portForwardCmd.Stderr = GinkgoWriter
	Expect(portForwardCmd.Start()).To(Succeed())
	DeferCleanup(func() {
		_ = portForwardCmd.Process.Kill()
		_ = portForwardCmd.Wait()
	})

	Eventually(func(g Gomega) {
		//nolint:exhaustruct_v5 // only need timeout for test
		dialer := &net.Dialer{
			Timeout: 1 * time.Second,
		}
		conn, dialErr := dialer.DialContext(context.Background(), "tcp", fmt.Sprintf("127.0.0.1:%d", localPort))
		g.Expect(dialErr).ShouldNot(HaveOccurred())
		g.Expect(conn.Close()).To(Succeed())
	}).Should(Succeed())
	return localPort
}

func waitForAutoPauseServerOnline(podName string, minOnlineCount int, requireAfterSleep bool) {
	EventuallyWithOffset(1, func(g Gomega) {
		stdout, _, execErr := kubectl("exec", podName, "-c", "minecraft", "--", "pgrep", "java")
		g.Expect(execErr).ShouldNot(HaveOccurred()) // pgrep returns 0 if found
		g.Expect(string(stdout)).ShouldNot(BeEmpty())

		logs, _, logErr := kubectl("logs", podName, "-c", "minecraft")
		g.Expect(logErr).NotTo(HaveOccurred())
		logStr := string(logs)
		g.Expect(strings.Count(logStr, lazymcServerOnlineLog)).Should(
			BeNumerically(">=", minOnlineCount),
			"lazymc has not reported server online enough times yet",
		)
		if requireAfterSleep {
			lastOnline := strings.LastIndex(logStr, lazymcServerOnlineLog)
			lastSleeping := strings.LastIndex(logStr, lazymcServerSleepingLog)
			g.Expect(lastOnline).Should(
				BeNumerically(">", lastSleeping),
				"server has not transitioned from sleeping to online",
			)
		}
	}).Should(Succeed())
}

func waitForAutoPauseServerPaused(podName string) {
	EventuallyWithOffset(1, func(g Gomega) {
		stdout, _, execErr := kubectl("exec", podName, "-c", "minecraft", "--", "pgrep", "java")
		g.Expect(execErr).Should(HaveOccurred())
		var exitErr *exec.ExitError
		g.Expect(errors.As(execErr, &exitErr)).Should(BeTrue())
		g.Expect(exitErr.ExitCode()).Should(Equal(1))
		g.Expect(string(stdout)).Should(BeEmpty())

		// https://github.com/timvisee/lazymc/blob/d058164aa6012b216eaae28e5581a6130dfeb7e6/src/server.rs#L524-L525
		// After stopping the server, there will be a short sleep before the status is updated, so wait for that.
		logs, _, logErr := kubectl("logs", podName, "-c", "minecraft")
		g.Expect(logErr).NotTo(HaveOccurred())
		logStr := string(logs)
		lastOnline := strings.LastIndex(logStr, lazymcServerOnlineLog)
		lastSleeping := strings.LastIndex(logStr, lazymcServerSleepingLog)
		g.Expect(lastOnline).Should(BeNumerically(">=", 0), "server never came online")
		g.Expect(lastSleeping).Should(
			BeNumerically(">", lastOnline),
			"lazymc has not finished sleeping after coming online",
		)
	}).Should(Succeed())
}

// waitForSleepingCondition waits until the Sleeping condition of the Minecraft has the status.
func waitForSleepingCondition(name, status string) {
	EventuallyWithOffset(1, func(g Gomega) {
		stdout, _, err := kubectl("get", "minecrafts.mcing.kmdkuk.com", name, "-o",
			`jsonpath={.status.conditions[?(@.type=="Sleeping")].status}`)
		g.Expect(err).ShouldNot(HaveOccurred())
		g.Expect(string(stdout)).To(Equal(status))
	}).Should(Succeed())
}

// addOperatorToAutoPauseServer changes the operators of the server, to check that the agent reconnects RCON
// when it is changed while the server is paused.
// The whitelist cannot be used here: when it is enabled, lazymc refuses E2ETestPlayer
// and the server never wakes up.
func addOperatorToAutoPauseServer() {
	kubectlSafe("patch", "minecrafts.mcing.kmdkuk.com", "autopause", "--type", "merge",
		"-p", `{"spec":{"ops":{"users":["kmdkuk"]}}}`)
}

// expectOperatorSyncedAfterReconnect checks that the agent connected again, instead of for the first time.
func expectOperatorSyncedAfterReconnect(podName string, localPort int) {
	EventuallyWithOffset(1, func(g Gomega) {
		// Keep the server awake until the periodic sync runs.
		g.Expect(mcTriggerServerStart(localPort)).To(Succeed())
		stdout, _, err := kubectl("exec", podName, "-c", "minecraft", "--", "cat", "/data/ops.json")
		g.Expect(err).ShouldNot(HaveOccurred())
		g.Expect(string(stdout)).To(ContainSubstring("kmdkuk"))
	}).Should(Succeed())

	logs := string(kubectlSafe("logs", podName, "-c", "mcing-agent"))
	ExpectWithOffset(1, strings.Count(logs, `"msg":"connected to the rcon server"`)).To(BeNumerically(">=", 2))

	restartCount := kubectlSafe("get", "pod", podName, "-o",
		`jsonpath={.status.containerStatuses[?(@.name=="mcing-agent")].restartCount}`)
	ExpectWithOffset(1, string(restartCount)).To(Equal("0"))
}

func testAutoPause() {
	It("should auto-pause and auto-resume", func() {
		const expectedResumeOnlineCount = 2

		stsName := "mcing-autopause"
		podName := stsName + "-0"
		manifest := renderTemplate(autopauseYAML, nil)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)

		By("Verifying the server is reported as sleeping before the first start")
		waitForSleepingCondition("autopause", "True")

		By("Connecting to trigger server start via port-forward")
		localPort := forwardServerPort(podName)

		By("Verifying server starts on connection")
		Eventually(func(g Gomega) {
			// This sends a Minecraft login request which triggers lazymc to start the server
			g.Expect(mcTriggerServerStart(localPort)).To(Succeed())
		}).Should(Succeed())

		waitForAutoPauseServerOnline(podName, 1, false)
		waitForSleepingCondition("autopause", "False")

		By("Waiting for auto-pause and verifying server is paused")
		waitForAutoPauseServerPaused(podName)
		waitForSleepingCondition("autopause", "True")

		By("Adding an operator while the server is paused")
		addOperatorToAutoPauseServer()

		By("Connecting to resume server")
		// Connect again to trigger resume
		Eventually(func(g Gomega) {
			// This sends a Minecraft login request which triggers lazymc to start the server
			g.Expect(mcTriggerServerStart(localPort)).To(Succeed())
		}).Should(Succeed())

		By("Verifying server is running")
		waitForAutoPauseServerOnline(podName, expectedResumeOnlineCount, true)

		logs, _, err := kubectl("logs", podName, "-c", "minecraft")
		Expect(err).NotTo(HaveOccurred())
		logStr := string(logs)
		Expect(logStr).NotTo(ContainSubstring("> Failed to RCON server to sleep: authentication failed"))
		Expect(logStr).NotTo(ContainSubstring("FAILED TO BIND TO PORT"))
		Expect(logStr).NotTo(ContainSubstring("Address in use"))
		Expect(logStr).NotTo(ContainSubstring("IllegalStateException"))

		By("Verifying the operator is synced after the resume")
		expectOperatorSyncedAfterReconnect(podName, localPort)

		// Cleanup
		manifest = renderTemplate(autopauseYAML, nil)
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
	})

	It("should run with disabled auto-pause", func() {
		stsName := "mcing-no-autopause"
		manifest := renderTemplate(noAutopauseYAML, nil)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)

		By("Verifying server is running")
		Eventually(func(g Gomega) {
			stdout, _, err := kubectl("exec", stsName+"-0", "-c", "minecraft", "--", "pgrep", "java")
			g.Expect(err).ShouldNot(HaveOccurred())
			g.Expect(string(stdout)).ShouldNot(BeEmpty())
		}).Should(Succeed())

		// Cleanup
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
	})
}
