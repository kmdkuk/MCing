package controller

import (
	"context"
	"crypto/x509"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("AgentClientReconciler", func() {
	const (
		certNS  = "agent-client-system"
		clientA = "agent-client-a"
		clientB = "agent-client-b"
		name    = "client"
	)
	ctx := context.Background()

	BeforeEach(func() {
		cacheNamespaces := map[string]cache.Config{}
		for _, ns := range []string{certNS, clientA, clientB} {
			ensureNamespace(ctx, ns)
			Expect(k8sClient.DeleteAllOf(ctx, &corev1.Secret{}, client.InNamespace(ns))).To(Succeed())
			cacheNamespaces[ns] = cache.Config{}
		}

		mgr, err := ctrl.NewManager(k8sCfg, ctrl.Options{
			Scheme:         scheme,
			LeaderElection: false,
			Metrics:        metricsserver.Options{BindAddress: "0"},
			Cache:          cache.Options{ByObject: secretCacheByObject(cacheNamespaces, certNS)},
			Controller:     config.Controller{SkipNameValidation: new(true)},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(
			NewAgentClientReconciler(mgr.GetClient(), mgr.GetAPIReader(), ctrl.Log, certNS).SetupWithManager(mgr),
		).To(Succeed())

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
	})

	// createSource creates the issued Secret of a client in clientA.
	createSource := func() *corev1.Secret {
		GinkgoHelper()
		source := makeIssuedSecret(certNS, name, clientA, clientCertificateOptions("sabawner"))
		Expect(k8sClient.Create(ctx, source)).To(Succeed())
		return source
	}

	It("should copy the issued Secret and follow a renewal", func() {
		// Given: an issued Secret of a client
		// When: it is created
		source := createSource()

		// Then: it is copied to the namespace of the client
		expectCopy(ctx, clientA, source)

		// When: cert-manager renews it
		renewed := makeIssuedSecret(certNS, name, clientA, clientCertificateOptions("sabawner"))
		source.Data = renewed.Data
		Expect(k8sClient.Update(ctx, source)).To(Succeed())

		// Then: the copy follows
		expectCopy(ctx, clientA, source)
	})

	It("should move the copy when the label changes", func() {
		// Given: a copy
		source := createSource()
		expectCopy(ctx, clientA, source)

		// When: the client namespace changes
		source.Labels[constants.LabelAgentClientNamespace] = clientB
		Expect(k8sClient.Update(ctx, source)).To(Succeed())

		// Then: the copy moves
		expectCopy(ctx, clientB, source)
		expectNoSecret(ctx, clientA, source)

		// When: it changes back
		source.Labels[constants.LabelAgentClientNamespace] = clientA
		Expect(k8sClient.Update(ctx, source)).To(Succeed())

		// Then: the copy moves back
		expectCopy(ctx, clientA, source)
		expectNoSecret(ctx, clientB, source)
	})

	It("should delete the copy when the issued Secret is removed", func() {
		// Given: a copy
		source := createSource()
		expectCopy(ctx, clientA, source)

		// When: the issued Secret is deleted
		Expect(k8sClient.Delete(ctx, source)).To(Succeed())

		// Then: the copy is deleted
		expectNoSecret(ctx, clientA, source)
	})

	It("should delete the copy when the label is removed", func() {
		// Given: a copy
		source := createSource()
		expectCopy(ctx, clientA, source)

		// When: the label is removed
		delete(source.Labels, constants.LabelAgentClientNamespace)
		Expect(k8sClient.Update(ctx, source)).To(Succeed())

		// Then: the copy is deleted
		expectNoSecret(ctx, clientA, source)
	})

	It("should label a copy again after it left the cache", func() {
		// Given: a copy
		source := createSource()
		expectCopy(ctx, clientA, source)

		// When: the label that the cache selects is removed
		s, err := getSecret(ctx, clientA, name)
		Expect(err).NotTo(HaveOccurred())
		delete(s.Labels, constants.LabelAppCreatedBy)
		Expect(k8sClient.Update(ctx, s)).To(Succeed())

		// Then: the controller finds the copy in the API server and adds the label
		Eventually(func(g Gomega) {
			s, err := getSecret(ctx, clientA, name)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(s.Labels).To(HaveKeyWithValue(constants.LabelAppCreatedBy, constants.ControllerName))
		}).Should(Succeed())
	})

	It("should restore a deleted or changed copy", func() {
		// Given: a copy
		source := createSource()
		expectCopy(ctx, clientA, source)

		// When: the copy is deleted
		s, err := getSecret(ctx, clientA, name)
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Delete(ctx, s)).To(Succeed())

		// Then: it is restored
		expectCopy(ctx, clientA, source)

		// When: the data of the copy is changed
		s, err = getSecret(ctx, clientA, name)
		Expect(err).NotTo(HaveOccurred())
		s.Data["tls.key"] = []byte("changed")
		s.Data["extra"] = []byte("added")
		Expect(k8sClient.Update(ctx, s)).To(Succeed())

		// Then: it is restored
		expectCopy(ctx, clientA, source)
	})

	DescribeTable("should not overwrite or delete a Secret that is not a copy",
		func(labels map[string]string) {
			// Given: a Secret with the name of the copy
			other := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: clientA, Name: name, Labels: labels},
				Type:       corev1.SecretTypeOpaque,
				Data:       map[string][]byte{"password": []byte("secret")},
			}
			Expect(k8sClient.Create(ctx, other)).To(Succeed())

			// When: the certificate of a client is issued
			source := createSource()

			// Then: the Secret is left as it is
			expectUnchanged := func() {
				GinkgoHelper()
				Consistently(func(g Gomega) {
					s, err := getSecret(ctx, clientA, name)
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(s.Data).To(Equal(other.Data))
					g.Expect(s.ResourceVersion).To(Equal(other.ResourceVersion))
				}).WithTimeout(2 * time.Second).Should(Succeed())
			}
			expectUnchanged()

			// When: the issued Secret is deleted
			Expect(k8sClient.Delete(ctx, source)).To(Succeed())

			// Then: the Secret is still left as it is
			expectUnchanged()
		},
		Entry("an unrelated Secret", nil),
		Entry("a Secret with the copy label and another type",
			map[string]string{constants.LabelAgentClientCopy: "true"}),
	)

	DescribeTable("should not copy a certificate that is not of a client",
		func(options certificateOptions) {
			// Given: an issued Secret with such a certificate, and then one of a client
			invalid := makeIssuedSecret(certNS, "invalid", clientA, options)
			Expect(k8sClient.Create(ctx, invalid)).To(Succeed())
			valid := createSource()

			// When: the later one has been copied, so the earlier one has been reconciled
			expectCopy(ctx, clientA, valid)

			// Then: the invalid one is not copied
			_, err := getSecret(ctx, clientA, "invalid")
			Expect(apierrors.IsNotFound(err)).To(BeTrue(), "error: %v", err)

			// When: the certificate of the client is replaced by such a certificate
			valid.Data = invalid.Data
			Expect(k8sClient.Update(ctx, valid)).To(Succeed())

			// Then: its copy is deleted
			expectNoSecret(ctx, clientA, valid)
		},
		Entry("server auth", certificateOptions{
			commonName: "sabawner", isCA: false,
			usages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, unknown: nil,
		}),
		Entry("no extended key usage", certificateOptions{
			commonName: "sabawner", isCA: false, usages: nil, unknown: nil,
		}),
		Entry("CA", certificateOptions{
			commonName: "sabawner", isCA: true,
			usages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, unknown: nil,
		}),
		Entry("common name of the controller", clientCertificateOptions(constants.AgentControllerCommonName)),
	)

	It("should not copy to the namespace of the controller", func() {
		// Given: a client in the namespace of the controller, and then one in another namespace
		own := makeIssuedSecret(certNS, "own", certNS, clientCertificateOptions("own"))
		Expect(k8sClient.Create(ctx, own)).To(Succeed())
		source := createSource()

		// When: the later one has been copied
		expectCopy(ctx, clientA, source)

		// Then: the issued Secret of the former is left as it is
		s, err := getSecret(ctx, certNS, "own")
		Expect(err).NotTo(HaveOccurred())
		Expect(s.ResourceVersion).To(Equal(own.ResourceVersion))
		Expect(s.Labels).NotTo(HaveKey(constants.LabelAgentClientCopy))
	})
})

var _ = Describe("AgentClientReconciler without the namespace of the client", func() {
	It("should copy after the namespace is created", func() {
		const (
			certNS = "agent-client-late-system"
			target = "agent-client-late"
			name   = "late-client"
		)
		ctx := context.Background()

		// Given: a client whose namespace does not exist
		ensureNamespace(ctx, certNS)
		source := makeIssuedSecret(certNS, name, target, clientCertificateOptions("sabawner"))
		Expect(k8sClient.Create(ctx, source)).To(Succeed())
		r := NewAgentClientReconciler(k8sClient, k8sClient, ctrl.Log, certNS)
		req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: certNS, Name: name}}

		// When: it is reconciled
		result, err := r.Reconcile(ctx, req)

		// Then: it is tried again later
		Expect(err).NotTo(HaveOccurred())
		Expect(result.RequeueAfter).To(Equal(agentClientRequeueInterval))

		// When: it is reconciled after the namespace is created
		ensureNamespace(ctx, target)
		result, err = r.Reconcile(ctx, req)

		// Then: it is copied
		Expect(err).NotTo(HaveOccurred())
		Expect(result.RequeueAfter).To(BeZero())
		expectCopy(ctx, target, source)
	})
})
