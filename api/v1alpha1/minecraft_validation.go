package v1alpha1

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"

	"github.com/kmdkuk/mcing/pkg/constants"
)

func (s *MinecraftSpec) validateCreate() field.ErrorList {
	var allErrs field.ErrorList

	specPath := field.NewPath("spec")
	allErrs = append(allErrs, s.validateVolumeClaimTemplates(specPath.Child("volumeClaimTemplates"))...)
	allErrs = append(allErrs, s.validatePodTemplate(specPath.Child("podTemplate", "spec"))...)

	return allErrs
}

func (s *MinecraftSpec) validateVolumeClaimTemplates(fldPath *field.Path) field.ErrorList {
	if s.ExistingDataClaimName != nil {
		var allErrs field.ErrorList
		claimPath := field.NewPath("spec", "existingDataClaimName")
		for _, msg := range validation.IsDNS1123Subdomain(*s.ExistingDataClaimName) {
			allErrs = append(allErrs, field.Invalid(claimPath, *s.ExistingDataClaimName, msg))
		}
		if len(s.VolumeClaimTemplates) != 0 {
			allErrs = append(allErrs, field.Forbidden(fldPath, "must be empty when existingDataClaimName is set"))
		}
		volumesPath := field.NewPath("spec", "podTemplate", "spec", "volumes")
		for i := range s.PodTemplate.Spec.Volumes {
			if s.PodTemplate.Spec.Volumes[i].Name == constants.DataVolumeName {
				allErrs = append(
					allErrs,
					field.Invalid(volumesPath.Index(i), constants.DataVolumeName, "reserved volume name"),
				)
			}
		}
		return allErrs
	}
	for i := range s.VolumeClaimTemplates {
		if s.VolumeClaimTemplates[i].Name == constants.DataVolumeName {
			return nil
		}
	}

	return field.ErrorList{
		field.Required(
			fldPath,
			fmt.Sprintf("required volume claim template %s is missing", constants.DataVolumeName),
		),
	}
}

func (s *MinecraftSpec) validatePodTemplate(fldPath *field.Path) field.ErrorList {
	containersPath := fldPath.Child("containers")
	minecraftIndex := -1
	for i := range s.PodTemplate.Spec.Containers {
		if s.PodTemplate.Spec.Containers[i].Name == constants.MinecraftContainerName {
			minecraftIndex = i
		}
	}

	if minecraftIndex == -1 {
		return field.ErrorList{
			field.Required(
				containersPath,
				fmt.Sprintf("required container %s is missing", constants.MinecraftContainerName),
			),
		}
	}

	return validateMinecraftContainer(
		containersPath.Index(minecraftIndex),
		&s.PodTemplate.Spec.Containers[minecraftIndex],
	)
}

func validateMinecraftContainer(fldPath *field.Path, container *corev1.Container) field.ErrorList {
	var allErrs field.ErrorList
	allErrs = append(allErrs, validateMinecraftContainerPorts(fldPath.Child("ports"), container.Ports)...)
	allErrs = append(allErrs, validateMinecraftContainerEnv(fldPath.Child("env"), container.Env)...)
	return allErrs
}

func validateMinecraftContainerPorts(fldPath *field.Path, ports []corev1.ContainerPort) field.ErrorList {
	var allErrs field.ErrorList
	for i := range ports {
		port := &ports[i]
		switch port.ContainerPort {
		case constants.ServerPort, constants.RconPort:
			allErrs = append(allErrs, field.Invalid(fldPath.Index(i), port.ContainerPort, "reserved port"))
		}
		switch port.Name {
		case constants.ServerPortName, constants.RconPortName:
			allErrs = append(allErrs, field.Invalid(fldPath.Index(i), port.Name, "reserved port name"))
		}
	}
	return allErrs
}

func validateMinecraftContainerEnv(fldPath *field.Path, env []corev1.EnvVar) field.ErrorList {
	for i := range env {
		if env[i].Name == constants.EulaEnvName {
			return nil
		}
	}

	return field.ErrorList{
		field.Required(fldPath, "EULA is required. The server will not start unless EULA=true."),
	}
}

func (s *MinecraftSpec) validateUpdate(old MinecraftSpec) field.ErrorList {
	var allErrs field.ErrorList
	// StatefulSet volumeClaimTemplates are immutable, and switching the data volume would replace the world data.
	if !apiequality.Semantic.DeepEqual(s.ExistingDataClaimName, old.ExistingDataClaimName) {
		allErrs = append(allErrs, field.Forbidden(
			field.NewPath("spec", "existingDataClaimName"), "cannot be set, changed or removed after creation"))
	}
	if !apiequality.Semantic.DeepEqual(s.VolumeClaimTemplates, old.VolumeClaimTemplates) {
		allErrs = append(allErrs, field.Forbidden(
			field.NewPath("spec", "volumeClaimTemplates"),
			"cannot be changed after creation; recreate the Minecraft resource to use different templates"))
	}

	return append(allErrs, s.validateCreate()...)
}
