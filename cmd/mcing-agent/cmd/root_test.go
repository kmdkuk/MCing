package cmd

import (
	"context"
	"crypto/x509"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/tlsconfig/tlsconfigtest"
)

type blockingStopper struct {
	called  chan struct{}
	release chan struct{}
}

func (s *blockingStopper) Stop(_ context.Context) error {
	close(s.called)
	<-s.release
	return nil
}

func (s *blockingStopper) Requests() <-chan time.Time {
	return nil
}

func TestStopServerOnDoneWaitsForStop(t *testing.T) {
	// Given: a stopper that takes time to stop the server
	stopper := &blockingStopper{called: make(chan struct{}), release: make(chan struct{})}
	sig := make(chan struct{})
	var canceled atomic.Bool
	ctx, cancelCtx := context.WithCancel(context.Background())
	defer cancelCtx()
	cancel := func() {
		canceled.Store(true)
		cancelCtx()
	}
	done := make(chan struct{})
	go func() {
		stopServerOnDone(ctx, sig, cancel, stopper, 0, zap.NewNop())
		close(done)
	}()

	// When: the signal arrives
	close(sig)
	<-stopper.called

	// Then: cancel is not called until the stopper returns
	time.Sleep(20 * time.Millisecond)
	if canceled.Load() {
		t.Fatal("cancel was called before the server stopped")
	}
	close(stopper.release)
	<-done
	if !canceled.Load() {
		t.Error("cancel was not called after the server stopped")
	}
}

type countingStopper struct {
	calls    atomic.Int32
	requests chan time.Time
}

func (s *countingStopper) Stop(_ context.Context) error {
	s.calls.Add(1)
	return nil
}

func (s *countingStopper) Requests() <-chan time.Time {
	return s.requests
}

func TestStopServerOnDoneWaitsForRequest(t *testing.T) {
	// Given: a paused server, so that Stop returns at once, and a request of an earlier container restart
	stopper := &countingStopper{calls: atomic.Int32{}, requests: make(chan time.Time, 1)}
	stopper.requests <- time.Now().Add(-time.Hour)
	sig := make(chan struct{})
	close(sig)
	canceled := make(chan struct{})

	// When: the signal arrives before the Stop RPC
	go stopServerOnDone(
		context.Background(), sig, func() { close(canceled) }, stopper, time.Minute, zap.NewNop(),
	)

	// Then: cancel, which stops the gRPC server, is not called until the RPC
	select {
	case <-canceled:
		t.Fatal("cancel was called before the Stop RPC")
	case <-time.After(50 * time.Millisecond):
	}
	stopper.requests <- time.Now()
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("cancel was not called after the Stop RPC")
	}
}

func TestWaitForRequestBeforeSignal(t *testing.T) {
	// Given: the preStop hook called Stop just before the signal
	requests := make(chan time.Time, 1)
	received := time.Now()
	requests <- received.Add(-100 * time.Millisecond)

	// When / Then: the agent does not wait for another call
	if !waitForRequest(context.Background(), requests, received, time.Second) {
		t.Error("waitForRequest() = false, want true")
	}
}

func TestStopServerOnDoneRequestTimeout(t *testing.T) {
	// Given: no preStop hook calls the Stop RPC
	stopper := &countingStopper{calls: atomic.Int32{}, requests: make(chan time.Time, 1)}
	sig := make(chan struct{})
	close(sig)
	canceled := false

	// When: the signal arrives
	stopServerOnDone(
		context.Background(), sig, func() { canceled = true }, stopper, 10*time.Millisecond, zap.NewNop(),
	)

	// Then: the agent does not wait forever
	if !canceled {
		t.Error("cancel was not called")
	}
}

func TestStopServerOnDoneContextCanceled(t *testing.T) {
	// Given: no signal arrives
	stopper := &countingStopper{calls: atomic.Int32{}, requests: nil}
	ctx, cancel := context.WithCancel(context.Background())
	var canceled atomic.Int32
	done := make(chan struct{})
	go func() {
		stopServerOnDone(ctx, make(chan struct{}), func() { canceled.Add(1) }, stopper, 0, zap.NewNop())
		close(done)
	}()

	// When: ctx is canceled, for example because the gRPC server failed
	cancel()

	// Then: it returns without stopping the server or calling cancel
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stopServerOnDone did not return")
	}
	if got := stopper.calls.Load(); got != 0 {
		t.Errorf("Stop was called %d times, want 0", got)
	}
	if got := canceled.Load(); got != 0 {
		t.Errorf("cancel was called %d times, want 0", got)
	}
}

func closeAll(listeners []net.Listener) {
	for _, l := range listeners {
		_ = l.Close()
	}
}

func TestListen(t *testing.T) {
	t.Parallel()

	ca, err := tlsconfigtest.NewTestCA("test-ca")
	require.NoError(t, err)
	certDir := t.TempDir()
	require.NoError(t, ca.WriteLeaf(certDir, 2, x509.ExtKeyUsageServerAuth, "agent"))

	tests := []struct {
		name          string
		f             flags
		wantListeners int
		wantErr       bool
	}{
		{
			name: "TLS and loopback listeners",
			f: flags{
				address:      "127.0.0.1:0",
				localAddress: "127.0.0.1:0",
				tlsCertDir:   certDir,
				autoPause:    false,
			},
			wantListeners: 2,
		},
		{
			name:          "loopback listener disabled",
			f:             flags{address: "127.0.0.1:0", localAddress: "", tlsCertDir: certDir, autoPause: false},
			wantListeners: 1,
		},
		{
			name: "missing certificate",
			f: flags{
				address:      "127.0.0.1:0",
				localAddress: "127.0.0.1:0",
				tlsCertDir:   t.TempDir(),
				autoPause:    false,
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: the flags of a test case
			// When: the agent opens its listeners
			servers, listeners, err := listen(tt.f, zap.NewNop())
			defer closeAll(listeners)

			// Then: it opens one server per listener, or fails without a certificate
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, servers, tt.wantListeners)
			require.Len(t, listeners, tt.wantListeners)
		})
	}
}
