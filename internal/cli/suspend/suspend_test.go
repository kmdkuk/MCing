package suspend

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

func newMinecraft(suspend bool) *mcingv1alpha1.Minecraft {
	return &mcingv1alpha1.Minecraft{
		ObjectMeta: metav1.ObjectMeta{Name: "test-mc", Namespace: "default"},
		Spec:       mcingv1alpha1.MinecraftSpec{Suspend: suspend},
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	scheme := runtime.NewScheme()
	require.NoError(t, mcingv1alpha1.AddToScheme(scheme))

	tests := []struct {
		name        string
		existing    *mcingv1alpha1.Minecraft
		suspend     bool
		failPatch   bool
		wantSuspend bool
		wantOut     string
		wantErr     bool
	}{
		{
			name:        "suspend a running server",
			existing:    newMinecraft(false),
			suspend:     true,
			wantSuspend: true,
			wantOut:     "minecraft default/test-mc suspended\n",
		},
		{
			name:        "resume a suspended server",
			existing:    newMinecraft(true),
			suspend:     false,
			wantSuspend: false,
			wantOut:     "minecraft default/test-mc resumed\n",
		},
		{
			name:        "suspend an already suspended server",
			existing:    newMinecraft(true),
			suspend:     true,
			failPatch:   true,
			wantSuspend: true,
			wantOut:     "minecraft default/test-mc is already suspended\n",
		},
		{
			name:        "resume a running server",
			existing:    newMinecraft(false),
			suspend:     false,
			failPatch:   true,
			wantSuspend: false,
			wantOut:     "minecraft default/test-mc is already resumed\n",
		},
		{
			name:    "minecraft not found",
			suspend: true,
			wantErr: true,
		},
		{
			name:        "patch fails",
			existing:    newMinecraft(false),
			suspend:     true,
			failPatch:   true,
			wantSuspend: false,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a cluster with the existing Minecraft resource
			builder := fake.NewClientBuilder().WithScheme(scheme)
			if tt.existing != nil {
				builder = builder.WithObjects(tt.existing)
			}
			if tt.failPatch {
				builder = builder.WithInterceptorFuncs(interceptor.Funcs{
					Patch: func(
						context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption,
					) error {
						return errors.New("patch failed")
					},
				})
			}
			c := builder.Build()
			out := &bytes.Buffer{}

			// When: Run is called
			err := Run(t.Context(), c, out, "default", "test-mc", tt.suspend)

			// Then: spec.suspend and the output match
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.wantOut, out.String())
			}
			if tt.existing == nil {
				return
			}
			got := &mcingv1alpha1.Minecraft{}
			require.NoError(t, c.Get(t.Context(), types.NamespacedName{Namespace: "default", Name: "test-mc"}, got))
			require.Equal(t, tt.wantSuspend, got.Spec.Suspend)
		})
	}
}
