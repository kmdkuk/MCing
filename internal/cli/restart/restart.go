// Package restart implements `kubectl mcing restart`.
package restart

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

// Run sets spec.restartRequestedAt of the Minecraft resource namespace/name to now and writes the result to out.
// It fails if the server is suspended.
func Run(ctx context.Context, c client.Client, out io.Writer, namespace, name string, now time.Time) error {
	mc := &mcingv1alpha1.Minecraft{}
	if err := c.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, mc); err != nil {
		return fmt.Errorf("failed to get Minecraft %s/%s: %w", namespace, name, err)
	}

	if mc.Spec.Suspend {
		return fmt.Errorf("minecraft %s/%s is suspended; run `kubectl mcing resume %s` to start it",
			namespace, name, name)
	}

	patch, err := json.Marshal(map[string]any{
		"spec": map[string]any{"restartRequestedAt": metav1.NewTime(now)},
	})
	if err != nil {
		return err
	}
	if err = c.Patch(ctx, mc, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return fmt.Errorf("failed to patch Minecraft %s/%s: %w", namespace, name, err)
	}

	_, err = fmt.Fprintf(out, "minecraft %s/%s restart requested\n", namespace, name)
	return err
}
