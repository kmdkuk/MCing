package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/kmdkuk/mcing/internal/cli/restart"
)

// NewRestartCmd creates a new restart command.
func NewRestartCmd(opts *MCingOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "restart <minecraft-name>",
		Short: "Restart a Minecraft server",
		Long: `Set spec.restartRequestedAt of the Minecraft resource to the current time.
The controller stops the server gracefully and starts it again. A suspended server is not restarted.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			namespace, _, err := opts.ConfigFlags.ToRawKubeConfigLoader().Namespace()
			if err != nil {
				return err
			}
			return restart.Run(cmd.Context(), opts.K8sClient, opts.IOStreams.Out, namespace, args[0], time.Now())
		},
	}
}
