// Package suspend implements `kubectl mcing suspend` and `kubectl mcing resume`.
package suspend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

// Run sets spec.suspend of the Minecraft resource namespace/name to suspend and writes the result to out.
// It does nothing if the field already has that value.
func Run(ctx context.Context, c client.Client, out io.Writer, namespace, name string, suspend bool) error {
	mc := &mcingv1alpha1.Minecraft{}
	if err := c.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, mc); err != nil {
		return fmt.Errorf("failed to get Minecraft %s/%s: %w", namespace, name, err)
	}

	verb := "resumed"
	if suspend {
		verb = "suspended"
	}

	if mc.Spec.Suspend == suspend {
		state := "not suspended"
		if suspend {
			state = "already suspended"
		}
		_, err := fmt.Fprintf(out, "minecraft %s/%s is %s\n", namespace, name, state)
		return err
	}

	patch, err := json.Marshal(map[string]any{
		"spec": map[string]any{"suspend": suspend},
	})
	if err != nil {
		return err
	}
	if err = c.Patch(ctx, mc, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return fmt.Errorf("failed to patch Minecraft %s/%s: %w", namespace, name, err)
	}

	_, err = fmt.Fprintf(out, "minecraft %s/%s %s\n", namespace, name, verb)
	return err
}
