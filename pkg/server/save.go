package server

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// SaveOff returns FailedPrecondition only if save-off was not sent, because there is no RCON connection.
// After any other error, the server may have received it.
// gRPC itself never generates this code, unlike Unavailable, so a client can rely on it.
func (s agentService) SaveOff(_ context.Context, _ *proto.SaveOffRequest) (*proto.SaveOffResponse, error) {
	err := rcon.SaveOff(s.conn)
	if errors.Is(err, rcon.ErrNotConnected) {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	if err != nil {
		return nil, err
	}
	return &proto.SaveOffResponse{}, nil
}

func (s agentService) SaveAllFlush(
	_ context.Context,
	_ *proto.SaveAllFlushRequest,
) (*proto.SaveAllFlushResponse, error) {
	err := rcon.SaveAllFlush(s.conn)
	if err != nil {
		return nil, err
	}
	return &proto.SaveAllFlushResponse{}, nil
}

func (s agentService) SaveOn(_ context.Context, _ *proto.SaveOnRequest) (*proto.SaveOnResponse, error) {
	err := rcon.SaveOn(s.conn)
	if err != nil {
		return nil, err
	}
	return &proto.SaveOnResponse{}, nil
}
