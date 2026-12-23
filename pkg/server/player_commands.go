package server

import (
	"context"
	"errors"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// The logs of these handlers must not contain the message or the reason, which players may consider private.

func (s agentService) Kick(_ context.Context, req *proto.KickRequest) (*proto.KickResponse, error) {
	out, err := rcon.Kick(s.conn, req.GetPlayer(), req.GetReason())
	if err != nil {
		return nil, playerCommandError(err)
	}
	s.logger.Info("executed command", zap.String("command", "kick"), zap.String("player", req.GetPlayer()))
	return &proto.KickResponse{Output: out}, nil
}

func (s agentService) Say(_ context.Context, req *proto.SayRequest) (*proto.SayResponse, error) {
	out, err := rcon.Say(s.conn, req.GetMessage())
	if err != nil {
		return nil, playerCommandError(err)
	}
	s.logger.Info("executed command", zap.String("command", "say"))
	return &proto.SayResponse{Output: out}, nil
}

func (s agentService) Tell(_ context.Context, req *proto.TellRequest) (*proto.TellResponse, error) {
	out, err := rcon.Tell(s.conn, req.GetPlayer(), req.GetMessage())
	if err != nil {
		return nil, playerCommandError(err)
	}
	s.logger.Info("executed command", zap.String("command", "tell"), zap.String("player", req.GetPlayer()))
	return &proto.TellResponse{Output: out}, nil
}

// playerCommandError maps the errors of the player commands to gRPC status codes.
func playerCommandError(err error) error {
	switch {
	case errors.Is(err, rcon.ErrInvalidArgument):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, rcon.ErrPlayerNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return err
	}
}
