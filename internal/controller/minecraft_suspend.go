package controller

import (
	"context"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

// suspendReason returns the reason of the Suspended condition, and whether the server must be stopped.
// Sources are checked in order of priority, so that one source never resumes a server that another one suspended.
// Automatic suspension (reason Idle) and the lock of restore (reason Restore) are meant to be added here.
// See docs/adr/0003-split-suspend-by-actor.md.
func suspendReason(mc *mcingv1alpha1.Minecraft) (string, bool) {
	if mc.Spec.Suspend {
		return mcingv1alpha1.SuspendedReasonManual, true
	}
	return mcingv1alpha1.SuspendedReasonNotSuspended, false
}

// desiredReplicas returns the number of replicas of the StatefulSet.
func desiredReplicas(mc *mcingv1alpha1.Minecraft) int32 {
	if _, suspended := suspendReason(mc); suspended {
		return 0
	}
	return 1
}

// suspendedCondition returns the Suspended condition for the current spec of mc.
func suspendedCondition(mc *mcingv1alpha1.Minecraft) metav1.Condition {
	reason, suspended := suspendReason(mc)
	cond := metav1.Condition{
		Type:               mcingv1alpha1.ConditionSuspended,
		Status:             metav1.ConditionFalse,
		ObservedGeneration: mc.Generation,
		LastTransitionTime: metav1.Time{},
		Reason:             reason,
		Message:            "The server is not suspended",
	}
	if suspended {
		cond.Status = metav1.ConditionTrue
		cond.Message = "The StatefulSet is scaled to zero replicas"
	}
	return cond
}

// reconcileSuspendedCondition records the Suspended condition in the status of mc.
func (r *MinecraftReconciler) reconcileSuspendedCondition(ctx context.Context, mc *mcingv1alpha1.Minecraft) error {
	base := mc.DeepCopy()
	if !meta.SetStatusCondition(&mc.Status.Conditions, suspendedCondition(mc)) {
		return nil
	}
	return r.Status().Patch(ctx, mc, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{}))
}
