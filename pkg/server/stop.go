package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// pausedMessage is logged when lazymc runs the server and RCON refuses connections.
const pausedMessage = "no server accepts RCON, it is paused or still starting, nothing to do"

// Stopper saves the world and stops the Minecraft server.
// Concurrent callers share one run of the sequence. A caller after the end of a run starts
// a new one, because the minecraft container may have restarted while the agent kept running.
// Both the Stop RPC, called from the preStop hook of the minecraft container,
// and the agent itself on SIGTERM use the same Stopper.
type Stopper struct {
	logger *zap.Logger
	conn   rcon.Console
	// autoPause means that lazymc runs the server, so that it may be stopped at any time.
	autoPause bool
	mu        sync.Mutex
	// requests holds the time of the last Stop RPC until it is read.
	requests chan time.Time
	// latest is the run in progress, or the last one. It is nil before the first run.
	latest *stopRun
}

// stopRun is one run of the sequence. The other fields must be read only after done is closed.
type stopRun struct {
	done chan struct{}
	// stopped means that the server has closed the connection after "stop".
	stopped bool
	err     error
}

// finished reports whether the run has ended.
func (r *stopRun) finished() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// NewStopper creates a new Stopper. With autoPause, a server that refuses connections is taken for paused.
func NewStopper(logger *zap.Logger, conn rcon.Console, autoPause bool) *Stopper {
	return &Stopper{
		logger:    logger.With(zap.String("func", "stop")),
		conn:      conn,
		autoPause: autoPause,
		mu:        sync.Mutex{},
		requests:  make(chan time.Time, 1),
		latest:    nil,
	}
}

// Requests returns a channel with the time of the last Stop RPC that has not been read.
func (s *Stopper) Requests() <-chan time.Time {
	return s.requests
}

// recordRequest replaces the time in requests. It does not block.
func (s *Stopper) recordRequest() {
	select {
	case <-s.requests:
	default:
	}
	select {
	case s.requests <- time.Now():
	default: // A concurrent call has just recorded its time.
	}
}

// Stop runs `save-all flush` and then `stop`, and waits until the server has stopped
// or ctx is done. If the sequence is already running, Stop waits for its result.
// If the previous run has stopped the server and RCON refuses connections since then,
// Stop returns the result of that run. With autoPause, Stop succeeds also if no run has stopped the server.
func (s *Stopper) Stop(ctx context.Context) error {
	r := s.join()
	select {
	case <-r.done:
		return r.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// join returns the run in progress, or starts a new one.
func (s *Stopper) join() *stopRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.latest
	if prev != nil && !prev.finished() {
		return prev
	}
	r := &stopRun{done: make(chan struct{}), stopped: false, err: nil}
	s.latest = r
	go func() {
		defer close(r.done)
		r.stopped, r.err = s.run(prev)
	}()
	return r
}

// run sends "stop" even if "save-all flush" fails, because the server also saves the world
// while it stops. Skipping "stop" would leave the server to SIGTERM or SIGKILL instead.
// prev is the previous run, or nil. run reports whether the server has stopped.
func (s *Stopper) run(prev *stopRun) (bool, error) {
	s.logger.Info("saving the world")
	var saveErr error
	if err := rcon.SaveAllFlush(s.conn); err != nil {
		// The preStop hook and SIGTERM request the same shutdown, and one may come after the other
		// has finished. A refused connection means that no server listens, so there is nothing to send.
		// A server that is still starting again looks the same. It gets SIGTERM.
		// Other errors, such as a failed authentication, come from a server that listens.
		if prev != nil && prev.stopped && errors.Is(err, syscall.ECONNREFUSED) {
			s.logger.Info("no server accepts RCON since the previous stop, nothing to do")
			return true, prev.err
		}
		// lazymc has stopped the server, which saved the world. Or the server is still starting,
		// and lazymc stops it on the signal from "mcing-agent run-lazymc".
		if s.autoPause && errors.Is(err, syscall.ECONNREFUSED) {
			s.logger.Info(pausedMessage)
			return true, nil
		}
		saveErr = fmt.Errorf("failed to save the world: %w", err)
		s.logger.Error("failed to save the world, stopping the server anyway", zap.Error(err))
	}
	s.logger.Info("stopping the server")
	if err := rcon.Stop(s.conn); err != nil {
		// The save failed on the connection to a server that lazymc has stopped since the last command.
		if s.autoPause && errors.Is(err, syscall.ECONNREFUSED) {
			s.logger.Info(pausedMessage)
			return true, nil
		}
		s.logger.Error("failed to stop the server", zap.Error(err))
		return false, errors.Join(saveErr, fmt.Errorf("failed to stop the server: %w", err))
	}
	s.logger.Info("the server has stopped")
	return true, saveErr
}

func (s agentService) Stop(ctx context.Context, _ *proto.StopRequest) (*proto.StopResponse, error) {
	s.stopper.recordRequest()
	if err := s.stopper.Stop(ctx); err != nil {
		return nil, err
	}
	return &proto.StopResponse{}, nil
}
