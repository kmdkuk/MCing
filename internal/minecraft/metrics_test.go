package minecraft

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	"k8s.io/apimachinery/pkg/types"

	"github.com/kmdkuk/mcing/pkg/proto"
)

func newTestServerMetrics(t *testing.T) (*serverMetrics, *prometheus.Registry) {
	t.Helper()
	reg := prometheus.NewRegistry()
	m, err := newServerMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	return m, reg
}

func Test_newServerMetrics_reusesRegistered(t *testing.T) {
	m1, reg := newTestServerMetrics(t)
	m2, err := newServerMetrics(reg)
	if err != nil {
		t.Fatalf("newServerMetrics() error = %v", err)
	}
	if m1.online != m2.online || m1.max != m2.max || m1.ticksPerSecond != m2.ticksPerSecond ||
		m1.storageUsed != m2.storageUsed {
		t.Error("newServerMetrics() did not reuse the registered collectors")
	}
}

func Test_managerProcess_updatePlayerMetrics(t *testing.T) {
	m, reg := newTestServerMetrics(t)
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}
	p := &managerProcess{ //nolint:exhaustruct_v5 // internal struct
		name:    name,
		log:     logr.Discard(),
		metrics: m,
	}

	// When the agent returns the player list, the series is set.
	agent := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
		getPlayerListFunc: func(
			_ context.Context,
			_ *proto.GetPlayerListRequest,
			_ ...grpc.CallOption,
		) (*proto.GetPlayerListResponse, error) {
			return &proto.GetPlayerListResponse{Online: 3, Max: 20, Players: []string{"a", "b", "c"}}, nil
		},
	}
	if err := p.updatePlayerMetrics(context.Background(), agent); err != nil {
		t.Fatalf("updatePlayerMetrics() error = %v", err)
	}
	want := `
# HELP mcing_players_max The maximum number of players of the Minecraft server.
# TYPE mcing_players_max gauge
mcing_players_max{name="mc",namespace="ns"} 20
# HELP mcing_players_online The number of players online on the Minecraft server.
# TYPE mcing_players_online gauge
mcing_players_online{name="mc",namespace="ns"} 3
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want)); err != nil {
		t.Error(err)
	}

	// When the agent fails, the series is removed instead of keeping a stale value.
	agent.getPlayerListFunc = func(
		_ context.Context,
		_ *proto.GetPlayerListRequest,
		_ ...grpc.CallOption,
	) (*proto.GetPlayerListResponse, error) {
		return nil, errors.New("rcon is down")
	}
	if err := p.updatePlayerMetrics(context.Background(), agent); err == nil {
		t.Fatal("updatePlayerMetrics() error = nil, want error")
	}
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 0 {
		t.Errorf("GatherAndCount() = %d, %v, want 0", n, err)
	}
}

func Test_managerProcess_StartRemovesMetricsOnStop(t *testing.T) {
	m, reg := newTestServerMetrics(t)
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}
	m.setPlayers(name, PlayerList{Online: 1, Max: 10, Players: []string{"a"}})
	m.setTickRate(name, 20)
	m.setStorageUsage(name, 1024)

	ctx, cancel := context.WithCancel(context.Background())
	p := newManagerProcess(nil, nil, name, logr.Discard(), m, time.Minute, cancel)
	done := make(chan struct{})
	go func() {
		p.Start(ctx, time.Hour)
		close(done)
	}()

	p.Cancel()
	<-done
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 0 {
		t.Errorf("GatherAndCount() = %d, %v, want 0", n, err)
	}
}
