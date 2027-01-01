package minecraft

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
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

// newRecordingConn returns an agent whose metric RPCs fail with the given errors.
// It records the names of the RPCs in calls, in the order of the calls.
func newRecordingConn(calls *[]string, playerListErr, tickRateErr, storageErr error) *mockAgentConn {
	return &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
		getPlayerListFunc: func(
			_ context.Context,
			_ *proto.GetPlayerListRequest,
			_ ...grpc.CallOption,
		) (*proto.GetPlayerListResponse, error) {
			*calls = append(*calls, "GetPlayerList")
			return &proto.GetPlayerListResponse{}, playerListErr
		},
		getTickRateFunc: func(
			_ context.Context,
			_ *proto.GetTickRateRequest,
			_ ...grpc.CallOption,
		) (*proto.GetTickRateResponse, error) {
			*calls = append(*calls, "GetTickRate")
			return &proto.GetTickRateResponse{TicksPerSecond: 20}, tickRateErr
		},
		getStorageUsageFunc: func(
			_ context.Context,
			_ *proto.GetStorageUsageRequest,
			_ ...grpc.CallOption,
		) (*proto.GetStorageUsageResponse, error) {
			*calls = append(*calls, "GetStorageUsage")
			return &proto.GetStorageUsageResponse{UsedBytes: 2048}, storageErr
		},
		syncWhitelistFunc: func(
			_ context.Context,
			_ *proto.SyncWhitelistRequest,
			_ ...grpc.CallOption,
		) (*proto.SyncWhitelistResponse, error) {
			*calls = append(*calls, "SyncWhitelist")
			return &proto.SyncWhitelistResponse{}, nil
		},
		syncOpsFunc: func(
			_ context.Context,
			_ *proto.SyncOpsRequest,
			_ ...grpc.CallOption,
		) (*proto.SyncOpsResponse, error) {
			*calls = append(*calls, "SyncOps")
			return &proto.SyncOpsResponse{}, nil
		},
	}
}

// assertSeriesCounts checks the number of series of each metric.
func assertSeriesCounts(t *testing.T, reg *prometheus.Registry, want map[string]int) {
	t.Helper()
	for metric, count := range want {
		if n, err := testutil.GatherAndCount(reg, metric); err != nil || n != count {
			t.Errorf("GatherAndCount(%s) = %d, %v, want %d", metric, n, err, count)
		}
	}
}

func Test_managerProcess_do_updatesMetricsIndependently(t *testing.T) {
	errPlayerList := errors.New("player list error")
	errTickRate := errors.New("tick rate error")
	errStorage := errors.New("storage error")
	tests := []struct {
		name          string
		playerListErr error
		tickRateErr   error
		storageErr    error
		wantPlayers   int
		wantTickRate  int
		wantStorage   int
		wantErr       error
	}{
		{
			name:        "GetTickRate fails",
			tickRateErr: errTickRate,
			wantPlayers: 1,
			wantStorage: 1,
			wantErr:     errTickRate,
		},
		{
			name:          "GetPlayerList fails",
			playerListErr: errPlayerList,
			wantTickRate:  1,
			wantStorage:   1,
			wantErr:       errPlayerList,
		},
		{
			name:        "GetTickRate is not supported",
			tickRateErr: status.Error(codes.Unimplemented, "unsupported"),
			wantPlayers: 1,
			wantStorage: 1,
		},
		{
			name:         "GetStorageUsage fails",
			storageErr:   errStorage,
			wantPlayers:  1,
			wantTickRate: 1,
			wantErr:      errStorage,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: an agent that fails one of the RPCs, and all series of the resource
			name := types.NamespacedName{Namespace: "ns", Name: "mc"}
			mc := newTestMinecraft(name)
			m, reg := newTestServerMetrics(t)
			m.setPlayers(name, PlayerList{Online: 1, Max: 10, Players: []string{"a"}})
			m.setTickRate(name, 19)
			m.setStorageUsage(name, 1024)
			var calls []string
			conn := newRecordingConn(&calls, tt.playerListErr, tt.tickRateErr, tt.storageErr)
			c := fake.NewClientBuilder().
				WithScheme(newTestScheme(t)).
				WithObjects(mc, newTestPod(mc, "10.0.0.1")).
				WithStatusSubresource(mc).
				Build()
			p := newManagerProcess(
				&mockAgentFactory{conn: conn, err: nil},
				c,
				name,
				logr.Discard(),
				m,
				time.Minute,
				func() {},
			)

			// When: the operation runs
			err := p.do(context.Background())

			// Then: only the series of the failed RPC are removed, and the storage usage is requested last
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("do() error = %v, want %v", err, tt.wantErr)
			}
			wantCalls := []string{"GetPlayerList", "GetTickRate", "SyncWhitelist", "SyncOps", "GetStorageUsage"}
			if !slices.Equal(calls, wantCalls) {
				t.Errorf("calls = %v, want %v", calls, wantCalls)
			}
			assertSeriesCounts(t, reg, map[string]int{
				"mcing_players_online":     tt.wantPlayers,
				"mcing_players_max":        tt.wantPlayers,
				"mcing_ticks_per_second":   tt.wantTickRate,
				"mcing_storage_used_bytes": tt.wantStorage,
			})
		})
	}
}

func Test_serverMetrics_delete(t *testing.T) {
	// Given: all series of a resource
	m, reg := newTestServerMetrics(t)
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}
	m.setPlayers(name, PlayerList{Online: 1, Max: 10, Players: []string{"a"}})
	m.setTickRate(name, 20)
	m.setStorageUsage(name, 1024)
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 4 {
		t.Fatalf("GatherAndCount() = %d, %v, want 4", n, err)
	}

	// When: the resource is removed
	m.delete(name)

	// Then: no series is left
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 0 {
		t.Errorf("GatherAndCount() = %d, %v, want 0", n, err)
	}
}
