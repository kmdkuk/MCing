package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

// serverAddress returns the address that players connect to, or nil if there is none yet.
func (r *MinecraftReconciler) serverAddress(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
) (*mcingv1alpha1.ServerAddress, error) {
	key := types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()}
	if r.gatewayConfig.Enabled {
		key = r.gatewayServiceKey()
	}
	svc := &corev1.Service{}
	if err := r.Get(ctx, key, svc); err != nil {
		// The Service may not be in the cache yet, or GatewayReconciler may not have created it.
		// Its creation triggers another reconcile.
		return nil, client.IgnoreNotFound(err)
	}
	if r.gatewayConfig.Enabled {
		return mcRouterAddress(mc.GetExternalServerName(r.gatewayConfig.DefaultDomain), svc), nil
	}
	return serviceAddress(svc), nil
}

// mcRouterAddress returns the address of the server that mc-router serves as host.
// svc is the Service of mc-router, which all servers share.
func mcRouterAddress(host string, svc *corev1.Service) *mcingv1alpha1.ServerAddress {
	port := servicePort(svc, constants.MCRouterPortName)
	if port == 0 {
		return nil
	}
	return &mcingv1alpha1.ServerAddress{Type: mcingv1alpha1.AddressTypeMCRouter, Host: host, Port: port}
}

// serviceAddress returns the address of the server that is exposed by its own Service.
func serviceAddress(svc *corev1.Service) *mcingv1alpha1.ServerAddress {
	port := servicePort(svc, constants.ServerPortName)
	if port == 0 {
		return nil
	}
	switch svc.Spec.Type {
	case corev1.ServiceTypeLoadBalancer:
		for _, ingress := range svc.Status.LoadBalancer.Ingress {
			host := ingress.Hostname
			if host == "" {
				host = ingress.IP
			}
			if host != "" {
				return &mcingv1alpha1.ServerAddress{
					Type: mcingv1alpha1.AddressTypeLoadBalancer, Host: host, Port: port,
				}
			}
		}
		return nil
	case corev1.ServiceTypeNodePort:
		// Which address of the nodes players can reach is not known here, so leave the host out.
		return &mcingv1alpha1.ServerAddress{Type: mcingv1alpha1.AddressTypeNodePort, Host: "", Port: port}
	case corev1.ServiceTypeClusterIP, corev1.ServiceTypeExternalName:
		return nil
	default:
		return nil
	}
}

// servicePort returns the port of svc that is open to the outside of the cluster:
// the node port if the type is NodePort, and the port of the Service otherwise.
// It returns 0 if there is no port with the name, or the node port is not assigned yet.
func servicePort(svc *corev1.Service, name string) int32 {
	for _, p := range svc.Spec.Ports {
		if p.Name != name {
			continue
		}
		if svc.Spec.Type == corev1.ServiceTypeNodePort {
			return p.NodePort
		}
		return p.Port
	}
	return 0
}

func (r *MinecraftReconciler) gatewayServiceKey() types.NamespacedName {
	return types.NamespacedName{Namespace: r.gatewayConfig.Namespace, Name: constants.MCRouterAppName}
}

// gatewayPortChanged passes only events of the Service of mc-router that can change the port in the addresses,
// because each event it passes reconciles every Minecraft.
func (r *MinecraftReconciler) gatewayPortChanged() predicate.Predicate {
	isGateway := predicate.NewPredicateFuncs(func(obj client.Object) bool {
		return client.ObjectKeyFromObject(obj) == r.gatewayServiceKey()
	})
	return predicate.And(isGateway, predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldSvc, ok := e.ObjectOld.(*corev1.Service)
			if !ok {
				return true
			}
			newSvc, ok := e.ObjectNew.(*corev1.Service)
			if !ok {
				return true
			}
			return servicePort(oldSvc, constants.MCRouterPortName) != servicePort(newSvc, constants.MCRouterPortName)
		},
	})
}

// mapAllMinecrafts maps the Service of mc-router to every Minecraft, because the address of each has its port.
func (r *MinecraftReconciler) mapAllMinecrafts(ctx context.Context, _ client.Object) []reconcile.Request {
	mcs := &mcingv1alpha1.MinecraftList{}
	if err := r.List(ctx, mcs); err != nil {
		r.log.Error(err, "failed to list Minecraft for the Service of mc-router")
		return nil
	}
	reqs := make([]reconcile.Request, 0, len(mcs.Items))
	for i := range mcs.Items {
		reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&mcs.Items[i])})
	}
	return reqs
}
