package v1alpha1

import (
	"maps"

	corev1 "k8s.io/api/core/v1"
)

// ToCoreV1 converts the PodTemplateSpec to corev1.PodTemplateSpec.
func (p *PodTemplateSpec) ToCoreV1() corev1.PodTemplateSpec {
	podTemplateSpec := corev1.PodTemplateSpec{}
	podTemplateSpec.Name = p.Name
	if len(p.Labels) > 0 {
		podTemplateSpec.Labels = make(map[string]string)
		maps.Copy(podTemplateSpec.Labels, p.Labels)
	}
	if len(p.Annotations) > 0 {
		podTemplateSpec.Annotations = make(map[string]string)
		maps.Copy(podTemplateSpec.Annotations, p.Annotations)
	}
	podTemplateSpec.Spec = *p.Spec.DeepCopy()
	return podTemplateSpec
}

// ToCoreV1 converts the PersistentVolumeClaim to corev1.PersistentVolumeClaim.
func (p *PersistentVolumeClaim) ToCoreV1() corev1.PersistentVolumeClaim {
	claim := corev1.PersistentVolumeClaim{}
	claim.Name = p.Name
	if len(p.Labels) > 0 {
		claim.Labels = make(map[string]string)
		maps.Copy(claim.Labels, p.Labels)
	}
	if len(p.Annotations) > 0 {
		claim.Annotations = make(map[string]string)
		maps.Copy(claim.Annotations, p.Annotations)
	}
	claim.Spec = *p.Spec.DeepCopy()
	if claim.Spec.VolumeMode == nil {
		modeFilesystem := corev1.PersistentVolumeFilesystem
		claim.Spec.VolumeMode = &modeFilesystem
	}
	claim.Status.Phase = corev1.ClaimPending
	return claim
}
