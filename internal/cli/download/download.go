package download

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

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
// It is sent as soon as tar has ended, before the downloaded archive is validated.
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
	restoreAutoSave := func() error { return nil }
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
		// The deferred call reports the error of save-on, which is sent only once.
		restoreAutoSave = sync.OnceValue(cleanup)
		defer func() {
			retErr = errors.Join(retErr, restoreAutoSave())
		}()
	}

	excludes := BuildExcludes(mc.Spec.Backup.Excludes, d.Options.Excludes)
	tmpName, downloadErr := d.downloadArchive(ctx, mc.PodName(), excludes)
	if downloadErr != nil {
		return downloadErr
	}
	// Validating a large archive takes long and needs only the local file, so do not keep auto-save disabled.
	_ = restoreAutoSave()
	return d.publishArchive(ctx, tmpName)
}

// downloadArchive writes the archive of /data to a temporary file next to the output file and returns its name.
// It leaves no file behind when it fails.
func (d *Downloader) downloadArchive(ctx context.Context, podName string, excludes []string) (string, error) {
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
		return "", fmt.Errorf("failed to create a temporary file: %w", err)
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
	if err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("failed to download data: %w", err)
	}
	return tmpName, nil
}

// publishArchive renames the temporary file to the output file if it holds a complete archive.
// Otherwise it removes the temporary file.
func (d *Downloader) publishArchive(ctx context.Context, tmpName string) error {
	// After a successful rename, there is nothing left to remove.
	defer func() { _ = os.Remove(tmpName) }()

	// Exec can return nil although the end of the output was lost (kubernetes/kubernetes#142376).
	klog.Info("Validating the downloaded archive...")
	if err := validateArchive(ctx, tmpName); err != nil {
		return fmt.Errorf("failed to validate the downloaded archive: %w", err)
	}
	if err := os.Rename(tmpName, d.Options.Output); err != nil {
		return fmt.Errorf("failed to download data: %w", err)
	}

	klog.Info("Download completed successfully.")
	return nil
}

// validateArchive reads the gzip compressed tar archive at path to its end and returns an error if it is incomplete.
// It extracts nothing, and the memory that it needs does not grow with the size of the archive.
func validateArchive(ctx context.Context, path string) (retErr error) {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		retErr = errors.Join(retErr, f.Close())
	}()

	// gzip takes no more than its stream from a bufio.Reader, so what follows the stream stays in br.
	br := bufio.NewReader(&contextReader{ctx: ctx, r: f})
	zr, err := gzip.NewReader(br)
	if err != nil {
		return fmt.Errorf("failed to read the gzip header: %w", err)
	}
	zr.Multistream(false)

	tr := tar.NewReader(zr)
	for {
		// Next also reads the content of the previous entry, so it finds a truncated one.
		_, err = tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read a tar entry: %w", err)
		}
	}
	// The tar reader stops before the end of the gzip stream, and gzip checks the checksum and the size only there.
	//nolint:gosec // G110: the data is discarded, and a size limit would reject large backups.
	if _, err = io.Copy(io.Discard, zr); err != nil {
		return fmt.Errorf("failed to read the gzip stream: %w", err)
	}
	if err = zr.Close(); err != nil {
		return fmt.Errorf("failed to close the gzip stream: %w", err)
	}
	return checkPadding(br)
}

// checkPadding returns an error unless r holds nothing but zeros.
// Some tar commands, such as bsdtar, pad the compressed output with zeros.
func checkPadding(r io.ByteReader) error {
	for {
		b, err := r.ReadByte()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if b != 0 {
			return errors.New("unexpected data after the gzip stream")
		}
	}
}

// contextReader reads from r until ctx is done, so that an interrupt also stops a long validation.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
