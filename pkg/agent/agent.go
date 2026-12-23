package agent

import (
	"context"
	"io"
	"net"
	"strconv"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	"github.com/kmdkuk/mcing/pkg/constants"
	agent "github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

const (
	keepaliveTime     = 1 * time.Minute
	backoffBaseDelay  = 1.0 * time.Second
	backoffMultiplier = 1.6
	backoffJitter     = 0.2
	backoffMaxDelay   = 30 * time.Second
	minConnectTimeout = 20 * time.Second
)

// Conn represents a gRPC connection to a mcing-agent.
type Conn interface {
	agent.AgentClient
	io.Closer
}

type agentConn struct {
	agent.AgentClient
	*grpc.ClientConn
}

var _ Conn = agentConn{} //nolint:exhaustruct_v5 // interface check

// Factory represents the interface of a factory to create Conn.
type Factory interface {
	// New connects to the agent at host over mutual TLS. host is the IP of the Pod,
	// or its DNS name for clients that cannot read Pods.
	// serverName must be one of the DNS names in the certificate of the agent.
	New(ctx context.Context, host, serverName string) (Conn, error)
}

// NewFactory returns a new Factory that authenticates with the client certificate in source.
func NewFactory(source *tlsconfig.Source) Factory {
	return defaultAgentFactory{source: source, port: constants.AgentPort}
}

type defaultAgentFactory struct {
	source *tlsconfig.Source
	port   int32
}

var _ Factory = defaultAgentFactory{} //nolint:exhaustruct_v5 // interface check

func (f defaultAgentFactory) New(_ context.Context, host, serverName string) (Conn, error) {
	tlsConfig, err := f.source.ClientConfig(serverName)
	if err != nil {
		return agentConn{}, err
	}
	addr := net.JoinHostPort(host, strconv.Itoa(int(f.port)))
	kp := keepalive.ClientParameters{
		Time:                keepaliveTime,
		Timeout:             0,
		PermitWithoutStream: false,
	}
	cp := grpc.ConnectParams{
		Backoff: backoff.Config{
			BaseDelay:  backoffBaseDelay,
			Multiplier: backoffMultiplier,
			Jitter:     backoffJitter,
			MaxDelay:   backoffMaxDelay,
		},
		MinConnectTimeout: minConnectTimeout,
	}
	conn, err := grpc.NewClient(addr,
		grpc.WithKeepaliveParams(kp),
		grpc.WithConnectParams(cp),
		grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)),
	)
	if err != nil {
		return agentConn{}, err
	}
	return agentConn{
		AgentClient: agent.NewAgentClient(conn),
		ClientConn:  conn,
	}, nil
}
