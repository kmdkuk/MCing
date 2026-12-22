package cmd

import (
	"context"
	"net"
	"time"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

const minKeepaliveTime = 10 * time.Second

// listen opens the listeners of the gRPC API and creates a server for each of them.
// The server on f.address uses mutual TLS if f.tlsCertDir is set.
// The server on f.localAddress never uses TLS; only processes in the Pod and
// kubectl port-forward, which Kubernetes RBAC authorizes, can reach a loopback address.
func listen(f flags, zapLogger *zap.Logger) ([]*grpc.Server, []net.Listener, error) {
	var tlsOpt []grpc.ServerOption
	if f.tlsCertDir != "" {
		source, err := tlsconfig.NewSource(f.tlsCertDir)
		if err != nil {
			return nil, nil, err
		}
		tlsOpt = append(tlsOpt, grpc.Creds(credentials.NewTLS(source.ServerConfig())))
		zapLogger.Info("serving gRPC with mutual TLS", zap.String("address", f.address))
	} else {
		zapLogger.Warn("serving gRPC without TLS, because --tls-cert-dir is not set", zap.String("address", f.address))
	}

	type endpoint struct {
		address string
		opts    []grpc.ServerOption
	}
	endpoints := []endpoint{{address: f.address, opts: tlsOpt}}
	if f.localAddress != "" {
		endpoints = append(endpoints, endpoint{address: f.localAddress, opts: nil})
	}

	var lc net.ListenConfig
	servers := make([]*grpc.Server, 0, len(endpoints))
	listeners := make([]net.Listener, 0, len(endpoints))
	for _, e := range endpoints {
		lis, err := lc.Listen(context.Background(), "tcp", e.address)
		if err != nil {
			for _, l := range listeners {
				_ = l.Close()
			}
			return nil, nil, err
		}
		listeners = append(listeners, lis)
		servers = append(servers, newGRPCServer(zapLogger, e.opts...))
	}
	return servers, listeners, nil
}

func newGRPCServer(zapLogger *zap.Logger, opts ...grpc.ServerOption) *grpc.Server {
	grpcLogger := zapLogger.Named("grpc")
	logOpts := []logging.Option{
		logging.WithLogOnEvents(logging.StartCall, logging.FinishCall),
		// Add any other option (check functions starting with logging.With).
	}
	opts = append(opts,
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             minKeepaliveTime,
			PermitWithoutStream: false,
		}),
		grpc.ChainUnaryInterceptor(
			logging.UnaryServerInterceptor(InterceptorLogger(grpcLogger), logOpts...),
			// Add any other interceptor you want.
		),
		grpc.ChainStreamInterceptor(
			logging.StreamServerInterceptor(InterceptorLogger(grpcLogger), logOpts...),
			// Add any other interceptor you want.
		),
	)
	return grpc.NewServer(opts...)
}
