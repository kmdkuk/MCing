package server

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

func (s agentService) GetTickRate(
	_ context.Context,
	_ *proto.GetTickRateRequest,
) (*proto.GetTickRateResponse, error) {
	rate, err := rcon.TickRate(s.conn)
	if errors.Is(err, rcon.ErrTickRateUnsupported) {
		return nil, status.Error(codes.Unimplemented, err.Error())
	}
	if err != nil {
		return nil, err
	}
	return &proto.GetTickRateResponse{TicksPerSecond: rate}, nil
}
