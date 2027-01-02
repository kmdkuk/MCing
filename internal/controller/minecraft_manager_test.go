package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

var _ = Describe("Stopping the periodic sync", func() {
	newReconciler := func(mgr *mockManager, objs ...*mcingv1alpha1.Minecraft) *MinecraftReconciler {
		builder := fake.NewClientBuilder().WithScheme(scheme)
		for _, o := range objs {
			builder = builder.WithObjects(o)
		}
		c := builder.Build()
		return NewMinecraftReconciler(
			c,
			c,
			ctrl.Log.WithName("controllers"),
			scheme,
			"init",
			"agent",
			mgr,
			GatewayConfig{}, //nolint:exhaustruct_v5 // mc-router disabled
			AgentCertConfig{Namespace: "default", IssuerName: testIssuerName},
		)
	}

	It("should stop the sync when the Minecraft resource is not found", func() {
		// Given: a running sync for a resource that no longer exists
		name := types.NamespacedName{Namespace: "default", Name: "gone"}
		mgr := &mockManager{minecrafts: map[string]struct{}{name.String(): {}}} //nolint:exhaustruct_v5 // test
		r := newReconciler(mgr)

		// When: the resource is reconciled
		_, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: name})

		// Then: the sync is stopped
		Expect(err).NotTo(HaveOccurred())
		Expect(mgr.minecrafts).NotTo(HaveKey(name.String()))
	})

	It("should stop the sync when the Minecraft resource is being deleted", func() {
		// Given: a running sync for a resource with a deletion timestamp
		mc := makeMinecraft("deleting", "default")
		now := metav1.Now()
		mc.DeletionTimestamp = &now
		name := types.NamespacedName{Namespace: mc.Namespace, Name: mc.Name}
		mgr := &mockManager{minecrafts: map[string]struct{}{name.String(): {}}} //nolint:exhaustruct_v5 // test
		r := newReconciler(mgr, mc)

		// When: the resource is reconciled
		_, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: name})

		// Then: the sync is stopped
		Expect(err).NotTo(HaveOccurred())
		Expect(mgr.minecrafts).NotTo(HaveKey(name.String()))
	})
})
