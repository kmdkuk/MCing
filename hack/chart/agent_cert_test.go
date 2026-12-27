package chart_test

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	rbacv1 "k8s.io/api/rbac/v1"

	"github.com/stretchr/testify/require"

	"github.com/kmdkuk/mcing/pkg/constants"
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

func TestAgentClientCertificates(t *testing.T) {
	t.Parallel()

	// Given: two registered clients
	// When: the chart is rendered
	objects := mustRender(t,
		"--set", "agentClients[0].name=sabawner,agentClients[0].namespace=default",
		"--set", "agentClients[1].name=cert,agentClients[1].namespace=bots")

	// Then: each client has a client certificate whose Secret names its namespace
	for name, clientNamespace := range map[string]string{"sabawner": "default", "cert": "bots"} {
		certName := "mcing-client-" + name
		require.Equal(t, map[string]any{
			"commonName": name,
			"usages":     []any{"client auth", "digital signature"},
			"secretName": certName,
			"secretTemplate": map[string]any{
				"labels": map[string]any{constants.LabelAgentClientNamespace: clientNamespace},
			},
			"privateKey": map[string]any{"algorithm": "ECDSA", "size": float64(256), "rotationPolicy": "Always"},
			"issuerRef":  map[string]any{"kind": "Issuer", "name": "mcing-agent-ca-issuer"},
		}, specOf(t, objects, "Certificate/"+certName))
	}
}

func TestNoAgentClientCertificatesByDefault(t *testing.T) {
	t.Parallel()

	// Given: the default values
	// When: the chart is rendered
	objects := mustRender(t)

	// Then: no client is registered
	for _, key := range keys(objects) {
		require.NotContains(t, key, "Certificate/mcing-client-")
	}
}

func TestInvalidAgentClients(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		values string
		want   string
	}{
		{
			name:   "invalid name",
			values: `[{"name":"Saba_wner","namespace":"default"}]`,
			want:   "agentClients",
		},
		{
			name:   "name of the controller",
			values: `[{"name":"mcing-controller","namespace":"default"}]`,
			want:   "agentClients",
		},
		{
			name:   "duplicate names",
			values: `[{"name":"sabawner","namespace":"default"},{"name":"sabawner","namespace":"bots"}]`,
			want:   "more than one client is named",
		},
		{
			name:   "missing namespace",
			values: `[{"name":"sabawner"}]`,
			want:   "namespace",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: invalid clients
			// When: the chart is rendered
			_, err := render(t, "--set-json", "agentClients="+tt.values)

			// Then: it fails
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestControllerCommonName(t *testing.T) {
	t.Parallel()

	// Given: the default values
	// When: the chart is rendered
	client := specOf(t, mustRender(t), "Certificate/mcing-agent-client-cert")

	// Then: the certificate of the controller has the common name that mcing-agent allows everything
	require.Equal(t, constants.AgentControllerCommonName, client["commonName"])
}

func TestAgentCertRole(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		args           []string
		fullname       string
		serviceAccount string
	}{
		{name: "default values", fullname: "mcing", serviceAccount: "mcing"},
		{
			name:           "own names",
			args:           []string{"--set", "fullnameOverride=other", "--set", "serviceAccount.name=own-sa"},
			fullname:       "other",
			serviceAccount: "own-sa",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: the values of the case
			// When: the chart is rendered
			objects := mustRender(t, tt.args...)

			// Then: the ClusterRole does not allow Certificates in the whole cluster
			clusterRole := decode[rbacv1.ClusterRole](t, objects, "ClusterRole/"+tt.fullname+"-manager-role")
			for _, rule := range clusterRole.Rules {
				require.NotContains(t, rule.APIGroups, "cert-manager.io")
			}

			// Then: a Role with the rules in config/ allows them in the namespace of the controller
			role := decode[rbacv1.Role](t, objects, "Role/"+tt.fullname+"-agent-cert-role")
			require.Equal(t, readConfig[rbacv1.Role](t, "config/rbac/role.yaml", "Role").Rules, role.Rules)
			require.Equal(t, namespace, role.Namespace)
			binding := decode[rbacv1.RoleBinding](t, objects, "RoleBinding/"+tt.fullname+"-agent-cert-rolebinding")
			require.Equal(t, namespace, binding.Namespace)
			require.Equal(t,
				rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: role.Name}, binding.RoleRef)
			require.Equal(t,
				[]rbacv1.Subject{{Kind: "ServiceAccount", Name: tt.serviceAccount, Namespace: namespace}},
				binding.Subjects)
		})
	}
}
