package controller

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"      //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"         //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega/gstruct" //nolint:revive // dot imports for tests
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

func getAgentCertificate(ctx context.Context, namespace, name string) (*unstructured.Unstructured, error) {
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certificateGVK)
	err := k8sClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, cert)
	return cert, err
}

var _ = Describe("Agent certificate", func() {
	// Like in a real cluster, the Certificates are in another namespace than the Minecraft.
	const namespace = "agent-cert"
	const certNamespace = "agent-cert-system"
	runMinecraftControllerWith(
		namespace,
		certNamespace,
		GatewayConfig{}, //nolint:exhaustruct_v5 // mc-router disabled
		true,
	)

	It("should create a Certificate and copy the issued Secret", func() {
		ctx := context.Background()

		// Given: a Minecraft without the finalizer
		mc := makeMinecraft("test", namespace)
		mc.Finalizers = nil

		// When: it is created
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: the Certificate asks the Issuer for the DNS name the controller verifies
		var cert *unstructured.Unstructured
		Eventually(func() error {
			var err error
			cert, err = getAgentCertificate(ctx, certNamespace, agentCertName(mc))
			return err
		}).Should(Succeed())
		Expect(agentCertName(mc)).To(Equal("mcing-agent." + namespace + ".test"))
		Expect(cert.Object["spec"]).To(MatchAllKeys(Keys{
			"secretName": Equal(agentCertName(mc)),
			"dnsNames":   Equal([]any{"mcing-test-0.mcing-test-headless." + namespace + ".svc"}),
			"usages":     Equal([]any{"server auth", "digital signature"}),
			"issuerRef": Equal(map[string]any{
				"group": "cert-manager.io",
				"kind":  "Issuer",
				"name":  testIssuerName,
			}),
			"privateKey": HaveKeyWithValue("rotationPolicy", "Always"),
			"secretTemplate": HaveKeyWithValue("labels", SatisfyAll(
				HaveKeyWithValue(constants.LabelMinecraftNamespace, namespace),
				HaveKeyWithValue(constants.LabelMinecraftName, "test"),
			)),
		}))

		// Then: the issued Secret is copied next to the Minecraft and owned by it
		copied := &corev1.Secret{}
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: mc.AgentTLSSecretName()}, copied)
		}).Should(Succeed())
		Expect(copied.Type).To(Equal(corev1.SecretTypeTLS))
		Expect(copied.Data).To(Equal(map[string][]byte{
			"tls.crt": []byte("cert of " + agentCertName(mc)),
			"tls.key": []byte("key of " + agentCertName(mc)),
			"ca.crt":  []byte("ca"),
		}))
		Expect(copied.OwnerReferences).To(ConsistOf(MatchFields(IgnoreExtras, Fields{
			"Kind": Equal("Minecraft"),
			"Name": Equal("test"),
		})))

		// Then: the finalizer is added, to delete the Certificate later
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
			g.Expect(mc.Finalizers).To(ContainElement(constants.Finalizer))
		}).Should(Succeed())
	})

	It("should copy a renewed certificate", func() {
		ctx := context.Background()

		// Given: a Minecraft whose certificate has been copied
		mc := makeMinecraft("test", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		copied := &corev1.Secret{}
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: mc.AgentTLSSecretName()}, copied)
		}).Should(Succeed())

		// When: cert-manager renews the certificate
		issued := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: certNamespace, Name: agentCertName(mc)}, issued)).
			To(Succeed())
		base := issued.DeepCopy()
		issued.Data["tls.crt"] = []byte("renewed")
		Expect(k8sClient.Patch(ctx, issued, client.MergeFrom(base))).To(Succeed())

		// Then: the copy is updated
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(copied), copied)).To(Succeed())
			g.Expect(copied.Data["tls.crt"]).To(Equal([]byte("renewed")))
		}).Should(Succeed())
	})

	It("should keep the fields of the Certificate it does not manage", func() {
		ctx := context.Background()

		// Given: a Certificate with a field set by someone else, such as a default of cert-manager
		mc := makeMinecraft("test", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		var cert *unstructured.Unstructured
		Eventually(func() error {
			var err error
			cert, err = getAgentCertificate(ctx, certNamespace, agentCertName(mc))
			return err
		}).Should(Succeed())
		certBase := cert.DeepCopy()
		Expect(unstructured.SetNestedField(cert.Object, "2160h", "spec", "duration")).To(Succeed())
		Expect(unstructured.SetNestedField(cert.Object, "PKCS1", "spec", "privateKey", "encoding")).To(Succeed())
		Expect(k8sClient.Patch(ctx, cert, client.MergeFrom(certBase))).To(Succeed())

		// When: the Minecraft is reconciled again, triggered by a renewal of the issued Secret
		issued := &corev1.Secret{}
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: certNamespace, Name: agentCertName(mc)}, issued)
		}).Should(Succeed())
		base := issued.DeepCopy()
		issued.Data["tls.crt"] = []byte("renewed")
		Expect(k8sClient.Patch(ctx, issued, client.MergeFrom(base))).To(Succeed())
		Eventually(func(g Gomega) {
			copied := &corev1.Secret{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: mc.AgentTLSSecretName()},
				copied)).To(Succeed())
			g.Expect(copied.Data["tls.crt"]).To(Equal([]byte("renewed")))
		}).Should(Succeed())

		// Then: the fields are kept next to the managed ones
		cert, err := getAgentCertificate(ctx, certNamespace, agentCertName(mc))
		Expect(err).NotTo(HaveOccurred())
		Expect(cert.Object["spec"]).To(SatisfyAll(
			HaveKeyWithValue("duration", "2160h"),
			HaveKeyWithValue("privateKey", SatisfyAll(
				HaveKeyWithValue("encoding", "PKCS1"),
				HaveKeyWithValue("rotationPolicy", "Always"),
			)),
			HaveKeyWithValue("dnsNames", Equal([]any{mc.AgentDNSName()})),
		))
	})

	It("should delete the Certificate and the issued Secret with the Minecraft", func() {
		ctx := context.Background()

		// Given: a Minecraft whose certificate has been issued
		mc := makeMinecraft("test", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: mc.AgentTLSSecretName()},
				&corev1.Secret{})
		}).Should(Succeed())

		// When: the Minecraft is deleted
		Expect(k8sClient.Delete(ctx, mc)).To(Succeed())

		// Then: the Certificate, the issued Secret and the Minecraft are gone
		Eventually(func(g Gomega) {
			_, err := getAgentCertificate(ctx, certNamespace, agentCertName(mc))
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue())
			err = k8sClient.Get(ctx, types.NamespacedName{Namespace: certNamespace, Name: agentCertName(mc)},
				&corev1.Secret{})
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue())
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}).Should(Succeed())
	})
})

