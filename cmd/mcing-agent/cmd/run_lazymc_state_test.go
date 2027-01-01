package cmd

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/kmdkuk/mcing/pkg/serverstate"
)

func TestRunLazymcServerState(t *testing.T) {
	tests := []struct {
		name   string
		server string
		want   bool
	}{
		{name: "server is stopped", server: serverStopped, want: false},
		{name: "server is running", server: serverRunning, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: lazymc is running
			var lc net.ListenConfig
			lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			sig, done := startFakeLazymc(t, tt.server, lis)

			// When: the state of the server is asked
			got, err := serverstate.NewClient(lis.Addr().String()).Running(context.Background())

			// Then: it tells whether the server process exists
			if err != nil || got != tt.want {
				t.Errorf("Running() = %v, %v, want %v", got, err, tt.want)
			}

			// When: a termination signal is received
			sig <- syscall.SIGTERM

			// Then: the listener is closed when runLazymc returns
			waitForExit(t, done)
			if _, err := lis.Accept(); !errors.Is(err, net.ErrClosed) {
				t.Errorf("Accept() error = %v, want %v", err, net.ErrClosed)
			}
		})
	}
}

func TestChildrenUnreadable(t *testing.T) {
	const pid = 7
	// writeStat adds a process to proc. An empty stat makes it a directory, which cannot be read.
	writeStat := func(t *testing.T, proc, process, stat string) {
		t.Helper()
		path := filepath.Join(proc, process, "stat")
		if stat == "" {
			if err := os.MkdirAll(path, 0o700); err != nil {
				t.Fatal(err)
			}
			return
		}
		if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(stat), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name    string
		stats   []string
		want    bool
		wantErr bool
	}{
		{name: "no process", stats: nil, want: false, wantErr: true},
		{name: "unreadable process", stats: []string{""}, want: false, wantErr: true},
		{name: "child after an unreadable process", stats: []string{"", "12 (java) S 7 1"}, want: true, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a proc directory
			proc := t.TempDir()
			for i, stat := range tt.stats {
				writeStat(t, proc, strconv.Itoa(11+i), stat)
			}

			// When: the children are looked for
			got, err := children(proc, pid)

			// Then: a process that cannot be read is not taken for no child
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("children() = %v, %v, want %v, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
