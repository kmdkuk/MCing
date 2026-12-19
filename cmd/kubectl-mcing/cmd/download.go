package cmd

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/kmdkuk/mcing/internal/cli/download"
	"github.com/kmdkuk/mcing/pkg/kube"
)

// NewDownloadCmd creates a new download command.
func NewDownloadCmd(opts *MCingOptions) *cobra.Command {
	o := download.NewOptions()
	cmd := &cobra.Command{
		Use:   "download <minecraft-name>",
		Short: "Download minecraft data directory",
		Long: `Compress and download the /data directory of a specified Minecraft server to the local machine.

Before the archive is created, auto-save of the server is disabled with save-off and the world is written with save-all flush.
Auto-save is enabled again with save-on when the download ends, fails or is interrupted.`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			// Namespace is explicitly required here because ConfigFlags logic handles it
			// lazily or needs the flags parsed. However, NewConfigFlags sets up flags.
			// The original logic relied on o.ConfigFlags to parse namespace later in Run.
			// Let's ensure flags are parsed by Cobra before RunE.
			if err := o.Complete(args); err != nil {
				return err
			}

			if o.Namespace == "" {
				var err error
				o.Namespace, _, err = opts.ConfigFlags.ToRawKubeConfigLoader().Namespace()
				if err != nil {
					return err
				}
			}

			kubeExecutor := &kube.DefaultExecutor{
				Clientset:  opts.Clientset,
				RestConfig: opts.RestConfig,
			}

			d := download.NewDownloader(o, opts.K8sClient, kubeExecutor)
			// Cancel the download on SIGINT or SIGTERM. Run still re-enables auto-save before it returns.
			// Signals stay caught until Run returns, so another Ctrl+C does not skip save-on.
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return d.Run(ctx)
		},
	}

	cmd.Flags().StringVarP(&o.Output, "output", "o", "", "Output filename (default: <minecraft-name>-data.tar.gz)")
	cmd.Flags().StringVarP(&o.Container, "container", "c", o.Container, "Container that runs tar to archive /data")
	cmd.Flags().StringArrayVarP(&o.Excludes, "exclude", "e", nil,
		"Pattern to exclude from the archive, in addition to session.lock and spec.backup.excludes. Can be repeated")

	return cmd
}
