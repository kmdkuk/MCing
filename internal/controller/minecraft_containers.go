package controller

import (
	"errors"
	"path/filepath"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

const (
	// probeTimeoutSeconds bounds one probe run. mc-health starts a shell and mc-monitor,
	// which can take longer than the Kubernetes default of 1 second on a busy node.
	probeTimeoutSeconds = 10
	probePeriodSeconds  = 10
	// startupFailureThreshold allows 15 minutes for the first start, which can include
	// downloading the server and mods and generating the world.
	startupFailureThreshold   = 90
	readinessFailureThreshold = 3
	livenessPeriodSeconds     = 30
	// livenessFailureThreshold restarts a server that stops answering for 2 minutes.
	livenessFailureThreshold = 4
)

func makeMinecraftContainer(
	mc *mcingv1alpha1.Minecraft,
	desired, _ []corev1.Container,
) (corev1.Container, error) {
	var source *corev1.Container
	for i := range desired {
		c := &desired[i]
		if c.Name == constants.MinecraftContainerName {
			source = c
			break
		}
	}
	if source == nil {
		return corev1.Container{}, errors.New("minecraft container not found")
	}

	c := source.DeepCopy()
	c.Stdin = true
	c.TTY = true
	rconSecretName := mc.RconSecretName()
	c.Env = append(c.Env, corev1.EnvVar{
		Name: constants.RconPasswordEnvName,
		ValueFrom: &corev1.EnvVarSource{
			SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{
					Name: rconSecretName,
				},
				Key: constants.RconPasswordSecretKey,
			},
		},
	})
	c.Ports = append(
		c.Ports,
		corev1.ContainerPort{
			ContainerPort: constants.ServerPort,
			Name:          constants.ServerPortName,
			Protocol:      corev1.ProtocolTCP,
		},
		corev1.ContainerPort{
			ContainerPort: constants.RconPort,
			Name:          constants.RconPortName,
			Protocol:      corev1.ProtocolTCP,
		},
	)
	c.VolumeMounts = append(c.VolumeMounts,
		corev1.VolumeMount{
			MountPath: constants.DataPath,
			Name:      constants.DataVolumeName,
		},
		corev1.VolumeMount{
			MountPath: constants.ConfigPath,
			Name:      constants.ConfigVolumeName,
			ReadOnly:  true,
		},
		corev1.VolumeMount{
			MountPath: constants.ToolsPath,
			Name:      constants.ToolsVolumeName,
			ReadOnly:  true,
		},
	)
	c.Lifecycle = &corev1.Lifecycle{
		PreStop: &corev1.LifecycleHandler{
			Exec: &corev1.ExecAction{
				// Ask the mcing-agent sidecar to save the world and stop the server,
				// and wait until it has stopped. If this fails, Kubernetes still sends SIGTERM.
				Command: []string{filepath.Join(constants.ToolsPath, constants.AgentBinName), "client", "stop"},
			},
		},
	}

	if *mc.Spec.AutoPause.Enabled {
		// The agent exits before the hook connects if the server is paused. run-lazymc then stops lazymc.
		c.Lifecycle.PreStop.Exec.Command = append(c.Lifecycle.PreStop.Exec.Command, "--ignore-unavailable")
		c.Command = []string{
			filepath.Join(constants.ToolsPath, constants.AgentBinName), "run-lazymc", "--",
			filepath.Join(constants.LazymcPath, constants.LazymcBinName),
		}
		c.Args = []string{"--config", filepath.Join(constants.LazymcPath, constants.LazymcConfigName)}
		c.Env = setEnvVar(c.Env, corev1.EnvVar{
			Name:  constants.ServerPortEnvName,
			Value: strconv.Itoa(int(constants.InternalServerPort)),
		})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{
			Name:      constants.LazymcVolumeName,
			MountPath: constants.LazymcPath,
		})
	}
	setDefaultProbes(c, *mc.Spec.AutoPause.Enabled)
	return *c, nil
}

// setDefaultProbes sets the startup, readiness and liveness probes of the Minecraft container.
// A probe that the user set in spec.podTemplate is kept as is.
//
// Without autoPause, the probes run mc-health of the itzg/minecraft-server image, which pings
// the server at SERVER_PORT. With autoPause, SERVER_PORT is the port of the server behind
// lazymc, which is stopped while lazymc sleeps, so mc-health would fail. The probes then only
// open a TCP connection to the public port of lazymc. lazymc starts the server only when a
// player joins, so the probes do not wake it.
func setDefaultProbes(c *corev1.Container, autoPause bool) {
	handler := corev1.ProbeHandler{
		Exec: &corev1.ExecAction{
			Command: []string{constants.HealthCommand},
		},
	}
	if autoPause {
		handler = corev1.ProbeHandler{
			TCPSocket: &corev1.TCPSocketAction{
				Port: intstr.FromInt32(constants.ServerPort),
			},
		}
	}

	if c.StartupProbe == nil {
		c.StartupProbe = &corev1.Probe{
			ProbeHandler:     *handler.DeepCopy(),
			TimeoutSeconds:   probeTimeoutSeconds,
			PeriodSeconds:    probePeriodSeconds,
			FailureThreshold: startupFailureThreshold,
		}
	}
	if c.ReadinessProbe == nil {
		c.ReadinessProbe = &corev1.Probe{
			ProbeHandler:     *handler.DeepCopy(),
			TimeoutSeconds:   probeTimeoutSeconds,
			PeriodSeconds:    probePeriodSeconds,
			FailureThreshold: readinessFailureThreshold,
		}
	}
	if c.LivenessProbe == nil {
		c.LivenessProbe = &corev1.Probe{
			ProbeHandler:     *handler.DeepCopy(),
			TimeoutSeconds:   probeTimeoutSeconds,
			PeriodSeconds:    livenessPeriodSeconds,
			FailureThreshold: livenessFailureThreshold,
		}
	}
}

