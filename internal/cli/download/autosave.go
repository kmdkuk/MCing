package download

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"k8s.io/klog/v2"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
	agent "github.com/kmdkuk/mcing/pkg/proto"
)

// saveOnTimeout bounds the time spent re-enabling auto-save after the main context is cancelled.
const saveOnTimeout = 30 * time.Second

// connectAgent connects to mcing-agent of the server.
// It returns a function that closes the connection.
func (d *Downloader) connectAgent(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
) (agent.AgentClient, func(), error) {
	// Port forward to the loopback listener of the agent, which does not require a client certificate.
	// Kubernetes RBAC for pods/portforward authorizes this connection.
	localPort, stopCh, err := d.kubeExecutor.PortForward(
		ctx,
		d.Options.Namespace,
		mc.PodName(),
		int(constants.AgentLocalPort),
		nil,       // No stdout needed for portforward setup logs
		os.Stderr, // Log errors to stderr
	)
	if err != nil {
		return nil, nil, err
	}

	agentClient, closeConn, err := d.agentFactory(localPort)
	if err != nil {
		close(stopCh)
		return nil, nil, err
	}

	return agentClient, func() {
		_ = closeConn()
		close(stopCh)
	}, nil
}

// setupBackup disables auto-save and flushes the world to disk through the agent.
// It returns a cleanup function that re-enables auto-save and calls disconnect.
// If it fails after save-off was sent, it re-enables auto-save before returning.
func (d *Downloader) setupBackup(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
	agentClient agent.AgentClient,
	disconnect func(),
) (func() error, error) {
	podName := mc.PodName()

	cleanup := func() error {
		err := d.enableAutoSave(agentClient, podName)
		disconnect()
		return err
	}

	// From here on, the server may have received save-off even if the call returns an error,
	// for example when ctx is cancelled. So every failure re-enables auto-save.
	if err := d.prepareBackup(ctx, agentClient); err != nil {
		return nil, errors.Join(err, cleanup())
	}

	return cleanup, nil
}

func (d *Downloader) prepareBackup(ctx context.Context, client agent.AgentClient) error {
	klog.Info("Disabling auto-save...")
	if _, err := client.SaveOff(ctx, &agent.SaveOffRequest{}); err != nil {
		return fmt.Errorf("failed to execute save-off: %w", err)
	}

	klog.Info("Saving game to disk...")
	if _, err := client.SaveAllFlush(ctx, &agent.SaveAllFlushRequest{}); err != nil {
		return fmt.Errorf("failed to execute save-all: %w", err)
	}
	return nil
}

// enableAutoSave sends save-on with its own context, because the main context may already be cancelled.
func (d *Downloader) enableAutoSave(client agent.AgentClient, podName string) error {
	klog.Info("Enabling auto-save...")
	ctx, cancel := context.WithTimeout(context.Background(), saveOnTimeout)
	defer cancel()
	if _, err := client.SaveOn(ctx, &agent.SaveOnRequest{}); err != nil {
		return fmt.Errorf(
			"failed to execute save-on; auto-save of the server stays disabled, "+
				"run `kubectl exec -n %s %s -c %s -- rcon-cli save-on` to enable it: %w",
			d.Options.Namespace, podName, constants.MinecraftContainerName, err,
		)
	}
	return nil
}
