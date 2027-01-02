package controller

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

// agentClientRequeueInterval is how long to wait before trying again to make a copy that
// a change of no watched Secret would trigger.
const agentClientRequeueInterval = time.Minute

// errNotOurCopy means that a Secret which the controller did not create is in the place of a copy.
var errNotOurCopy = errors.New("the Secret is not a copy of a client certificate")

// AgentClientReconciler copies the client certificates of mcing-agent to the namespaces of the clients.
//
// A client is registered by a Certificate in the namespace of the controller, whose issued Secret
// has the label constants.LabelAgentClientNamespace.
type AgentClientReconciler struct {
	client.Client

	log           logr.Logger
	certNamespace string
}

// NewAgentClientReconciler returns a new AgentClientReconciler.
// apiReader reads the Secrets that are not in the cache of client. See NewCacheOptions.
// certNamespace is the namespace where the Certificates and the issued Secrets are.
func NewAgentClientReconciler(
	client client.Client,
	apiReader client.Reader,
	log logr.Logger,
	certNamespace string,
) *AgentClientReconciler {
	return &AgentClientReconciler{
		Client:        &secretClient{Client: client, live: apiReader},
		log:           log.WithName("AgentClient"),
		certNamespace: certNamespace,
	}
}

// Reconcile makes the copies of the issued Secret req, which is in the namespace of the controller.
func (r *AgentClientReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := r.log.WithValues("secret", req.Name)

	source := &corev1.Secret{}
	target := ""
	err := r.Get(ctx, req.NamespacedName, source)
	switch {
	case apierrors.IsNotFound(err):
	case err != nil:
		return ctrl.Result{}, err
	case source.DeletionTimestamp.IsZero():
		target = source.Labels[constants.LabelAgentClientNamespace]
	}

	// The issued Secret itself serves a client in the namespace of the controller.
	if target == r.certNamespace {
		target = ""
	}
	if target != "" {
		if errs := validation.IsDNS1123Label(target); len(errs) > 0 {
			log.Error(errors.New(strings.Join(errs, ", ")), "invalid namespace of the client", "namespace", target)
			target = ""
		}
	}
	if target != "" {
		for _, key := range []string{tlsconfig.CertFileName, tlsconfig.KeyFileName, tlsconfig.CAFileName} {
			if len(source.Data[key]) == 0 {
				// cert-manager is still issuing. The change of the Secret triggers this again.
				return ctrl.Result{}, nil
			}
		}
		if err := validateClientCertificate(source.Data[tlsconfig.CertFileName]); err != nil {
			log.Error(err, "not a certificate of a client, so it is not copied")
			target = ""
		}
	}

	if err := r.deleteCopies(ctx, req.Name, target); err != nil {
		return ctrl.Result{}, err
	}
	if target == "" {
		return ctrl.Result{}, nil
	}
	return r.reconcileCopy(ctx, source, target)
}

// deleteCopies deletes the copies called name, except the one in the namespace target.
func (r *AgentClientReconciler) deleteCopies(ctx context.Context, name, target string) error {
	copies := &corev1.SecretList{}
	if err := r.List(ctx, copies, client.MatchingLabels{constants.LabelAgentClientCopy: "true"}); err != nil {
		return err
	}
	for i := range copies.Items {
		s := &copies.Items[i]
		if s.Name != name || s.Namespace == target || s.Namespace == r.certNamespace || !isAgentClientCopy(s) {
			continue
		}
		if err := r.Delete(ctx, s); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return err
		}
		r.log.Info("deleted a copy of a client certificate", "namespace", s.Namespace, "secret", s.Name)
	}
	return nil
}

// isAgentClientCopy returns whether secret is a copy that the controller created, so that it may change or delete it.
func isAgentClientCopy(secret *corev1.Secret) bool {
	return secret.Labels[constants.LabelAgentClientCopy] == "true" && secret.Type == corev1.SecretTypeTLS
}

