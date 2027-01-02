package controller

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

// suspendReason returns the reason of the Suspended condition, and whether the server must be stopped.
// Sources are checked in order of priority, so that one source never resumes a server that another one suspended.
// The lock of a restore comes first, because the server must not start until it is released, whatever the user wants.
// Automatic suspension (reason Idle) is meant to be added here.
// See docs/adr/0003-split-suspend-by-actor.md.
func suspendReason(mc *mcingv1alpha1.Minecraft) (string, bool) {
	if mc.RestoreLocked() {
		return mcingv1alpha1.SuspendedReasonRestore, true
	}
	if mc.Spec.Suspend {
		return mcingv1alpha1.SuspendedReasonManual, true
	}
	return mcingv1alpha1.SuspendedReasonNotSuspended, false
}

// suspendRequester returns what asks to stop the server for reason, as shown in the message of the Suspended condition.
func suspendRequester(reason string) string {
	if reason == mcingv1alpha1.SuspendedReasonRestore {
		return "the annotation " + constants.AnnotationSuspend
	}
	return "spec.suspend"
}

// desiredReplicas returns the number of replicas of the StatefulSet. pod is nil if it does not exist.
func desiredReplicas(mc *mcingv1alpha1.Minecraft, pod *corev1.Pod) int32 {
	if _, suspended := suspendReason(mc); suspended || restartPending(mc, pod) {
		return 0
	}
	return 1
}

// suspendedCondition returns the Suspended condition for the current spec and annotations of mc.
// The condition is True only after the Pod has gone, so that preStop has saved the world.
func suspendedCondition(mc *mcingv1alpha1.Minecraft, podExists bool) metav1.Condition {
	reason, suspended := suspendReason(mc)
	cond := metav1.Condition{
		Type:               mcingv1alpha1.ConditionSuspended,
		Status:             metav1.ConditionFalse,
		ObservedGeneration: mc.Generation,
		LastTransitionTime: metav1.Time{},
		Reason:             reason,
		Message:            "The server is not suspended",
	}
	if !suspended {
		return cond
	}
	if podExists {
		cond.Reason = mcingv1alpha1.SuspendedReasonSuspending
		cond.Message = fmt.Sprintf(
			"Waiting for Pod %s to stop (requested by %s)",
			mc.PodName(),
			suspendRequester(reason),
		)
		return cond
	}
	cond.Status = metav1.ConditionTrue
	cond.Message = "The server is stopped and its StatefulSet has zero replicas"
	return cond
}

// suspendedPodExists returns whether the server is suspended but its Pod still exists, including a terminating one.
// It does not read the Pod of a server that is not suspended.
func (r *MinecraftReconciler) suspendedPodExists(ctx context.Context, mc *mcingv1alpha1.Minecraft) (bool, error) {
	if _, suspended := suspendReason(mc); !suspended {
		return false, nil
	}
	_, exists, err := r.getPod(ctx, mc)
	return exists, err
}

// reconcileSuspendedCondition records the Suspended condition in the status of mc.
// The condition becomes True only after the Pod has gone. The deletion of the Pod triggers that reconcile.
func (r *MinecraftReconciler) reconcileSuspendedCondition(ctx context.Context, mc *mcingv1alpha1.Minecraft) error {
	podExists, err := r.suspendedPodExists(ctx, mc)
	if err != nil {
		return err
	}
	base := mc.DeepCopy()
	if !meta.SetStatusCondition(&mc.Status.Conditions, suspendedCondition(mc, podExists)) {
		return nil
	}
	return r.Status().Patch(ctx, mc, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{}))
}
