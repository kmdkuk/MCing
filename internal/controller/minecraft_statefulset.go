package controller

import (
	"context"

	"github.com/google/go-cmp/cmp"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

const (
	defaultTerminationGracePeriodSeconds = 30
	defaultConfigMode                    = 0o644
	// agentTLSMode lets mcing-agent read the key without fsGroup. Only mcing-agent mounts the volume.
	agentTLSMode = 0o444
)

//nolint:gocognit,funlen // debug logic increases complexity
func (r *MinecraftReconciler) reconcileStatefulSet(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
	props *corev1.ConfigMap,
) error {
	logger := r.log.WithName("statefulset")

	sts := &appsv1.StatefulSet{}
	sts.Namespace = mc.Namespace
	sts.Name = mc.PrefixedName()

	var orig, updated *appsv1.StatefulSetSpec

	pod, _, podErr := r.getPod(ctx, mc)
	if podErr != nil {
		return podErr
	}

	result, err := ctrl.CreateOrUpdate(ctx, r.Client, sts, func() error {
		if logger.V(1).Enabled() {
			orig = sts.Spec.DeepCopy()
		}
		labels := labelSet(mc, constants.AppComponentServer)
		sts.Labels = config.MergeMap(sts.Labels, labels)

		sts.Spec.Replicas = new(desiredReplicas(mc, pod))
		sts.Spec.Selector = &metav1.LabelSelector{
			MatchLabels: labels,
		}
		sts.Spec.ServiceName = mc.HeadlessServiceName()
		sts.Spec.VolumeClaimTemplates = nil
		if len(mc.Spec.VolumeClaimTemplates) != 0 {
			sts.Spec.VolumeClaimTemplates = make([]corev1.PersistentVolumeClaim, len(mc.Spec.VolumeClaimTemplates))
		}
		for i, v := range mc.Spec.VolumeClaimTemplates {
			pvc := v.ToCoreV1()
			pvc.Namespace = mc.Namespace
			if err := ctrl.SetControllerReference(mc, &pvc, r.scheme); err != nil {
				panic(err)
			}
			pvc.Namespace = ""
			sts.Spec.VolumeClaimTemplates[i] = pvc
		}

		sts.Spec.Template.Annotations = config.MergeMap(sts.Spec.Template.Annotations, mc.Spec.PodTemplate.Annotations)
		if value := restartRequestValue(mc); value != "" {
			if sts.Spec.Template.Annotations == nil {
				sts.Spec.Template.Annotations = map[string]string{}
			}
			sts.Spec.Template.Annotations[constants.AnnotationRestartRequestedAt] = value
		}
		sts.Spec.Template.Labels = config.MergeMap(sts.Spec.Template.Labels, mc.Spec.PodTemplate.Labels)
		sts.Spec.Template.Labels = config.MergeMap(sts.Spec.Template.Labels, labels)

		podSpec := mc.Spec.PodTemplate.Spec.DeepCopy()
		podSpec.DeprecatedServiceAccount = sts.Spec.Template.Spec.DeprecatedServiceAccount
		if len(podSpec.RestartPolicy) == 0 {
			podSpec.RestartPolicy = sts.Spec.Template.Spec.RestartPolicy
		}
		if podSpec.TerminationGracePeriodSeconds == nil {
			podSpec.TerminationGracePeriodSeconds = ptr.To[int64](defaultTerminationGracePeriodSeconds)
		}
		if len(podSpec.DNSPolicy) == 0 {
			podSpec.DNSPolicy = sts.Spec.Template.Spec.DNSPolicy
		}
		if podSpec.SecurityContext == nil {
			podSpec.SecurityContext = sts.Spec.Template.Spec.SecurityContext
		}
		if len(podSpec.SchedulerName) == 0 {
			podSpec.SchedulerName = sts.Spec.Template.Spec.SchedulerName
		}

		podSpec.Volumes = append(podSpec.Volumes,
			corev1.Volume{
				Name: constants.ConfigVolumeName, VolumeSource: corev1.VolumeSource{
					ConfigMap: &corev1.ConfigMapVolumeSource{
						LocalObjectReference: corev1.LocalObjectReference{
							Name: props.Name,
						},
						DefaultMode: ptr.To[int32](defaultConfigMode),
					},
				},
			},
		)

		if mc.Spec.ExistingDataClaimName != nil {
			podSpec.Volumes = append(podSpec.Volumes, corev1.Volume{
				Name: constants.DataVolumeName,
				VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
						ClaimName: *mc.Spec.ExistingDataClaimName,
					},
				},
			})
		}

		podSpec.Volumes = append(podSpec.Volumes, corev1.Volume{
			Name: constants.ToolsVolumeName,
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		})

		podSpec.Volumes = append(podSpec.Volumes,
			corev1.Volume{
				Name: constants.AgentTLSVolumeName, VolumeSource: corev1.VolumeSource{
					Secret: &corev1.SecretVolumeSource{
						SecretName:  mc.AgentTLSSecretName(),
						DefaultMode: ptr.To[int32](agentTLSMode),
					},
				},
			},
		)

		if *mc.Spec.AutoPause.Enabled {
			podSpec.Volumes = append(podSpec.Volumes, corev1.Volume{
				Name: constants.LazymcVolumeName,
				VolumeSource: corev1.VolumeSource{
					EmptyDir: &corev1.EmptyDirVolumeSource{},
				},
			})
		}

		containers := make([]corev1.Container, 0)
		minecraftContainer, err := makeMinecraftContainer(
			mc,
			podSpec.Containers,
			sts.Spec.Template.Spec.Containers,
		)
		if err != nil {
			return err
		}
		containers = append(containers, minecraftContainer)
		containers = append(containers, r.makeAgentContainer(mc))
		podSpec.Containers = containers
		podSpec.InitContainers = r.makeInitContainer(mc)

		podSpec.DeepCopyInto(&sts.Spec.Template.Spec)

		if logger.V(1).Enabled() {
			updated = sts.Spec.DeepCopy()
		}
		return ctrl.SetControllerReference(mc, sts, r.scheme)
	})
	if err != nil {
		logger.Error(err, "failed to reconcile stateful set")
		return err
	}
	if result != controllerutil.OperationResultNone {
		logger.Info("reconciled stateful set", "operation", string(result))
		if logger.V(1).Enabled() {
			logger.V(1).Info("diff", "diff", cmp.Diff(orig, updated))
		}
	}
	return nil
}
