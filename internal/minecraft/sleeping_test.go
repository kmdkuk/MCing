package minecraft

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/proto"
)

func sleepingTestName() types.NamespacedName {
	return types.NamespacedName{Namespace: "ns", Name: "mc"}
}

// newServerStateConn returns an agent that answers state and err to GetServerState,
// and records the other RPCs in calls.
func newServerStateConn(calls *[]string, state proto.ServerState, err error) *mockAgentConn {
	conn := newRecordingConn(calls, nil, nil, nil)
	conn.getServerStateFunc = func(
		_ context.Context,
		_ *proto.GetServerStateRequest,
		_ ...grpc.CallOption,
	) (*proto.GetServerStateResponse, error) {
		*calls = append(*calls, "GetServerState")
		if err != nil {
			return nil, err
		}
		return &proto.GetServerStateResponse{State: state}, nil
	}
	return conn
}

// sleepingClient returns a client with mc and its Pod, which counts the patches of the status in patches.
func sleepingClient(
	t *testing.T,
	mc *mcingv1alpha1.Minecraft,
	patches *int,
	patchErr error,
	objects ...client.Object,
) client.Client {
	t.Helper()
	return fake.NewClientBuilder().
		WithScheme(newTestScheme(t)).
		WithObjects(append(objects, mc)...).
		WithStatusSubresource(mc).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourcePatch: func(
				ctx context.Context,
				c client.Client,
				subResource string,
				obj client.Object,
				patch client.Patch,
				opts ...client.SubResourcePatchOption,
			) error {
				*patches++
				if patchErr != nil {
					return patchErr
				}
				return c.SubResource(subResource).Patch(ctx, obj, patch, opts...)
			},
		}).
		Build()
}

func sleepingConditionOf(t *testing.T, c client.Client) *metav1.Condition {
	t.Helper()
	mc := &mcingv1alpha1.Minecraft{}
	if err := c.Get(context.Background(), sleepingTestName(), mc); err != nil {
		t.Fatal(err)
	}
	return meta.FindStatusCondition(mc.Status.Conditions, mcingv1alpha1.ConditionSleeping)
}

func Test_managerProcess_do_serverState(t *testing.T) {
	errUnavailable := status.Error(codes.Unavailable, "connection refused")
	allCalls := []string{
		"GetServerState", "GetPlayerList", "GetTickRate", "SyncWhitelist", "SyncOps", "GetStorageUsage",
	}
	tests := []struct {
		name       string
		state      proto.ServerState
		err        error
		wantCalls  []string
		wantSeries int
		wantStatus metav1.ConditionStatus
		wantReason string
		wantErr    bool
	}{
		{
			name:       "sleeping",
			state:      proto.ServerState_SERVER_STATE_SLEEPING,
			wantCalls:  []string{"GetServerState", "GetStorageUsage"},
			wantSeries: 0,
			wantStatus: metav1.ConditionTrue,
			wantReason: mcingv1alpha1.SleepingReasonAutoPaused,
		},
		{
			name:       "running",
			state:      proto.ServerState_SERVER_STATE_RUNNING,
			wantCalls:  allCalls,
			wantSeries: 1,
			wantStatus: metav1.ConditionFalse,
			wantReason: mcingv1alpha1.SleepingReasonServerRunning,
		},
		{
			name:       "older agent",
			err:        status.Error(codes.Unimplemented, "unknown method"),
			wantCalls:  allCalls,
			wantSeries: 1,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
		},
		{
			name:       "unavailable",
			err:        errUnavailable,
			wantCalls:  allCalls,
			wantSeries: 1,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
			wantErr:    true,
		},
		{
			name:       "unspecified",
			state:      proto.ServerState_SERVER_STATE_UNSPECIFIED,
			wantCalls:  allCalls,
			wantSeries: 1,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
			wantErr:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: all series of a server with auto-pause, and an agent that answers the state
			mc := newTestMinecraft(sleepingTestName())
			mc.Generation = 3
			m, reg := newTestServerMetrics(t)
			m.setPlayers(sleepingTestName(), PlayerList{Online: 1, Max: 10, Players: []string{"a"}})
			m.setTickRate(sleepingTestName(), 20)
			m.setStorageUsage(sleepingTestName(), 1024)
			var calls []string
			conn := newServerStateConn(&calls, tt.state, tt.err)
			var patches int
			c := sleepingClient(t, mc, &patches, nil, newTestPod(mc, "10.0.0.1"))
			p := newManagerProcess(&mockAgentFactory{conn: conn, err: nil}, c, sleepingTestName(),
				logr.Discard(), m, time.Minute, func() {})

			// When: the operation runs twice
			err := p.do(context.Background())
			secondErr := p.do(context.Background())

			// Then: RCON is used only for a server that is not sleeping, and the condition is written once
			if (err != nil) != tt.wantErr || (secondErr != nil) != tt.wantErr {
				t.Errorf("do() error = %v, %v, wantErr %v", err, secondErr, tt.wantErr)
			}
			if want := slices.Concat(tt.wantCalls, tt.wantCalls); !slices.Equal(calls, want) {
				t.Errorf("calls = %v, want %v", calls, want)
			}
			assertSeriesCounts(t, reg, map[string]int{
				"mcing_players_online":     tt.wantSeries,
				"mcing_players_max":        tt.wantSeries,
				"mcing_ticks_per_second":   tt.wantSeries,
				"mcing_storage_used_bytes": 1,
			})
			if patches != 1 {
				t.Errorf("patches = %d, want 1", patches)
			}
			cond := sleepingConditionOf(t, c)
			if cond == nil {
				t.Fatal("the Sleeping condition is not set")
			}
			if cond.Status != tt.wantStatus || cond.Reason != tt.wantReason || cond.ObservedGeneration != 3 {
				t.Errorf("condition = %s/%s of generation %d, want %s/%s of 3",
					cond.Status, cond.Reason, cond.ObservedGeneration, tt.wantStatus, tt.wantReason)
			}
		})
	}
}
