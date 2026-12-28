package server

import (
	"sync"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// NewAgentService creates a new AgentServer.
// The Stop RPC uses stopper, which the caller may share with other triggers of the shutdown.
func NewAgentService(logger *zap.Logger, conn rcon.Console, stopper *Stopper) proto.AgentServer {
	return agentService{ //nolint:exhaustruct_v5 // unimplemented embedded struct
		logger:   logger.With(zap.String("service", "mcing-agent")),
		conn:     conn,
		dataPath: constants.DataPath,
		stopper:  stopper,

		storageMu: &sync.Mutex{},
	}
}

type agentService struct {
	proto.UnimplementedAgentServer

	logger   *zap.Logger
	conn     rcon.Console
	dataPath string
	stopper  *Stopper

	// storageMu allows one walk of the data directory at a time.
	storageMu *sync.Mutex
}
