package tlsconfig_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kmdkuk/mcing/pkg/tlsconfig"
	"github.com/kmdkuk/mcing/pkg/tlsconfig/tlsconfigtest"
)

const serverName = "mcing-test-0.mcing-test-headless.default.svc"

type pki struct {
	ca        *tlsconfigtest.TestCA
	serverDir string
	clientDir string
}

func newPKI(t *testing.T) pki {
	t.Helper()
	ca, err := tlsconfigtest.NewTestCA("test-ca")
	require.NoError(t, err)
	p := pki{ca: ca, serverDir: t.TempDir(), clientDir: t.TempDir()}
	require.NoError(t, ca.WriteLeaf(p.serverDir, 2, x509.ExtKeyUsageServerAuth, serverName))
	require.NoError(t, ca.WriteLeaf(p.clientDir, 3, x509.ExtKeyUsageClientAuth))
	return p
}

// handshake runs a TLS handshake over loopback TCP and returns the errors of both sides.
func handshake(t *testing.T, serverConfig, clientConfig *tls.Config) (error, error) {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer lis.Close()

	serverErr := make(chan error, 1)
	go func() {
		conn, acceptErr := lis.Accept()
		if acceptErr != nil {
			serverErr <- acceptErr
			return
		}
		defer conn.Close()
		server := tls.Server(conn, serverConfig)
		handshakeErr := server.HandshakeContext(context.Background())
		if handshakeErr == nil {
			// Echo one byte, so that the client sees the result of the client certificate check.
			buf := make([]byte, 1)
			if _, handshakeErr = server.Read(buf); handshakeErr == nil {
				_, handshakeErr = server.Write(buf)
			}
		}
		serverErr <- handshakeErr
	}()

	var d net.Dialer
	conn, err := d.DialContext(context.Background(), "tcp", lis.Addr().String())
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	client := tls.Client(conn, clientConfig)
	clientErr := client.HandshakeContext(context.Background())
	if clientErr == nil {
		_, clientErr = client.Write([]byte{0})
	}
	if clientErr == nil {
		_, clientErr = client.Read(make([]byte, 1))
	}
	if clientErr != nil {
		// Unblock the server if the client gave up first.
		_ = conn.Close()
	}
	return <-serverErr, clientErr
}

func TestMutualTLS(t *testing.T) {
	t.Parallel()

	// Given: a server and a client certificate issued by the same CA
	p := newPKI(t)
	server, err := tlsconfig.NewSource(p.serverDir)
	require.NoError(t, err)
	client, err := tlsconfig.NewSource(p.clientDir)
	require.NoError(t, err)
	clientConfig, err := client.ClientConfig(serverName)
	require.NoError(t, err)

	// When: they handshake
	serverErr, clientErr := handshake(t, server.ServerConfig(), clientConfig)

	// Then: both sides accept each other
	require.NoError(t, serverErr)
	require.NoError(t, clientErr)
}

func TestMutualTLSRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, p pki) *tls.Config
	}{
		{
			name: "no client certificate",
			setup: func(t *testing.T, p pki) *tls.Config {
				t.Helper()
				c, err := tlsconfig.NewSource(p.clientDir)
				require.NoError(t, err)
				cfg, err := c.ClientConfig(serverName)
				require.NoError(t, err)
				cfg.Certificates = nil
				return cfg
			},
		},
		{
			name: "client certificate from another CA",
			setup: func(t *testing.T, p pki) *tls.Config {
				t.Helper()
				other, err := tlsconfigtest.NewTestCA("other-ca")
				require.NoError(t, err)
				dir := t.TempDir()
				require.NoError(t, other.WriteLeaf(dir, 4, x509.ExtKeyUsageClientAuth))
				c, err := tlsconfig.NewSource(dir)
				require.NoError(t, err)
				cfg, err := c.ClientConfig(serverName)
				require.NoError(t, err)
				// Trust the server, so that only the server can reject the handshake.
				ok, err := tlsconfig.NewSource(p.clientDir)
				require.NoError(t, err)
				okCfg, err := ok.ClientConfig(serverName)
				require.NoError(t, err)
				cfg.RootCAs = okCfg.RootCAs
				return cfg
			},
		},
		{
			name: "server certificate used as a client certificate",
			setup: func(t *testing.T, p pki) *tls.Config {
				t.Helper()
				c, err := tlsconfig.NewSource(p.serverDir)
				require.NoError(t, err)
				cfg, err := c.ClientConfig(serverName)
				require.NoError(t, err)
				return cfg
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a client that the server must not trust
			p := newPKI(t)
			server, err := tlsconfig.NewSource(p.serverDir)
			require.NoError(t, err)
			clientConfig := tt.setup(t, p)

			// When: they handshake
			serverErr, _ := handshake(t, server.ServerConfig(), clientConfig)

			// Then: the server rejects the client
			require.Error(t, serverErr)
		})
	}
}

