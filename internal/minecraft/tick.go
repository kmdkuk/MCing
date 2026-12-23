package minecraft

import (
	"context"

	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
)

// GetTickRate asks the agent for the number of ticks per second of the server.
// The gRPC error is returned as is. Its code is Unimplemented if the server or the agent cannot tell it.
func GetTickRate(ctx context.Context, conn agent.Conn) (float64, error) {
	res, err := conn.GetTickRate(ctx, &proto.GetTickRateRequest{})
	if err != nil {
		return 0, err
	}
	return res.GetTicksPerSecond(), nil
}
