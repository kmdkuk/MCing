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

	"github.com/kmdkuk/mcing/pkg/server"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

const minKeepaliveTime = 10 * time.Second

// listen opens the listeners of the gRPC API and creates a server for each of them.
// The server on f.address uses mutual TLS if f.tlsCertDir is set, and then
// authorizes each RPC by the common name of the client certificate.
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
		address   string
		opts      []grpc.ServerOption
		authorize bool
	}
	endpoints := []endpoint{{address: f.address, opts: tlsOpt, authorize: f.tlsCertDir != ""}}
	if f.localAddress != "" {
		endpoints = append(endpoints, endpoint{address: f.localAddress, opts: nil, authorize: false})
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
		servers = append(servers, newGRPCServer(zapLogger, e.authorize, e.opts...))
	}
	return servers, listeners, nil
}

// newGRPCServer creates a server that logs each call. If authorize is true, the server has to use
// mutual TLS; it logs the name of the client and rejects the RPCs that the client may not call.
func newGRPCServer(zapLogger *zap.Logger, authorize bool, opts ...grpc.ServerOption) *grpc.Server {
	grpcLogger := zapLogger.Named("grpc")
	logOpts := []logging.Option{
		logging.WithLogOnEvents(logging.StartCall, logging.FinishCall),
		// Add any other option (check functions starting with logging.With).
	}
	if authorize {
		logOpts = append(logOpts, logging.WithFieldsFromContext(clientFields))
	}
	unary := []grpc.UnaryServerInterceptor{
		logging.UnaryServerInterceptor(InterceptorLogger(grpcLogger), logOpts...),
	}
	stream := []grpc.StreamServerInterceptor{
		logging.StreamServerInterceptor(InterceptorLogger(grpcLogger), logOpts...),
	}
	// After the logging interceptors, so that denied calls are logged.
	if authorize {
		unary = append(unary, server.AuthorizeUnary)
		stream = append(stream, server.AuthorizeStream)
	}
	opts = append(opts,
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             minKeepaliveTime,
			PermitWithoutStream: false,
		}),
		grpc.ChainUnaryInterceptor(unary...),
		grpc.ChainStreamInterceptor(stream...),
	)
	return grpc.NewServer(opts...)
}

// clientFields returns the log fields that identify the client of a call.
func clientFields(ctx context.Context) logging.Fields {
	name, ok := server.ClientName(ctx)
	if !ok {
		return nil
	}
	return logging.Fields{"client", name}
}
