package download

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/kube"
	agent "github.com/kmdkuk/mcing/pkg/proto"
)

// AgentClientFactory is a function to create an agent client.
type AgentClientFactory func(port int) (agent.AgentClient, func() error, error)

func defaultAgentClientFactory(port int) (agent.AgentClient, func() error, error) {
	conn, err := grpc.NewClient(
		fmt.Sprintf("127.0.0.1:%d", port),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, nil, err
	}
	return agent.NewAgentClient(conn), conn.Close, nil
}

// Options struct for holding download command options.
type Options struct {
	Namespace     string
	MinecraftName string
	Output        string
	// Container is the container that runs tar. It must mount /data.
	Container string
	// Excludes are patterns given on the command line, added to DefaultExcludes and spec.backup.excludes.
	Excludes []string
}

// NewOptions creates a new Options struct.
func NewOptions() *Options {
	return &Options{
		Namespace:     "",
		MinecraftName: "",
		Output:        "",
		Container:     constants.MinecraftContainerName,
		Excludes:      nil,
	}
}

// Complete completes validation of the options.
func (o *Options) Complete(args []string) error {
	o.MinecraftName = args[0]

	if o.Output == "" {
		o.Output = fmt.Sprintf("%s-data.tar.gz", o.MinecraftName)
	}
	if o.Container == "" {
		o.Container = constants.MinecraftContainerName
	}
	return nil
}

// Downloader struct for executing download logic.
type Downloader struct {
	Options *Options

	k8sClient    client.Client
	kubeExecutor kube.Executor
	agentFactory AgentClientFactory
}

// NewDownloader creates a new Downloader struct.
func NewDownloader(
	opts *Options,
	k8sClient client.Client,
	kubeExecutor kube.Executor,
) *Downloader {
	return &Downloader{
		Options:      opts,
		k8sClient:    k8sClient,
		kubeExecutor: kubeExecutor,
		agentFactory: defaultAgentClientFactory,
	}
}

// Run executes the download workflow.
// Once save-off may have been sent, save-on is always sent before Run returns,
// even when the download fails or ctx is cancelled.
func (d *Downloader) Run(ctx context.Context) (retErr error) {
	var mc mcingv1alpha1.Minecraft
	err := d.k8sClient.Get(
		ctx,
		types.NamespacedName{Namespace: d.Options.Namespace, Name: d.Options.MinecraftName},
		&mc,
	)
	if err != nil {
		return fmt.Errorf("failed to get Minecraft resource: %w", err)
	}

	if err = d.checkSuspended(ctx, &mc); err != nil {
		return err
	}

	agentClient, disconnect, err := d.connectAgent(ctx, &mc)
	if err != nil {
		return err
	}
	// The status of the resource can be out of date, so ask the agent itself.
	sleeping, err := d.isServerSleeping(ctx, agentClient)
	if err != nil {
		disconnect()
		return err
	}
	if sleeping {
		klog.Warningf(
			"Server appears to be sleeping (AutoPause enabled). Skipping backup preparation (save-off/save-all).",
		)
		disconnect()
	} else {
		cleanup, err := d.setupBackup(ctx, &mc, agentClient, disconnect)
		if err != nil {
			return err
		}
		defer func() {
			retErr = errors.Join(retErr, cleanup())
		}()
	}

	return d.performDownload(ctx, mc.PodName(), BuildExcludes(mc.Spec.Backup.Excludes, d.Options.Excludes))
}

func (d *Downloader) performDownload(ctx context.Context, podName string, excludes []string) error {
	klog.Infof("Downloading data to %s...", d.Options.Output)
	tarCmd := []string{"tar", "czf", "-", "-C", "/data"}
	for _, ex := range excludes {
		tarCmd = append(tarCmd, "--exclude", ex)
	}
	tarCmd = append(tarCmd, ".")

	// Write to a temporary file next to the output and rename it on success,
	// so that a failed download neither leaves a partial archive nor destroys an existing file.
	outFile, err := os.CreateTemp(filepath.Dir(d.Options.Output), "."+filepath.Base(d.Options.Output)+".*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create a temporary file: %w", err)
	}
	tmpName := outFile.Name()

	err = d.kubeExecutor.Exec(
		ctx,
		d.Options.Namespace,
		podName,
		d.Options.Container,
		tarCmd,
		nil,
		outFile,
		os.Stderr,
	)
	closeErr := outFile.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmpName, d.Options.Output)
	}
	if err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to download data: %w", err)
	}

	klog.Info("Download completed successfully.")
	return nil
}
