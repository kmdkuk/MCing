package controller

import (
	"context"
	"fmt"

	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

func (r *MinecraftReconciler) reconcileAllService(ctx context.Context, mc *mcingv1alpha1.Minecraft) error {
	err := r.reconcileService(ctx, mc, true)
	if err != nil {
		return err
	}
	err = r.reconcileService(ctx, mc, false)
	if err != nil {
		return err
	}
	return nil
}

//nolint:gocognit,funlen // debug logic increases complexity and length
func (r *MinecraftReconciler) reconcileService(ctx context.Context, mc *mcingv1alpha1.Minecraft, headless bool) error {
	logger := r.log.WithName("service")

	svc := &corev1.Service{}
	svc.Namespace = mc.Namespace
	svc.Name = mc.PrefixedName()
	if headless {
		svc.Name = mc.HeadlessServiceName()
	}
	var orig, updated *corev1.ServiceSpec
	result, err := ctrl.CreateOrUpdate(ctx, r.Client, svc, func() error {
		if logger.V(1).Enabled() {
			orig = svc.Spec.DeepCopy()
		}
		labels := labelSet(mc, constants.AppComponentServer)
		sSpec := &corev1.ServiceSpec{}
		tmpl := mc.Spec.ServiceTemplate

		// Handle service configuration based on type and mc-router settings
		switch {
		case !headless && r.gatewayConfig.Enabled:
			// When mc-router is enabled and this is NOT the headless service,
			// force ClusterIP type and add the mc-router annotation
			externalServerName := mc.GetExternalServerName(r.gatewayConfig.DefaultDomain)
			if svc.Annotations == nil {
				svc.Annotations = make(map[string]string)
			}
			svc.Annotations[constants.MCRouterAnnotation] = externalServerName

			// Still allow other annotations, labels, and spec from template
			if tmpl != nil {
				svc.Annotations = config.MergeMap(svc.Annotations, tmpl.Annotations)
				// Ensure mc-router annotation is not overwritten
				svc.Annotations[constants.MCRouterAnnotation] = externalServerName
				svc.Labels = config.MergeMap(svc.Labels, tmpl.Labels)
				// Apply ServiceTemplate.Spec settings (e.g., sessionAffinity, ports)
				if tmpl.Spec != nil {
					tmpl.Spec.DeepCopyInto(sSpec)
				}
			}
			svc.Labels = config.MergeMap(svc.Labels, labels)

			// Force ClusterIP type when mc-router is enabled (overrides template)
			sSpec.Type = corev1.ServiceTypeClusterIP
		case !headless && tmpl != nil:
			svc.Annotations = config.MergeMap(svc.Annotations, tmpl.Annotations)
			svc.Labels = config.MergeMap(svc.Labels, tmpl.Labels)
			svc.Labels = config.MergeMap(svc.Labels, labels)

			if tmpl.Spec != nil {
				tmpl.Spec.DeepCopyInto(sSpec)
			}
		default:
			svc.Labels = config.MergeMap(svc.Labels, labels)
		}

		if headless {
			sSpec.ClusterIP = corev1.ClusterIPNone
			sSpec.ClusterIPs = svc.Spec.ClusterIPs
			sSpec.Type = corev1.ServiceTypeClusterIP
			sSpec.PublishNotReadyAddresses = true
		} else {
			sSpec.ClusterIP = svc.Spec.ClusterIP
			sSpec.ClusterIPs = svc.Spec.ClusterIPs
			// Only set type from existing service if not already set (e.g., by mc-router or template)
			if len(sSpec.Type) == 0 {
				sSpec.Type = svc.Spec.Type
			}
		}
		if len(sSpec.SessionAffinity) == 0 {
			sSpec.SessionAffinity = svc.Spec.SessionAffinity
		}
		if len(sSpec.ExternalTrafficPolicy) == 0 {
			sSpec.ExternalTrafficPolicy = svc.Spec.ExternalTrafficPolicy
		}
		if sSpec.HealthCheckNodePort == 0 {
			sSpec.HealthCheckNodePort = svc.Spec.HealthCheckNodePort
		}
		if sSpec.IPFamilies == nil {
			sSpec.IPFamilies = svc.Spec.IPFamilies
		}
		if sSpec.IPFamilyPolicy == nil {
			sSpec.IPFamilyPolicy = svc.Spec.IPFamilyPolicy
		}
		sSpec.Selector = labels

		var serverNodePort, rconNodePort int32
		if sSpec.Type != corev1.ServiceTypeClusterIP {
			for _, p := range svc.Spec.Ports {
				switch p.Name {
				case constants.ServerPortName:
					serverNodePort = p.NodePort
				case constants.RconPortName:
					rconNodePort = p.NodePort
				}
			}
		}
		sSpec.Ports = append(sSpec.Ports, corev1.ServicePort{
			Name:       constants.ServerPortName,
			Protocol:   corev1.ProtocolTCP,
			Port:       constants.ServerPort,
			TargetPort: intstr.FromString(constants.ServerPortName),
			NodePort:   serverNodePort,
		})

		if headless || sSpec.Type != corev1.ServiceTypeLoadBalancer {
			sSpec.Ports = append(sSpec.Ports, corev1.ServicePort{
				Name:       constants.RconPortName,
				Protocol:   corev1.ProtocolTCP,
				Port:       constants.RconPort,
				TargetPort: intstr.FromString(constants.RconPortName),
				NodePort:   rconNodePort,
			})
		}

		sSpec.DeepCopyInto(&svc.Spec)

		if logger.V(1).Enabled() {
			updated = svc.Spec.DeepCopy()
		}
		return ctrl.SetControllerReference(mc, svc, r.scheme)
	})
	if err != nil {
		return fmt.Errorf("failed to reconcile service: %w", err)
	}
	if result != controllerutil.OperationResultNone {
		logger.Info("reconciled service", "operation", string(result))
		if logger.V(1).Enabled() {
			logger.V(1).Info("diff", "diff", cmp.Diff(orig, updated))
		}
	}

	return nil
}
