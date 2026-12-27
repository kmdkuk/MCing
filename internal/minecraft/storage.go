package minecraft

import (
	"context"

	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
)

// GetStorageUsage asks the agent for the bytes used by the files in the data volume of the server.
// The gRPC error is returned as is. Its code is Unimplemented if the agent cannot tell it.
func GetStorageUsage(ctx context.Context, conn agent.Conn) (int64, error) {
	res, err := conn.GetStorageUsage(ctx, &proto.GetStorageUsageRequest{})
	if err != nil {
		return 0, err
	}
	return res.GetUsedBytes(), nil
}
