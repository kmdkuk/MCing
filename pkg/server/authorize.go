package server

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
)

// AuthorizeUnary rejects a unary RPC that the client of the mutual TLS connection may not call.
func AuthorizeUnary(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	if err := authorize(ctx, info.FullMethod); err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

// AuthorizeStream is AuthorizeUnary for streaming RPCs.
func AuthorizeStream(
	srv any,
	ss grpc.ServerStream,
	info *grpc.StreamServerInfo,
	handler grpc.StreamHandler,
) error {
	if err := authorize(ss.Context(), info.FullMethod); err != nil {
		return err
	}
	return handler(srv, ss)
}

// ClientName returns the common name of the verified client certificate of the connection.
func ClientName(ctx context.Context) (string, bool) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return "", false
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return "", false
	}
	chains := info.State.VerifiedChains
	if len(chains) == 0 || len(chains[0]) == 0 {
		return "", false
	}
	return chains[0][0].Subject.CommonName, true
}

// authorize lets the controller call every RPC, and other clients only those listed here.
// Any other RPC, including one added later, is denied to them.
func authorize(ctx context.Context, fullMethod string) error {
	name, ok := ClientName(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "no verified client certificate")
	}
	if name == constants.AgentControllerCommonName {
		return nil
	}
	switch fullMethod {
	case proto.Agent_GetPlayerList_FullMethodName,
		proto.Agent_Kick_FullMethodName,
		proto.Agent_Say_FullMethodName,
		proto.Agent_Tell_FullMethodName:
		return nil
	}
	return status.Errorf(codes.PermissionDenied, "client %q may not call %s", name, fullMethod)
}
