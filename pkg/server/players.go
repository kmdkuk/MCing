package server

import (
	"context"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

func (s agentService) GetPlayerList(
	_ context.Context,
	_ *proto.GetPlayerListRequest,
) (*proto.GetPlayerListResponse, error) {
	list, err := rcon.ListPlayers(s.conn)
	if err != nil {
		return nil, err
	}
	return &proto.GetPlayerListResponse{
		Online:  list.Online,
		Max:     list.Max,
		Players: list.Players,
	}, nil
}
