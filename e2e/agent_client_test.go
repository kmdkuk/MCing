package e2e

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

//go:embed testdata/agent-client-certificate.yaml.tmpl
var agentClientCertificateTmpl string

// writeSecretFiles waits for the Secret, and writes its files into a new directory, as a volume of it has.
func writeSecretFiles(namespace, name string) string {
	var secret corev1.Secret
	EventuallyWithOffset(1, func() error {
		stdout, stderr, err := kubectl("get", "secret", name, "-n", namespace, "-o", "json")
		if err != nil {
			return fmt.Errorf("stderr: %s, err: %w", stderr, err)
		}
		return json.Unmarshal(stdout, &secret)
	}).Should(Succeed())

	dir := GinkgoT().TempDir()
	for _, key := range []string{tlsconfig.CertFileName, tlsconfig.KeyFileName, tlsconfig.CAFileName} {
		ExpectWithOffset(1, secret.Data[key]).NotTo(BeEmpty(), key)
		ExpectWithOffset(1, os.WriteFile(filepath.Join(dir, key), secret.Data[key], 0o600)).To(Succeed())
	}
	return dir
}

// newAgentClient connects to address with the certificate in certDir.
func newAgentClient(address, certDir, serverName string) proto.AgentClient {
	source, err := tlsconfig.NewSource(certDir)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	config, err := source.ClientConfig(serverName)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(credentials.NewTLS(config)))
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	DeferCleanup(conn.Close)
	return proto.NewAgentClient(conn)
}

// verifyClientCertificate verifies the certificate in certDir in the same way as mcing-agent verifies its clients.
func verifyClientCertificate(certDir string) error {
	pair, err := tls.LoadX509KeyPair(
		filepath.Join(certDir, tlsconfig.CertFileName), filepath.Join(certDir, tlsconfig.KeyFileName))
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	ca, err := os.ReadFile(filepath.Join(certDir, tlsconfig.CAFileName))
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	roots := x509.NewCertPool()
	ExpectWithOffset(1, roots.AppendCertsFromPEM(ca)).To(BeTrue())
	_, err = pair.Leaf.Verify(x509.VerifyOptions{ //nolint:exhaustruct_v5 // defaults are fine
		Roots:     roots,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	})
	return err
}

func testAgentClient() {
	It("should let a registered client call only the RPCs for clients", func() {
		const (
			serverNS = "default"
			server   = "agent-client"
			clientNS = "agent-client-e2e"
			client   = "e2e-agent-client"
		)

		By("Registering a client")
		createNamespace(clientNS)
		certificate := renderTemplate(agentClientCertificateTmpl, map[string]any{
			"Name":            client,
			"Namespace":       controllerNS,
			"ClientNamespace": clientNS,
		})
		kubectlSafeWithInput(certificate, "apply", "-f", "-")

		By("Creating a Minecraft server")
		manifest := renderTemplate(minecraftTmpl, map[string]any{
			"Name":      server,
			"Namespace": serverNS,
			"AutoPause": false,
		})
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet(serverNS, "mcing-"+server, 1)

		By("Waiting for the certificate to be copied to the namespace of the client")
		clientDir := writeSecretFiles(clientNS, client)

		By("Forwarding the port of mcing-agent")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		portForward, localPort, err := PortForwardCmd(
			ctx, serverNS, "pod/mcing-"+server+"-0", int(constants.AgentPort))
		Expect(err).NotTo(HaveOccurred())
		Expect(portForward.Start()).To(Succeed())
		defer func() {
			cancel()
			_ = portForward.Wait()
		}()
		address := net.JoinHostPort("localhost", strconv.Itoa(localPort))

		mc := &mcingv1alpha1.Minecraft{}
		mc.Name = server
		mc.Namespace = serverNS

		By("Calling the RPCs with the copied certificate")
		agentClient := newAgentClient(address, clientDir, mc.AgentDNSName())
		Eventually(func() error {
			callCtx, callCancel := context.WithTimeout(ctx, 10*time.Second)
			defer callCancel()
			_, sayErr := agentClient.Say(callCtx, &proto.SayRequest{Message: "hello"})
			return sayErr
		}).Should(Succeed())
		_, err = agentClient.Stop(ctx, &proto.StopRequest{})
		Expect(status.Code(err)).To(Equal(codes.PermissionDenied), "error: %v", err)

		By("Checking that the certificate of the agent cannot be used as a client")
		agentDir := writeSecretFiles(serverNS, mc.AgentTLSSecretName())
		Expect(verifyClientCertificate(clientDir)).To(Succeed())
		var invalid x509.CertificateInvalidError
		err = verifyClientCertificate(agentDir)
		Expect(errors.As(err, &invalid)).To(BeTrue(), "error: %v", err)
		Expect(invalid.Reason).To(Equal(x509.IncompatibleUsage))
		// The rejected connection can end the port-forward, so this has to be the last call.
		_, err = newAgentClient(address, agentDir, mc.AgentDNSName()).
			Say(ctx, &proto.SayRequest{Message: "hello"})
		Expect(status.Code(err)).To(Equal(codes.Unavailable), "error: %v", err)

		// Cleanup (skip on failure)
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
		kubectlSafeWithInput(certificate, "delete", "-f", "-")
		kubectlSafe("delete", "secret", client, "-n", controllerNS)
		kubectlSafe("delete", "namespace", clientNS)
	})
}
