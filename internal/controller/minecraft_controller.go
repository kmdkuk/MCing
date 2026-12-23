package controller

import (
	"context"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/internal/minecraft"
	"github.com/kmdkuk/mcing/pkg/constants"
)

// MinecraftReconciler reconciles a Minecraft object.
type MinecraftReconciler struct {
	client.Client

	log              logr.Logger
	scheme           *runtime.Scheme
	initImageName    string
	agentImageName   string
	minecraftManager minecraft.MinecraftManager
	gatewayConfig    GatewayConfig
	agentCert        AgentCertConfig
}

// NewMinecraftReconciler returns a new MinecraftReconciler.
func NewMinecraftReconciler(
	client client.Client,
	log logr.Logger,
	scheme *runtime.Scheme,
	initImageName, agentImageName string,
	minecraftManager minecraft.MinecraftManager,
	gatewayConfig GatewayConfig,
	agentCert AgentCertConfig,
) *MinecraftReconciler {
	l := log.WithName("Minecraft")
	return &MinecraftReconciler{
		Client:           client,
		log:              l,
		scheme:           scheme,
		initImageName:    initImageName,
		agentImageName:   agentImageName,
		minecraftManager: minecraftManager,
		gatewayConfig:    gatewayConfig,
		agentCert:        agentCert,
	}
}

//+kubebuilder:rbac:groups=mcing.kmdkuk.com,resources=minecrafts,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=mcing.kmdkuk.com,resources=minecrafts/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=mcing.kmdkuk.com,resources=minecrafts/finalizers,verbs=update
//+kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=core,resources=pods,verbs=get;list;watch
//+kubebuilder:rbac:groups=core,resources=services,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=core,resources=configmaps,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=core,resources=secrets,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=cert-manager.io,resources=certificates,verbs=get;create;update;patch;delete

// Reconcile implements Reconciler interface.
// See https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.8.3/pkg/reconcile
func (r *MinecraftReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := r.log.WithValues("minecraft", req.NamespacedName)
	log.Info("start reconciliation loop")

	mc := &mcingv1alpha1.Minecraft{}
	if err := r.Get(ctx, req.NamespacedName, mc); err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("Minecraft is not found")
			// Stop the sync goroutine of the deleted resource, in case the deletion was not seen
			// while the finalizer was there.
			r.minecraftManager.Stop(req.NamespacedName)
			return ctrl.Result{}, nil
		}
		log.Error(err, "unable to get Minecraft")
		return ctrl.Result{}, err
	}

	if mc.DeletionTimestamp != nil {
		return ctrl.Result{}, r.finalize(ctx, log, mc)
	}

	if err := r.ensureFinalizer(ctx, mc); err != nil {
		log.Error(err, "failed to add finalizer")
		return ctrl.Result{}, err
	}

	props, err := r.reconcileConfigMap(ctx, mc)
	if err != nil {
		log.Error(err, "failed to reconcile configmap")
		return ctrl.Result{}, err
	}

	if err = r.reconcileRconSecret(ctx, mc); err != nil {
		log.Error(err, "failed to reconcile rcon secret")
		return ctrl.Result{}, err
	}

	if err = r.reconcileAllService(ctx, mc); err != nil {
		log.Error(err, "failed to reconcile service")
		return ctrl.Result{}, err
	}

	// Wait for the certificate, so that the Pod never starts without it.
	// An existing StatefulSet is kept as it is until then.
	certReady, err := r.reconcileAgentCertificate(ctx, mc)
	if err != nil {
		log.Error(err, "failed to reconcile the certificate of mcing-agent")
		return ctrl.Result{}, err
	}
	if !certReady {
		// The StatefulSet is not touched yet, but the status should tell why the server is not ready.
		if _, condErr := r.reconcileConditions(ctx, log, mc, props); condErr != nil {
			return ctrl.Result{}, condErr
		}
		log.Info("waiting for cert-manager to issue the certificate of mcing-agent")
		return ctrl.Result{RequeueAfter: agentCertRequeueInterval}, nil
	}

	if err := r.reconcileStatefulSet(ctx, mc, props); err != nil {
		log.Error(err, "failed to reconcile statefulset")
		return ctrl.Result{}, err
	}

	stopping, condErr := r.reconcileConditions(ctx, log, mc, props)
	if condErr != nil {
		return ctrl.Result{}, condErr
	}

	// A suspended server has no Pod, so the periodic sync has no agent to talk to.
	if _, suspended := suspendReason(mc); suspended {
		r.minecraftManager.Stop(client.ObjectKeyFromObject(mc))
	} else if err := r.minecraftManager.Update(client.ObjectKeyFromObject(mc)); err != nil {
		log.Error(err, "failed to update MinecraftManager")
		return ctrl.Result{}, err
	}
	result := ctrl.Result{}
	if stopping {
		log.Info("waiting for the Pod to stop")
		result.RequeueAfter = suspendingRequeueInterval
	}
	log.Info("finish reconciliation")
	return result, nil
}

