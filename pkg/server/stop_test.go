package server

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/proto"
)

// recordingConsole records the commands and closes the connection after "stop".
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

func newTestService(conn *recordingConsole) agentService {
	return agentService{
		UnimplementedAgentServer: proto.UnimplementedAgentServer{},
		logger:                   zap.NewNop(),
		conn:                     conn,
		dataPath:                 "",
		stopper:                  NewStopper(zap.NewNop(), conn),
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
