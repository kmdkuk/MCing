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
	"os"
	"os/signal"
	"path"
	"sync"
	"syscall"
	"time"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
	"github.com/kmdkuk/mcing/pkg/server"
	"github.com/kmdkuk/mcing/pkg/serverstate"
	"github.com/kmdkuk/mcing/pkg/watcher"
)

const (
	grpcDefaultAddr  = ":9080"
	localDefaultAddr = "127.0.0.1:9081"
	watcherInterval  = 10 * time.Second
	// stopRequestTimeout is how long the agent waits for the preStop hook on SIGTERM with auto-pause.
	stopRequestTimeout = 5 * time.Second
)

type flags struct {
	address      string
	localAddress string
	tlsCertDir   string
	autoPause    bool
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
	f := flags{address: "", localAddress: "", tlsCertDir: "", autoPause: false}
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
	fs.BoolVar(&f.autoPause, "auto-pause", false,
		"lazymc runs the Minecraft server, so the server may be stopped. "+
			"If RCON refuses connections, the Stop RPC then succeeds because there is nothing to stop. "+
			"On SIGTERM, the agent waits a few seconds for the Stop RPC of the preStop hook.")

	rootCmd.AddCommand(newVersionCmd())
	rootCmd.AddCommand(newClientCmd())
	rootCmd.AddCommand(newInstallToolsCmd())
	rootCmd.AddCommand(newRunLazymcCmd())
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
	// gRPC handlers, the stopper and the watcher share one connection. Serialize their commands.
	// The connection is made by the first command, so that the agent serves without RCON.
	// It is not closed at exit, because the stop sequence may still use it.
	console := rcon.NewSyncConsole(rcon.NewReconnectingConsole(zapLogger, dialRcon))
	stopper := server.NewStopper(zapLogger, console, f.autoPause)
	var running func(context.Context) (bool, error)
	if f.autoPause {
		running = serverstate.NewClient(constants.ServerStateAddress).Running
	}
	agentService := server.NewAgentService(zapLogger, console, stopper, running)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup

	wg.Go(func() {
		var wait time.Duration
		if f.autoPause {
			wait = stopRequestTimeout
		}
		stopServerOnSignal(ctx, cancel, stopper, wait, zapLogger)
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

// dialRcon connects to the RCON server with the port in the current server.properties.
func dialRcon() (rcon.Conn, error) {
	props, err := config.ParseServerPropsFromPath(path.Join(constants.DataPath, constants.ServerPropsName))
	if err != nil {
		return nil, err
	}
	conn, err := rcon.NewConn("127.0.0.1:"+props[constants.RconPortProps], os.Getenv(constants.RconPasswordEnvName))
	if err != nil {
		// Do not return conn, which is a typed nil pointer.
		return nil, err
	}
	return conn, nil
}

// stopServerOnSignal stops the Minecraft server on SIGTERM or an interrupt, and then calls cancel.
func stopServerOnSignal(
	ctx context.Context,
	cancel context.CancelFunc,
	stopper serverStopper,
	requestTimeout time.Duration,
	logger *zap.Logger,
) {
	sigCtx, stopNotify := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stopNotify()
	stopServerOnDone(ctx, sigCtx.Done(), cancel, stopper, requestTimeout, logger)
}

// serverStopper is implemented by *server.Stopper.
type serverStopper interface {
	Stop(ctx context.Context) error
	Requests() <-chan time.Time
}

// stopServerOnDone stops the Minecraft server when sig is closed, and then calls cancel.
// Kubernetes sends SIGTERM to this sidecar while the preStop hook of the minecraft container
// is still calling the Stop RPC, so cancel, which stops the gRPC server, waits until the server has stopped.
// It then waits up to requestTimeout for the Stop RPC. A paused server has nothing to stop, so the agent
// would otherwise exit before the hook connects, and the hook would fail.
// It returns without stopping the server if ctx is done first.
func stopServerOnDone(
	ctx context.Context,
	sig <-chan struct{},
	cancel context.CancelFunc,
	stopper serverStopper,
	requestTimeout time.Duration,
	logger *zap.Logger,
) {
	select {
	case <-ctx.Done():
		return
	case <-sig:
	}
	received := time.Now()
	logger.Info("received a termination signal, stopping the Minecraft server before exiting")
	if err := stopper.Stop(ctx); err != nil {
		logger.Error("failed to stop the Minecraft server", zap.Error(err))
	}
	if requestTimeout > 0 && !waitForRequest(ctx, stopper.Requests(), received, requestTimeout) {
		logger.Info("the preStop hook has not called Stop, exiting")
	}
	cancel()
}

// waitForRequest waits up to timeout for the request of the preStop hook that belongs to a signal
// received at the given time, and reports whether it came. The hook may call shortly before the signal.
// An earlier request is from a restart of only the minecraft container, and is ignored.
func waitForRequest(
	ctx context.Context,
	requests <-chan time.Time,
	received time.Time,
	timeout time.Duration,
) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case t := <-requests:
			if received.Sub(t) < timeout {
				return true
			}
		case <-timer.C:
			return false
		case <-ctx.Done():
			return false
		}
	}
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := NewRootCmd().Execute(); err != nil {
		os.Exit(exitCode(err))
	}
}
