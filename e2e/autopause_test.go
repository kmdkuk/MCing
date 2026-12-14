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

func testAutoPause() {
	It("should auto-pause and auto-resume", func() {
		const expectedResumeOnlineCount = 2

		stsName := "mcing-autopause"
		podName := stsName + "-0"
		manifest := renderTemplate(autopauseYAML, nil)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)

		// Use port-forward to connect to the pod
		By("Connecting to trigger server start via port-forward")

		// Start port-forward in the background
		portForwardCmd, localPort, err := PortForwardCmd(
			context.Background(),
			"default",
			podName,
			int(constants.ServerPort),
		)
		Expect(err).ShouldNot(HaveOccurred())
		portForwardCmd.Stdout = GinkgoWriter
		portForwardCmd.Stderr = GinkgoWriter
		err = portForwardCmd.Start()
		Expect(err).ShouldNot(HaveOccurred())
		defer func() {
			if portForwardCmd.Process != nil {
				_ = portForwardCmd.Process.Kill()
			}
		}()

		// Wait for port-forward to be ready
		By("Waiting for port-forward connection")
		Eventually(func(g Gomega) {
			//nolint:exhaustruct_v5 // only need timeout for test
			dialer := &net.Dialer{
				Timeout: 1 * time.Second,
			}
			conn, dialErr := dialer.DialContext(context.Background(), "tcp", fmt.Sprintf("127.0.0.1:%d", localPort))
			g.Expect(dialErr).ShouldNot(HaveOccurred())
			err = conn.Close()
			g.Expect(err).ShouldNot(HaveOccurred())
		}).Should(Succeed())

		By("Verifying server starts on connection")
		Eventually(func(g Gomega) {
			// This sends a Minecraft login request which triggers lazymc to start the server
			err = mcTriggerServerStart("127.0.0.1", localPort)
			g.Expect(err).ShouldNot(HaveOccurred())
		}).Should(Succeed())

		waitForAutoPauseServerOnline(podName, 1, false)

		By("Waiting for auto-pause and verifying server is paused")
		waitForAutoPauseServerPaused(podName)

		By("Connecting to resume server")
		// Connect again to trigger resume
		Eventually(func(g Gomega) {
			// This sends a Minecraft login request which triggers lazymc to start the server
			err = mcTriggerServerStart("127.0.0.1", localPort)
			g.Expect(err).ShouldNot(HaveOccurred())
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
