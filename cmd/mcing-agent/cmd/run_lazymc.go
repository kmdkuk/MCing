package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/serverstate"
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
		RunE: func(c *cobra.Command, args []string) error {
			var lc net.ListenConfig
			lis, err := lc.Listen(c.Context(), "tcp", constants.ServerStateAddress)
			if err != nil {
				// The server must run even if the agent cannot ask for its state.
				c.PrintErrf("failed to listen for the server state: %v\n", err)
				lis = nil
			}
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
			defer signal.Stop(sig)
			return runLazymc(sig, lazymcStopInterval, lis, args[0], args[1:]...)
		},
	}
}

// runLazymc runs lazymc until it exits, and returns its exit status as an [exec.ExitError].
//
// On SIGINT, lazymc exits if the server is stopped. Otherwise it only stops the server and keeps
// running, so it needs another SIGINT when the server process has ended. It must not get one earlier:
// lazymc would then send SIGTERM to a server that is still saving the world.
//
// While lazymc runs, it tells on lis whether the server process exists. lis is closed before it returns,
// and may be nil.
func runLazymc(
	sig <-chan os.Signal,
	interval time.Duration,
	lis net.Listener,
	name string,
	args ...string,
) error {
	cmd := exec.Command(name, args...) //nolint:noctx // ends by SIGINT
	// Pass the files as they are, so that the console of the server stays a terminal.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		if lis != nil {
			_ = lis.Close()
		}
		return fmt.Errorf("failed to start %s: %w", name, err)
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	if lis != nil {
		defer serveServerState(lis, cmd.Process.Pid)()
	}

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

// serveServerState tells on lis whether lazymc, with the process ID pid, runs the server.
// It returns a function that stops serving and closes lis.
func serveServerState(lis net.Listener, pid int) func() {
	srv := serverstate.NewServer(func() (bool, error) {
		return children("/proc", pid)
	})
	served := make(chan struct{})
	go func() {
		defer close(served)
		if err := srv.Serve(lis); !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "failed to serve the server state: %v\n", err)
		}
	}()
	return func() {
		_ = srv.Close()
		// Close does not close lis if Serve has not started yet.
		_ = lis.Close()
		<-served
	}
}

// hasChild reports whether a process in procPath has the parent pid and has not ended.
// A process that cannot be read counts as ended.
func hasChild(procPath string, pid int) bool {
	found, _ := children(procPath, pid)
	return found
}

// children reports whether a process in procPath has the parent pid and has not ended.
// It returns an error if there is no such process among those that can be read,
// but it cannot tell whether there is another one.
func children(procPath string, pid int) (bool, error) {
	stats, err := filepath.Glob(filepath.Join(procPath, "[0-9]*", "stat"))
	if err != nil {
		return false, err
	}
	if len(stats) == 0 {
		return false, fmt.Errorf("no process in %s", procPath)
	}
	var readErr error
	for _, path := range stats {
		stat, err := os.ReadFile(path)
		if err != nil {
			// The process has ended.
			if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ESRCH) {
				readErr = err
			}
			continue
		}
		// "pid (name) state ppid ...", where the name can have spaces and parentheses.
		fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
		if len(fields) > 1 && string(fields[0]) != "Z" && string(fields[1]) == strconv.Itoa(pid) {
			return true, nil
		}
	}
	return false, readErr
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
