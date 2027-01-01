package controller

import (
	"context"
	"fmt"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

// reconcileStatus updates the status of the Minecraft resource through the status subresource.
func (r *MinecraftReconciler) reconcileStatus(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
	props *corev1.ConfigMap,
) error {
	pod, _, err := r.getPod(ctx, mc)
	if err != nil {
		return err
	}

	address, err := r.serverAddress(ctx, mc)
	if err != nil {
		return err
	}

	orig := mc.DeepCopy()
	var changed []metav1.Condition
	conditions := []metav1.Condition{
		restartRequiredCondition(mc, pod, props),
		readyCondition(mc, pod),
	}
	if cond, ok := sleepingCondition(mc, pod); ok {
		conditions = append(conditions, cond)
	}
	for _, cond := range conditions {
		cond.ObservedGeneration = mc.Generation
		if meta.SetStatusCondition(&mc.Status.Conditions, cond) {
			changed = append(changed, cond)
		}
	}
	addressChanged := !equality.Semantic.DeepEqual(mc.Status.Address, address)
	mc.Status.Address = address
	if len(changed) == 0 && !addressChanged {
		return nil
	}
	// The patch replaces the whole list of conditions, so refuse it if mc is out of date.
	if err := r.Status().
		Patch(ctx, mc, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})); err != nil {
		return err
	}
	for _, cond := range changed {
		r.log.WithName("status").Info("updated condition",
			"minecraft", client.ObjectKeyFromObject(mc),
			"type", cond.Type, "status", cond.Status, "reason", cond.Reason)
	}
	if addressChanged {
		r.log.WithName("status").Info("updated address",
			"minecraft", client.ObjectKeyFromObject(mc), "address", address)
	}
	return nil
}

// getPod returns the Pod of mc. The Pod is nil and the bool is false if it does not exist.
func (r *MinecraftReconciler) getPod(ctx context.Context, mc *mcingv1alpha1.Minecraft) (*corev1.Pod, bool, error) {
	pod := &corev1.Pod{}
	if err := r.Get(ctx, types.NamespacedName{Namespace: mc.Namespace, Name: mc.PodName()}, pod); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return pod, true, nil
}

// readyCondition tells whether players can join the server of mc. pod is nil if it does not exist.
func readyCondition(mc *mcingv1alpha1.Minecraft, pod *corev1.Pod) metav1.Condition {
	cond := metav1.Condition{
		Type: mcingv1alpha1.ConditionReady,
	}
	switch _, suspended := suspendReason(mc); {
	case suspended:
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReadyReasonSuspended
		cond.Message = "The server is suspended"
	case pod == nil:
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReadyReasonPodNotFound
		cond.Message = fmt.Sprintf("Pod %s does not exist", mc.PodName())
	case restartPending(mc, pod):
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReadyReasonRestarting
		cond.Message = fmt.Sprintf("Waiting for Pod %s to stop so that the server restarts", mc.PodName())
	default:
		cond.Status, cond.Reason, cond.Message = podReadiness(pod)
	}
	return cond
}

// sleepingCondition returns the Sleeping condition that follows from mc and its Pod, which is nil
// if it does not exist. The bool is false if the condition must be left as it is, because the periodic
// sync has written, or will write, what mcing-agent told it.
func sleepingCondition(mc *mcingv1alpha1.Minecraft, pod *corev1.Pod) (metav1.Condition, bool) {
	cond := metav1.Condition{
		Type: mcingv1alpha1.ConditionSleeping,
	}
	unknown := func(message string) (metav1.Condition, bool) {
		cond.Status = metav1.ConditionUnknown
		cond.Reason = mcingv1alpha1.SleepingReasonAgentUnavailable
		cond.Message = message
		return cond, true
	}
	switch _, suspended := suspendReason(mc); {
	case suspended:
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.SleepingReasonSuspended
		cond.Message = "The server is suspended"
		return cond, true
	case !mc.AutoPauseEnabled():
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.SleepingReasonAutoPauseDisabled
		cond.Message = "AutoPause is disabled"
		return cond, true
	case pod == nil:
		return unknown(fmt.Sprintf("Pod %s does not exist", mc.PodName()))
	case pod.DeletionTimestamp != nil:
		return unknown(fmt.Sprintf("Pod %s is stopping", mc.PodName()))
	}
	current := meta.FindStatusCondition(mc.Status.Conditions, mcingv1alpha1.ConditionSleeping)
	if current == nil ||
		current.Reason == mcingv1alpha1.SleepingReasonSuspended ||
		current.Reason == mcingv1alpha1.SleepingReasonAutoPauseDisabled {
		return unknown("mcing-agent has not been asked for the state of the server yet")
	}
	return cond, false
}

