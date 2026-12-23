package chart_test

import (
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/stretchr/testify/require"
)

const (
	metricsService     = "mcing-metrics-service"
	metricsCertificate = "Certificate/mcing-metrics-server-cert"
	serviceMonitor     = "ServiceMonitor/mcing-metrics-monitor"
)

type certificate struct {
	Spec struct {
		DNSNames   []string `json:"dnsNames"`
		Usages     []string `json:"usages"`
		SecretName string   `json:"secretName"`
		IssuerRef  struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"issuerRef"`
		PrivateKey map[string]any `json:"privateKey"`
	} `json:"spec"`
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	Metadata   map[string]any `json:"metadata"`
}

type monitor struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name      string            `json:"name"`
		Namespace string            `json:"namespace"`
		Labels    map[string]string `json:"labels"`
	} `json:"metadata"`
	Spec struct {
		Endpoints []struct {
			Path            string `json:"path"`
			Port            string `json:"port"`
			Scheme          string `json:"scheme"`
			Interval        string `json:"interval"`
			BearerTokenFile string `json:"bearerTokenFile"`
			HonorLabels     bool   `json:"honorLabels"`
			TLSConfig       struct {
				ServerName string `json:"serverName"`
				CA         struct {
					Secret corev1.SecretKeySelector `json:"secret"`
				} `json:"ca"`
			} `json:"tlsConfig"`
		} `json:"endpoints"`
		Selector struct {
			MatchLabels map[string]string `json:"matchLabels"`
		} `json:"selector"`
	} `json:"spec"`
}

// containerPort returns the port of the manager container with the name.
func containerPort(deploy *appsv1.Deployment, name string) int32 {
	for _, p := range deploy.Spec.Template.Spec.Containers[0].Ports {
		if p.Name == name {
			return p.ContainerPort
		}
	}
	return 0
}

func TestMetrics(t *testing.T) {
	t.Parallel()

	// Given: the default values
	// When: the chart is rendered
	objects := mustRender(t)
	deploy := decode[appsv1.Deployment](t, objects, "Deployment/mcing-controller")

	// Then: the Service reaches the metrics port of the controller Pods
	svc := decode[corev1.Service](t, objects, "Service/"+metricsService)
	require.Equal(t, deploy.Spec.Selector.MatchLabels, svc.Spec.Selector)
	require.Len(t, svc.Spec.Ports, 1)
	require.Equal(t, "https", svc.Spec.Ports[0].Name)
	require.Equal(t, int32(8443), svc.Spec.Ports[0].Port)
	require.Equal(t, intstr.FromString("https"), svc.Spec.Ports[0].TargetPort)
	require.Equal(t, int32(8443), containerPort(deploy, "https"))

	// Then: the certificate is for the Service, is the same as in config/, and cannot call mcing-agent
	cert := decode[certificate](t, objects, metricsCertificate)
	require.Equal(t, []string{
		metricsService + "." + namespace + ".svc",
		metricsService + "." + namespace + ".svc.cluster.local",
	}, cert.Spec.DNSNames)
	require.NotContains(t, cert.Spec.Usages, "client auth")
	want := readConfig[certificate](t, "config/certmanager/metrics_certificate.yaml", "Certificate")
	require.Equal(t, want.Spec.Usages, cert.Spec.Usages)
	require.Equal(t, want.Spec.PrivateKey, cert.Spec.PrivateKey)
	require.Equal(t, "mcing-agent-ca-issuer", cert.Spec.IssuerRef.Name)
	require.Equal(t, cert.Spec.SecretName, volumeSecret(t, deploy, "metrics-certs"))
	require.Contains(t, deploy.Spec.Template.Spec.Containers[0].VolumeMounts, corev1.VolumeMount{
		Name: "metrics-certs", MountPath: "/tmp/k8s-metrics-server/metrics-certs", ReadOnly: true,
	})

	// Then: the RBAC rules are those in config/
	authRole := decode[rbacv1.ClusterRole](t, objects, "ClusterRole/mcing-metrics-auth-role")
	require.Equal(t,
		readConfig[rbacv1.ClusterRole](t, "config/rbac/metrics_auth_role.yaml", "ClusterRole").Rules,
		authRole.Rules)
	reader := decode[rbacv1.ClusterRole](t, objects, "ClusterRole/mcing-metrics-reader")
	require.Equal(t,
		readConfig[rbacv1.ClusterRole](t, "config/rbac/metrics_reader_role.yaml", "ClusterRole").Rules,
		reader.Rules)
	binding := decode[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding/mcing-metrics-auth-rolebinding")
	require.Equal(t, authRole.Name, binding.RoleRef.Name)
	require.Equal(t, []rbacv1.Subject{{Kind: "ServiceAccount", Name: "mcing", Namespace: namespace}}, binding.Subjects)

	// Then: there is no ServiceMonitor, which needs the CRD of the Prometheus Operator
	require.NotContains(t, objects, serviceMonitor)
}

func TestServiceMonitor(t *testing.T) {
	t.Parallel()

	// Given: the ServiceMonitor is enabled
	// When: the chart is rendered
	objects := mustRender(t,
		"--set", "metrics.serviceMonitor.enabled=true",
		"--set", "metrics.serviceMonitor.labels.release=prometheus",
	)

	// Then: it reads the port of the metrics Service, and verifies the certificate
	sm := decode[monitor](t, objects, serviceMonitor)
	require.Equal(t, "prometheus", sm.Metadata.Labels["release"])
	require.Len(t, sm.Spec.Endpoints, 1)
	endpoint := sm.Spec.Endpoints[0]
	require.Equal(t, "https", endpoint.Scheme)
	require.Empty(t, endpoint.Interval)
	require.True(t, endpoint.HonorLabels)
	svc := decode[corev1.Service](t, objects, "Service/"+metricsService)
	require.Equal(t, svc.Spec.Ports[0].Name, endpoint.Port)
	cert := decode[certificate](t, objects, metricsCertificate)
	require.Contains(t, cert.Spec.DNSNames, endpoint.TLSConfig.ServerName)
	require.Equal(t, cert.Spec.SecretName, endpoint.TLSConfig.CA.Secret.Name)
	require.Equal(t, "ca.crt", endpoint.TLSConfig.CA.Secret.Key)

	// Then: it selects the metrics Service, and not the webhook Service
	selector := labels.SelectorFromSet(sm.Spec.Selector.MatchLabels)
	require.True(t, selector.Matches(labels.Set(svc.Labels)))
	webhook := decode[corev1.Service](t, objects, "Service/mcing-webhook-service")
	require.False(t, selector.Matches(labels.Set(webhook.Labels)))

	// When: an interval is set
	objects = mustRender(t,
		"--set", "metrics.serviceMonitor.enabled=true",
		"--set", "metrics.serviceMonitor.interval=30s",
	)

	// Then: the ServiceMonitor uses it
	require.Equal(t, "30s", decode[monitor](t, objects, serviceMonitor).Spec.Endpoints[0].Interval)
}

func TestMetricsDisabled(t *testing.T) {
	t.Parallel()

	// Given: the metrics endpoint is disabled
	args := []string{"--set-string", "controller.metricsBindAddress=0"}

	// When: the chart is rendered
	objects := mustRender(t, args...)

	// Then: nothing of the metrics endpoint is rendered
	for key := range objects {
		require.NotContains(t, key, "metrics")
	}
	deploy := decode[appsv1.Deployment](t, objects, "Deployment/mcing-controller")
	container := deploy.Spec.Template.Spec.Containers[0]
	require.Contains(t, container.Args, "--metrics-bind-address=0")
	for _, arg := range container.Args {
		require.NotContains(t, arg, "--metrics-cert")
	}
	require.Zero(t, containerPort(deploy, "https"))
	for _, v := range deploy.Spec.Template.Spec.Volumes {
		require.NotEqual(t, "metrics-certs", v.Name)
	}
	for _, m := range container.VolumeMounts {
		require.NotEqual(t, "metrics-certs", m.Name)
	}

	// When: the ServiceMonitor is enabled too
	_, err := render(t, append(args, "--set", "metrics.serviceMonitor.enabled=true")...)

	// Then: the chart fails with the reason
	require.ErrorContains(t, err, "needs the metrics endpoint")
}

func TestMetricsPort(t *testing.T) {
	t.Parallel()

	// Given: an address with colons in the host
	// When: the chart is rendered
	objects := mustRender(t, "--set-string", `controller.metricsBindAddress=[::]:9443`)

	// Then: the container port is the one after the last colon
	deploy := decode[appsv1.Deployment](t, objects, "Deployment/mcing-controller")
	require.Equal(t, int32(9443), containerPort(deploy, "https"))
}

func TestMetricsLongName(t *testing.T) {
	t.Parallel()

	// Given: a full name of 63 characters, the longest one
	// When: the chart is rendered
	objects := mustRender(t, "--set", "fullnameOverride="+strings.Repeat("a", 63))

	// Then: the name of the metrics Service fits in 63 characters
	name := strings.Repeat("a", 47) + "-metrics-service"
	require.Len(t, name, 63)
	decode[corev1.Service](t, objects, "Service/"+name)
}
