package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
)

// GetServerState tells whether the server process exists or lazymc has stopped it. It does not use RCON.
func (s agentService) GetServerState(
	ctx context.Context,
	_ *proto.GetServerStateRequest,
) (*proto.GetServerStateResponse, error) {
	// Without auto-pause, nothing stops the server.
	if s.running == nil {
		return &proto.GetServerStateResponse{State: proto.ServerState_SERVER_STATE_RUNNING}, nil
	}
	running, err := s.running(ctx)
	if err != nil {
		// An unknown state must never be reported as sleeping.
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	if !running {
		return &proto.GetServerStateResponse{State: proto.ServerState_SERVER_STATE_SLEEPING}, nil
	}
	return &proto.GetServerStateResponse{State: proto.ServerState_SERVER_STATE_RUNNING}, nil
}