// podReadiness returns the status, reason and message of the Ready condition that follow from the Pod.
// The message holds nothing that changes while the Pod stays in the same state, such as a back-off delay.
func podReadiness(pod *corev1.Pod) (metav1.ConditionStatus, string, string) {
	if pod.DeletionTimestamp != nil {
		return metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodTerminating,
			fmt.Sprintf("Pod %s is stopping", pod.Name)
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
			return metav1.ConditionTrue, mcingv1alpha1.ReadyReasonServerReady,
				fmt.Sprintf("Pod %s is ready", pod.Name)
		}
	}
	if message := podFailure(pod); message != "" {
		return metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodFailed, message
	}
	// Check every container, not only minecraft: with autoPause, minecraft starts
	// while the image of mcing-agent may still be being pulled.
	for _, c := range pod.Spec.Containers {
		started := slices.ContainsFunc(pod.Status.ContainerStatuses, func(s corev1.ContainerStatus) bool {
			return s.Name == c.Name && s.Started != nil && *s.Started
		})
		if !started {
			return metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
				fmt.Sprintf("Container %s of Pod %s has not started yet", c.Name, pod.Name)
		}
	}
	for _, s := range pod.Status.ContainerStatuses {
		if !s.Ready {
			return metav1.ConditionFalse, mcingv1alpha1.ReadyReasonContainerNotReady,
				fmt.Sprintf("Container %s of Pod %s is not ready", s.Name, pod.Name)
		}
	}
	return metav1.ConditionFalse, mcingv1alpha1.ReadyReasonContainerNotReady,
		fmt.Sprintf("Pod %s is not ready", pod.Name)
}

// podFailure describes why the Pod has failed, or returns an empty string if it has not.
func podFailure(pod *corev1.Pod) string {
	for _, s := range slices.Concat(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses) {
		if w := s.State.Waiting; w != nil {
			switch w.Reason {
			// These are the only reasons of a normal start. The kubelet uses the others for failures.
			case "", "ContainerCreating", "PodInitializing":
			default:
				return fmt.Sprintf("Container %s of Pod %s is waiting: %s", s.Name, pod.Name, w.Reason)
			}
		}
		if t := s.State.Terminated; t != nil && t.ExitCode != 0 {
			return fmt.Sprintf("Container %s of Pod %s has terminated with exit code %d", s.Name, pod.Name, t.ExitCode)
		}
	}
	if pod.Status.Phase != corev1.PodFailed {
		return ""
	}
	if pod.Status.Reason == "" {
		return fmt.Sprintf("Pod %s has failed", pod.Name)
	}
	return fmt.Sprintf("Pod %s has failed: %s", pod.Name, pod.Status.Reason)
}

// restartRequiredCondition compares the hash of the current configuration with the one
// that mcing-init recorded in its termination message when the Pod started. pod is nil if it does not exist.
func restartRequiredCondition(
	mc *mcingv1alpha1.Minecraft,
	pod *corev1.Pod,
	props *corev1.ConfigMap,
) metav1.Condition {
	cond := metav1.Condition{
		Type: mcingv1alpha1.ConditionRestartRequired,
	}

	if pod == nil {
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReasonPodNotStarted
		cond.Message = fmt.Sprintf("Pod %s does not exist. It will start with the current configuration.", mc.PodName())
		return cond
	}

	started, ok := startedConfigHash(pod)
	switch {
	case !ok:
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReasonPodNotStarted
		cond.Message = fmt.Sprintf("Pod %s has not finished %s yet. It will start with the current configuration.",
			pod.Name, constants.InitContainerName)
	case started == "":
		cond.Status = metav1.ConditionUnknown
		cond.Reason = mcingv1alpha1.ReasonConfigHashUnknown
		cond.Message = fmt.Sprintf("%s of Pod %s did not record the hash of the configuration. "+
			"Restart the server to record it.", constants.InitContainerName, pod.Name)
	case started != config.HashConfigData(props.Data):
		cond.Status = metav1.ConditionTrue
		cond.Reason = mcingv1alpha1.ReasonConfigChanged
		cond.Message = fmt.Sprintf("The configuration in ConfigMap %s has changed since Pod %s started. "+
			"Restart the server to apply it.", props.Name, pod.Name)
	default:
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReasonConfigUpToDate
		cond.Message = fmt.Sprintf("Pod %s runs with the current configuration.", pod.Name)
	}
	return cond
}

// startedConfigHash returns the configuration hash that mcing-init recorded in its termination message.
// ok is false until mcing-init has succeeded. The hash is empty if mcing-init did not record it.
func startedConfigHash(pod *corev1.Pod) (string, bool) {
	for _, s := range pod.Status.InitContainerStatuses {
		if s.Name != constants.InitContainerName {
			continue
		}
		t := s.State.Terminated
		if t == nil || t.ExitCode != 0 {
			return "", false
		}
		return strings.TrimSpace(t.Message), true
	}
	return "", false
}

// podStatusChanged passes Pod updates only when the configuration hash recorded by mcing-init or
// what the Ready condition tells about the Pod changes, so other probe and status updates of the Pod
// do not trigger a reconcile. Creates and deletes always pass.
func podStatusChanged() predicate.Funcs {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldPod, ok := e.ObjectOld.(*corev1.Pod)
			if !ok {
				return true
			}
			newPod, ok := e.ObjectNew.(*corev1.Pod)
			if !ok {
				return true
			}
			oldHash, oldOK := startedConfigHash(oldPod)
			newHash, newOK := startedConfigHash(newPod)
			if oldOK != newOK || oldHash != newHash {
				return true
			}
			oldStatus, oldReason, oldMessage := podReadiness(oldPod)
			newStatus, newReason, newMessage := podReadiness(newPod)
			return oldStatus != newStatus || oldReason != newReason || oldMessage != newMessage
		},
	}
}