// reconcileCopy creates or updates the copy of source in the namespace target.
func (r *AgentClientReconciler) reconcileCopy(
	ctx context.Context,
	source *corev1.Secret,
	target string,
) (ctrl.Result, error) {
	log := r.log.WithValues("namespace", target, "secret", source.Name)

	secret := &corev1.Secret{}
	secret.Namespace = target
	secret.Name = source.Name
	result, err := ctrl.CreateOrUpdate(ctx, r.Client, secret, func() error {
		// Never overwrite a Secret of someone else.
		if secret.ResourceVersion != "" && !isAgentClientCopy(secret) {
			return errNotOurCopy
		}
		secret.Labels = config.MergeMap(secret.Labels, map[string]string{
			constants.LabelAppName:         constants.AppName,
			constants.LabelAppCreatedBy:    constants.ControllerName,
			constants.LabelAgentClientCopy: "true",
		})
		secret.Type = corev1.SecretTypeTLS
		secret.Data = map[string][]byte{
			tlsconfig.CertFileName: source.Data[tlsconfig.CertFileName],
			tlsconfig.KeyFileName:  source.Data[tlsconfig.KeyFileName],
			tlsconfig.CAFileName:   source.Data[tlsconfig.CAFileName],
		}
		return nil
	})
	switch {
	case errors.Is(err, errNotOurCopy):
		log.Error(err, "cannot copy the client certificate")
		return ctrl.Result{RequeueAfter: agentClientRequeueInterval}, nil
	case apierrors.IsNotFound(err):
		log.Info("cannot copy the client certificate, because the namespace does not exist")
		return ctrl.Result{RequeueAfter: agentClientRequeueInterval}, nil
	case err != nil:
		return ctrl.Result{}, err
	}
	if result != controllerutil.OperationResultNone {
		log.Info("reconciled a copy of a client certificate", "operation", string(result))
	}
	return ctrl.Result{}, nil
}

// validateClientCertificate checks that pemData is a certificate that only a client of mcing-agent can use.
// A CA, or the certificate of an agent or of the controller, must not leave the namespace of the controller.
func validateClientCertificate(pemData []byte) error {
	var block *pem.Block
	for rest := pemData; ; {
		block, rest = pem.Decode(rest)
		if block == nil {
			return errors.New("no PEM block of a certificate")
		}
		if block.Type == "CERTIFICATE" {
			break
		}
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse the certificate: %w", err)
	}
	if cert.IsCA {
		return errors.New("the certificate is a CA")
	}
	// A certificate without extended key usages is valid for any use, so it could impersonate an agent.
	if !slices.Equal(cert.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}) ||
		len(cert.UnknownExtKeyUsage) > 0 {
		return errors.New("the only extended key usage of the certificate must be client auth")
	}
	switch cert.Subject.CommonName {
	case "":
		return errors.New("the certificate has no common name")
	case constants.AgentControllerCommonName:
		return fmt.Errorf("the common name %q is of the controller", constants.AgentControllerCommonName)
	}
	return nil
}

// mapSecret maps an issued Secret of a client, or a copy of it, to the name of the issued Secret.
func (r *AgentClientReconciler) mapSecret(_ context.Context, obj client.Object) []reconcile.Request {
	labels := obj.GetLabels()
	if obj.GetNamespace() == r.certNamespace {
		if labels[constants.LabelAgentClientNamespace] == "" {
			return nil
		}
	} else if labels[constants.LabelAgentClientCopy] != "true" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: r.certNamespace, Name: obj.GetName()}}}
}

// SetupWithManager sets up the controller with the Manager.
func (r *AgentClientReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		Named("agent-client").
		// EnqueueRequestsFromMapFunc maps the old and the new object, so removing a label is seen.
		Watches(&corev1.Secret{}, handler.EnqueueRequestsFromMapFunc(r.mapSecret)).
		Complete(r)
}
