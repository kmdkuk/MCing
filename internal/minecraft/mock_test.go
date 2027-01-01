package minecraft

import (
	"context"

	"google.golang.org/grpc"

	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
)

type mockAgentConn struct {
	reloadFunc        func(ctx context.Context, in *proto.ReloadRequest, opts ...grpc.CallOption) (*proto.ReloadResponse, error)
	syncWhitelistFunc func(ctx context.Context, in *proto.SyncWhitelistRequest, opts ...grpc.CallOption) (*proto.SyncWhitelistResponse, error)
	syncOpsFunc       func(ctx context.Context, in *proto.SyncOpsRequest, opts ...grpc.CallOption) (*proto.SyncOpsResponse, error)
	getPlayerListFunc func(
		ctx context.Context,
		in *proto.GetPlayerListRequest,
		opts ...grpc.CallOption,
	) (*proto.GetPlayerListResponse, error)
	getTickRateFunc func(
		ctx context.Context,
		in *proto.GetTickRateRequest,
		opts ...grpc.CallOption,
	) (*proto.GetTickRateResponse, error)
	getStorageUsageFunc func(
		ctx context.Context,
		in *proto.GetStorageUsageRequest,
		opts ...grpc.CallOption,
	) (*proto.GetStorageUsageResponse, error)
	getServerStateFunc func(
		ctx context.Context,
		in *proto.GetServerStateRequest,
		opts ...grpc.CallOption,
	) (*proto.GetServerStateResponse, error)
	closeErr   error
	closeCount int
}

func (m *mockAgentConn) GetServerState(
	ctx context.Context,
	in *proto.GetServerStateRequest,
	opts ...grpc.CallOption,
) (*proto.GetServerStateResponse, error) {
	if m.getServerStateFunc != nil {
		return m.getServerStateFunc(ctx, in, opts...)
	}
	return &proto.GetServerStateResponse{State: proto.ServerState_SERVER_STATE_RUNNING}, nil
}

func (m *mockAgentConn) GetPlayerList(
	ctx context.Context,
	in *proto.GetPlayerListRequest,
	opts ...grpc.CallOption,
) (*proto.GetPlayerListResponse, error) {
	if m.getPlayerListFunc != nil {
		return m.getPlayerListFunc(ctx, in, opts...)
	}
	return &proto.GetPlayerListResponse{}, nil
}

func (m *mockAgentConn) GetTickRate(
	ctx context.Context,
	in *proto.GetTickRateRequest,
	opts ...grpc.CallOption,
) (*proto.GetTickRateResponse, error) {
	if m.getTickRateFunc != nil {
		return m.getTickRateFunc(ctx, in, opts...)
	}
	return &proto.GetTickRateResponse{}, nil
}

func (m *mockAgentConn) GetStorageUsage(
	ctx context.Context,
	in *proto.GetStorageUsageRequest,
	opts ...grpc.CallOption,
) (*proto.GetStorageUsageResponse, error) {
	if m.getStorageUsageFunc != nil {
		return m.getStorageUsageFunc(ctx, in, opts...)
	}
	return &proto.GetStorageUsageResponse{}, nil
}

func (m *mockAgentConn) Reload(
	ctx context.Context,
	in *proto.ReloadRequest,
	opts ...grpc.CallOption,
) (*proto.ReloadResponse, error) {
	if m.reloadFunc != nil {
		return m.reloadFunc(ctx, in, opts...)
	}
	return &proto.ReloadResponse{}, nil
}

func (m *mockAgentConn) SyncWhitelist(
	ctx context.Context,
	in *proto.SyncWhitelistRequest,
	opts ...grpc.CallOption,
) (*proto.SyncWhitelistResponse, error) {
	if m.syncWhitelistFunc != nil {
		return m.syncWhitelistFunc(ctx, in, opts...)
	}
	return &proto.SyncWhitelistResponse{}, nil
}

func (m *mockAgentConn) SyncOps(
	ctx context.Context,
	in *proto.SyncOpsRequest,
	opts ...grpc.CallOption,
) (*proto.SyncOpsResponse, error) {
	if m.syncOpsFunc != nil {
		return m.syncOpsFunc(ctx, in, opts...)
	}
	return &proto.SyncOpsResponse{}, nil
}

func (m *mockAgentConn) SaveOff(
	_ context.Context,
	_ *proto.SaveOffRequest,
	_ ...grpc.CallOption,
) (*proto.SaveOffResponse, error) {
	return &proto.SaveOffResponse{}, nil
}

func (m *mockAgentConn) SaveAllFlush(
	_ context.Context,
	_ *proto.SaveAllFlushRequest,
	_ ...grpc.CallOption,
) (*proto.SaveAllFlushResponse, error) {
	return &proto.SaveAllFlushResponse{}, nil
}

func (m *mockAgentConn) SaveOn(
	_ context.Context,
	_ *proto.SaveOnRequest,
	_ ...grpc.CallOption,
) (*proto.SaveOnResponse, error) {
	return &proto.SaveOnResponse{}, nil
}

func (m *mockAgentConn) Stop(
	_ context.Context,
	_ *proto.StopRequest,
	_ ...grpc.CallOption,
) (*proto.StopResponse, error) {
	return &proto.StopResponse{}, nil
}

func (m *mockAgentConn) Kick(
	_ context.Context,
	_ *proto.KickRequest,
	_ ...grpc.CallOption,
) (*proto.KickResponse, error) {
	return &proto.KickResponse{}, nil
}

func (m *mockAgentConn) Say(
	_ context.Context,
	_ *proto.SayRequest,
	_ ...grpc.CallOption,
) (*proto.SayResponse, error) {
	return &proto.SayResponse{}, nil
}

func (m *mockAgentConn) Tell(
	_ context.Context,
	_ *proto.TellRequest,
	_ ...grpc.CallOption,
) (*proto.TellResponse, error) {
	return &proto.TellResponse{}, nil
}

func (m *mockAgentConn) Close() error {
	m.closeCount++
	return m.closeErr
}

var _ agent.Conn = &mockAgentConn{} //nolint:exhaustruct_v5 // interface check
