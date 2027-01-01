package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// lazymcStopInterval is how often runLazymc checks whether lazymc can be told to exit.
const lazymcStopInterval = 500 * time.Millisecond

func newRunLazymcCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run-lazymc -- COMMAND [ARGS...]",
		Short: "Run lazymc and stop it on SIGTERM",
		Long: `Run lazymc as a child process and make it exit on SIGTERM.
lazymc handles only SIGINT, so without this command the minecraft container would ignore
the SIGTERM of Kubernetes and run until it is killed at the end of the termination grace period.
It is the main process of the minecraft container when auto-pause is enabled.`,
		Args: cobra.MinimumNArgs(1),
		// The error is the exit status of lazymc, not a wrong usage.
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
			defer signal.Stop(sig)
			return runLazymc(sig, lazymcStopInterval, args[0], args[1:]...)
		},
	}
}

// runLazymc runs lazymc until it exits, and returns its exit status as an [exec.ExitError].
//
// On SIGINT, lazymc exits if the server is stopped. Otherwise it only stops the server and keeps
// running, so it needs another SIGINT when the server process has ended. It must not get one earlier:
// lazymc would then send SIGTERM to a server that is still saving the world.
func runLazymc(sig <-chan os.Signal, interval time.Duration, name string, args ...string) error {
	cmd := exec.Command(name, args...) //nolint:noctx // ends by SIGINT
	// Pass the files as they are, so that the console of the server stays a terminal.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start %s: %w", name, err)
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err
	case s := <-sig:
		// Ctrl-C in a terminal attached to the container sends SIGINT to lazymc too, so do not repeat it.
		if s != os.Interrupt {
			// An error means that lazymc has just exited, which done reports.
			_ = cmd.Process.Signal(os.Interrupt)
		}
	}

	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			if !hasChild("/proc", cmd.Process.Pid) {
				_ = cmd.Process.Signal(os.Interrupt)
			}
		}
	}
}

// hasChild reports whether a process in procPath has the parent pid and has not ended.
func hasChild(procPath string, pid int) bool {
	stats, err := filepath.Glob(filepath.Join(procPath, "[0-9]*", "stat"))
	if err != nil {
		return false
	}
	for _, path := range stats {
		stat, err := os.ReadFile(path)
		if err != nil {
			continue // The process has ended.
		}
		// "pid (name) state ppid ...", where the name can have spaces and parentheses.
		fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
		if len(fields) > 1 && string(fields[0]) != "Z" && string(fields[1]) == strconv.Itoa(pid) {
			return true
		}
	}
	return false
}

// exitCode returns the exit code of this process for an error of a command.
// It keeps the exit code of lazymc, so that the status of the container shows it.
func exitCode(err error) int {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return 1
	}
	if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		const signalExitCodeBase = 128 // the convention of shells
		return signalExitCodeBase + int(status.Signal())
	}
	return exitErr.ExitCode()
}
