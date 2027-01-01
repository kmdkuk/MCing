package server

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// NewAgentService creates a new AgentServer.
// The Stop RPC uses stopper, which the caller may share with other triggers of the shutdown.
// The GetServerState RPC uses running, which tells whether the server process exists.
// It is nil without auto-pause, where the server always runs.
func NewAgentService(
	logger *zap.Logger,
	conn rcon.Console,
	stopper *Stopper,
	running func(context.Context) (bool, error),
) proto.AgentServer {
	return agentService{ //nolint:exhaustruct_v5 // unimplemented embedded struct
		logger:   logger.With(zap.String("service", "mcing-agent")),
		conn:     conn,
		dataPath: constants.DataPath,
		stopper:  stopper,
		running:  running,

		storageMu: &sync.Mutex{},
	}
}

type agentService struct {
	proto.UnimplementedAgentServer

	logger   *zap.Logger
	conn     rcon.Console
	dataPath string
	stopper  *Stopper
	running  func(context.Context) (bool, error)

	// storageMu allows one walk of the data directory at a time.
	storageMu *sync.Mutex
}
