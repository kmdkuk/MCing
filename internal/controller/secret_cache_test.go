package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Cache of Secrets", func() {
	const (
		certNS = "secret-cache-system"
		appNS  = "secret-cache-app"
	)
	ctx := context.Background()

	BeforeEach(func() {
		for _, ns := range []string{certNS, appNS} {
			ensureNamespace(ctx, ns)
			Expect(k8sClient.DeleteAllOf(ctx, &corev1.Secret{}, client.InNamespace(ns))).To(Succeed())
		}
	})

	It("should hold only the Secrets of the controller outside its namespace", func() {
		// Given: Secrets with and without the label of the controller
		managed := map[string]string{constants.LabelAppCreatedBy: constants.ControllerName}
		for _, s := range []*corev1.Secret{
			{ObjectMeta: metav1.ObjectMeta{Namespace: certNS, Name: "issued"}},
			{ObjectMeta: metav1.ObjectMeta{Namespace: appNS, Name: "managed", Labels: managed}},
			{ObjectMeta: metav1.ObjectMeta{Namespace: appNS, Name: "unrelated"}},
		} {
			Expect(k8sClient.Create(ctx, s)).To(Succeed())
		}

		// When: a cache with the options of the manager starts
		opts := NewCacheOptions(certNS)
		opts.Scheme = scheme
		c, err := cache.New(k8sCfg, opts)
		Expect(err).NotTo(HaveOccurred())
		cacheCtx, cancel := context.WithCancel(ctx)
		DeferCleanup(cancel)
		go func() {
			defer GinkgoRecover()
			Expect(c.Start(cacheCtx)).To(Succeed())
		}()
		Expect(c.WaitForCacheSync(cacheCtx)).To(BeTrue())

		// Then: the Secret of another application is not in it
		get := func(ns, name string) error {
			return c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &corev1.Secret{})
		}
		Expect(get(certNS, "issued")).To(Succeed())
		Expect(get(appNS, "managed")).To(Succeed())
		Expect(apierrors.IsNotFound(get(appNS, "unrelated"))).To(BeTrue())
	})
})

var _ = Describe("RCON Secret outside the cache", func() {
	const (
		namespace = "test-secret-upgrade"
		certNS    = "test-secret-upgrade-system"
	)
	ctx := context.Background()

	// expectManaged waits until the Secret of key has the label of the controller and an owner, and returns it.
	expectManaged := func(key client.ObjectKey) *corev1.Secret {
		GinkgoHelper()
		secret := &corev1.Secret{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key, secret)).To(Succeed())
			g.Expect(secret.Labels).To(HaveKeyWithValue(constants.LabelAppCreatedBy, constants.ControllerName))
			g.Expect(secret.OwnerReferences).To(HaveLen(1))
		}).Should(Succeed())
		return secret
	}

	runMinecraftControllerWith(
		namespace, certNS, GatewayConfig{}, true, //nolint:exhaustruct_v5 // mc-router disabled
	)

	It("should label an existing Secret and keep its password", func() {
		// Given: a Secret without labels, as earlier versions created it
		mc := makeMinecraft("upgrade", namespace)
		key := client.ObjectKey{Namespace: namespace, Name: mc.RconSecretName()}
		Expect(k8sClient.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: key.Namespace, Name: key.Name},
			Data:       map[string][]byte{constants.RconPasswordSecretKey: []byte("keep-me")},
		})).To(Succeed())

		// When: the Minecraft is reconciled
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: the Secret has the label, and the same password
		secret := expectManaged(key)
		Expect(secret.Data).To(HaveKeyWithValue(constants.RconPasswordSecretKey, []byte("keep-me")))

		// When: someone removes the labels, so that the Secret leaves the cache
		secret.Labels = nil
		Expect(k8sClient.Update(ctx, secret)).To(Succeed())

		// Then: they come back, and the password is still the same
		secret = expectManaged(key)
		Expect(secret.Data).To(HaveKeyWithValue(constants.RconPasswordSecretKey, []byte("keep-me")))

		// When: the Secret is deleted
		Expect(k8sClient.Delete(ctx, secret)).To(Succeed())

		// Then: it is created again
		Expect(expectManaged(key).UID).NotTo(Equal(secret.UID))
	})
})
