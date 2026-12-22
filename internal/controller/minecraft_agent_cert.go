package controller

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

// agentCertRequeueInterval is how long to wait before checking again for a certificate
// that cert-manager has not issued yet. A change of the issued Secret also triggers reconciliation.
const agentCertRequeueInterval = 10 * time.Second

// AgentCertConfig is the configuration of the certificates of mcing-agent.
type AgentCertConfig struct {
	// Namespace is where the Issuer is, and where the controller creates the Certificates.
	Namespace string
	// IssuerName is the name of the cert-manager Issuer that signs the certificates.
	IssuerName string
}

//nolint:gochecknoglobals // constant GroupVersionKind
var certificateGVK = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"}

// agentCertName returns the name of the Certificate and of the Secret that cert-manager issues
// in the namespace of the controller. Namespace names cannot contain dots, so the name is unique.
func agentCertName(mc *mcingv1alpha1.Minecraft) string {
	return "mcing-agent." + mc.Namespace + "." + mc.Name
}

func agentCertLabels(mc *mcingv1alpha1.Minecraft) map[string]string {
	return map[string]string{
		constants.LabelAppName:            constants.AppName,
		constants.LabelAppCreatedBy:       constants.ControllerName,
		constants.LabelMinecraftNamespace: mc.Namespace,
		constants.LabelMinecraftName:      mc.Name,
	}
}

// reconcileAgentCertificate creates the Certificate of mcing-agent in the namespace of the controller,
// and copies the issued Secret to the namespace of the Minecraft.
// It returns false if cert-manager has not issued the certificate yet.
//
// The Issuer is namespaced, so the Certificate has to be in its namespace. This keeps the private key
// of the CA in the namespace of the controller.
func (r *MinecraftReconciler) reconcileAgentCertificate(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
) (bool, error) {
	logger := r.log.WithName("agent-cert")

	labels := agentCertLabels(mc)
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certificateGVK)
	cert.SetNamespace(r.agentCert.Namespace)
	cert.SetName(agentCertName(mc))
	result, err := ctrl.CreateOrUpdate(ctx, r.Client, cert, func() error {
		cert.SetLabels(config.MergeMap(cert.GetLabels(), labels))
		// Set only the fields this controller manages, so that fields defaulted by cert-manager
		// or added by others are kept and an unchanged Certificate is not updated.
		fields := map[string]any{
			"secretName":     agentCertName(mc),
			"secretTemplate": map[string]any{"labels": toAnyMap(labels)},
			"dnsNames":       []any{mc.AgentDNSName()},
			"usages":         []any{"server auth", "digital signature"},
			"privateKey": map[string]any{
				"algorithm":      "ECDSA",
				"size":           int64(256), //nolint:mnd // P-256
				"rotationPolicy": "Always",
			},
			"issuerRef": map[string]any{
				"group": certificateGVK.Group,
				"kind":  "Issuer",
				"name":  r.agentCert.IssuerName,
			},
		}
		return setNestedFields(cert.Object, fields, "spec")
	})
	if err != nil {
		logger.Error(err, "failed to reconcile certificate")
		return false, err
	}
	if result != controllerutil.OperationResultNone {
		logger.Info("reconciled certificate", "operation", string(result))
	}

	issued := &corev1.Secret{}
	err = r.Get(ctx, types.NamespacedName{Namespace: r.agentCert.Namespace, Name: agentCertName(mc)}, issued)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, key := range []string{tlsconfig.CertFileName, tlsconfig.KeyFileName, tlsconfig.CAFileName} {
		if len(issued.Data[key]) == 0 {
			return false, nil
		}
	}

	secret := &corev1.Secret{}
	secret.Namespace = mc.Namespace
	secret.Name = mc.AgentTLSSecretName()
	result, err = ctrl.CreateOrUpdate(ctx, r.Client, secret, func() error {
		secret.Labels = config.MergeMap(secret.Labels, labelSet(mc, constants.AppComponentAgent))
		if secret.Type == "" {
			secret.Type = corev1.SecretTypeTLS
		}
		secret.Data = map[string][]byte{
			tlsconfig.CertFileName: issued.Data[tlsconfig.CertFileName],
			tlsconfig.KeyFileName:  issued.Data[tlsconfig.KeyFileName],
			tlsconfig.CAFileName:   issued.Data[tlsconfig.CAFileName],
		}
		return ctrl.SetControllerReference(mc, secret, r.scheme)
	})
	if err != nil {
		logger.Error(err, "failed to reconcile secret")
		return false, err
	}
	if result != controllerutil.OperationResultNone {
		logger.Info("reconciled secret", "operation", string(result))
	}
	return true, nil
}

// deleteAgentCertificate deletes what reconcileAgentCertificate created in the namespace of the controller.
// Owner references cannot cross namespaces, so the finalizer of the Minecraft does this.
func (r *MinecraftReconciler) deleteAgentCertificate(ctx context.Context, mc *mcingv1alpha1.Minecraft) error {
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certificateGVK)
	cert.SetNamespace(r.agentCert.Namespace)
	cert.SetName(agentCertName(mc))
	// Ignore a missing CRD, so that a Minecraft can be deleted after cert-manager is uninstalled.
	if err := r.Delete(ctx, cert); err != nil && !apierrors.IsNotFound(err) && !meta.IsNoMatchError(err) {
		return err
	}

	// cert-manager keeps the Secret after the Certificate is deleted, unless it is configured otherwise.
	secret := &corev1.Secret{}
	secret.Namespace = r.agentCert.Namespace
	secret.Name = agentCertName(mc)
	if err := r.Delete(ctx, secret); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

// mapIssuedSecret maps a Secret issued for mcing-agent to its Minecraft.
func (r *MinecraftReconciler) mapIssuedSecret(_ context.Context, obj client.Object) []reconcile.Request {
	if obj.GetNamespace() != r.agentCert.Namespace {
		return nil
	}
	labels := obj.GetLabels()
	ns, name := labels[constants.LabelMinecraftNamespace], labels[constants.LabelMinecraftName]
	if ns == "" || name == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: ns, Name: name}}}
}

// setNestedFields sets the leaves of fields under path in obj, and keeps the other fields in the maps on the way.
// A slice is a leaf, and is replaced as a whole.
func setNestedFields(obj map[string]any, fields map[string]any, path ...string) error {
	for k, v := range fields {
		p := append(append([]string{}, path...), k)
		if m, ok := v.(map[string]any); ok {
			if err := setNestedFields(obj, m, p...); err != nil {
				return err
			}
			continue
		}
		if err := unstructured.SetNestedField(obj, v, p...); err != nil {
			return err
		}
	}
	return nil
}

func toAnyMap(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
