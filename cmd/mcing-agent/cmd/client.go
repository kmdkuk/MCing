package cmd

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
)

type clientFlags struct {
	address string
	timeout time.Duration
}

func newClientCmd() *cobra.Command {
	f := clientFlags{
		// The loopback listener does not require a client certificate.
		address: net.JoinHostPort("127.0.0.1", strconv.Itoa(int(constants.AgentLocalPort))),
		timeout: 0,
	}
	clientCmd := &cobra.Command{
		Use:   "client",
		Short: "Call the gRPC API of a running mcing-agent",
	}
	pfs := clientCmd.PersistentFlags()
	pfs.StringVar(&f.address, "address", f.address, "Address and port of the mcing-agent gRPC API.")
	pfs.DurationVar(&f.timeout, "timeout", f.timeout, "Timeout of the request. 0 means no timeout.")

	clientCmd.AddCommand(newClientStopCmd(&f))
	return clientCmd
}

func newClientStopCmd(f *clientFlags) *cobra.Command {
	ignoreUnavailable := false
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Save the world and stop the Minecraft server",
		Long: `Save the world with "save-all flush" and stop the Minecraft server with "stop".
The command returns after the server has stopped.
It is used as the preStop hook of the minecraft container.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runClient(cmd.Context(), f, func(ctx context.Context, c proto.AgentClient) error {
				_, err := c.Stop(ctx, &proto.StopRequest{})
				if ignoreUnavailable && status.Code(err) == codes.Unavailable {
					return nil
				}
				return err
			})
		},
	}
	// The agent gets SIGTERM together with the preStop hook. While the server is paused, it has
	// nothing to stop and exits before the hook connects to it.
	cmd.Flags().BoolVar(&ignoreUnavailable, "ignore-unavailable", ignoreUnavailable,
		"Succeed if mcing-agent does not run. Use it only if something else stops the server, such as run-lazymc.")
	return cmd
}

func runClient(
	ctx context.Context,
	f *clientFlags,
	call func(context.Context, proto.AgentClient) error,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if f.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, f.timeout)
		defer cancel()
	}
	conn, err := grpc.NewClient(f.address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("failed to create a client for %s: %w", f.address, err)
	}
	defer func() {
		_ = conn.Close()
	}()
	if err := call(ctx, proto.NewAgentClient(conn)); err != nil {
		return fmt.Errorf("request to %s failed: %w", f.address, err)
	}
	return nil
}
