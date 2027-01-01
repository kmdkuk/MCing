package cmd

import (
	"context"
	"crypto/x509"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
	"github.com/kmdkuk/mcing/pkg/tlsconfig/tlsconfigtest"
)

const agentServerName = "agent"

type kickingAgent struct {
	*fakeAgent
}

func (kickingAgent) Kick(context.Context, *proto.KickRequest) (*proto.KickResponse, error) {
	return &proto.KickResponse{}, nil
}

// serveAgent opens the listeners of f, serves a fake agent on them, and returns their addresses.
func serveAgent(t *testing.T, f flags, logger *zap.Logger) []string {
	t.Helper()
	servers, listeners, err := listen(f, logger)
	require.NoError(t, err)
	agentServer := kickingAgent{fakeAgent: newFakeAgent(nil, 0)}
	addresses := make([]string, 0, len(listeners))
	for i, s := range servers {
		proto.RegisterAgentServer(s, agentServer)
		lis := listeners[i]
		addresses = append(addresses, lis.Addr().String())
		go func() {
			_ = s.Serve(lis)
		}()
		t.Cleanup(s.Stop)
	}
	return addresses
}

func dialAgent(t *testing.T, address string, creds credentials.TransportCredentials) proto.AgentClient {
	t.Helper()
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(creds))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return proto.NewAgentClient(conn)
}

func clientCredentials(
	t *testing.T,
	ca *tlsconfigtest.TestCA,
	usage x509.ExtKeyUsage,
	commonName string,
) credentials.TransportCredentials {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, ca.WriteLeafWithCommonName(dir, 3, usage, commonName))
	source, err := tlsconfig.NewSource(dir)
	require.NoError(t, err)
	config, err := source.ClientConfig(agentServerName)
	require.NoError(t, err)
	return credentials.NewTLS(config)
}

func TestListenAuthorization(t *testing.T) {
	t.Parallel()

	// Given: an agent with mutual TLS
	ca, err := tlsconfigtest.NewTestCA("test-ca")
	require.NoError(t, err)
	certDir := t.TempDir()
	require.NoError(t, ca.WriteLeaf(certDir, 2, x509.ExtKeyUsageServerAuth, agentServerName))
	core, logs := observer.New(zap.InfoLevel)
	addresses := serveAgent(
		t,
		flags{
			address:      "127.0.0.1:0",
			localAddress: "127.0.0.1:0",
			tlsCertDir:   certDir,
			autoPause:    false,
		},
		zap.New(core),
	)
	require.Len(t, addresses, 2)
	tlsAddress, localAddress := addresses[0], addresses[1]

	t.Run("a registered client", func(t *testing.T) {
		t.Parallel()

		client := dialAgent(t, tlsAddress, clientCredentials(t, ca, x509.ExtKeyUsageClientAuth, "sabawner"))

		// When: it calls Kick and Stop
		_, kickErr := client.Kick(t.Context(), &proto.KickRequest{Player: "steve", Reason: ""})
		_, stopErr := client.Stop(t.Context(), &proto.StopRequest{})

		// Then: only Kick is allowed
		require.NoError(t, kickErr)
		assert.Equal(t, codes.PermissionDenied, status.Code(stopErr))

		// Then: the calls are logged with the name of the client, including the denied one
		entries := logs.FilterField(zap.String("client", "sabawner"))
		assert.NotZero(t, entries.FilterField(zap.String("grpc.method", "Kick")).Len())
		assert.NotZero(t, entries.FilterField(zap.String("grpc.code", codes.PermissionDenied.String())).Len())
	})

	t.Run("the controller", func(t *testing.T) {
		t.Parallel()

		client := dialAgent(t, tlsAddress,
			clientCredentials(t, ca, x509.ExtKeyUsageClientAuth, constants.AgentControllerCommonName))

		// When: it calls Stop
		_, err := client.Stop(t.Context(), &proto.StopRequest{})

		// Then: it is allowed
		require.NoError(t, err)
	})

	t.Run("the certificate of an agent", func(t *testing.T) {
		t.Parallel()

		client := dialAgent(t, tlsAddress,
			clientCredentials(t, ca, x509.ExtKeyUsageServerAuth, constants.AgentControllerCommonName))

		// When: it calls Kick
		_, err := client.Kick(t.Context(), &proto.KickRequest{Player: "steve", Reason: ""})

		// Then: the handshake fails
		assert.Equal(t, codes.Unavailable, status.Code(err))
	})

	t.Run("the loopback listener", func(t *testing.T) {
		t.Parallel()

		client := dialAgent(t, localAddress, insecure.NewCredentials())

		// When: Stop is called without a certificate
		_, err := client.Stop(t.Context(), &proto.StopRequest{})

		// Then: it is allowed
		require.NoError(t, err)
	})
}

func TestListenWithoutTLS(t *testing.T) {
	t.Parallel()

	// Given: an agent without --tls-cert-dir
	addresses := serveAgent(
		t,
		flags{address: "127.0.0.1:0", localAddress: "", tlsCertDir: "", autoPause: false},
		zap.NewNop(),
	)
	require.Len(t, addresses, 1)

	// When: Stop is called on the main listener
	_, err := dialAgent(t, addresses[0], insecure.NewCredentials()).Stop(t.Context(), &proto.StopRequest{})

	// Then: it is allowed
	require.NoError(t, err)
}
