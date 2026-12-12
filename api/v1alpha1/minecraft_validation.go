package v1alpha1

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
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

func (s *MinecraftSpec) validateUpdate(_ MinecraftSpec) field.ErrorList {
	var allErrs field.ErrorList

	return append(allErrs, s.validateCreate()...)
}
