package cmd

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/kmdkuk/mcing/pkg/proto"
)

type fakeAgent struct {
	proto.UnimplementedAgentServer

	stopCalls atomic.Int32
	stopErr   error
	delay     time.Duration
}

func newFakeAgent(stopErr error, delay time.Duration) *fakeAgent {
	return &fakeAgent{
		UnimplementedAgentServer: proto.UnimplementedAgentServer{},
		stopCalls:                atomic.Int32{},
		stopErr:                  stopErr,
		delay:                    delay,
	}
}

func (f *fakeAgent) Stop(ctx context.Context, _ *proto.StopRequest) (*proto.StopResponse, error) {
	f.stopCalls.Add(1)
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if f.stopErr != nil {
		return nil, f.stopErr
	}
	return &proto.StopResponse{}, nil
}

func startFakeAgent(t *testing.T, f *fakeAgent) string {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	proto.RegisterAgentServer(s, f)
	go func() {
		_ = s.Serve(lis)
	}()
	t.Cleanup(s.Stop)
	return lis.Addr().String()
}

func runRootCmd(args ...string) error {
	c := NewRootCmd()
	c.SetArgs(args)
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	return c.Execute()
}

func TestClientStop(t *testing.T) {
	tests := []struct {
		name    string
		agent   *fakeAgent
		args    []string
		wantErr bool
	}{
		{
			name:    "success",
			agent:   newFakeAgent(nil, 0),
			args:    nil,
			wantErr: false,
		},
		{
			name:    "agent returns an error",
			agent:   newFakeAgent(errors.New("rcon is not available"), 0),
			args:    nil,
			wantErr: true,
		},
		{
			name:    "timeout",
			agent:   newFakeAgent(nil, time.Minute),
			args:    []string{"--timeout", "100ms"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a running agent
			addr := startFakeAgent(t, tt.agent)

			// When: "client stop" is run against it
			err := runRootCmd(append([]string{"client", "stop", "--address", addr}, tt.args...)...)

			// Then: the Stop RPC is called once and its result is returned
			if (err != nil) != tt.wantErr {
				t.Errorf("client stop error = %v, wantErr %v", err, tt.wantErr)
			}
			if got := tt.agent.stopCalls.Load(); got != 1 {
				t.Errorf("Stop was called %d times, want 1", got)
			}
		})
	}
}

func TestClientStopIgnoreUnavailable(t *testing.T) {
	// Given: an address where no agent listens, and an agent that fails
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	unused := lis.Addr().String()
	if err := lis.Close(); err != nil {
		t.Fatal(err)
	}
	failing := startFakeAgent(t, newFakeAgent(errors.New("rcon is not available"), 0))

	tests := []struct {
		name    string
		args    []string
		wantErr bool
	}{
		{name: "no agent", args: []string{"--address", unused}, wantErr: true},
		{name: "no agent, ignored", args: []string{"--address", unused, "--ignore-unavailable"}, wantErr: false},
		{name: "failed RPC", args: []string{"--address", failing, "--ignore-unavailable"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When: "client stop" is run
			err := runRootCmd(append([]string{"client", "stop"}, tt.args...)...)

			// Then: only a missing agent is ignored
			if (err != nil) != tt.wantErr {
				t.Errorf("client stop error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestClientDefaultAddress(t *testing.T) {
	// Given: the client command, which has no client certificate
	// When: its default address is read
	got := newClientCmd().PersistentFlags().Lookup("address").DefValue

	// Then: it is the loopback listener without TLS of the agent
	if got != localDefaultAddr {
		t.Errorf("default address = %q, want %q", got, localDefaultAddr)
	}
}

func TestClientStopNoAgent(t *testing.T) {
	// Given: an address where nothing listens
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	_ = lis.Close()

	// When: "client stop" is run against it
	err = runRootCmd("client", "stop", "--address", addr, "--timeout", "5s")

	// Then: it fails
	if err == nil {
		t.Error("client stop error = nil, want an error")
	}
}
