package controller

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

// suspendingRequeueInterval is the interval to check again while a suspended server still has its Pod.
// The controller does not watch Pods, so it checks again until the Pod is gone.
const suspendingRequeueInterval = 5 * time.Second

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
		cond.Message = fmt.Sprintf("Waiting for Pod %s to stop", mc.PodName())
		return cond
	}
	cond.Status = metav1.ConditionTrue
	cond.Message = "The server is stopped and its StatefulSet has zero replicas"
	return cond
}

// podExists returns whether the Pod of mc still exists, including a terminating one.
func (r *MinecraftReconciler) podExists(ctx context.Context, mc *mcingv1alpha1.Minecraft) (bool, error) {
	pod := &corev1.Pod{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: mc.Namespace, Name: mc.PodName()}, pod); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// suspendedPodExists returns whether the server is suspended but its Pod still exists.
// It does not read the Pod of a server that is not suspended.
func (r *MinecraftReconciler) suspendedPodExists(ctx context.Context, mc *mcingv1alpha1.Minecraft) (bool, error) {
	if _, suspended := suspendReason(mc); !suspended {
		return false, nil
	}
	return r.podExists(ctx, mc)
}

// reconcileSuspendedCondition records the Suspended condition in the status of mc.
// The condition becomes True only after the Pod has gone.
// It returns true while the server is suspended but its Pod still exists.
func (r *MinecraftReconciler) reconcileSuspendedCondition(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
) (bool, error) {
	stopping, err := r.suspendedPodExists(ctx, mc)
	if err != nil {
		return false, err
	}
	base := mc.DeepCopy()
	if !meta.SetStatusCondition(&mc.Status.Conditions, suspendedCondition(mc, stopping)) {
		return stopping, nil
	}
	if err := r.Status().
		Patch(ctx, mc, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{})); err != nil {
		return false, err
	}
	return stopping, nil
}
