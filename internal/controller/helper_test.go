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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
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
	return runMinecraftControllerWith(namespace, namespace, gatewayConfig, true)
}

// secretCacheByObject caches Secrets as NewCacheOptions does, but only in namespaces.
func secretCacheByObject(namespaces map[string]cache.Config, certNamespace string) map[client.Object]cache.ByObject {
	secrets := make(map[string]cache.Config, len(namespaces))
	for ns := range namespaces {
		secrets[ns] = cache.Config{LabelSelector: managedSecretSelector()}
	}
	secrets[certNamespace] = cache.Config{}
	return map[client.Object]cache.ByObject{&corev1.Secret{}: {Namespaces: secrets}}
}

// runMinecraftControllerWith is runMinecraftController with the namespace of the controller, certNamespace,
// where the Certificates and the issued Secrets are. It can also leave out the fake issuer,
// to test what happens before cert-manager issues the certificate of mcing-agent.
func runMinecraftControllerWith(
	namespace, certNamespace string,
	gatewayConfig GatewayConfig,
	issue bool,
) *mockManager {
	GinkgoHelper()

	mockMinecraftMgr := &mockManager{ //nolint:exhaustruct_v5 // internal struct
		minecrafts: make(map[string]struct{}),
	}

	BeforeEach(func() {
		ctx := context.Background()
		cacheNamespaces := map[string]cache.Config{namespace: {}}
		ensureNamespace(ctx, namespace)
		cleanupNamespace(ctx, namespace)
		if certNamespace != namespace {
			ensureNamespace(ctx, certNamespace)
			cleanupNamespace(ctx, certNamespace)
			cacheNamespaces[certNamespace] = cache.Config{}
		}
		if gatewayConfig.Enabled {
			ensureNamespace(ctx, gatewayConfig.Namespace)
			cleanupNamespace(ctx, gatewayConfig.Namespace)
			cacheNamespaces[gatewayConfig.Namespace] = cache.Config{}
		}

		mgr, err := ctrl.NewManager(k8sCfg, ctrl.Options{
			Scheme:         scheme,
			LeaderElection: false,
			Metrics:        metricsserver.Options{BindAddress: "0"},
			// Ignore objects left in other namespaces by specs that use a different GatewayConfig.
			Cache: cache.Options{
				DefaultNamespaces: cacheNamespaces,
				ByObject:          secretCacheByObject(cacheNamespaces, certNamespace),
			},
			Controller: config.Controller{
				SkipNameValidation: new(true),
			},
		})
		Expect(err).ToNot(HaveOccurred())

		mockMinecraftMgr.reset()

		r := NewMinecraftReconciler(
			mgr.GetClient(),
			mgr.GetAPIReader(),
			ctrl.Log.WithName("controllers"),
			mgr.GetScheme(),
			"ghcr.io/kmdkuk/mcing-init:"+strings.TrimPrefix(version.Version, "v"),
			"ghcr.io/kmdkuk/mcing-agent:"+strings.TrimPrefix(version.Version, "v"),
			mockMinecraftMgr,
			gatewayConfig,
			AgentCertConfig{Namespace: certNamespace, IssuerName: testIssuerName},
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
		if issue {
			go runFakeIssuer(mgrCtx, certNamespace)
		}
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
		base := m.DeepCopy()
		m.Finalizers = nil
		Expect(k8sClient.Patch(ctx, m, client.MergeFrom(base))).To(Succeed())
	}

	svcs := &corev1.ServiceList{}
	Expect(k8sClient.List(ctx, svcs, client.InNamespace(namespace))).To(Succeed())
	for i := range svcs.Items {
		Expect(k8sClient.Delete(ctx, &svcs.Items[i])).To(Succeed())
	}

	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certificateGVK)
	Expect(k8sClient.DeleteAllOf(ctx, cert, client.InNamespace(namespace))).To(Succeed())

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

const testIssuerName = "mcing-agent-ca-issuer"

// runFakeIssuer stands for cert-manager: it creates the Secret of each Certificate in namespace.
func runFakeIssuer(ctx context.Context, namespace string) {
	defer GinkgoRecover()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		certs := &unstructured.UnstructuredList{}
		certs.SetGroupVersionKind(certificateGVK.GroupVersion().WithKind("CertificateList"))
		if err := k8sClient.List(ctx, certs, client.InNamespace(namespace)); err != nil {
			continue
		}
		for i := range certs.Items {
			issueFakeCertificate(ctx, &certs.Items[i])
		}
	}
}

// issueFakeCertificate creates the Secret of cert with dummy contents, as cert-manager would.
func issueFakeCertificate(ctx context.Context, cert *unstructured.Unstructured) {
	secretName, _, _ := unstructured.NestedString(cert.Object, "spec", "secretName")
	labels, _, _ := unstructured.NestedStringMap(cert.Object, "spec", "secretTemplate", "labels")
	secret := &corev1.Secret{}
	secret.Namespace = cert.GetNamespace()
	secret.Name = secretName
	secret.Labels = labels
	secret.Type = corev1.SecretTypeTLS
	secret.Data = map[string][]byte{
		"tls.crt": []byte("cert of " + secretName),
		"tls.key": []byte("key of " + secretName),
		"ca.crt":  []byte("ca"),
	}
	_ = k8sClient.Create(ctx, secret)
}
