package controller

import (
	"context"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/version"
)

// runMinecraftController registers a hook that runs MinecraftReconciler around each spec of the enclosing container.
// Every caller must use its own namespace, because Ginkgo may run top-level containers in any order.
// It returns the mock MinecraftManager given to the reconciler. The mock is reset before each spec.
func runMinecraftController(namespace string, gatewayConfig GatewayConfig) *mockManager {
	GinkgoHelper()

	mockMinecraftMgr := &mockManager{ //nolint:exhaustruct_v5 // internal struct
		minecrafts: make(map[string]struct{}),
	}

	BeforeEach(func() {
		ctx := context.Background()
		ensureNamespace(ctx, namespace)
		cleanupNamespace(ctx, namespace)

		mgr, err := ctrl.NewManager(k8sCfg, ctrl.Options{
			Scheme:         scheme,
			LeaderElection: false,
			Metrics:        metricsserver.Options{BindAddress: "0"},
			// Ignore objects left in other namespaces by specs that use a different GatewayConfig.
			Cache: cache.Options{
				DefaultNamespaces: map[string]cache.Config{namespace: {}},
			},
			Controller: config.Controller{
				SkipNameValidation: new(true),
			},
		})
		Expect(err).ToNot(HaveOccurred())

		mockMinecraftMgr.reset()

		r := NewMinecraftReconciler(
			mgr.GetClient(),
			ctrl.Log.WithName("controllers"),
			mgr.GetScheme(),
			"ghcr.io/kmdkuk/mcing-init:"+strings.TrimPrefix(version.Version, "v"),
			"ghcr.io/kmdkuk/mcing-agent:"+strings.TrimPrefix(version.Version, "v"),
			mockMinecraftMgr,
			gatewayConfig,
		)
		Expect(r.SetupWithManager(mgr)).To(Succeed())

		mgrCtx, mgrCancel := context.WithCancel(context.Background())
		DeferCleanup(func() {
			mgrCancel()
			time.Sleep(100 * time.Millisecond)
		})
		go func() {
			if err := mgr.Start(mgrCtx); err != nil {
				panic(err)
			}
		}()
		time.Sleep(time.Second)
	})

	return mockMinecraftMgr
}

// ensureNamespace creates the namespace unless an earlier spec has already created it.
func ensureNamespace(ctx context.Context, name string) {
	GinkgoHelper()

	ns := &corev1.Namespace{}
	ns.Name = name
	if err := k8sClient.Create(ctx, ns); !apierrors.IsAlreadyExists(err) {
		Expect(err).NotTo(HaveOccurred())
	}
}

// cleanupNamespace deletes what earlier specs left behind. Envtest has no garbage collector,
// so resources owned by a Minecraft have to be deleted explicitly.
func cleanupNamespace(ctx context.Context, namespace string) {
	GinkgoHelper()

	ms := &mcingv1alpha1.MinecraftList{}
	Expect(k8sClient.List(ctx, ms, client.InNamespace(namespace))).To(Succeed())
	for i := range ms.Items {
		m := &ms.Items[i]
		m.Finalizers = nil
		Expect(k8sClient.Update(ctx, m)).To(Succeed())
	}

	svcs := &corev1.ServiceList{}
	Expect(k8sClient.List(ctx, svcs, client.InNamespace(namespace))).To(Succeed())
	for i := range svcs.Items {
		Expect(k8sClient.Delete(ctx, &svcs.Items[i])).To(Succeed())
	}

	for _, obj := range []client.Object{
		&mcingv1alpha1.Minecraft{},
		&appsv1.StatefulSet{},
		&corev1.ConfigMap{},
		&corev1.Secret{},
		&corev1.Pod{},
	} {
		Expect(k8sClient.DeleteAllOf(ctx, obj, client.InNamespace(namespace))).To(Succeed())
	}
}
