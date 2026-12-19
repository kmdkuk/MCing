/*
Copyright © 2020 kouki kamada(kmdkuk.com)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
*/

// Package cmd represents the base command when called without any subcommands.
package cmd

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path"
	"sync"
	"syscall"
	"time"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	james4krcon "github.com/james4k/rcon"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
	"github.com/kmdkuk/mcing/pkg/server"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
	"github.com/kmdkuk/mcing/pkg/watcher"
)

const (
	grpcDefaultAddr  = ":9080"
	localDefaultAddr = "127.0.0.1:9081"
	minKeepaliveTime = 10 * time.Second
	rconRetryCount   = 30
	watcherInterval  = 10 * time.Second
)

type flags struct {
	address      string
	localAddress string
	tlsCertDir   string
}

// InterceptorLogger adapts zap logger to interceptor logger.
// This code is simple enough to be copied and not imported.
func InterceptorLogger(l *zap.Logger) logging.Logger {
	return logging.LoggerFunc(func(_ context.Context, lvl logging.Level, msg string, fields ...any) {
		f := make([]zap.Field, 0, len(fields)/2) //nolint:mnd // fields are key-value pairs

		for i := 0; i < len(fields); i += 2 {
			key := fields[i]
			value := fields[i+1]

			switch v := value.(type) {
			case string:
				f = append(f, zap.String(fmt.Sprintf("%v", key), v))
			case int:
				f = append(f, zap.Int(fmt.Sprintf("%v", key), v))
			case bool:
				f = append(f, zap.Bool(fmt.Sprintf("%v", key), v))
			default:
				f = append(f, zap.Any(fmt.Sprintf("%v", key), v))
			}
		}

		logger := l.WithOptions(zap.AddCallerSkip(1)).With(f...)

		switch lvl {
		case logging.LevelDebug:
			logger.Debug(msg)
		case logging.LevelInfo:
			logger.Info(msg)
		case logging.LevelWarn:
			logger.Warn(msg)
		case logging.LevelError:
			logger.Error(msg)
		default:
			panic(fmt.Sprintf("unknown level %v", lvl))
		}
	})
}

// NewRootCmd represents the base command when called without any subcommands.
func NewRootCmd() *cobra.Command {
	f := flags{address: "", localAddress: "", tlsCertDir: ""}
	rootCmd := &cobra.Command{
		Use:   "mcing-agent",
		Short: "A brief description of your application",
		Long: `A longer description that spans multiple lines and likely contains
examples and usage of using your application. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
		// Uncomment the following line if your bare application
		// has an action associated with it:
		RunE: func(_ *cobra.Command, _ []string) error {
			return runAgent(f)
		},
	}

	fs := rootCmd.Flags()
	fs.StringVar(&f.address, "address", grpcDefaultAddr,
		"Listening address and port for gRPC API. It uses mutual TLS if --tls-cert-dir is set.")
	fs.StringVar(&f.localAddress, "local-address", localDefaultAddr,
		"Listening address and port for gRPC API without TLS, for kubectl port-forward. "+
			"Keep it on a loopback address. Empty disables it.")
	fs.StringVar(&f.tlsCertDir, "tls-cert-dir", "",
		"Directory that contains tls.crt, tls.key and ca.crt. "+
			"If set, the gRPC API on --address requires a client certificate signed by ca.crt.")

	rootCmd.AddCommand(newVersionCmd())
	rootCmd.AddCommand(newClientCmd())
	rootCmd.AddCommand(newInstallToolsCmd())
	return rootCmd
}

func runAgent(f flags) error {
	zapLogger, err := zap.NewProduction(zap.AddStacktrace(zapcore.DPanicLevel))
	if err != nil {
		return err
	}
	defer func() {
		_ = zapLogger.Sync()
	}()

	servers, listeners, err := listen(f, zapLogger)
	if err != nil {
		return err
	}
	retryCount := 0
	var conn *james4krcon.RemoteConsole
	var props map[string]string
	for {
		props, err = config.ParseServerPropsFromPath(path.Join(constants.DataPath, constants.ServerPropsName))
		if err != nil {
			return err
		}

		hostPort := "127.0.0.1:" + props[constants.RconPortProps]
		password := os.Getenv(constants.RconPasswordEnvName)

		conn, err = rcon.NewConn(hostPort, password)
		if err == nil {
			break
		}
		if retryCount > rconRetryCount {
			return err
		}
		retryCount++
		wait := 1 * retryCount
		zapLogger.Error(fmt.Sprintf("connection error, retry after %d seconds", wait), zap.Error(err))
		time.Sleep(time.Duration(wait) * time.Second)
	}
	defer func() {
		err = conn.Close()
	}()

	// gRPC handlers, the stopper and the watcher share one connection. Serialize their commands.
	console := rcon.NewSyncConsole(conn)
	stopper := server.NewStopper(zapLogger, console)
	agentService := server.NewAgentService(zapLogger, console, stopper)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup

	wg.Go(func() {
		stopServerOnSignal(ctx, cancel, stopper, zapLogger)
	})
	for i, grpcServer := range servers {
		lis := listeners[i]
		proto.RegisterAgentServer(grpcServer, agentService)
		wg.Go(func() {
			err := grpcServer.Serve(lis)
			if err != nil {
				zapLogger.Error("failed to serve", zap.Error(err), zap.String("address", lis.Addr().String()))
				cancel()
			}
		})
		wg.Go(func() {
			<-ctx.Done()
			grpcServer.GracefulStop()
		})
	}

	wg.Go(func() {
		err := watcher.Watch(ctx, console, watcherInterval, watcher.NewDefaultConfig())
		if err != nil {
			zapLogger.Error("failed to watch", zap.Error(err))
		}
	})

	wg.Wait()
	return nil
}

// stopServerOnSignal stops the Minecraft server on SIGTERM or an interrupt, and then calls cancel.
func stopServerOnSignal(
	ctx context.Context,
	cancel context.CancelFunc,
	stopper serverStopper,
	logger *zap.Logger,
) {
	sigCtx, stopNotify := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stopNotify()
	stopServerOnDone(ctx, sigCtx.Done(), cancel, stopper, logger)
}

// serverStopper is implemented by *server.Stopper.
type serverStopper interface {
	Stop(ctx context.Context) error
}

// stopServerOnDone stops the Minecraft server when sig is closed, and then calls cancel.
// Kubernetes sends SIGTERM to this sidecar while the preStop hook of the minecraft container
// is still calling the Stop RPC, so cancel, which stops the gRPC server, waits until the server has stopped.
// It returns without stopping the server if ctx is done first.
func stopServerOnDone(
	ctx context.Context,
	sig <-chan struct{},
	cancel context.CancelFunc,
	stopper serverStopper,
	logger *zap.Logger,
) {
	select {
	case <-ctx.Done():
		return
	case <-sig:
	}
	logger.Info("received a termination signal, stopping the Minecraft server before exiting")
	if err := stopper.Stop(ctx); err != nil {
		logger.Error("failed to stop the Minecraft server", zap.Error(err))
	}
	cancel()
}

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

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := NewRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
