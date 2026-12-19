package minecraft

import (
	"context"

	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
)

// PlayerList is the players online on a Minecraft server.
type PlayerList struct {
	// Online is the number of players online.
	Online int32
	// Max is the maximum number of players.
	Max int32
	// Players is the names of the players online.
	Players []string
}

// GetPlayerList asks the agent for the players online.
// It is used for metrics, and can be reused by other features such as idle detection.
func GetPlayerList(ctx context.Context, conn agent.Conn) (PlayerList, error) {
	res, err := conn.GetPlayerList(ctx, &proto.GetPlayerListRequest{})
	if err != nil {
		return PlayerList{}, err
	}
	return PlayerList{
		Online:  res.GetOnline(),
		Max:     res.GetMax(),
		Players: res.GetPlayers(),
	}, nil
}
