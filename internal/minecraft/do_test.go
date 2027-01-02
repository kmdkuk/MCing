package minecraft

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
)

type mockAgentFactory struct {
	conn agent.Conn
	err  error
}

func (f *mockAgentFactory) New(_ context.Context, _, _ string) (agent.Conn, error) {
	return f.conn, f.err
}

func newTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := mcingv1alpha1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return s
}

func newTestMinecraft(name types.NamespacedName) *mcingv1alpha1.Minecraft {
	return &mcingv1alpha1.Minecraft{
		ObjectMeta: metav1.ObjectMeta{Name: name.Name, Namespace: name.Namespace},
		Spec: mcingv1alpha1.MinecraftSpec{
			Ops:       &mcingv1alpha1.Ops{},
			Whitelist: &mcingv1alpha1.Whitelist{},
		},
	}
}

func newTestPod(mc *mcingv1alpha1.Minecraft, ip string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: mc.PodName(), Namespace: mc.Namespace},
		Status:     corev1.PodStatus{PodIP: ip},
	}
}

func Test_managerProcess_do_removesMetricsOnFailure(t *testing.T) {
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}
	mc := newTestMinecraft(name)
	tests := []struct {
		name    string
		objects []client.Object
		factory agent.Factory
	}{
		{
			name:    "Minecraft is not found",
			objects: nil,
			factory: &mockAgentFactory{}, //nolint:exhaustruct_v5 // not called
		},
		{
			name:    "Pod has no IP",
			objects: []client.Object{mc.DeepCopy(), newTestPod(mc, "")},
			factory: &mockAgentFactory{}, //nolint:exhaustruct_v5 // not called
		},
		{
			name:    "agent cannot be created",
			objects: []client.Object{mc.DeepCopy(), newTestPod(mc, "10.0.0.1")},
			factory: &mockAgentFactory{conn: nil, err: errors.New("dial error")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: all series of the resource
			m, reg := newTestServerMetrics(t)
			m.setPlayers(name, PlayerList{Online: 1, Max: 10, Players: []string{"a"}})
			m.setTickRate(name, 20)
			m.setStorageUsage(name, 1024)
			c := fake.NewClientBuilder().WithScheme(newTestScheme(t)).WithObjects(tt.objects...).
				WithStatusSubresource(&mcingv1alpha1.Minecraft{}).Build()
			p := newManagerProcess(tt.factory, c, name, logr.Discard(), m, time.Minute, func() {})

			// When: the operation fails before calling the agent
			err := p.do(context.Background())

			// Then: the series are removed
			if err == nil {
				t.Fatal("do() error = nil, want error")
			}
			if n, err := testutil.GatherAndCount(reg); err != nil || n != 0 {
				t.Errorf("GatherAndCount() = %d, %v, want 0", n, err)
			}
		})
	}
}

func Test_managerProcess_do_syncsWhenPlayerListFails(t *testing.T) {
	// Given: an agent that fails only GetPlayerList, and a series of the resource
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}
	mc := newTestMinecraft(name)
	m, reg := newTestServerMetrics(t)
	m.setPlayers(name, PlayerList{Online: 1, Max: 10, Players: []string{"a"}})

	var whitelistSynced, opsSynced bool
	conn := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
		getPlayerListFunc: func(
			_ context.Context,
			_ *proto.GetPlayerListRequest,
			_ ...grpc.CallOption,
		) (*proto.GetPlayerListResponse, error) {
			return nil, errors.New("rcon is down")
		},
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
	c := fake.NewClientBuilder().
		WithScheme(newTestScheme(t)).
		WithObjects(mc, newTestPod(mc, "10.0.0.1")).
		WithStatusSubresource(mc).
		Build()
	p := newManagerProcess(&mockAgentFactory{conn: conn, err: nil}, c, name, logr.Discard(), m, time.Minute, func() {})

	// When: the operation runs
	err := p.do(context.Background())

	// Then: the error is returned, the whitelist and operators are still synced,
	// the player series are removed, and the tick rate and storage series stay
	if err == nil {
		t.Fatal("do() error = nil, want error")
	}
	if !whitelistSynced || !opsSynced {
		t.Errorf("synced whitelist = %v, ops = %v, want both true", whitelistSynced, opsSynced)
	}
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 2 {
		t.Errorf("GatherAndCount() = %d, %v, want 2", n, err)
	}
	if n, err := testutil.GatherAndCount(reg, "mcing_ticks_per_second"); err != nil || n != 1 {
		t.Errorf("GatherAndCount(mcing_ticks_per_second) = %d, %v, want 1", n, err)
	}
	if n, err := testutil.GatherAndCount(reg, "mcing_storage_used_bytes"); err != nil || n != 1 {
		t.Errorf("GatherAndCount(mcing_storage_used_bytes) = %d, %v, want 1", n, err)
	}
}

