package controller

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/kmdkuk/mcing/pkg/constants"
)

func TestMapIssuedSecret(t *testing.T) {
	t.Parallel()

	r := &MinecraftReconciler{ //nolint:exhaustruct_v5 // only agentCert is used
		agentCert: AgentCertConfig{Namespace: "mcing-system", IssuerName: testIssuerName},
	}
	minecraftLabels := map[string]string{
		constants.LabelMinecraftNamespace: "user-ns",
		constants.LabelMinecraftName:      "server",
	}
	tests := []struct {
		name      string
		namespace string
		labels    map[string]string
		want      []reconcile.Request
	}{
		{
			name:      "issued Secret in the controller namespace",
			namespace: "mcing-system",
			labels:    minecraftLabels,
			want: []reconcile.Request{
				{NamespacedName: types.NamespacedName{Namespace: "user-ns", Name: "server"}},
			},
		},
		{
			name:      "Secret with the labels in another namespace",
			namespace: "user-ns",
			labels:    minecraftLabels,
			want:      nil,
		},
		{
			name:      "Secret without the name label",
			namespace: "mcing-system",
			labels:    map[string]string{constants.LabelMinecraftNamespace: "user-ns"},
			want:      nil,
		},
		{
			name:      "Secret without the namespace label",
			namespace: "mcing-system",
			labels:    map[string]string{constants.LabelMinecraftName: "server"},
			want:      nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a Secret
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: tt.namespace, Name: "secret", Labels: tt.labels},
			}

			// When: it is mapped
			got := r.mapIssuedSecret(context.Background(), secret)

			// Then: only an issued Secret in the controller namespace maps to its Minecraft
			assert.Equal(t, tt.want, got)
		})
	}
}
