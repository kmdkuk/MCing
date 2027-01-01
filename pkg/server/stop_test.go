package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// recordingConsole records the commands and closes the connection after "stop".
// It then refuses connections until Restart is called.
type recordingConsole struct {
	mu       sync.Mutex
	commands []string
	stopped  bool
	release  chan struct{}
	writeErr map[string]error
}

func newRecordingConsole() *recordingConsole {
	return &recordingConsole{
		mu:       sync.Mutex{},
		commands: nil,
		stopped:  false,
		release:  nil,
		writeErr: map[string]error{},
	}
}

func (c *recordingConsole) Write(cmd string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return 0, fmt.Errorf("%w: %w", rcon.ErrNotConnected, syscall.ECONNREFUSED)
	}
	c.commands = append(c.commands, cmd)
	if err := c.writeErr[cmd]; err != nil {
		return 0, err
	}
	if cmd == "stop" {
		c.stopped = true
	}
	return len(c.commands), nil
}

func (c *recordingConsole) Read() (string, int, error) {
	c.mu.Lock()
	stopped := c.stopped
	id := len(c.commands)
	c.mu.Unlock()
	if stopped {
		if c.release != nil {
			<-c.release
		}
		return "", 0, io.EOF
	}
	return "", id, nil
}

func (c *recordingConsole) Commands() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.commands)
}

// Restart starts the server again after "stop".
func (c *recordingConsole) Restart() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = false
}

// SetWriteErr sets the error of a command. A nil err clears it.
func (c *recordingConsole) SetWriteErr(cmd string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writeErr[cmd] = err
}

func newTestService(conn *recordingConsole) agentService {
	return agentService{ //nolint:exhaustruct_v5 // unset fields are not used
		UnimplementedAgentServer: proto.UnimplementedAgentServer{},
		logger:                   zap.NewNop(),
		conn:                     conn,
		stopper:                  NewStopper(zap.NewNop(), conn, false),
		storageMu:                &sync.Mutex{},
	}
}

func TestStopRPC(t *testing.T) {
	// Given: a running server
	conn := newRecordingConsole()
	s := newTestService(conn)

	// When: Stop is called twice
	_, err1 := s.Stop(context.Background(), &proto.StopRequest{})
	_, err2 := s.Stop(context.Background(), &proto.StopRequest{})

	// Then: the world is saved and the server is stopped only once
	if err1 != nil || err2 != nil {
		t.Fatalf("Stop() errors = %v, %v", err1, err2)
	}
	want := []string{"save-all flush", "stop"}
	if got := conn.Commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}

