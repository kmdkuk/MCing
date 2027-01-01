package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

type sleepingConditionCase struct {
	name   string
	modify []func(*mcingv1alpha1.Minecraft)
	// current is the reason of the condition of mc. Empty means that it has none.
	current    string
	pod        *corev1.Pod
	wantWrite  bool
	wantStatus metav1.ConditionStatus
	wantReason string
}

// sleepingConditionCases has a case for each row of the table of the Sleeping condition.
func sleepingConditionCases() []sleepingConditionCase {
	pod := &corev1.Pod{}
	terminating := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{DeletionTimestamp: new(metav1.Now())}}
	suspend := func(mc *mcingv1alpha1.Minecraft) { mc.Spec.Suspend = true }
	disable := func(mc *mcingv1alpha1.Minecraft) { mc.Spec.AutoPause.Enabled = new(false) }

	return []sleepingConditionCase{
		{
			name:       "suspended",
			modify:     []func(*mcingv1alpha1.Minecraft){suspend},
			current:    mcingv1alpha1.SleepingReasonAutoPaused,
			pod:        pod,
			wantWrite:  true,
			wantStatus: metav1.ConditionFalse,
			wantReason: mcingv1alpha1.SleepingReasonSuspended,
		},
		{ //nolint:exhaustruct_v5 // the other fields are zero
			name:       "suspended wins over disabled auto-pause",
			modify:     []func(*mcingv1alpha1.Minecraft){suspend, disable},
			pod:        nil,
			wantWrite:  true,
			wantStatus: metav1.ConditionFalse,
			wantReason: mcingv1alpha1.SleepingReasonSuspended,
		},
		{ //nolint:exhaustruct_v5 // the other fields are zero
			name:       "auto-pause is disabled",
			modify:     []func(*mcingv1alpha1.Minecraft){disable},
			pod:        nil,
			wantWrite:  true,
			wantStatus: metav1.ConditionFalse,
			wantReason: mcingv1alpha1.SleepingReasonAutoPauseDisabled,
		},
		{ //nolint:exhaustruct_v5 // the other fields are zero
			name:       "Pod does not exist",
			current:    mcingv1alpha1.SleepingReasonAutoPaused,
			pod:        nil,
			wantWrite:  true,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
		},
		{ //nolint:exhaustruct_v5 // the other fields are zero
			name:       "Pod is terminating",
			current:    mcingv1alpha1.SleepingReasonAutoPaused,
			pod:        terminating,
			wantWrite:  true,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
		},
		{ //nolint:exhaustruct_v5 // the other fields are zero
			name:       "not asked yet",
			pod:        pod,
			wantWrite:  true,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
		},
		{ //nolint:exhaustruct_v5 // the other fields are zero
			name:       "resumed",
			current:    mcingv1alpha1.SleepingReasonSuspended,
			pod:        pod,
			wantWrite:  true,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
		},
		{ //nolint:exhaustruct_v5 // the other fields are zero
			name:       "auto-pause is enabled again",
			current:    mcingv1alpha1.SleepingReasonAutoPauseDisabled,
			pod:        pod,
			wantWrite:  true,
			wantStatus: metav1.ConditionUnknown,
			wantReason: mcingv1alpha1.SleepingReasonAgentUnavailable,
		},
		{ //nolint:exhaustruct_v5 // left as it is
			name:    "observed sleeping",
			current: mcingv1alpha1.SleepingReasonAutoPaused,
			pod:     pod,
		},
		{ //nolint:exhaustruct_v5 // left as it is
			name:    "observed running",
			current: mcingv1alpha1.SleepingReasonServerRunning,
			pod:     pod,
		},
		{ //nolint:exhaustruct_v5 // left as it is
			name:    "observed unknown",
			current: mcingv1alpha1.SleepingReasonAgentUnavailable,
			pod:     pod,
		},
	}
}

func TestSleepingCondition(t *testing.T) {
	t.Parallel()

	for _, tt := range sleepingConditionCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a Minecraft resource
			mc := &mcingv1alpha1.Minecraft{}
			mc.Name = "test"
			for _, modify := range tt.modify {
				modify(mc)
			}
			if tt.current != "" {
				mc.Status.Conditions = []metav1.Condition{
					{Type: mcingv1alpha1.ConditionSleeping, Reason: tt.current},
				}
			}

			// When: the condition is derived
			cond, ok := sleepingCondition(mc, tt.pod)

			// Then: it is written only if the periodic sync is not responsible for it
			assert.Equal(t, tt.wantWrite, ok)
			if !tt.wantWrite {
				return
			}
			assert.Equal(t, mcingv1alpha1.ConditionSleeping, cond.Type)
			assert.Equal(t, tt.wantStatus, cond.Status)
			assert.Equal(t, tt.wantReason, cond.Reason)
		})
	}
}
