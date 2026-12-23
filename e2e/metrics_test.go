package e2e

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
)

const (
	metricsServiceName = "mcing-controller-manager-metrics-service"
	metricsPort        = 8443
)

// metricsToken creates a ServiceAccount and returns a token of it.
// Each caller needs its own ServiceAccount, because the controller caches denials.
func metricsToken(name string) string {
	// An interrupted run can leave it behind.
	kubectlSafe("delete", "serviceaccount", name, "-n", "default", "--ignore-not-found")
	kubectlSafe("create", "serviceaccount", name, "-n", "default")
	DeferCleanup(func() {
		kubectlSafe("delete", "serviceaccount", name, "-n", "default", "--ignore-not-found")
	})
	return strings.TrimSpace(string(kubectlSafe("create", "token", name, "-n", "default")))
}

// newTLSClient returns a client that trusts only roots, and expects the certificate of serverName.
func newTLSClient(roots *x509.CertPool, serverName string) *http.Client {
	tlsConfig := new(tls.Config)
	tlsConfig.MinVersion = tls.VersionTLS12
	tlsConfig.RootCAs = roots
	tlsConfig.ServerName = serverName

	transport := new(http.Transport)
	transport.TLSClientConfig = tlsConfig

	client := new(http.Client)
	client.Timeout = 10 * time.Second
	client.Transport = transport
	return client
}

// getMetrics requests /metrics with the token, and returns the status code and the body.
func getMetrics(client *http.Client, url, token string) (int, string, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, "", err
	}
	return res.StatusCode, string(body), nil
}

func testMetrics() {
	It("should serve /metrics over HTTPS only to authorized readers", func() {
		// Given: the CA of the certificate, a ServiceAccount without permissions, and one that is a reader
		encoded := kubectlSafe("get", "secret", "metrics-server-cert", "-n", controllerNS,
			"-o", `jsonpath={.data.ca\.crt}`)
		ca, err := base64.StdEncoding.DecodeString(string(encoded))
		Expect(err).NotTo(HaveOccurred())
		roots := x509.NewCertPool()
		Expect(roots.AppendCertsFromPEM(ca)).To(BeTrue())

		denied := metricsToken("metrics-denied")
		allowed := metricsToken("metrics-allowed")
		const binding = "e2e-metrics-reader"
		kubectlSafe("delete", "clusterrolebinding", binding, "--ignore-not-found")
		kubectlSafe("create", "clusterrolebinding", binding,
			"--clusterrole=mcing-metrics-reader", "--serviceaccount=default:metrics-allowed")
		DeferCleanup(func() {
			kubectlSafe("delete", "clusterrolebinding", binding, "--ignore-not-found")
		})

		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)
		portForwardCmd, localPort, err := PortForwardCmd(ctx, controllerNS, "svc/"+metricsServiceName, metricsPort)
		Expect(err).NotTo(HaveOccurred())
		portForwardCmd.Stdout = GinkgoWriter
		portForwardCmd.Stderr = GinkgoWriter
		Expect(portForwardCmd.Start()).To(Succeed())
		DeferCleanup(func() {
			cancel()
			_ = portForwardCmd.Wait()
		})

		client := newTLSClient(roots, metricsServiceName+"."+controllerNS+".svc")
		url := fmt.Sprintf("https://127.0.0.1:%d/metrics", localPort)

		// When: /metrics is requested without a token
		// Then: it is unauthorized
		Eventually(func(g Gomega) {
			status, _, getErr := getMetrics(client, url, "")
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(status).To(Equal(http.StatusUnauthorized))
		}).Should(Succeed())

		// When: the ServiceAccount without permissions requests it
		// Then: it is forbidden
		Eventually(func(g Gomega) {
			status, body, getErr := getMetrics(client, url, denied)
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(status).To(Equal(http.StatusForbidden), body)
		}).Should(Succeed())

		// When: the reader requests it
		// Then: it gets the metrics, once the new binding is in effect and a cached denial has expired
		Eventually(func(g Gomega) {
			status, body, getErr := getMetrics(client, url, allowed)
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(status).To(Equal(http.StatusOK), body)
			g.Expect(body).To(ContainSubstring("controller_runtime_"))
		}).Should(Succeed())
	})
}