func TestClientRejectsWrongServerName(t *testing.T) {
	t.Parallel()

	// Given: a client that expects the certificate of another agent
	p := newPKI(t)
	server, err := tlsconfig.NewSource(p.serverDir)
	require.NoError(t, err)
	client, err := tlsconfig.NewSource(p.clientDir)
	require.NoError(t, err)
	clientConfig, err := client.ClientConfig("mcing-other-0.mcing-other-headless.default.svc")
	require.NoError(t, err)

	// When: they handshake
	_, clientErr := handshake(t, server.ServerConfig(), clientConfig)

	// Then: the client rejects the server
	require.Error(t, clientErr)
}

func TestSourceReloadsChangedFiles(t *testing.T) {
	t.Parallel()

	// Given: a server whose certificate is renewed by a new CA after it started
	p := newPKI(t)
	server, err := tlsconfig.NewSource(p.serverDir)
	require.NoError(t, err)
	serverConfig := server.ServerConfig()

	newCA, err := tlsconfigtest.NewTestCA("new-ca")
	require.NoError(t, err)
	require.NoError(t, newCA.WriteLeaf(p.serverDir, 5, x509.ExtKeyUsageServerAuth, serverName))
	newClientDir := t.TempDir()
	require.NoError(t, newCA.WriteLeaf(newClientDir, 6, x509.ExtKeyUsageClientAuth))

	// When: a client of the new CA connects
	client, err := tlsconfig.NewSource(newClientDir)
	require.NoError(t, err)
	clientConfig, err := client.ClientConfig(serverName)
	require.NoError(t, err)
	serverErr, clientErr := handshake(t, serverConfig, clientConfig)

	// Then: the server uses the new files without a restart
	require.NoError(t, serverErr)
	require.NoError(t, clientErr)
}

func TestNewSourceErrors(t *testing.T) {
	t.Parallel()

	// Given: a directory without certificates
	dir := t.TempDir()

	// When: a Source is created
	_, err := tlsconfig.NewSource(dir)

	// Then: it fails
	require.Error(t, err)
}

func TestClientConfigRequiresServerName(t *testing.T) {
	t.Parallel()

	// Given: a valid Source
	p := newPKI(t)
	client, err := tlsconfig.NewSource(p.clientDir)
	require.NoError(t, err)

	// When: no server name is given
	_, err = client.ClientConfig("")

	// Then: it fails
	assert.Error(t, err)
}

func TestClientConfigReloadsChangedFiles(t *testing.T) {
	t.Parallel()

	// Given: a client whose certificate is renewed by a new CA after the Source was created
	p := newPKI(t)
	client, err := tlsconfig.NewSource(p.clientDir)
	require.NoError(t, err)
	oldConfig, err := client.ClientConfig(serverName)
	require.NoError(t, err)

	newCA, err := tlsconfigtest.NewTestCA("new-ca")
	require.NoError(t, err)
	require.NoError(t, newCA.WriteLeaf(p.clientDir, 7, x509.ExtKeyUsageClientAuth))
	newServerDir := t.TempDir()
	require.NoError(t, newCA.WriteLeaf(newServerDir, 8, x509.ExtKeyUsageServerAuth, serverName))
	server, err := tlsconfig.NewSource(newServerDir)
	require.NoError(t, err)

	// When: a configuration is created for a new connection
	newConfig, err := client.ClientConfig(serverName)
	require.NoError(t, err)

	// Then: it uses the new files, while the old configuration keeps the old ones
	serverErr, clientErr := handshake(t, server.ServerConfig(), newConfig)
	require.NoError(t, serverErr)
	require.NoError(t, clientErr)
	_, clientErr = handshake(t, server.ServerConfig(), oldConfig)
	require.Error(t, clientErr)
}
