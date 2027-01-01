package download

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	agent "github.com/kmdkuk/mcing/pkg/proto"
)

// ErrSuspended is returned when the server is stopped on purpose and has no Pod to download from.
var ErrSuspended = errors.New("server is suspended")

// checkSuspended returns ErrSuspended when the StatefulSet of the server has zero replicas.
// It looks at the StatefulSet rather than a field of the Minecraft resource,
// so it works whatever stopped the server.
func (d *Downloader) checkSuspended(ctx context.Context, mc *mcingv1alpha1.Minecraft) error {
	var sts appsv1.StatefulSet
	err := d.k8sClient.Get(ctx, types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()}, &sts)
	if apierrors.IsNotFound(err) {
		return fmt.Errorf("StatefulSet %s/%s is not found; the server is not running", mc.Namespace, mc.PrefixedName())
	}
	if err != nil {
		return fmt.Errorf("failed to get StatefulSet: %w", err)
	}
	if sts.Spec.Replicas != nil && *sts.Spec.Replicas == 0 {
		return fmt.Errorf(
			"%w: StatefulSet %s/%s of Minecraft %s has 0 replicas, so the server has no running Pod; "+
				"resume the server first (for example with `kubectl mcing resume %s` if your version has it), "+
				"then run download again",
			ErrSuspended,
			mc.Namespace,
			mc.PrefixedName(),
			mc.Name,
			mc.Name,
		)
	}
	return nil
}

// isServerSleeping asks the agent whether auto-pause has stopped the server process.
// It does not look at spec.autoPause, which may differ from that of the running Pod.
func (d *Downloader) isServerSleeping(ctx context.Context, client agent.AgentClient) (bool, error) {
	res, err := client.GetServerState(ctx, &agent.GetServerStateRequest{})
	if status.Code(err) == codes.Unimplemented {
		// If the server sleeps after all, save-off fails, so no inconsistent backup is made.
		klog.Warning("mcing-agent is too old to tell whether the server is sleeping. Assuming that it is running.")
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to get the state of the server: %w", err)
	}
	switch res.GetState() {
	case agent.ServerState_SERVER_STATE_SLEEPING:
		return true, nil
	case agent.ServerState_SERVER_STATE_RUNNING:
		return false, nil
	case agent.ServerState_SERVER_STATE_UNSPECIFIED:
	}
	return false, fmt.Errorf("unknown server state: %s", res.GetState())
}
