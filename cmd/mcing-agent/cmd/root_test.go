package cmd

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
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
