package minecraft

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
)

type managerProcess struct {
	agentf    agent.Factory
	k8sclient client.Client
	name      types.NamespacedName
	log       logr.Logger
	metrics   *serverMetrics
	// storageTimeout is the deadline of the request for the storage usage.
	storageTimeout time.Duration
	cancel         func()
}

func newManagerProcess(
	agentf agent.Factory,
	c client.Client,
	name types.NamespacedName,
	log logr.Logger,
	metrics *serverMetrics,
	storageTimeout time.Duration,
	cancel func(),
) *managerProcess {
	return &managerProcess{
		agentf:    agentf,
		k8sclient: c,
		name:      name,
		log:       log,
		metrics:   metrics,

		storageTimeout: storageTimeout,
		cancel:         cancel,
	}
}

func (p *managerProcess) Start(ctx context.Context, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
		case <-ctx.Done():
			// Remove the series here, after the last operation finished, so that it cannot
			// be set again by an operation running concurrently with Stop.
			p.metrics.delete(p.name)
			p.log.Info("quit")
			return
		}

		p.log.Info("start operation")
		err := p.do(ctx)
		if err != nil {
			if strings.Contains(err.Error(), "has no IP") {
				p.log.Info("waiting for pod IP", "error", err)
			} else {
				p.log.Error(err, "failed to operation")
			}
			continue
		}
		p.log.Info("finish operation")
	}
}

func (p *managerProcess) do(ctx context.Context) error {
	mc := &mcingv1alpha1.Minecraft{}
	if err := p.k8sclient.Get(ctx, p.name, mc); err != nil {
		p.metrics.delete(p.name)
		return fmt.Errorf("failed to get Minecraft: %w", err)
	}
	p.log.Info("get Minecraft", ".spec.whitelist", mc.Spec.Whitelist, ".spec.ops", mc.Spec.Ops)

	pod, err := p.getPod(ctx, mc)
	if err != nil {
		p.metrics.delete(p.name)
		// Reconcile reports a Pod that does not exist.
		if apierrors.IsNotFound(err) {
			return err
		}
		return errors.Join(err, p.setSleeping(ctx, mc, nil, sleepingUnknown()))
	}
	agent, err := p.newAgent(ctx, mc, pod)
	if err != nil {
		p.metrics.delete(p.name)
		return errors.Join(err, p.setSleeping(ctx, mc, pod, sleepingUnknown()))
	}
	defer func() {
		// Only log the failure, so that it does not hide or change the result of the sync.
		if err := agent.Close(); err != nil {
			p.log.Error(err, "failed to close the agent connection")
		}
	}()

	var sleeping bool
	var stateErr error
	if mc.AutoPauseEnabled() {
		sleeping, stateErr = p.checkServerState(ctx, mc, pod, agent)
	}
	if sleeping {
		// The server process does not exist, so RCON cannot be used.
		p.metrics.deletePlayers(p.name)
		p.metrics.deleteTickRate(p.name)
		return errors.Join(stateErr, p.updateStorageMetric(ctx, agent))
	}

	return errors.Join(
		stateErr,
		p.updatePlayerMetrics(ctx, agent),
		p.updateTickRateMetric(ctx, agent),
		p.sync(ctx, mc, agent),
		// Keep this last. It can take long on a slow volume, and must not delay the others.
		p.updateStorageMetric(ctx, agent),
	)
}

// updatePlayerMetrics exports the player count. If the agent cannot tell it, for example
// because the server is still starting or sleeping with autoPause, the player series are removed.
func (p *managerProcess) updatePlayerMetrics(ctx context.Context, agent agent.Conn) error {
	list, err := GetPlayerList(ctx, agent)
	if err != nil {
		p.metrics.deletePlayers(p.name)
		return fmt.Errorf("failed to get player list: %w", err)
	}
	p.metrics.setPlayers(p.name, list)
	return nil
}

