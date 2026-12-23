package restart

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

func newMinecraft(suspend bool, restartRequestedAt *metav1.Time) *mcingv1alpha1.Minecraft {
	return &mcingv1alpha1.Minecraft{
		ObjectMeta: metav1.ObjectMeta{Name: "test-mc", Namespace: "default"},
		Spec:       mcingv1alpha1.MinecraftSpec{Suspend: suspend, RestartRequestedAt: restartRequestedAt},
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	scheme := runtime.NewScheme()
	require.NoError(t, mcingv1alpha1.AddToScheme(scheme))

	now := time.Date(2026, time.December, 24, 1, 2, 3, 0, time.UTC)
	older := metav1.NewTime(now.Add(-time.Hour))

	tests := []struct {
		name      string
		existing  *mcingv1alpha1.Minecraft
		failPatch bool
		want      *time.Time
		wantOut   string
		wantErr   string
	}{
		{
			name:     "restart a server",
			existing: newMinecraft(false, nil),
			want:     &now,
			wantOut:  "minecraft default/test-mc restart requested\n",
		},
		{
			name:     "replace an older request",
			existing: newMinecraft(false, &older),
			want:     &now,
			wantOut:  "minecraft default/test-mc restart requested\n",
		},
		{
			name:     "suspended server",
			existing: newMinecraft(true, nil),
			wantErr: "minecraft default/test-mc is suspended; " +
				"run `kubectl mcing resume test-mc` to start it",
		},
		{
			name:    "minecraft not found",
			wantErr: "failed to get Minecraft default/test-mc",
		},
		{
			name:      "patch fails",
			existing:  newMinecraft(false, nil),
			failPatch: true,
			wantErr:   "failed to patch Minecraft default/test-mc: patch failed",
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
			err := Run(t.Context(), c, out, "default", "test-mc", now)

			// Then: spec.restartRequestedAt and the output match
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.wantOut, out.String())
			if tt.existing == nil {
				return
			}
			got := &mcingv1alpha1.Minecraft{}
			require.NoError(t, c.Get(t.Context(), types.NamespacedName{Namespace: "default", Name: "test-mc"}, got))
			if tt.want == nil {
				require.Nil(t, got.Spec.RestartRequestedAt)
				return
			}
			require.NotNil(t, got.Spec.RestartRequestedAt)
			require.True(t, tt.want.Equal(got.Spec.RestartRequestedAt.Time))
		})
	}
}
