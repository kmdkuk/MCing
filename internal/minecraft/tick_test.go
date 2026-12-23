package minecraft

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kmdkuk/mcing/pkg/proto"
)

func tickRateFunc(
	rate float64,
	err error,
) func(context.Context, *proto.GetTickRateRequest, ...grpc.CallOption) (*proto.GetTickRateResponse, error) {
	return func(
		_ context.Context,
		_ *proto.GetTickRateRequest,
		_ ...grpc.CallOption,
	) (*proto.GetTickRateResponse, error) {
		if err != nil {
			return nil, err
		}
		return &proto.GetTickRateResponse{TicksPerSecond: rate}, nil
	}
}

func Test_managerProcess_updateTickRateMetric(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr bool
		want    string
	}{
		{
			name: "the series is set",
			want: `
# HELP mcing_ticks_per_second The number of ticks per second of the Minecraft server.
# TYPE mcing_ticks_per_second gauge
mcing_ticks_per_second{name="mc",namespace="ns"} 19.5
`,
		},
		{name: "the series is removed on an error", err: errors.New("rcon is down"), wantErr: true},
		{name: "Unimplemented is not an error", err: status.Error(codes.Unimplemented, "unsupported")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a series of an earlier operation
			m, reg := newTestServerMetrics(t)
			name := types.NamespacedName{Namespace: "ns", Name: "mc"}
			m.setTickRate(name, 20)
			p := &managerProcess{ //nolint:exhaustruct_v5 // internal struct
				name:    name,
				log:     logr.Discard(),
				metrics: m,
			}
			conn := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
				getTickRateFunc: tickRateFunc(19.5, tt.err),
			}

			// When: the tick rate is updated
			err := p.updateTickRateMetric(context.Background(), conn)

			// Then: the series has the new value, or is removed
			if (err != nil) != tt.wantErr {
				t.Fatalf("updateTickRateMetric() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err := testutil.GatherAndCompare(reg, strings.NewReader(tt.want)); err != nil {
				t.Error(err)
			}
		})
	}
}

func Test_managerProcess_do_updatesMetricsIndependently(t *testing.T) {
	errPlayerList := errors.New("player list error")
	errTickRate := errors.New("tick rate error")
	tests := []struct {
		name          string
		playerListErr error
		tickRateErr   error
		wantPlayers   int
		wantTickRate  int
		wantErr       error
	}{
		{name: "GetTickRate fails", tickRateErr: errTickRate, wantPlayers: 1, wantErr: errTickRate},
		{name: "GetPlayerList fails", playerListErr: errPlayerList, wantTickRate: 1, wantErr: errPlayerList},
		{
			name:        "GetTickRate is not supported",
			tickRateErr: status.Error(codes.Unimplemented, "unsupported"),
			wantPlayers: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: an agent that fails one of the two RPCs, and all series of the resource
			name := types.NamespacedName{Namespace: "ns", Name: "mc"}
			mc := newTestMinecraft(name)
			m, reg := newTestServerMetrics(t)
			m.setPlayers(name, PlayerList{Online: 1, Max: 10, Players: []string{"a"}})
			m.setTickRate(name, 19)
			var synced bool
			conn := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
				getPlayerListFunc: func(
					_ context.Context,
					_ *proto.GetPlayerListRequest,
					_ ...grpc.CallOption,
				) (*proto.GetPlayerListResponse, error) {
					return &proto.GetPlayerListResponse{}, tt.playerListErr
				},
				getTickRateFunc: tickRateFunc(20, tt.tickRateErr),
				syncOpsFunc: func(
					_ context.Context,
					_ *proto.SyncOpsRequest,
					_ ...grpc.CallOption,
				) (*proto.SyncOpsResponse, error) {
					synced = true
					return &proto.SyncOpsResponse{}, nil
				},
			}
			c := fake.NewClientBuilder().
				WithScheme(newTestScheme(t)).
				WithObjects(mc, newTestPod(mc, "10.0.0.1")).
				Build()
			p := newManagerProcess(&mockAgentFactory{conn: conn, err: nil}, c, name, logr.Discard(), m, func() {})

			// When: the operation runs
			err := p.do(context.Background())

			// Then: only the series of the failed RPC are removed, and the sync runs
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("do() error = %v, want %v", err, tt.wantErr)
			}
			if !synced {
				t.Error("the operators are not synced")
			}
			for _, metric := range []string{"mcing_players_online", "mcing_players_max"} {
				if n, err := testutil.GatherAndCount(reg, metric); err != nil || n != tt.wantPlayers {
					t.Errorf("GatherAndCount(%s) = %d, %v, want %d", metric, n, err, tt.wantPlayers)
				}
			}
			if n, err := testutil.GatherAndCount(reg, "mcing_ticks_per_second"); err != nil || n != tt.wantTickRate {
				t.Errorf("GatherAndCount(mcing_ticks_per_second) = %d, %v, want %d", n, err, tt.wantTickRate)
			}
		})
	}
}

func Test_serverMetrics_delete(t *testing.T) {
	// Given: all series of a resource
	m, reg := newTestServerMetrics(t)
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}
	m.setPlayers(name, PlayerList{Online: 1, Max: 10, Players: []string{"a"}})
	m.setTickRate(name, 20)
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 3 {
		t.Fatalf("GatherAndCount() = %d, %v, want 3", n, err)
	}

	// When: the resource is removed
	m.delete(name)

	// Then: no series is left
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 0 {
		t.Errorf("GatherAndCount() = %d, %v, want 0", n, err)
	}
}