func Test_managerProcess_do_closesConnection(t *testing.T) {
	errPlayerList := errors.New("player list error")
	errWhitelist := errors.New("whitelist error")
	errOps := errors.New("ops error")
	errTickRate := errors.New("tick rate error")
	errStorage := errors.New("storage error")
	tests := []struct {
		name          string
		playerListErr error
		tickRateErr   error
		storageErr    error
		whitelistErr  error
		opsErr        error
		closeErr      error
		wantErr       error
	}{
		{name: "success"},
		{name: "GetPlayerList fails", playerListErr: errPlayerList, wantErr: errPlayerList},
		{name: "GetTickRate fails", tickRateErr: errTickRate, wantErr: errTickRate},
		{name: "GetStorageUsage fails", storageErr: errStorage, wantErr: errStorage},
		{name: "SyncWhitelist fails", whitelistErr: errWhitelist, wantErr: errWhitelist},
		{name: "SyncOps fails", opsErr: errOps, wantErr: errOps},
		{name: "Close fails after a successful sync", closeErr: errors.New("close error")},
		{
			name:         "Close fails after a failed sync",
			whitelistErr: errWhitelist,
			closeErr:     errors.New("close error"),
			wantErr:      errWhitelist,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: an agent connection that returns the errors of the case
			name := types.NamespacedName{Namespace: "ns", Name: "mc"}
			mc := newTestMinecraft(name)
			m, _ := newTestServerMetrics(t)
			conn := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
				getPlayerListFunc: func(
					_ context.Context,
					_ *proto.GetPlayerListRequest,
					_ ...grpc.CallOption,
				) (*proto.GetPlayerListResponse, error) {
					return &proto.GetPlayerListResponse{}, tt.playerListErr
				},
				getTickRateFunc: func(
					_ context.Context,
					_ *proto.GetTickRateRequest,
					_ ...grpc.CallOption,
				) (*proto.GetTickRateResponse, error) {
					return &proto.GetTickRateResponse{}, tt.tickRateErr
				},
				getStorageUsageFunc: storageUsageFunc(0, tt.storageErr),
				syncWhitelistFunc: func(
					_ context.Context,
					_ *proto.SyncWhitelistRequest,
					_ ...grpc.CallOption,
				) (*proto.SyncWhitelistResponse, error) {
					return &proto.SyncWhitelistResponse{}, tt.whitelistErr
				},
				syncOpsFunc: func(
					_ context.Context,
					_ *proto.SyncOpsRequest,
					_ ...grpc.CallOption,
				) (*proto.SyncOpsResponse, error) {
					return &proto.SyncOpsResponse{}, tt.opsErr
				},
				closeErr: tt.closeErr,
			}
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

			// Then: the connection is closed once, and only the error of the sync is returned
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("do() error = %v, want %v", err, tt.wantErr)
			}
			if conn.closeCount != 1 {
				t.Errorf("Close() is called %d times, want 1", conn.closeCount)
			}
		})
	}
}
