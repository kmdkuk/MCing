package cmd

import (
	"github.com/spf13/cobra"

	"github.com/kmdkuk/mcing/internal/cli/suspend"
)

// NewSuspendCmd creates a new suspend command.
func NewSuspendCmd(opts *MCingOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "suspend <minecraft-name>",
		Short: "Stop a Minecraft server and keep its data",
		Long: `Set spec.suspend of the Minecraft resource to true.
The controller scales the StatefulSet of the server to zero replicas. The data in the PersistentVolumeClaim is kept.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSuspend(cmd, opts, args[0], true)
		},
	}
}

// NewResumeCmd creates a new resume command.
func NewResumeCmd(opts *MCingOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "resume <minecraft-name>",
		Short: "Start a Minecraft server stopped by suspend",
		Long: `Set spec.suspend of the Minecraft resource to false.
The controller scales the StatefulSet of the server back to one replica.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSuspend(cmd, opts, args[0], false)
		},
	}
}

func runSuspend(cmd *cobra.Command, opts *MCingOptions, name string, suspended bool) error {
	namespace, _, err := opts.ConfigFlags.ToRawKubeConfigLoader().Namespace()
	if err != nil {
		return err
	}
	return suspend.Run(cmd.Context(), opts.K8sClient, opts.IOStreams.Out, namespace, name, suspended)
}