func TestStopRPCConcurrentCallers(t *testing.T) {
	// Given: a server that takes time to close the connection after "stop"
	conn := newRecordingConsole()
	conn.release = make(chan struct{})
	s := newTestService(conn)

	// When: two callers request Stop at the same time
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.Stop(context.Background(), &proto.StopRequest{})
			errs <- err
		}()
	}

	// Then: neither returns before the server has stopped
	select {
	case err := <-errs:
		t.Fatalf("Stop() returned before the server stopped: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(conn.release)
	for range 2 {
		if err := <-errs; err != nil {
			t.Errorf("Stop() error = %v", err)
		}
	}
	want := []string{"save-all flush", "stop"}
	if got := conn.Commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}

func TestStopRPCContextDone(t *testing.T) {
	// Given: a server that never closes the connection after "stop"
	conn := newRecordingConsole()
	conn.release = make(chan struct{})
	defer close(conn.release)
	s := newTestService(conn)

	// When: the request is canceled before the server stops
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := s.Stop(ctx, &proto.StopRequest{})

	// Then: Stop returns the context error
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Stop() error = %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestStopRPCSaveFailure(t *testing.T) {
	// Given: a server that fails to save
	conn := newRecordingConsole()
	conn.writeErr["save-all flush"] = errors.New("broken pipe")
	s := newTestService(conn)

	// When: Stop is called
	_, err := s.Stop(context.Background(), &proto.StopRequest{})

	// Then: it still sends "stop" and returns the error of the save
	if err == nil {
		t.Fatal("Stop() error = nil, want an error")
	}
	if got, want := conn.Commands(), []string{"save-all flush", "stop"}; !slices.Equal(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}

func TestStopRPCAfterRestart(t *testing.T) {
	// Given: a server that has started again after it was stopped
	conn := newRecordingConsole()
	s := newTestService(conn)
	if _, err := s.Stop(context.Background(), &proto.StopRequest{}); err != nil {
		t.Fatalf("first Stop() error = %v", err)
	}
	conn.Restart()

	// When: Stop is called again
	_, err := s.Stop(context.Background(), &proto.StopRequest{})
	// Then: the sequence runs for the new server too
	if err != nil {
		t.Fatalf("second Stop() error = %v", err)
	}
	want := []string{"save-all flush", "stop", "save-all flush", "stop"}
	if got := conn.Commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}

func TestStopRPCAlreadyStoppedKeepsSaveError(t *testing.T) {
	// Given: a server that failed to save and then stopped
	conn := newRecordingConsole()
	saveErr := errors.New("broken pipe")
	conn.SetWriteErr("save-all flush", saveErr)
	s := newTestService(conn)
	if _, err := s.Stop(context.Background(), &proto.StopRequest{}); !errors.Is(err, saveErr) {
		t.Fatalf("first Stop() error = %v, want %v", err, saveErr)
	}

	// When: Stop is called while the server is still stopped, more than once
	for range 2 {
		_, err := s.Stop(context.Background(), &proto.StopRequest{})

		// Then: it returns the result of the run that stopped the server
		if !errors.Is(err, saveErr) || errors.Is(err, syscall.ECONNREFUSED) {
			t.Errorf("Stop() error = %v, want only %v", err, saveErr)
		}
	}
}

func TestStopRPCRetriesAfterFailure(t *testing.T) {
	// Given: a server that could not be reached by the first call
	conn := newRecordingConsole()
	conn.SetWriteErr("save-all flush", syscall.ECONNREFUSED)
	conn.SetWriteErr("stop", syscall.ECONNREFUSED)
	s := newTestService(conn)
	if _, err := s.Stop(context.Background(), &proto.StopRequest{}); !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("first Stop() error = %v, want %v", err, syscall.ECONNREFUSED)
	}
	conn.SetWriteErr("save-all flush", nil)
	conn.SetWriteErr("stop", nil)

	// When: Stop is called again
	_, err := s.Stop(context.Background(), &proto.StopRequest{})
	// Then: it runs the sequence and does not return the earlier error
	if err != nil {
		t.Errorf("second Stop() error = %v", err)
	}
	want := []string{"save-all flush", "stop", "save-all flush", "stop"}
	if got := conn.Commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}

func TestStopRPCRefusedAfterFailure(t *testing.T) {
	// Given: a first call that failed to stop the server
	conn := newRecordingConsole()
	authErr := errors.New("authentication failed")
	conn.SetWriteErr("save-all flush", authErr)
	conn.SetWriteErr("stop", authErr)
	s := newTestService(conn)
	if _, err := s.Stop(context.Background(), &proto.StopRequest{}); !errors.Is(err, authErr) {
		t.Fatalf("first Stop() error = %v, want %v", err, authErr)
	}
	conn.SetWriteErr("save-all flush", syscall.ECONNREFUSED)
	conn.SetWriteErr("stop", syscall.ECONNREFUSED)

	// When: Stop is called again and the connection is refused
	_, err := s.Stop(context.Background(), &proto.StopRequest{})

	// Then: the server is not taken for stopped, so the new error is returned
	if !errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, authErr) {
		t.Errorf("second Stop() error = %v, want only %v", err, syscall.ECONNREFUSED)
	}
	want := []string{"save-all flush", "stop", "save-all flush", "stop"}
	if got := conn.Commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}

func TestStopRPCAfterRestartReportsOtherErrors(t *testing.T) {
	// Given: a restarted server that rejects the RCON password
	conn := newRecordingConsole()
	s := newTestService(conn)
	if _, err := s.Stop(context.Background(), &proto.StopRequest{}); err != nil {
		t.Fatalf("first Stop() error = %v", err)
	}
	conn.Restart()
	authErr := errors.New("authentication failed")
	conn.SetWriteErr("save-all flush", authErr)
	conn.SetWriteErr("stop", authErr)

	// When: Stop is called again
	_, err := s.Stop(context.Background(), &proto.StopRequest{})

	// Then: the error is not taken for a stopped server
	if !errors.Is(err, authErr) {
		t.Errorf("second Stop() error = %v, want %v", err, authErr)
	}
}
