package minecraft

import (
	"context"
	"errors"
	"testing"

	"github.com/go-logr/logr"
	"google.golang.org/grpc"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/proto"
)

func Test_managerProcess_sync(t *testing.T) {
	type args struct {
		mc *mcingv1alpha1.Minecraft
	}
	tests := []struct {
		name              string
		args              args
		syncWhitelistFunc func(ctx context.Context, in *proto.SyncWhitelistRequest, opts ...grpc.CallOption) (*proto.SyncWhitelistResponse, error)
		syncOpsFunc       func(ctx context.Context, in *proto.SyncOpsRequest, opts ...grpc.CallOption) (*proto.SyncOpsResponse, error)
		wantErr           bool
	}{
		{
			name: "success",
			args: args{
				mc: &mcingv1alpha1.Minecraft{
					Spec: mcingv1alpha1.MinecraftSpec{
						Whitelist: &mcingv1alpha1.Whitelist{
							Enabled: true,
							Users:   []string{"user1"},
						},
						Ops: &mcingv1alpha1.Ops{
							Users: []string{"op1"},
						},
					},
				},
			},
			syncWhitelistFunc: func(_ context.Context, in *proto.SyncWhitelistRequest, _ ...grpc.CallOption) (*proto.SyncWhitelistResponse, error) {
				if !in.GetEnabled() {
					t.Errorf("expected whitelist enabled, got false")
				}
				if len(in.GetUsers()) != 1 || in.GetUsers()[0] != "user1" {
					t.Errorf("expected whitelist users [user1], got %v", in.GetUsers())
				}
				return &proto.SyncWhitelistResponse{}, nil
			},
			syncOpsFunc: func(_ context.Context, in *proto.SyncOpsRequest, _ ...grpc.CallOption) (*proto.SyncOpsResponse, error) {
				if len(in.GetUsers()) != 1 || in.GetUsers()[0] != "op1" {
					t.Errorf("expected ops users [op1], got %v", in.GetUsers())
				}
				return &proto.SyncOpsResponse{}, nil
			},
			wantErr: false,
		},
		{
			name: "whitelist error",
			args: args{
				mc: &mcingv1alpha1.Minecraft{
					Spec: mcingv1alpha1.MinecraftSpec{Whitelist: &mcingv1alpha1.Whitelist{}},
				},
			},
			syncWhitelistFunc: func(_ context.Context, _ *proto.SyncWhitelistRequest, _ ...grpc.CallOption) (*proto.SyncWhitelistResponse, error) {
				return nil, errors.New("whitelist error")
			},
			wantErr: true,
		},
		{
			name: "ops error",
			args: args{
				mc: &mcingv1alpha1.Minecraft{
					Spec: mcingv1alpha1.MinecraftSpec{Ops: &mcingv1alpha1.Ops{}},
				},
			},
			syncOpsFunc: func(_ context.Context, _ *proto.SyncOpsRequest, _ ...grpc.CallOption) (*proto.SyncOpsResponse, error) {
				return nil, errors.New("ops error")
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &managerProcess{ //nolint:exhaustruct_v5 // internal struct
				log: logr.Discard(),
			}
			agent := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
				syncWhitelistFunc: tt.syncWhitelistFunc,
				syncOpsFunc:       tt.syncOpsFunc,
			}
			if err := p.sync(context.Background(), tt.args.mc, agent); (err != nil) != tt.wantErr {
				t.Errorf("managerProcess.sync() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_managerProcess_sync_unmanaged(t *testing.T) {
	tests := []struct {
		name          string
		spec          mcingv1alpha1.MinecraftSpec
		wantWhitelist bool
		wantOps       bool
	}{
		{name: "nil ops and nil whitelist"},
		{
			name:          "only whitelist",
			spec:          mcingv1alpha1.MinecraftSpec{Whitelist: &mcingv1alpha1.Whitelist{}},
			wantWhitelist: true,
		},
		{
			name:    "only ops",
			spec:    mcingv1alpha1.MinecraftSpec{Ops: &mcingv1alpha1.Ops{}},
			wantOps: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: an agent that records which RPCs are called
			var whitelistSynced, opsSynced bool
			p := &managerProcess{ //nolint:exhaustruct_v5 // internal struct
				log: logr.Discard(),
			}
			agent := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
				syncWhitelistFunc: func(
					_ context.Context,
					_ *proto.SyncWhitelistRequest,
					_ ...grpc.CallOption,
				) (*proto.SyncWhitelistResponse, error) {
					whitelistSynced = true
					return &proto.SyncWhitelistResponse{}, nil
				},
				syncOpsFunc: func(
					_ context.Context,
					_ *proto.SyncOpsRequest,
					_ ...grpc.CallOption,
				) (*proto.SyncOpsResponse, error) {
					opsSynced = true
					return &proto.SyncOpsResponse{}, nil
				},
			}

			// When: syncing
			err := p.sync(context.Background(), &mcingv1alpha1.Minecraft{Spec: tt.spec}, agent)
			// Then: only the managed lists are synced
			if err != nil {
				t.Fatalf("sync() error = %v", err)
			}
			if whitelistSynced != tt.wantWhitelist || opsSynced != tt.wantOps {
				t.Errorf("synced whitelist = %v, ops = %v, want %v, %v",
					whitelistSynced, opsSynced, tt.wantWhitelist, tt.wantOps)
			}
		})
	}
}

func Test_managerProcess_sync_mode(t *testing.T) {
	tests := []struct {
		name string
		mode mcingv1alpha1.SyncMode
		want proto.SyncMode
	}{
		{name: "Merge", mode: mcingv1alpha1.SyncModeMerge, want: proto.SyncMode_SYNC_MODE_MERGE},
		{name: "Strict", mode: mcingv1alpha1.SyncModeStrict, want: proto.SyncMode_SYNC_MODE_STRICT},
		{name: "not set", mode: "", want: proto.SyncMode_SYNC_MODE_MERGE},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: both lists with the mode of the case
			mc := &mcingv1alpha1.Minecraft{
				Spec: mcingv1alpha1.MinecraftSpec{
					Whitelist: &mcingv1alpha1.Whitelist{Mode: tt.mode},
					Ops:       &mcingv1alpha1.Ops{Mode: tt.mode},
				},
			}
			var whitelistMode, opsMode proto.SyncMode = -1, -1
			p := &managerProcess{ //nolint:exhaustruct_v5 // internal struct
				log: logr.Discard(),
			}
			agent := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
				syncWhitelistFunc: func(
					_ context.Context,
					in *proto.SyncWhitelistRequest,
					_ ...grpc.CallOption,
				) (*proto.SyncWhitelistResponse, error) {
					whitelistMode = in.GetMode()
					return &proto.SyncWhitelistResponse{}, nil
				},
				syncOpsFunc: func(
					_ context.Context,
					in *proto.SyncOpsRequest,
					_ ...grpc.CallOption,
				) (*proto.SyncOpsResponse, error) {
					opsMode = in.GetMode()
					return &proto.SyncOpsResponse{}, nil
				},
			}

			// When: syncing
			err := p.sync(context.Background(), mc, agent)
			// Then: the mode is passed to the agent
			if err != nil {
				t.Fatalf("sync() error = %v", err)
			}
			if whitelistMode != tt.want || opsMode != tt.want {
				t.Errorf("mode of whitelist = %v, ops = %v, want %v", whitelistMode, opsMode, tt.want)
			}
		})
	}
}
