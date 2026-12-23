package controller

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

// restartRequestValue returns the restart request of mc as written on the Pod, or an empty string if there is none.
func restartRequestValue(mc *mcingv1alpha1.Minecraft) string {
	if mc.Spec.RestartRequestedAt == nil {
		return ""
	}
	return mc.Spec.RestartRequestedAt.UTC().Format(time.RFC3339)
}

// restartPending returns whether the Pod started before the current restart request. pod is nil if it does not exist.
// The server is restarted through zero replicas: a rolling update alone, with OrderedReady,
// does not replace a Pod that is not Ready.
// See docs/adr/0012-restart-request-in-spec.md.
func restartPending(mc *mcingv1alpha1.Minecraft, pod *corev1.Pod) bool {
	value := restartRequestValue(mc)
	return value != "" && pod != nil && pod.Annotations[constants.AnnotationRestartRequestedAt] != value
}
