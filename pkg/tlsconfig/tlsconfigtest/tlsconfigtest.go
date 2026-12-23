// Package tlsconfigtest issues certificates for tests of mutual TLS.
package tlsconfigtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

// TestCA is a certificate authority for tests. Do not use it outside tests.
type TestCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

// NewTestCA creates a self-signed CA for tests.
func NewTestCA(commonName string) (*TestCA, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{ //nolint:exhaustruct_v5 // test certificate
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: commonName}, //nolint:exhaustruct_v5 // test certificate
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &TestCA{
		cert: cert,
		key:  key,
		pem:  encodePEM("CERTIFICATE", der),
	}, nil
}

// WriteLeaf issues a certificate with dnsNames and usage, and writes it with the key
// and the CA certificate into dir in the layout of a cert-manager Secret.
func (ca *TestCA) WriteLeaf(dir string, serial int64, usage x509.ExtKeyUsage, dnsNames ...string) error {
	return ca.WriteLeafWithCommonName(dir, serial, usage, "test", dnsNames...)
}

// WriteLeafWithCommonName is WriteLeaf with the common name of the certificate.
func (ca *TestCA) WriteLeafWithCommonName(
	dir string,
	serial int64,
	usage x509.ExtKeyUsage,
	commonName string,
	dnsNames ...string,
) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	tmpl := &x509.Certificate{ //nolint:exhaustruct_v5 // test certificate
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: commonName}, //nolint:exhaustruct_v5 // test certificate
		DNSNames:     dnsNames,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{usage},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	files := map[string][]byte{
		tlsconfig.CertFileName: encodePEM("CERTIFICATE", der),
		tlsconfig.KeyFileName:  encodePEM("EC PRIVATE KEY", keyDER),
		tlsconfig.CAFileName:   ca.pem,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func encodePEM(blockType string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: blockType, Headers: nil, Bytes: der})
}
