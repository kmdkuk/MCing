package controller

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

//go:embed lazymc.toml.tmpl
var lazymcTomlTmpl string

// LazymcConfig holds configuration for lazymc template rendering.
type LazymcConfig struct {
	PublicPort  int32
	ServerPort  int32
	Command     string
	SleepAfter  int32
	RconEnabled bool
	RconPort    int32
}

// buildServerCommand constructs the server command from container spec.
func buildServerCommand(mc *mcingv1alpha1.Minecraft) string {
	cmd := "/start"
	if len(mc.Spec.PodTemplate.Spec.Containers) == 0 {
		return cmd
	}
	for _, container := range mc.Spec.PodTemplate.Spec.Containers {
		if container.Name != constants.MinecraftContainerName || len(container.Command) == 0 {
			continue
		}
		parts := make([]string, 0, len(container.Command)+len(container.Args))
		parts = append(parts, container.Command...)
		parts = append(parts, container.Args...)
		return strings.Join(parts, " ")
	}
	return cmd
}

//nolint:gocognit,funlen // config map reconciliation has many conditional paths
func (r *MinecraftReconciler) reconcileConfigMap(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
) (*corev1.ConfigMap, error) {
	logger := r.log.WithName("configmap")

	var userProps map[string]string
	if mc.Spec.ServerPropertiesConfigMapName != nil {
		cm := &corev1.ConfigMap{}
		err := r.Get(
			ctx,
			types.NamespacedName{Namespace: mc.Namespace, Name: *mc.Spec.ServerPropertiesConfigMapName},
			cm,
		)
		if err != nil {
			logger.Error(err, "failed to get specified configmap", "configmap", *mc.Spec.ServerPropertiesConfigMapName)
			return nil, err
		}
		userProps = cm.Data
	}

	props, err := config.GenServerProps(userProps)
	if err != nil {
		return nil, err
	}

	if *mc.Spec.AutoPause.Enabled {
		// Force internal port by replacing the enforced standard port
		target := fmt.Sprintf("server-port=%d", constants.ServerPort)
		replacement := fmt.Sprintf("server-port=%d", constants.InternalServerPort)
		props = strings.Replace(props, target, replacement, 1)
	}

	var otherProps map[string]string
	if mc.Spec.OtherConfigMapName != nil {
		cm := &corev1.ConfigMap{}
		err = r.Get(ctx, types.NamespacedName{Namespace: mc.Namespace, Name: *mc.Spec.OtherConfigMapName}, cm)
		if err != nil {
			// Return the error, so that the generated ConfigMap keeps its current data and
			// reconciliation is retried, instead of dropping the files supplied by this ConfigMap.
			logger.Error(err, "failed to get specified configmap", "configmap", *mc.Spec.OtherConfigMapName)
			return nil, err
		}
		otherProps = cm.Data
	}

	cm := &corev1.ConfigMap{}
	cm.Namespace = mc.Namespace
	cm.Name = mc.PrefixedName()
	result, err := ctrl.CreateOrUpdate(ctx, r.Client, cm, func() error {
		cm.Labels = config.MergeMap(cm.Labels, labelSet(mc, constants.AppComponentServer))
		cm.Data = map[string]string{
			constants.ServerPropsName: props,
		}
		if v, ok := otherProps[constants.BanIPName]; ok {
			cm.Data[constants.BanIPName] = v
		}
		if v, ok := otherProps[constants.BanPlayerName]; ok {
			cm.Data[constants.BanPlayerName] = v
		}
		if v, ok := otherProps[constants.OpsName]; ok {
			cm.Data[constants.OpsName] = v
		}
		if v, ok := otherProps[constants.WhiteListName]; ok {
			cm.Data[constants.WhiteListName] = v
		}

		// Generate lazymc.toml from templates
		//nolint:nestif // autopause configuration adds necessary nesting
		if *mc.Spec.AutoPause.Enabled {
			// Determine backend command
			cmd := buildServerCommand(mc)

			rconEnabled := true
			rconPort := constants.RconPort

			if v, ok := userProps["enable-rcon"]; ok {
				if v == "false" {
					rconEnabled = false
				}
			}
			if v, ok := userProps["rcon.port"]; ok {
				if portVal, parseErr := strconv.Atoi(v); parseErr == nil {
					rconPort = int32(portVal) //nolint:gosec // port values are within int32 range
				}
			}

			// The rcon password is injected by mcing-init from secret via env.
			lazymcConfig := LazymcConfig{
				PublicPort:  constants.ServerPort,
				ServerPort:  constants.InternalServerPort,
				Command:     cmd,
				SleepAfter:  int32(mc.Spec.AutoPause.TimeoutSeconds), //nolint:gosec // timeout is within int32 range
				RconEnabled: rconEnabled,
				RconPort:    rconPort,
			}

			lazymcToml, lazymcTomlErr := config.ExecuteTemplate(lazymcTomlTmpl, lazymcConfig)
			if lazymcTomlErr != nil {
				return lazymcTomlErr
			}
			cm.Data["lazymc.toml"] = lazymcToml
		}

		return ctrl.SetControllerReference(mc, cm, r.scheme)
	})
	if err != nil {
		return nil, err
	}

	if result != controllerutil.OperationResultNone {
		logger.Info("reconciled server.properties configmap", "operation", string(result))
	}

	return cm, nil
}
