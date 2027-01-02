package minecraft

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/go-logr/logr"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
)

func Test_managerProcess_do_leavesSleepingToReconcile(t *testing.T) {
	tests := []struct {
		name      string
		modify    func(mc *mcingv1alpha1.Minecraft)
		podIP     string
		noPod     bool
		deleting  bool
		wantAsked bool
		wantErr   bool
	}{
		{
			name:   "auto-pause is disabled",
			modify: func(mc *mcingv1alpha1.Minecraft) { mc.Spec.AutoPause.Enabled = new(false) },
			podIP:  "10.0.0.1",
		},
		{
			name:      "suspended",
			modify:    func(mc *mcingv1alpha1.Minecraft) { mc.Spec.Suspend = true },
			podIP:     "10.0.0.1",
			wantAsked: true,
		},
		{
			name: "locked by a restore",
			modify: func(mc *mcingv1alpha1.Minecraft) {
				mc.Annotations = map[string]string{constants.AnnotationSuspend: "true"}
			},
			podIP:     "10.0.0.1",
			wantAsked: true,
		},
		{name: "Pod is terminating", podIP: "10.0.0.1", deleting: true, wantAsked: true},
		{name: "Pod does not exist", noPod: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server whose condition Reconcile writes
			mc := newTestMinecraft(sleepingTestName())
			if tt.modify != nil {
				tt.modify(mc)
			}
			var objects []client.Object
			if !tt.noPod {
				pod := newTestPod(mc, tt.podIP)
				if tt.deleting {
					// The fake client needs a finalizer to keep an object that is being deleted.
					pod.Finalizers = []string{"test/keep"}
					pod.DeletionTimestamp = new(metav1.Now())
				}
				objects = append(objects, pod)
			}
			var calls []string
			conn := newServerStateConn(&calls, proto.ServerState_SERVER_STATE_SLEEPING, nil)
			var patches int
			c := sleepingClient(t, mc, &patches, nil, objects...)
			m, _ := newTestServerMetrics(t)
			p := newManagerProcess(&mockAgentFactory{conn: conn, err: nil}, c, sleepingTestName(),
				logr.Discard(), m, time.Minute, func() {})

			// When: the operation runs
			err := p.do(context.Background())

			// Then: the condition is not written
			if (err != nil) != tt.wantErr {
				t.Errorf("do() error = %v, wantErr %v", err, tt.wantErr)
			}
			if asked := slices.Contains(calls, "GetServerState"); asked != tt.wantAsked {
				t.Errorf("GetServerState is called = %v, want %v", asked, tt.wantAsked)
			}
			if patches != 0 {
				t.Errorf("patches = %d, want 0", patches)
			}
		})
	}
}

func Test_managerProcess_do_unreachableAgent(t *testing.T) {
	tests := []struct {
		name    string
		podIP   string
		factory *mockAgentFactory
	}{
		{name: "Pod has no IP", podIP: "", factory: &mockAgentFactory{conn: nil, err: nil}},
		{
			name:    "agent cannot be created",
			podIP:   "10.0.0.1",
			factory: &mockAgentFactory{conn: nil, err: errors.New("dial error")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server whose agent cannot be asked
			mc := newTestMinecraft(sleepingTestName())
			var patches int
			c := sleepingClient(t, mc, &patches, nil, newTestPod(mc, tt.podIP))
			m, _ := newTestServerMetrics(t)
			p := newManagerProcess(tt.factory, c, sleepingTestName(), logr.Discard(), m, time.Minute, func() {})

			// When: the operation runs
			err := p.do(context.Background())

			// Then: the state is unknown
			if err == nil {
				t.Error("do() error = nil, want an error")
			}
			cond := sleepingConditionOf(t, c)
			if cond == nil || cond.Status != metav1.ConditionUnknown {
				t.Errorf("condition = %v, want Unknown", cond)
			}
		})
	}
}

func Test_managerProcess_do_statusPatchFailure(t *testing.T) {
	errPatch := errors.New("patch failed")
	tests := []struct {
		name     string
		patchErr error
		wantErr  error
	}{
		{
			name:     "conflict",
			patchErr: apierrors.NewConflict(schema.GroupResource{}, "mc", errors.New("modified")),
			wantErr:  nil,
		},
		{name: "another error", patchErr: errPatch, wantErr: errPatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a running server whose status cannot be patched
			mc := newTestMinecraft(sleepingTestName())
			var calls []string
			conn := newServerStateConn(&calls, proto.ServerState_SERVER_STATE_RUNNING, nil)
			var patches int
			c := sleepingClient(t, mc, &patches, tt.patchErr, newTestPod(mc, "10.0.0.1"))
			m, _ := newTestServerMetrics(t)
			p := newManagerProcess(&mockAgentFactory{conn: conn, err: nil}, c, sleepingTestName(),
				logr.Discard(), m, time.Minute, func() {})

			// When: the operation runs
			err := p.do(context.Background())

			// Then: a conflict is not an error, and the sync goes on in any case
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("do() error = %v, want %v", err, tt.wantErr)
			}
			if !slices.Contains(calls, "SyncOps") {
				t.Errorf("calls = %v, want the sync", calls)
			}
		})
	}
}
