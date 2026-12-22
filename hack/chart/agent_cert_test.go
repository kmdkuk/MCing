package chart_test

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"

	"github.com/stretchr/testify/require"
)

func TestAgentCertificates(t *testing.T) {
	t.Parallel()

	// Given: the default values
	// When: the chart is rendered
	objects := mustRender(t)

	// Then: the certificates for mcing-agent are those in config/, except the names
	for _, key := range []string{
		"Certificate/mcing-agent-ca", "Issuer/mcing-agent-ca-issuer", "Certificate/mcing-agent-client-cert",
		"Issuer/mcing-selfsigned-issuer",
	} {
		require.Contains(t, objects, key)
	}
	const agentCerts = "config/certmanager/agent_certificate.yaml"
	wantCA := readConfigSpec(t, agentCerts, "Certificate/agent-ca")
	wantCA["issuerRef"] = map[string]any{"kind": "Issuer", "name": "mcing-selfsigned-issuer"}
	require.Equal(t, wantCA, specOf(t, objects, "Certificate/mcing-agent-ca"))
	require.Equal(t, readConfigSpec(t, agentCerts, "Issuer/agent-ca-issuer"),
		specOf(t, objects, "Issuer/mcing-agent-ca-issuer"))
	wantClient := readConfigSpec(t, agentCerts, "Certificate/agent-client-cert")
	wantClient["issuerRef"] = map[string]any{"kind": "Issuer", "name": "mcing-agent-ca-issuer"}
	require.Equal(t, wantClient, specOf(t, objects, "Certificate/mcing-agent-client-cert"))
}

func TestAgentCertificateNames(t *testing.T) {
	t.Parallel()

	// Given: a full name other than mcing, so that names fixed in the templates would not match
	const fullname = "my-release"

	// When: the chart is rendered
	objects := mustRender(t, "--set", "fullnameOverride="+fullname)

	// Then: the certificates for mcing-agent refer to each other by the names of this release
	ca := specOf(t, objects, "Certificate/"+fullname+"-agent-ca")
	require.Equal(t, fullname+"-agent-ca", ca["secretName"])
	require.Equal(t, map[string]any{"kind": "Issuer", "name": fullname + "-selfsigned-issuer"}, ca["issuerRef"])
	require.Contains(t, objects, "Issuer/"+fullname+"-selfsigned-issuer")
	issuer := specOf(t, objects, "Issuer/"+fullname+"-agent-ca-issuer")
	require.Equal(t, map[string]any{"secretName": fullname + "-agent-ca"}, issuer["ca"])
	client := specOf(t, objects, "Certificate/"+fullname+"-agent-client-cert")
	require.Equal(t, fullname+"-agent-client-cert", client["secretName"])
	require.Equal(t, map[string]any{"kind": "Issuer", "name": fullname + "-agent-ca-issuer"}, client["issuerRef"])

	// Then: the controller mounts the client certificate and uses the CA Issuer of this release
	deploy := decode[appsv1.Deployment](t, objects, "Deployment/"+fullname+"-controller")
	require.Equal(t, fullname+"-agent-client-cert", volumeSecret(t, deploy, "agent-client-cert"))
	require.Contains(t, deploy.Spec.Template.Spec.Containers[0].Args,
		"--agent-issuer-name="+fullname+"-agent-ca-issuer")
}
