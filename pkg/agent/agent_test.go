package agent

import (
	"context"
	"crypto/x509"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
	"github.com/kmdkuk/mcing/pkg/tlsconfig/tlsconfigtest"
)

const testServerName = "mcing-test-0.mcing-test-headless.default.svc"

type stubAgentServer struct {
	proto.UnimplementedAgentServer
}

func (stubAgentServer) SyncOps(context.Context, *proto.SyncOpsRequest) (*proto.SyncOpsResponse, error) {
	return &proto.SyncOpsResponse{}, nil
}

// startAgent starts a gRPC server with mutual TLS on loopback and returns its port.
func startAgent(t *testing.T, ca *tlsconfigtest.TestCA) int32 {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, ca.WriteLeaf(dir, 10, x509.ExtKeyUsageServerAuth, testServerName))
	source, err := tlsconfig.NewSource(dir)
	require.NoError(t, err)

	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(source.ServerConfig())))
	proto.RegisterAgentServer(server, stubAgentServer{UnimplementedAgentServer: proto.UnimplementedAgentServer{}})
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	tcpAddr, ok := lis.Addr().(*net.TCPAddr)
	require.True(t, ok)
	return int32(tcpAddr.Port) //nolint:gosec // a TCP port fits in int32
}

func newTestFactory(t *testing.T, ca *tlsconfigtest.TestCA, port int32) Factory {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, ca.WriteLeaf(dir, 11, x509.ExtKeyUsageClientAuth))
	source, err := tlsconfig.NewSource(dir)
	require.NoError(t, err)
	return defaultAgentFactory{source: source, port: port}
}

func callSyncOps(t *testing.T, f Factory, serverName string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := f.New(ctx, "127.0.0.1", serverName)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.SyncOps(
		ctx,
		&proto.SyncOpsRequest{Users: nil, Mode: proto.SyncMode_SYNC_MODE_MERGE},
		grpc.WaitForReady(false),
	)
	return err
}

func TestFactoryConnectsWithMutualTLS(t *testing.T) {
	t.Parallel()

	// Given: an agent and a client certificate issued by the same CA
	ca, err := tlsconfigtest.NewTestCA("test-ca")
	require.NoError(t, err)
	f := newTestFactory(t, ca, startAgent(t, ca))

	// When: the controller calls an RPC
	err = callSyncOps(t, f, testServerName)

	// Then: it succeeds
	require.NoError(t, err)
}

func TestFactoryRejectsAgentOfAnotherCA(t *testing.T) {
	t.Parallel()

	// Given: an agent whose certificate is issued by another CA
	ca, err := tlsconfigtest.NewTestCA("test-ca")
	require.NoError(t, err)
	other, err := tlsconfigtest.NewTestCA("other-ca")
	require.NoError(t, err)
	f := newTestFactory(t, ca, startAgent(t, other))

	// When: the controller calls an RPC
	err = callSyncOps(t, f, testServerName)

	// Then: it fails
	require.Error(t, err)
}

func TestFactoryRejectsWrongServerName(t *testing.T) {
	t.Parallel()

	// Given: an agent with the certificate of another server
	ca, err := tlsconfigtest.NewTestCA("test-ca")
	require.NoError(t, err)
	f := newTestFactory(t, ca, startAgent(t, ca))

	// When: the controller expects another name
	err = callSyncOps(t, f, "mcing-other-0.mcing-other-headless.default.svc")

	// Then: it fails
	require.Error(t, err)
}

func TestFactoryRequiresServerName(t *testing.T) {
	t.Parallel()

	// Given: a factory
	ca, err := tlsconfigtest.NewTestCA("test-ca")
	require.NoError(t, err)
	f := newTestFactory(t, ca, 9080)

	// When: no server name is given
	_, err = f.New(context.Background(), "127.0.0.1", "")

	// Then: it fails
	require.Error(t, err)
}