// setEnvVar sets or replaces an environment variable in envs, removing duplicates.
func setEnvVar(envs []corev1.EnvVar, env corev1.EnvVar) []corev1.EnvVar {
	result := make([]corev1.EnvVar, 0, len(envs)+1)
	replaced := false
	for _, e := range envs {
		if e.Name == env.Name {
			if !replaced {
				result = append(result, env)
				replaced = true
			}
			continue
		}
		result = append(result, e)
	}
	if !replaced {
		result = append(result, env)
	}
	return result
}

func (r *MinecraftReconciler) makeAgentContainer(mc *mcingv1alpha1.Minecraft) corev1.Container {
	c := corev1.Container{}
	c.Name = constants.AgentContainerName
	c.Image = r.agentImageName
	c.Args = []string{"--tls-cert-dir=" + constants.AgentTLSPath}
	if *mc.Spec.AutoPause.Enabled {
		c.Args = append(c.Args, "--auto-pause")
	}
	c.Ports = []corev1.ContainerPort{
		{
			ContainerPort: constants.AgentPort,
			Name:          constants.AgentPortName,
			Protocol:      corev1.ProtocolTCP,
		},
	}
	c.VolumeMounts = append(c.VolumeMounts,
		corev1.VolumeMount{
			MountPath: constants.DataPath,
			Name:      constants.DataVolumeName,
		},
		corev1.VolumeMount{
			MountPath: constants.ConfigPath,
			Name:      constants.ConfigVolumeName,
			ReadOnly:  true,
		},
		// Not a subPath mount, so that a renewed certificate appears in the container.
		corev1.VolumeMount{
			MountPath: constants.AgentTLSPath,
			Name:      constants.AgentTLSVolumeName,
			ReadOnly:  true,
		},
	)

	rconSecretName := mc.RconSecretName()
	if mc.Spec.RconPasswordSecretName != nil {
		rconSecretName = *mc.Spec.RconPasswordSecretName
	}

	c.Env = append(c.Env, corev1.EnvVar{
		Name: constants.RconPasswordEnvName,
		ValueFrom: &corev1.EnvVarSource{
			SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{
					Name: rconSecretName,
				},
				Key: constants.RconPasswordSecretKey,
			},
		},
	})

	return c
}

func (r *MinecraftReconciler) makeInitContainer(mc *mcingv1alpha1.Minecraft) []corev1.Container {
	image := r.initImageName
	c := corev1.Container{
		Name:  constants.InitContainerName,
		Image: image,
		VolumeMounts: []corev1.VolumeMount{
			{
				MountPath: constants.ConfigPath,
				Name:      constants.ConfigVolumeName,
			},
			{
				MountPath: constants.DataPath,
				Name:      constants.DataVolumeName,
			},
		},
	}

	if *mc.Spec.AutoPause.Enabled {
		c.Args = append(c.Args, "--enable-lazymc")
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{
			Name:      constants.LazymcVolumeName,
			MountPath: constants.LazymcPath,
		})
		c.Env = append(c.Env, corev1.EnvVar{
			Name: constants.RconPasswordEnvName,
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: mc.RconSecretName(),
					},
					Key: constants.RconPasswordSecretKey,
				},
			},
		})
	}

	var initContainers []corev1.Container
	initContainers = append(initContainers, c, r.makeInstallToolsContainer())

	for _, given := range mc.Spec.PodTemplate.Spec.InitContainers {
		ic := given.DeepCopy()
		initContainers = append(initContainers, *ic)
	}
	return initContainers
}

// makeInstallToolsContainer returns the init container that copies mcing-agent to the shared tools volume.
func (r *MinecraftReconciler) makeInstallToolsContainer() corev1.Container {
	return corev1.Container{
		Name:  constants.InstallToolsContainerName,
		Image: r.agentImageName,
		Args:  []string{"install-tools", "--dest", constants.ToolsPath},
		VolumeMounts: []corev1.VolumeMount{
			{
				MountPath: constants.ToolsPath,
				Name:      constants.ToolsVolumeName,
			},
		},
	}
}
