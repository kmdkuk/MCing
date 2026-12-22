package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"k8s.io/utils/exec"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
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

func (d *Downloader) checkSleepingAndWarn(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
) (bool, error) {
	isSleeping, err := d.isServerSleeping(ctx, mc)
	if err != nil {
		return false, err
	}
	if isSleeping {
		klog.Warningf(
			"Server appears to be sleeping (AutoPause enabled). Skipping backup preparation (save-off/save-all).",
		)
		return true, nil
	}
	return false, nil
}

// isServerSleeping checks if the Minecraft server is sleeping loop.
// TODO: This check should be performed by the controller and reflected in the resource status.
// For example, Status.Phase should indicate "Sleeping" or similar.
// Then, this CLI command can just check the status instead of executing pgrep.
func (d *Downloader) isServerSleeping(ctx context.Context, mc *mcingv1alpha1.Minecraft) (bool, error) {
	if mc.Spec.AutoPause.Enabled != nil && !*mc.Spec.AutoPause.Enabled {
		return false, nil
	}

	var stdout bytes.Buffer
	// Check if java process exists. "pgrep java" exit code 1 means no process found.
	err := d.kubeExecutor.Exec(
		ctx,
		d.Options.Namespace,
		mc.PodName(),
		constants.MinecraftContainerName,
		[]string{"pgrep", "java"},
		nil,
		&stdout,
		nil,
	)
	if err != nil {
		// If command terminated with exit code 1, it implies process not found -> Sleeping
		var exitErr exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitStatus() == 1 {
			return true, nil
		}
		return false, err
	}

	// If err is nil, process found -> Not sleeping
	return false, nil
}
