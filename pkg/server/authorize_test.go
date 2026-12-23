package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
)

// peerContext returns the context of a call over a connection with authInfo.
func peerContext(authInfo credentials.AuthInfo) context.Context {
	return peer.NewContext(context.Background(), &peer.Peer{ //nolint:exhaustruct_v5 // only AuthInfo is used
		AuthInfo: authInfo,
	})
}

// clientContext returns the context of a call with a verified client certificate of commonName.
func clientContext(commonName string) context.Context {
	cert := &x509.Certificate{ //nolint:exhaustruct_v5 // only the common name is used
		Subject: pkix.Name{CommonName: commonName}, //nolint:exhaustruct_v5 // only the common name is used
	}
	return peerContext(credentials.TLSInfo{ //nolint:exhaustruct_v5 // only State is used
		State: tls.ConnectionState{ //nolint:exhaustruct_v5 // only VerifiedChains is used
			VerifiedChains: [][]*x509.Certificate{{cert}},
		},
	})
}

func callUnary(ctx context.Context, fullMethod string) (bool, error) {
	called := false
	_, err := AuthorizeUnary(ctx, nil,
		&grpc.UnaryServerInfo{Server: nil, FullMethod: fullMethod},
		func(context.Context, any) (any, error) {
			called = true
			return struct{}{}, nil
		})
	return called, err
}

func TestAuthorizeUnary(t *testing.T) {
	t.Parallel()

	allowedForClients := map[string]bool{"GetPlayerList": true, "Kick": true, "Say": true, "Tell": true}
	tests := []struct {
		name       string
		commonName string
		allowed    func(method string) bool
	}{
		{
			name:       "the controller",
			commonName: constants.AgentControllerCommonName,
			allowed:    func(string) bool { return true },
		},
		{
			name:       "another client",
			commonName: "sabawner",
			allowed:    func(method string) bool { return allowedForClients[method] },
		},
		{
			name:       "an empty common name",
			commonName: "",
			allowed:    func(method string) bool { return allowedForClients[method] },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: the certificate of a client, and every RPC of the service
			ctx := clientContext(tt.commonName)
			require.NotEmpty(t, proto.Agent_ServiceDesc.Methods)
			for _, m := range proto.Agent_ServiceDesc.Methods {
				// When: the client calls the RPC
				called, err := callUnary(ctx, "/"+proto.Agent_ServiceDesc.ServiceName+"/"+m.MethodName)

				// Then: the handler runs only if the client may call it
				assert.Equal(t, tt.allowed(m.MethodName), called, m.MethodName)
				if tt.allowed(m.MethodName) {
					assert.NoError(t, err, m.MethodName)
				} else {
					assert.Equal(t, codes.PermissionDenied, status.Code(err), m.MethodName)
				}
			}
		})
	}
}

func TestAuthorizeUnaryUnauthenticated(t *testing.T) {
	t.Parallel()

	cert := &x509.Certificate{ //nolint:exhaustruct_v5 // only the common name is used
		Subject: pkix.Name{CommonName: constants.AgentControllerCommonName}, //nolint:exhaustruct_v5 // test
	}
	tests := []struct {
		name string
		ctx  context.Context //nolint:containedctx // test input
	}{
		{name: "no peer", ctx: context.Background()},
		{name: "no TLS", ctx: peerContext(nil)},
		{
			name: "no verified chains",
			ctx: peerContext(credentials.TLSInfo{ //nolint:exhaustruct_v5 // only State is used
				State: tls.ConnectionState{ //nolint:exhaustruct_v5 // not verified
					PeerCertificates: []*x509.Certificate{cert},
				},
			}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a connection without a verified client certificate
			// When: an RPC that every client may call is called
			called, err := callUnary(tt.ctx, proto.Agent_Say_FullMethodName)

			// Then: it is rejected
			assert.False(t, called)
			assert.Equal(t, codes.Unauthenticated, status.Code(err))
		})
	}
}

type fakeServerStream struct {
	grpc.ServerStream

	ctx context.Context //nolint:containedctx // context of the stream
}

func (s fakeServerStream) Context() context.Context {
	return s.ctx
}

func TestAuthorizeStream(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		commonName string
		wantCode   codes.Code
	}{
		{name: "the controller", commonName: constants.AgentControllerCommonName, wantCode: codes.OK},
		{name: "another client", commonName: "sabawner", wantCode: codes.PermissionDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a stream of a client
			stream := fakeServerStream{ServerStream: nil, ctx: clientContext(tt.commonName)}
			called := false

			// When: it opens a streaming RPC that is not listed
			err := AuthorizeStream(nil, stream,
				&grpc.StreamServerInfo{FullMethod: "/mcing.Agent/Watch", IsClientStream: false, IsServerStream: true},
				func(any, grpc.ServerStream) error {
					called = true
					return nil
				})

			// Then: only the controller can
			assert.Equal(t, tt.wantCode, status.Code(err))
			assert.Equal(t, tt.wantCode == codes.OK, called)
		})
	}
}
