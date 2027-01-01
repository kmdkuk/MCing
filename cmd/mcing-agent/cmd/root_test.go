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
		stopServerOnDone(ctx, sig, cancel, stopper, zap.NewNop())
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
	calls atomic.Int32
}

func (s *countingStopper) Stop(_ context.Context) error {
	s.calls.Add(1)
	return nil
}

func TestStopServerOnDoneContextCanceled(t *testing.T) {
	// Given: no signal arrives
	stopper := &countingStopper{calls: atomic.Int32{}}
	ctx, cancel := context.WithCancel(context.Background())
	var canceled atomic.Int32
	done := make(chan struct{})
	go func() {
		stopServerOnDone(ctx, make(chan struct{}), func() { canceled.Add(1) }, stopper, zap.NewNop())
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
