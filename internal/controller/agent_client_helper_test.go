package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kmdkuk/mcing/pkg/constants"
)

// makeIssuedSecret returns the Secret that cert-manager would issue for a client in target.
func makeIssuedSecret(namespace, name, target string, options certificateOptions) *corev1.Secret {
	GinkgoHelper()
	cert, err := makeCertificate(options)
	Expect(err).NotTo(HaveOccurred())
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: namespace,
			Name:      name,
			Labels:    map[string]string{constants.LabelAgentClientNamespace: target},
		},
		Type: corev1.SecretTypeTLS,
		Data: map[string][]byte{"tls.crt": cert, "tls.key": []byte("key"), "ca.crt": []byte("ca")},
	}
}

func getSecret(ctx context.Context, namespace, name string) (*corev1.Secret, error) {
	s := &corev1.Secret{}
	err := k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, s)
	return s, err
}

// expectCopy waits until the copy in namespace has the data of source.
func expectCopy(ctx context.Context, namespace string, source *corev1.Secret) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		s, err := getSecret(ctx, namespace, source.Name)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(s.Type).To(Equal(corev1.SecretTypeTLS))
		g.Expect(s.Data).To(Equal(source.Data))
		g.Expect(s.Labels).To(HaveKeyWithValue(constants.LabelAgentClientCopy, "true"))
		g.Expect(s.Labels).To(HaveKeyWithValue(constants.LabelAppCreatedBy, constants.ControllerName))
		g.Expect(s.Labels).NotTo(HaveKey(constants.LabelAgentClientNamespace))
	}).Should(Succeed())
}

// expectNoSecret waits until there is no copy of source in namespace.
func expectNoSecret(ctx context.Context, namespace string, source *corev1.Secret) {
	GinkgoHelper()
	Eventually(func() bool {
		_, err := getSecret(ctx, namespace, source.Name)
		return apierrors.IsNotFound(err)
	}).Should(BeTrue())
}