var _ = Describe("Agent certificate before it is issued", func() {
	const namespace = "agent-cert-wait"
	const certNamespace = "agent-cert-wait-system"
	runMinecraftControllerWith(
		namespace,
		certNamespace,
		GatewayConfig{}, //nolint:exhaustruct_v5 // mc-router disabled
		false,
	)

	It("should create the StatefulSet only after the certificate is issued", func() {
		ctx := context.Background()

		// Given: cert-manager has not issued the certificate of a new Minecraft
		mc := makeMinecraft("test", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		var cert *unstructured.Unstructured
		Eventually(func() error {
			var err error
			cert, err = getAgentCertificate(ctx, certNamespace, agentCertName(mc))
			return err
		}).Should(Succeed())

		// Then: no StatefulSet is created, so that the Pod never starts without the certificate
		sts := &appsv1.StatefulSet{}
		stsKey := types.NamespacedName{Namespace: namespace, Name: mc.PrefixedName()}
		Consistently(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, stsKey, sts))
		}, "2s").Should(BeTrue())

		// When: the certificate is issued
		issueFakeCertificate(ctx, cert)

		// Then: the StatefulSet is created
		Eventually(func() error {
			return k8sClient.Get(ctx, stsKey, sts)
		}).Should(Succeed())
	})
})

var _ = Describe("Conditions before the agent certificate is issued", func() {
	const namespace = "agent-cert-status"
	const certNamespace = "agent-cert-status-system"
	runMinecraftControllerWith(
		namespace,
		certNamespace,
		GatewayConfig{}, //nolint:exhaustruct_v5 // mc-router disabled
		false,
	)

	// conditions returns the status and reason of each condition of mc, keyed by type.
	conditions := func(ctx context.Context, mc *mcingv1alpha1.Minecraft) func() (map[string]string, error) {
		return func() (map[string]string, error) {
			got := &mcingv1alpha1.Minecraft{}
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got); err != nil {
				return nil, err
			}
			conds := map[string]string{}
			for _, c := range got.Status.Conditions {
				if c.ObservedGeneration != got.Generation {
					return nil, fmt.Errorf("observedGeneration of %s is %d, want %d",
						c.Type, c.ObservedGeneration, got.Generation)
				}
				conds[c.Type] = string(c.Status) + "/" + c.Reason
			}
			return conds, nil
		}
	}

	It("should report that the Pod of a new server does not exist", func() {
		ctx := context.Background()

		// Given: a new Minecraft whose certificate is not issued
		mc := makeMinecraft("test", namespace)

		// When: it is created
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: it is not ready because there is no Pod
		Eventually(conditions(ctx, mc)).Should(HaveKeyWithValue(
			mcingv1alpha1.ConditionReady, "False/"+mcingv1alpha1.ReadyReasonPodNotFound))
	})

	It("should report that a suspended server is suspended", func() {
		ctx := context.Background()

		// Given: a suspended Minecraft whose certificate is not issued
		mc := makeMinecraft("test", namespace)
		mc.Spec.Suspend = true

		// When: it is created
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: both conditions tell that it is suspended
		Eventually(conditions(ctx, mc)).Should(SatisfyAll(
			HaveKeyWithValue(mcingv1alpha1.ConditionReady, "False/"+mcingv1alpha1.ReadyReasonSuspended),
			HaveKeyWithValue(mcingv1alpha1.ConditionSuspended, "True/"+mcingv1alpha1.SuspendedReasonManual),
		))
	})
})
