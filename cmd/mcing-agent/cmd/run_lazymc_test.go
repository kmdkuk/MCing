package cmd

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	// fakeLazymcEnv is set to the state of the server behind the fake lazymc.
	fakeLazymcEnv = "MCING_TEST_FAKE_LAZYMC"
	serverStopped = "stopped"
	serverRunning = "running"
	// fakeLazymcLog and fakeLazymcPID are in the working directory.
	fakeLazymcLog    = "events.log"
	fakeLazymcPID    = "pid"
	testStopInterval = 20 * time.Millisecond
)

// TestFakeLazymc is not a test. runLazymc runs it in a child process as lazymc.
// Like lazymc, it exits on SIGINT only if the server is stopped, and otherwise stops the server.
func TestFakeLazymc(t *testing.T) {
	state := os.Getenv(fakeLazymcEnv)
	if state == "" {
		t.Skip("only for the tests of runLazymc")
	}
	log := func(line string) {
		f, err := os.OpenFile(fakeLazymcLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			panic(err)
		}
		_, _ = fmt.Fprintln(f, line)
		_ = f.Close()
	}
	sig := make(chan os.Signal, 10)
	signal.Notify(sig, os.Interrupt)

	stopped := make(chan struct{})
	stopServer := func() {}
	if state == serverStopped {
		close(stopped)
	} else {
		// The server runs until its stdin is closed.
		server := exec.Command("cat") //nolint:noctx // ends with its stdin
		stdin, err := server.StdinPipe()
		if err != nil {
			panic(err)
		}
		if err := server.Start(); err != nil {
			panic(err)
		}
		stopServer = func() {
			time.Sleep(10 * testStopInterval) // saving the world
			// Before the process ends, because the next SIGINT can come right after that.
			log("server stopped")
			close(stopped)
			_ = stdin.Close()
			_ = server.Wait()
		}
	}
	if err := os.WriteFile(fakeLazymcPID, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		panic(err)
	}
	log("ready")
	for first := true; ; first = false {
		<-sig
		log("SIGINT")
		select {
		case <-stopped:
			os.Exit(0)
		default:
		}
		if first {
			go stopServer()
		}
	}
}

func readEvents() []string {
	content, _ := os.ReadFile(fakeLazymcLog)
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func waitForEvent(t *testing.T, event string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !slices.Contains(readEvents(), event) {
		if time.Now().After(deadline) {
			t.Fatalf("no event %q", event)
		}
		time.Sleep(testStopInterval)
	}
}

// startFakeLazymc runs TestFakeLazymc with runLazymc in a new working directory, and waits until it is ready.
func startFakeLazymc(t *testing.T, server string, lis net.Listener) (chan<- os.Signal, <-chan error) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv(fakeLazymcEnv, server)
	sig := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() {
		done <- runLazymc(sig, testStopInterval, lis, self, "-test.run=^TestFakeLazymc$")
	}()
	waitForEvent(t, "ready")
	return sig, done
}

func waitForExit(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("runLazymc() error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runLazymc() did not return")
	}
}

func TestRunLazymcStopsOnSignal(t *testing.T) {
	tests := []struct {
		name   string
		server string
		want   []string
	}{
		{
			name:   "server is stopped",
			server: serverStopped,
			want:   []string{"ready", "SIGINT"},
		},
		{
			name:   "server is running",
			server: serverRunning,
			want:   []string{"ready", "SIGINT", "server stopped", "SIGINT"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: lazymc is running
			sig, done := startFakeLazymc(t, tt.server, nil)

			// When: a termination signal is received
			sig <- syscall.SIGTERM

			// Then: lazymc exits, and gets no second SIGINT while the server is stopping
			waitForExit(t, done)
			if got := readEvents(); !slices.Equal(got, tt.want) {
				t.Errorf("events = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRunLazymcInterruptFromTerminal(t *testing.T) {
	// Given: lazymc with a running server
	sig, done := startFakeLazymc(t, serverRunning, nil)

	// When: runLazymc receives SIGINT
	sig <- os.Interrupt

	// Then: it does not pass the signal on, because a terminal sends it to lazymc too
	time.Sleep(10 * testStopInterval)
	if got, want := readEvents(), []string{"ready"}; !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}

	// When: lazymc receives the signal of the terminal
	content, err := os.ReadFile(fakeLazymcPID)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(content))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}

	// Then: lazymc exits after the server has stopped
	waitForExit(t, done)
	if got, want := readEvents(), []string{"ready", "SIGINT", "server stopped", "SIGINT"}; !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestRunLazymcExitCode(t *testing.T) {
	tests := []struct {
		name    string
		command []string
		want    int
	}{
		{name: "exit code", command: []string{"sh", "-c", "exit 7"}, want: 7},
		{name: "killed by a signal", command: []string{"sh", "-c", "kill -KILL $$"}, want: 137},
		{name: "command not found", command: []string{filepath.Join(t.TempDir(), "missing")}, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When: lazymc ends by itself, or does not start
			err := runRootCmd(append([]string{"run-lazymc", "--"}, tt.command...)...)

			// Then: the exit code tells why
			if err == nil {
				t.Fatal("run-lazymc error = nil, want an error")
			}
			if got := exitCode(err); got != tt.want {
				t.Errorf("exitCode() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestExitCodeOtherError(t *testing.T) {
	if got := exitCode(errors.New("failed")); got != 1 {
		t.Errorf("exitCode() = %d, want 1", got)
	}
}

func TestHasChild(t *testing.T) {
	const pid = 7
	tests := []struct {
		name string
		stat string
		want bool
	}{
		{name: "child", stat: "12 (java) S 7 1 1 0", want: true},
		{name: "child with a confusing name", stat: "12 (a) S 1 (b) S 7 1 1 0", want: true},
		{name: "child of another process", stat: "12 (java) S 70 7 7 0", want: false},
		{name: "ended child", stat: "12 (java) Z 7 1 1 0", want: false},
		{name: "broken", stat: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a proc directory with one process
			proc := t.TempDir()
			dir := filepath.Join(proc, strconv.Itoa(12))
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(tt.stat), 0o600); err != nil {
				t.Fatal(err)
			}

			// When / Then
			if got := hasChild(proc, pid); got != tt.want {
				t.Errorf("hasChild() = %v, want %v", got, tt.want)
			}
		})
	}
}
