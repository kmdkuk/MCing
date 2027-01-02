package controller

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/kmdkuk/mcing/pkg/constants"
)

// certificateOptions describes a self-signed certificate for tests.
type certificateOptions struct {
	commonName string
	isCA       bool
	usages     []x509.ExtKeyUsage
	unknown    []asn1.ObjectIdentifier
}

func clientCertificateOptions(commonName string) certificateOptions {
	return certificateOptions{
		commonName: commonName,
		isCA:       false,
		usages:     []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		unknown:    nil,
	}
}

func makeCertificate(o certificateOptions) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{ //nolint:exhaustruct_v5 // test certificate
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: o.commonName}, //nolint:exhaustruct_v5 // test certificate
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  o.isCA,
		BasicConstraintsValid: true,
		ExtKeyUsage:           o.usages,
		UnknownExtKeyUsage:    o.unknown,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: der}), nil
}

func TestValidateClientCertificate(t *testing.T) {
	t.Parallel()

	with := func(change func(o *certificateOptions)) certificateOptions {
		o := clientCertificateOptions("sabawner")
		change(&o)
		return o
	}
	tests := []struct {
		name    string
		options certificateOptions
		wantErr bool
	}{
		{name: "client auth", options: clientCertificateOptions("sabawner"), wantErr: false},
		{
			name: "server auth",
			options: with(func(o *certificateOptions) {
				o.usages = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
			}),
			wantErr: true,
		},
		{
			name: "client auth and server auth",
			options: with(func(o *certificateOptions) {
				o.usages = append(o.usages, x509.ExtKeyUsageServerAuth)
			}),
			wantErr: true,
		},
		{
			name:    "no extended key usage",
			options: with(func(o *certificateOptions) { o.usages = nil }),
			wantErr: true,
		},
		{
			name: "unknown extended key usage",
			options: with(func(o *certificateOptions) {
				o.unknown = []asn1.ObjectIdentifier{{1, 2, 3, 4}}
			}),
			wantErr: true,
		},
		{name: "CA", options: with(func(o *certificateOptions) { o.isCA = true }), wantErr: true},
		{name: "no common name", options: clientCertificateOptions(""), wantErr: true},
		{
			name:    "common name of the controller",
			options: clientCertificateOptions(constants.AgentControllerCommonName),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a certificate
			cert, err := makeCertificate(tt.options)
			require.NoError(t, err)

			// When: it is validated
			err = validateClientCertificate(cert)

			// Then: only a certificate of a client is accepted
			assert.Equal(t, tt.wantErr, err != nil, "error: %v", err)
		})
	}

	t.Run("not a certificate", func(t *testing.T) {
		t.Parallel()

		// Given: data without a certificate
		// When: it is validated
		err := validateClientCertificate([]byte("key"))

		// Then: it is rejected
		assert.Error(t, err)
	})
}

func TestMapAgentClientSecret(t *testing.T) {
	t.Parallel()

	r := NewAgentClientReconciler(nil, nil, ctrl.Log, "mcing-system")
	want := []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: "mcing-system", Name: "secret"}}}
	source := map[string]string{constants.LabelAgentClientNamespace: "user-ns"}
	copied := map[string]string{constants.LabelAgentClientCopy: "true"}
	tests := []struct {
		name      string
		namespace string
		labels    map[string]string
		want      []reconcile.Request
	}{
		{name: "issued Secret", namespace: "mcing-system", labels: source, want: want},
		{name: "copy", namespace: "user-ns", labels: copied, want: want},
		{name: "label of an issued Secret in another namespace", namespace: "user-ns", labels: source, want: nil},
		{name: "label of a copy in the controller namespace", namespace: "mcing-system", labels: copied, want: nil},
		{
			name:      "empty namespace label",
			namespace: "mcing-system",
			labels:    map[string]string{constants.LabelAgentClientNamespace: ""},
			want:      nil,
		},
		{name: "no labels", namespace: "user-ns", labels: nil, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a Secret
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: tt.namespace, Name: "secret", Labels: tt.labels},
			}

			// When: it is mapped
			got := r.mapSecret(context.Background(), secret)

			// Then: an issued Secret and its copies map to the issued Secret
			assert.Equal(t, tt.want, got)
		})
	}
}
