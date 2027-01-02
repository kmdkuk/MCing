package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/rand"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

const rconPasswordLength = 24

func (r *MinecraftReconciler) reconcileRconSecret(ctx context.Context, mc *mcingv1alpha1.Minecraft) error {
	logger := r.log.WithName("rcon-secret")
	if mc.Spec.RconPasswordSecretName != nil {
		return nil
	}
	// default
	secretName := mc.RconSecretName()
	secret := &corev1.Secret{}
	secret.Namespace = mc.Namespace
	secret.Name = secretName
	result, err := ctrl.CreateOrUpdate(ctx, r.Client, secret, func() error {
		secret.Labels = config.MergeMap(secret.Labels, labelSet(mc, constants.AppComponentServer))
		if secret.Data == nil {
			secret.Data = make(map[string][]byte)
		}
		if _, ok := secret.Data[constants.RconPasswordSecretKey]; !ok {
			secret.Data[constants.RconPasswordSecretKey] = []byte(rand.String(rconPasswordLength))
		}
		return ctrl.SetControllerReference(mc, secret, r.scheme)
	})
	if err != nil {
		return err
	}
	if result != controllerutil.OperationResultNone {
		logger.Info("reconciled rcon secret", "operation", string(result))
	}
	return nil
}
