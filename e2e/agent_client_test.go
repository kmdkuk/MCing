package e2e

import (
	"context"
	_ "embed"
	"encoding/json"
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

		By("Calling an RPC with the certificate of the agent")
		agentDir := writeSecretFiles(serverNS, mc.AgentTLSSecretName())
		_, err = newAgentClient(address, agentDir, mc.AgentDNSName()).
			Say(ctx, &proto.SayRequest{Message: "hello"})
		Expect(status.Code(err)).To(Equal(codes.Unavailable), "error: %v", err)
		// The forwarded port still works, so it is the certificate that was rejected.
		_, err = agentClient.Say(ctx, &proto.SayRequest{Message: "hello"})
		Expect(err).NotTo(HaveOccurred())

		// Cleanup (skip on failure)
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
		kubectlSafeWithInput(certificate, "delete", "-f", "-")
		kubectlSafe("delete", "secret", client, "-n", controllerNS)
		kubectlSafe("delete", "namespace", clientNS)
	})
}
