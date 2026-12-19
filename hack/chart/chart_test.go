package chart_test

import (
	"strings"
	"testing"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/yaml"

	"github.com/stretchr/testify/require"
)

func TestDefaultValues(t *testing.T) {
	t.Parallel()

	// Given: the default values
	// When: the chart is rendered
	objects := mustRender(t)

	// Then: the CRD is the one in config/ and is kept on uninstall
	crd := decode[apiextensionsv1.CustomResourceDefinition](t, objects,
		"CustomResourceDefinition/minecrafts.mcing.kmdkuk.com")
	wantCRD := readConfig[apiextensionsv1.CustomResourceDefinition](t,
		"config/crd/bases/mcing.kmdkuk.com_minecrafts.yaml", "CustomResourceDefinition")
	require.Equal(t, wantCRD.Spec, crd.Spec)
	require.Equal(t, "keep", crd.Annotations["helm.sh/resource-policy"])

	// Then: the RBAC rules are those in config/
	role := decode[rbacv1.ClusterRole](t, objects, "ClusterRole/mcing-manager-role")
	require.Equal(t, readConfig[rbacv1.ClusterRole](t, "config/rbac/role.yaml", "ClusterRole").Rules, role.Rules)
	leRole := decode[rbacv1.Role](t, objects, "Role/mcing-leader-election-role")
	require.Equal(t,
		readConfig[rbacv1.Role](t, "config/rbac/leader_election_role.yaml", "Role").Rules, leRole.Rules)
	binding := decode[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding/mcing-manager-rolebinding")
	require.Equal(t, []rbacv1.Subject{{Kind: "ServiceAccount", Name: "mcing", Namespace: namespace}}, binding.Subjects)
	decode[corev1.ServiceAccount](t, objects, "ServiceAccount/mcing")
	require.NotContains(t, objects, "ClusterRole/mcing-mc-router-role")

	// Then: the webhooks are those in config/, call the Service of the chart, and get the CA from cert-manager
	wantMutating := readConfig[admissionregistrationv1.MutatingWebhookConfiguration](t,
		"config/webhook/manifests.yaml", "MutatingWebhookConfiguration")
	mutating := decode[admissionregistrationv1.MutatingWebhookConfiguration](t, objects,
		"MutatingWebhookConfiguration/mcing-mutating-webhook-configuration")
	require.Len(t, mutating.Webhooks, len(wantMutating.Webhooks))
	for i, w := range mutating.Webhooks {
		require.Equal(t, wantMutating.Webhooks[i].Rules, w.Rules)
		require.Equal(t, wantMutating.Webhooks[i].ClientConfig.Service.Path, w.ClientConfig.Service.Path)
		require.Equal(t, "mcing-webhook-service", w.ClientConfig.Service.Name)
		require.Equal(t, namespace, w.ClientConfig.Service.Namespace)
		require.Empty(t, w.ClientConfig.CABundle)
	}
	require.Equal(t, namespace+"/mcing-serving-cert", mutating.Annotations["cert-manager.io/inject-ca-from"])
	wantValidating := readConfig[admissionregistrationv1.ValidatingWebhookConfiguration](t,
		"config/webhook/manifests.yaml", "ValidatingWebhookConfiguration")
	validating := decode[admissionregistrationv1.ValidatingWebhookConfiguration](t, objects,
		"ValidatingWebhookConfiguration/mcing-validating-webhook-configuration")
	require.Len(t, validating.Webhooks, len(wantValidating.Webhooks))
	for i, w := range validating.Webhooks {
		require.Equal(t, wantValidating.Webhooks[i].Rules, w.Rules)
		require.Equal(t, "mcing-webhook-service", w.ClientConfig.Service.Name)
	}
	require.Equal(t, namespace+"/mcing-serving-cert", validating.Annotations["cert-manager.io/inject-ca-from"])
	require.Contains(t, objects, "Certificate/mcing-serving-cert")
	require.Contains(t, objects, "Issuer/mcing-selfsigned-issuer")

	// Then: the controller runs the image of the appVersion with the default flags
	deploy := decode[appsv1.Deployment](t, objects, "Deployment/mcing-controller")
	container := deploy.Spec.Template.Spec.Containers[0]
	require.Equal(t, "ghcr.io/kmdkuk/mcing-controller:"+chartYAML(t).AppVersion, container.Image)
	require.Equal(t, []string{
		"--leader-elect",
		"--health-probe-bind-address=:8081",
		"--metrics-bind-address=:8080",
		"--check-interval=1m",
		"--webhook-cert-path=/tmp/k8s-webhook-server/serving-certs",
	}, container.Args)
	require.Equal(t, "mcing-webhook-server-cert", deploy.Spec.Template.Spec.Volumes[0].Secret.SecretName)

	// Then: the webhook Service selects the controller Pods
	svc := decode[corev1.Service](t, objects, "Service/mcing-webhook-service")
	require.Equal(t, deploy.Spec.Selector.MatchLabels, svc.Spec.Selector)
}

func TestMCRouter(t *testing.T) {
	t.Parallel()

	// Given: mc-router is enabled with another namespace and service account
	// When: the chart is rendered
	objects := mustRender(t,
		"--set", "mcRouter.enabled=true",
		"--set", "mcRouter.defaultDomain=mc.example.com",
		"--set", "mcRouter.namespace=gateway",
		"--set", "mcRouter.serviceAccount=router",
		"--set", "mcRouter.serviceType=NodePort",
		"--set", "controller.initImage=example.com/init:1",
		"--set", "controller.extraArgs[0]=--zap-log-level=debug",
	)

	// Then: the flags are passed to the controller
	args := managerArgs(t, objects)
	for _, want := range []string{
		"--enable-mc-router",
		"--mc-router-default-domain=mc.example.com",
		"--mc-router-namespace=gateway",
		"--mc-router-service-account=router",
		"--mc-router-service-type=NodePort",
		"--mc-router-image=itzg/mc-router:latest",
		"--mc-router-reconcile-interval=3m",
		"--init-image-name=example.com/init:1",
		"--zap-log-level=debug",
	} {
		require.Contains(t, args, want)
	}

	// Then: the service account of mc-router gets the rules in config/
	role := decode[rbacv1.ClusterRole](t, objects, "ClusterRole/mcing-mc-router-role")
	require.Equal(t,
		readConfig[rbacv1.ClusterRole](t, "config/rbac/mc_router_role.yaml", "ClusterRole").Rules, role.Rules)
	binding := decode[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding/mcing-mc-router-rolebinding")
	require.Equal(t, []rbacv1.Subject{{Kind: "ServiceAccount", Name: "router", Namespace: "gateway"}}, binding.Subjects)
}

func TestWithoutCertManager(t *testing.T) {
	t.Parallel()

	// Given: cert-manager and the CRD are disabled, and the certificate is given
	// When: the chart is rendered
	objects := mustRender(t,
		"--set", "crds.enabled=false",
		"--set", "webhook.certManager.enabled=false",
		"--set", "webhook.secretName=my-cert",
		"--set", "webhook.caBundle=Y2EK",
	)

	// Then: no cert-manager resources and no CRD are rendered
	require.NotContains(t, objects, "Certificate/mcing-serving-cert")
	require.NotContains(t, objects, "Issuer/mcing-selfsigned-issuer")
	require.NotContains(t, objects, "CustomResourceDefinition/minecrafts.mcing.kmdkuk.com")

	// Then: the webhooks have the CA bundle and the controller mounts the Secret
	mutating := decode[admissionregistrationv1.MutatingWebhookConfiguration](t, objects,
		"MutatingWebhookConfiguration/mcing-mutating-webhook-configuration")
	require.NotContains(t, mutating.Annotations, "cert-manager.io/inject-ca-from")
	for _, w := range mutating.Webhooks {
		require.Equal(t, []byte("ca\n"), w.ClientConfig.CABundle)
	}
	deploy := decode[appsv1.Deployment](t, objects, "Deployment/mcing-controller")
	require.Equal(t, "my-cert", deploy.Spec.Template.Spec.Volumes[0].Secret.SecretName)
}

func TestIssuerRef(t *testing.T) {
	t.Parallel()

	// Given: an existing issuer
	// When: the chart is rendered
	objects := mustRender(t,
		"--set", "webhook.certManager.issuerRef.kind=ClusterIssuer",
		"--set", "webhook.certManager.issuerRef.name=my-issuer",
	)

	// Then: the certificate uses it, and no Issuer is created
	require.NotContains(t, objects, "Issuer/mcing-selfsigned-issuer")
	cert := map[string]any{}
	require.NoError(t, yaml.Unmarshal(objects["Certificate/mcing-serving-cert"], &cert))
	spec, ok := cert["spec"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, map[string]any{"kind": "ClusterIssuer", "name": "my-issuer"}, spec["issuerRef"])
}

func TestInvalidValues(t *testing.T) {
	t.Parallel()

	for name, args := range map[string][]string{
		"unknown service type of mc-router": {"--set", "mcRouter.serviceType=ClusterIP"},
		"port out of range":                 {"--set", "controller.healthProbePort=70000"},
		"port is not a number":              {"--set-string", "controller.healthProbePort=8081"},
		"flag is not a boolean":             {"--set-string", "controller.leaderElect=yes"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Given: an invalid value
			// When: the chart is rendered
			_, err := render(t, args...)

			// Then: the values schema rejects it
			require.Error(t, err)
		})
	}
}

func TestLongName(t *testing.T) {
	t.Parallel()

	// Given: a full name of 63 characters, the longest one
	fullname := strings.Repeat("a", 63)

	// When: the chart is rendered
	objects := mustRender(t, "--set", "fullnameOverride="+fullname)

	// Then: the name of the webhook Service fits in 63 characters, and the webhooks call it
	name := strings.Repeat("a", 47) + "-webhook-service"
	require.Len(t, name, 63)
	decode[corev1.Service](t, objects, "Service/"+name)
	mutating := decode[admissionregistrationv1.MutatingWebhookConfiguration](t, objects,
		"MutatingWebhookConfiguration/"+fullname+"-mutating-webhook-configuration")
	for _, w := range mutating.Webhooks {
		require.Equal(t, name, w.ClientConfig.Service.Name)
	}
}