// updateTickRateMetric exports the tick rate. If the agent cannot tell it, the series is removed.
// Unimplemented is not an error, because the server may have no command for the tick rate,
// and an agent older than the controller has no RPC for it.
func (p *managerProcess) updateTickRateMetric(ctx context.Context, agent agent.Conn) error {
	rate, err := GetTickRate(ctx, agent)
	if err != nil {
		p.metrics.deleteTickRate(p.name)
		if status.Code(err) == codes.Unimplemented {
			p.log.Info("the tick rate is not available", "reason", err.Error())
			return nil
		}
		return fmt.Errorf("failed to get tick rate: %w", err)
	}
	p.metrics.setTickRate(p.name, rate)
	return nil
}

// updateStorageMetric exports the storage usage. If the agent cannot tell it, the series is removed.
// Unimplemented is not an error, because an agent older than the controller has no RPC for it.
func (p *managerProcess) updateStorageMetric(ctx context.Context, agent agent.Conn) error {
	ctx, cancel := context.WithTimeout(ctx, p.storageTimeout)
	defer cancel()

	used, err := GetStorageUsage(ctx, agent)
	if err != nil {
		p.metrics.deleteStorageUsage(p.name)
		if status.Code(err) == codes.Unimplemented {
			p.log.Info("the storage usage is not available", "reason", err.Error())
			return nil
		}
		return fmt.Errorf("failed to get storage usage: %w", err)
	}
	p.metrics.setStorageUsage(p.name, used)
	return nil
}

func (p *managerProcess) sync(ctx context.Context, mc *mcingv1alpha1.Minecraft, agent agent.Conn) error {
	err := p.syncWhitelist(ctx, mc, agent)
	if err != nil {
		return err
	}
	err = p.syncOps(ctx, mc, agent)
	if err != nil {
		return err
	}
	return nil
}

func (p *managerProcess) syncWhitelist(ctx context.Context, mc *mcingv1alpha1.Minecraft, agent agent.Conn) error {
	if mc.Spec.Whitelist == nil {
		return nil
	}
	in := &proto.SyncWhitelistRequest{
		Enabled: mc.Spec.Whitelist.Enabled,
		Users:   mc.Spec.Whitelist.Users,
		Mode:    syncModeToProto(mc.Spec.Whitelist.Mode),
	}
	p.log.Info("syncWhitelist", "in", in)
	_, err := agent.SyncWhitelist(ctx, in)
	if err != nil {
		return err
	}
	return nil
}

func (p *managerProcess) syncOps(ctx context.Context, mc *mcingv1alpha1.Minecraft, agent agent.Conn) error {
	if mc.Spec.Ops == nil {
		return nil
	}
	in := &proto.SyncOpsRequest{
		Users: mc.Spec.Ops.Users,
		Mode:  syncModeToProto(mc.Spec.Ops.Mode),
	}
	_, err := agent.SyncOps(ctx, in)
	if err != nil {
		return err
	}
	return nil
}

// syncModeToProto returns MERGE for anything but Strict, so that an empty mode removes nobody.
func syncModeToProto(mode mcingv1alpha1.SyncMode) proto.SyncMode {
	if mode == mcingv1alpha1.SyncModeStrict {
		return proto.SyncMode_SYNC_MODE_STRICT
	}
	return proto.SyncMode_SYNC_MODE_MERGE
}

func (p *managerProcess) Cancel() {
	p.cancel()
}

func (p *managerProcess) getPod(ctx context.Context, mc *mcingv1alpha1.Minecraft) (*corev1.Pod, error) {
	pod := &corev1.Pod{}
	if err := p.k8sclient.Get(ctx, client.ObjectKey{Namespace: mc.Namespace, Name: mc.PodName()}, pod); err != nil {
		return nil, err
	}
	return pod, nil
}

func (p *managerProcess) newAgent(
	ctx context.Context,
	mc *mcingv1alpha1.Minecraft,
	pod *corev1.Pod,
) (agent.Conn, error) {
	if pod.Status.PodIP == "" {
		return nil, fmt.Errorf("pod %s/%s has no IP", pod.Namespace, pod.Name)
	}
	return p.agentf.New(ctx, pod.Status.PodIP, mc.AgentDNSName())
}
