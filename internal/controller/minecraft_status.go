package controller

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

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
	cond, err := r.restartRequiredCondition(ctx, mc, props)
	if err != nil {
		return err
	}
	cond.ObservedGeneration = mc.Generation

	orig := mc.DeepCopy()
	if !meta.SetStatusCondition(&mc.Status.Conditions, cond) {
		return nil
	}
	if err := r.Status().Patch(ctx, mc, client.MergeFrom(orig)); err != nil {
		return err
	}
	r.log.WithName("status").Info("updated condition",
		"minecraft", client.ObjectKeyFromObject(mc),
		"type", cond.Type, "status", cond.Status, "reason", cond.Reason)
	return nil
}

// restartRequiredCondition compares the hash of the current configuration with the one
// that mcing-init recorded in its termination message when the Pod started.
func (r *MinecraftReconciler) restartRequiredCondition(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
	props *corev1.ConfigMap,
) (metav1.Condition, error) {
	cond := metav1.Condition{
		Type: mcingv1alpha1.ConditionRestartRequired,
	}

	pod := &corev1.Pod{}
	err := r.Get(ctx, types.NamespacedName{Namespace: mc.Namespace, Name: mc.PodName()}, pod)
	if apierrors.IsNotFound(err) {
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReasonPodNotStarted
		cond.Message = fmt.Sprintf("Pod %s does not exist. It will start with the current configuration.", mc.PodName())
		return cond, nil
	}
	if err != nil {
		return cond, err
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
			"Restart the Pod to record it.", constants.InitContainerName, pod.Name)
	case started != config.HashConfigData(props.Data):
		cond.Status = metav1.ConditionTrue
		cond.Reason = mcingv1alpha1.ReasonConfigChanged
		cond.Message = fmt.Sprintf("The configuration in ConfigMap %s has changed since Pod %s started. "+
			"Restart the Pod to apply it.", props.Name, pod.Name)
	default:
		cond.Status = metav1.ConditionFalse
		cond.Reason = mcingv1alpha1.ReasonConfigUpToDate
		cond.Message = fmt.Sprintf("Pod %s runs with the current configuration.", pod.Name)
	}
	return cond, nil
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