// reconcileConditions records the conditions in the status of mc.
// It returns true while the server is suspended but its Pod still exists.
func (r *MinecraftReconciler) reconcileConditions(
	ctx context.Context,
	log logr.Logger,
	mc *mcingv1alpha1.Minecraft,
	props *corev1.ConfigMap,
) (bool, error) {
	stopping, err := r.reconcileSuspendedCondition(ctx, mc)
	if err != nil {
		log.Error(err, "failed to update the Suspended condition")
		return false, err
	}

	if err := r.reconcileStatus(ctx, mc, props); err != nil {
		log.Error(err, "failed to reconcile status")
		return false, err
	}
	return stopping, nil
}

// ensureFinalizer adds the finalizer, which deletes the certificate of mcing-agent in another namespace.
func (r *MinecraftReconciler) ensureFinalizer(ctx context.Context, mc *mcingv1alpha1.Minecraft) error {
	if !controllerutil.AddFinalizer(mc, constants.Finalizer) {
		return nil
	}
	return r.Update(ctx, mc)
}

// finalize stops the periodic sync, deletes what the owner references of the Minecraft cannot delete,
// and removes the finalizer.
func (r *MinecraftReconciler) finalize(ctx context.Context, log logr.Logger, mc *mcingv1alpha1.Minecraft) error {
	// This also removes the metrics of the server.
	r.minecraftManager.Stop(client.ObjectKeyFromObject(mc))

	if !controllerutil.ContainsFinalizer(mc, constants.Finalizer) {
		return nil
	}

	log.Info("start finalizing Minecraft")

	if err := r.deleteAgentCertificate(ctx, mc); err != nil {
		log.Error(err, "failed to delete the certificate of mcing-agent")
		return err
	}

	controllerutil.RemoveFinalizer(mc, constants.Finalizer)
	if err := r.Update(ctx, mc); err != nil {
		log.Error(err, "failed to remove finalizer")
		return err
	}

	log.Info("finalizing Minecraft is completed")
	return nil
}

func labelSet(mc *mcingv1alpha1.Minecraft, component string) map[string]string {
	return map[string]string{
		constants.LabelAppInstance:  mc.Name,
		constants.LabelAppName:      constants.AppName,
		constants.LabelAppComponent: component,
		constants.LabelAppCreatedBy: constants.ControllerName,
	}
}

// SetupWithManager sets up the controller with the Manager.
func (r *MinecraftReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if err := mgr.Add(r.minecraftManager); err != nil {
		return err
	}
	configMapHandler := handler.EnqueueRequestsFromMapFunc(
		func(ctx context.Context, a client.Object) []reconcile.Request {
			mcs := &mcingv1alpha1.MinecraftList{}
			if err := r.List(ctx, mcs, client.InNamespace(a.GetNamespace())); err != nil {
				return nil
			}
			var reqs []reconcile.Request
			for _, mc := range mcs.Items {
				if mc.Spec.ServerPropertiesConfigMapName == nil {
					continue
				}
				if *mc.Spec.ServerPropertiesConfigMapName == a.GetName() {
					reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&mc)})
				}
			}
			return reqs
		},
	)
	// The Pod is owned by the StatefulSet, not by the Minecraft resource, so map it by its labels.
	// Its status tells which configuration the server started with, and whether the server is ready.
	podHandler := handler.EnqueueRequestsFromMapFunc(
		func(_ context.Context, a client.Object) []reconcile.Request {
			labels := a.GetLabels()
			if labels[constants.LabelAppCreatedBy] != constants.ControllerName ||
				labels[constants.LabelAppName] != constants.AppName ||
				labels[constants.LabelAppComponent] != constants.AppComponentServer {
				return nil
			}
			name := labels[constants.LabelAppInstance]
			if name == "" {
				return nil
			}
			return []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: a.GetNamespace(), Name: name}}}
		},
	)
	return ctrl.NewControllerManagedBy(mgr).
		For(&mcingv1alpha1.Minecraft{}).
		Owns(&appsv1.StatefulSet{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.ConfigMap{}).
		Owns(&corev1.Secret{}).
		Watches(&corev1.ConfigMap{}, configMapHandler).
		Watches(&corev1.Service{}, handler.EnqueueRequestsFromMapFunc(r.mapGatewayService)).
		Watches(&corev1.Pod{}, podHandler, builder.WithPredicates(podStatusChanged())).
		Watches(&corev1.Secret{}, handler.EnqueueRequestsFromMapFunc(r.mapIssuedSecret)).
		Complete(r)
}

// podStatusChanged passes Pod updates only when the configuration hash recorded by mcing-init or
// what the Ready condition tells about the Pod changes, so other probe and status updates of the Pod
// do not trigger a reconcile. Creates and deletes always pass.
func podStatusChanged() predicate.Funcs {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldPod, ok := e.ObjectOld.(*corev1.Pod)
			if !ok {
				return true
			}
			newPod, ok := e.ObjectNew.(*corev1.Pod)
			if !ok {
				return true
			}
			oldHash, oldOK := startedConfigHash(oldPod)
			newHash, newOK := startedConfigHash(newPod)
			if oldOK != newOK || oldHash != newHash {
				return true
			}
			oldStatus, oldReason, oldMessage := podReadiness(oldPod)
			newStatus, newReason, newMessage := podReadiness(newPod)
			return oldStatus != newStatus || oldReason != newReason || oldMessage != newMessage
		},
	}
}
