package minecraft

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
)

// sleepingState is what the periodic sync reports with the Sleeping condition.
// The message is fixed for each state. An error changes often, and each change would patch the status
// and trigger a reconcile, so errors are only logged.
type sleepingState struct {
	status  metav1.ConditionStatus
	reason  string
	message string
}

func sleepingPaused() sleepingState {
	return sleepingState{
		status:  metav1.ConditionTrue,
		reason:  mcingv1alpha1.SleepingReasonAutoPaused,
		message: "AutoPause has stopped the server. It starts when a player joins",
	}
}

func sleepingRunning() sleepingState {
	return sleepingState{
		status:  metav1.ConditionFalse,
		reason:  mcingv1alpha1.SleepingReasonServerRunning,
		message: "The server process is running",
	}
}

func sleepingUnknown() sleepingState {
	return sleepingState{
		status:  metav1.ConditionUnknown,
		reason:  mcingv1alpha1.SleepingReasonAgentUnavailable,
		message: "mcing-agent cannot tell the state of the server",
	}
}

// checkServerState asks the agent whether the server sleeps, and writes the Sleeping condition.
// The server counts as sleeping only if the agent says so.
func (p *managerProcess) checkServerState(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
	pod *corev1.Pod,
	agent agent.Conn,
) (bool, error) {
	res, err := agent.GetServerState(ctx, &proto.GetServerStateRequest{})
	if status.Code(err) == codes.Unimplemented {
		// An agent older than the controller has no RPC for it.
		p.log.Info("the state of the server is not available", "reason", err.Error())
		return false, p.setSleeping(ctx, mc, pod, sleepingUnknown())
	}
	if err != nil {
		return false, errors.Join(
			fmt.Errorf("failed to get server state: %w", err),
			p.setSleeping(ctx, mc, pod, sleepingUnknown()),
		)
	}
	switch res.GetState() {
	case proto.ServerState_SERVER_STATE_SLEEPING:
		return true, p.setSleeping(ctx, mc, pod, sleepingPaused())
	case proto.ServerState_SERVER_STATE_RUNNING:
		return false, p.setSleeping(ctx, mc, pod, sleepingRunning())
	case proto.ServerState_SERVER_STATE_UNSPECIFIED:
	}
	return false, errors.Join(
		fmt.Errorf("unknown server state: %s", res.GetState()),
		p.setSleeping(ctx, mc, pod, sleepingUnknown()),
	)
}

// setSleeping writes the Sleeping condition of mc if it changes. pod is nil if it could not be read.
// It writes nothing when Reconcile is responsible for the condition, so this must follow sleepingCondition
// in internal/controller.
func (p *managerProcess) setSleeping(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
	pod *corev1.Pod,
	state sleepingState,
) error {
	suspended := mc.RestoreLocked() || mc.Spec.Suspend
	if suspended || !mc.AutoPauseEnabled() || (pod != nil && pod.DeletionTimestamp != nil) {
		return nil
	}
	updated := mc.DeepCopy()
	if !meta.SetStatusCondition(&updated.Status.Conditions, metav1.Condition{
		Type:               mcingv1alpha1.ConditionSleeping,
		Status:             state.status,
		Reason:             state.reason,
		Message:            state.message,
		ObservedGeneration: mc.Generation,
	}) {
		return nil
	}
	// The patch replaces the whole list of conditions, so refuse it if mc is out of date.
	err := p.k8sclient.Status().
		Patch(ctx, updated, client.MergeFromWithOptions(mc, client.MergeFromWithOptimisticLock{}))
	if apierrors.IsConflict(err) {
		p.log.Info("the Minecraft resource has changed, the condition is written at the next interval",
			"type", mcingv1alpha1.ConditionSleeping)
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to update the %s condition: %w", mcingv1alpha1.ConditionSleeping, err)
	}
	p.log.Info("updated condition",
		"type", mcingv1alpha1.ConditionSleeping, "status", state.status, "reason", state.reason)
	return nil
}
