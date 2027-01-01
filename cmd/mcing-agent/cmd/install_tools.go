package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/kmdkuk/mcing/pkg/constants"
)

const toolFileMode = 0o755

func newInstallToolsCmd() *cobra.Command {
	dest := constants.ToolsPath
	cmd := &cobra.Command{
		Use:   "install-tools",
		Short: "Copy the mcing-agent binary to a directory",
		Long: `Copy the binary of this command to a directory.
The init container of a server Pod uses it to share mcing-agent with the minecraft container,
which runs "mcing-agent client stop" as its preStop hook,
and "mcing-agent run-lazymc" as its main process when auto-pause is enabled.`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			src, err := os.Executable()
			if err != nil {
				return fmt.Errorf("failed to find the executable: %w", err)
			}
			return installTools(src, dest)
		},
	}
	cmd.Flags().StringVar(&dest, "dest", dest, "Directory to copy the binary to.")
	return cmd
}

// installTools copies src to dest/mcing-agent through a temporary file,
// so that the destination never holds a partially written binary.
func installTools(src, dest string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", src, err)
	}
	defer func() {
		err = errors.Join(err, in.Close())
	}()

	tmp, err := os.CreateTemp(dest, "."+constants.AgentBinName+"-*")
	if err != nil {
		return fmt.Errorf("failed to create a file in %s: %w", dest, err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to copy %s: %w", src, err)
	}
	if err = tmp.Chmod(toolFileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to change the mode of %s: %w", tmp.Name(), err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("failed to close %s: %w", tmp.Name(), err)
	}
	target := filepath.Join(dest, constants.AgentBinName)
	if err = os.Rename(tmp.Name(), target); err != nil {
		return fmt.Errorf("failed to rename %s to %s: %w", tmp.Name(), target, err)
	}
	return nil
}
