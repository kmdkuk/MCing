package server

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// Stopper saves the world and stops the Minecraft server.
// The sequence runs at most once, however many callers request it.
// Both the Stop RPC, called from the preStop hook of the minecraft container,
// and the agent itself on SIGTERM use the same Stopper.
type Stopper struct {
	logger *zap.Logger
	conn   rcon.Console
	once   sync.Once
	done   chan struct{}
	err    error
}

// NewStopper creates a new Stopper.
func NewStopper(logger *zap.Logger, conn rcon.Console) *Stopper {
	return &Stopper{
		logger: logger.With(zap.String("func", "stop")),
		conn:   conn,
		once:   sync.Once{},
		done:   make(chan struct{}),
		err:    nil,
	}
}

// Stop runs `save-all flush` and then `stop`, and waits until the server has stopped
// or ctx is done. If the sequence has already started, Stop waits for its result.
func (s *Stopper) Stop(ctx context.Context) error {
	s.once.Do(func() {
		go s.run()
	})
	select {
	case <-s.done:
		return s.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// run sends "stop" even if "save-all flush" fails, because the server also saves the world
// while it stops. Skipping "stop" would leave the server to SIGTERM or SIGKILL instead.
func (s *Stopper) run() {
	defer close(s.done)
	s.logger.Info("saving the world")
	var saveErr error
	if err := rcon.SaveAllFlush(s.conn); err != nil {
		saveErr = fmt.Errorf("failed to save the world: %w", err)
		s.logger.Error("failed to save the world, stopping the server anyway", zap.Error(err))
	}
	s.logger.Info("stopping the server")
	if err := rcon.Stop(s.conn); err != nil {
		s.err = errors.Join(saveErr, fmt.Errorf("failed to stop the server: %w", err))
		s.logger.Error("failed to stop the server", zap.Error(err))
		return
	}
	s.err = saveErr
	s.logger.Info("the server has stopped")
}

func (s agentService) Stop(ctx context.Context, _ *proto.StopRequest) (*proto.StopResponse, error) {
	if err := s.stopper.Stop(ctx); err != nil {
		return nil, err
	}
	return &proto.StopResponse{}, nil
}
