package cmd

import (

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.

	"crypto/tls"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"

	_ "k8s.io/client-go/plugin/pkg/client/auth" // required for authentication

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/certwatcher"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	"github.com/go-logr/logr"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/internal/controller"
	"github.com/kmdkuk/mcing/internal/minecraft"
	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
	//+kubebuilder:scaffold:imports
)

// subMain is the actual main function.
//
//nolint:funlen // controller setup requires many initialization steps
func subMain(config Config) error {
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&config.zapOpts)))
	setupLog := ctrl.Log.WithName("setup")
	mcMgrLog := ctrl.Log.WithName("minecraft-manager")

	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(mcingv1alpha1.AddToScheme(scheme))

	webhookCertWatcher, webhookTLSOpts, err := setupWebhookCertWatcher(config, setupLog)
	if err != nil {
		setupLog.Error(err, "Failed to initialize webhook certificate watcher")
		os.Exit(1)
	}

	webhookAddr := ":9443"
	host, p, err := net.SplitHostPort(webhookAddr)
	if err != nil {
		return fmt.Errorf("invalid webhook address: %s, %w", webhookAddr, err)
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		return fmt.Errorf("invalid webhook address: %s, %w", webhookAddr, err)
	}

	metricsOptions, err := newMetricsOptions(config)
	if err != nil {
		setupLog.Error(err, "unable to set up the metrics endpoint")
		return err
	}

	webhookServer := webhook.NewServer(webhook.Options{
		Host:    host,
		Port:    port,
		TLSOpts: webhookTLSOpts,
	})

	af, agentCertNamespace, err := setupAgentTLS(config)
	if err != nil {
		setupLog.Error(err, "unable to set up TLS for mcing-agent")
		return err
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		Cache:                  controller.NewCacheOptions(agentCertNamespace),
		Metrics:                metricsOptions,
		WebhookServer:          webhookServer,
		HealthProbeBindAddress: config.probeAddr,
		LeaderElection:         config.enableLeaderElection,
		LeaderElectionID:       "6f987ab0.kmdkuk.com",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		return err
	}

	minecraftMgr, err := minecraft.NewManager(af, config.interval, mgr, mcMgrLog)
	if err != nil {
		setupLog.Error(err, "unable to create Minecraft manager")
		return err
	}

	gatewayConfig, err := newGatewayConfig(config)
	if err != nil {
		return err
	}

	if err = controller.NewMinecraftReconciler(
		mgr.GetClient(),
		mgr.GetAPIReader(),
		ctrl.Log.WithName("controllers"),
		mgr.GetScheme(),
		config.initImageName,
		config.agentImageName,
		minecraftMgr,
		gatewayConfig,
		controller.AgentCertConfig{
			Namespace:  agentCertNamespace,
			IssuerName: config.agentIssuerName,
		},
	).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Minecraft")
		return err
	}

	if err = controller.NewAgentClientReconciler(
		mgr.GetClient(),
		mgr.GetAPIReader(),
		ctrl.Log.WithName("controllers"),
		agentCertNamespace,
	).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AgentClient")
		return err
	}

	// Register Gateway controller if mc-router is enabled
	if gatewayConfig.Enabled {
		if err = controller.NewGatewayReconciler(
			mgr.GetClient(),
			ctrl.Log.WithName("controllers"),
			mgr.GetScheme(),
			gatewayConfig,
		).SetupWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create controller", "controller", "Gateway")
			return err
		}
	}

	if err = (&mcingv1alpha1.Minecraft{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "Minecraft")
		return err
	}

	if webhookCertWatcher != nil {
		setupLog.Info("Adding webhook certificate watcher to manager")
		if err := mgr.Add(webhookCertWatcher); err != nil {
			setupLog.Error(err, "unable to add webhook certificate watcher to manager")
			return err
		}
	}

	//+kubebuilder:scaffold:builder

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		return err
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		return err
	}

	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		return err
	}

	return nil
}

// newMetricsOptions returns the options of the metrics server, which serves HTTPS
// and authenticates and authorizes every request with the API server.
func newMetricsOptions(config Config) (metricsserver.Options, error) {
	options := metricsserver.Options{
		BindAddress:    config.metricsAddr,
		SecureServing:  true,
		FilterProvider: filters.WithAuthenticationAndAuthorization,
	}
	if config.metricsCertPath == "" {
		return options, nil
	}
	options.CertDir = config.metricsCertPath
	options.CertName = config.metricsCertName
	options.KeyName = config.metricsCertKey

	// controller-runtime silently generates a self-signed certificate when a file is missing.
	if config.metricsAddr != "0" {
		for _, name := range []string{config.metricsCertName, config.metricsCertKey} {
			if _, err := os.Stat(filepath.Join(config.metricsCertPath, name)); err != nil {
				return metricsserver.Options{}, fmt.Errorf("unable to read the metrics certificate: %w", err)
			}
		}
	}
	return options, nil
}

// newGatewayConfig creates the gateway config from command-line flags, and validates the mc-router service type.
func newGatewayConfig(config Config) (controller.GatewayConfig, error) {
	gatewayConfig := controller.GatewayConfig{
		Enabled:           config.enableMCRouter,
		DefaultDomain:     config.mcRouterDefaultDomain,
		Namespace:         config.mcRouterNamespace,
		ServiceAccount:    config.mcRouterServiceAccount,
		ServiceType:       corev1.ServiceType(config.mcRouterServiceType),
		Image:             config.mcRouterImage,
		ReconcileInterval: config.mcRouterReconcileInterval,
	}
	if gatewayConfig.Enabled &&
		gatewayConfig.ServiceType != corev1.ServiceTypeLoadBalancer &&
		gatewayConfig.ServiceType != corev1.ServiceTypeNodePort {
		return gatewayConfig, fmt.Errorf(
			"invalid mc-router-service-type %q: must be LoadBalancer or NodePort",
			config.mcRouterServiceType,
		)
	}
	return gatewayConfig, nil
}

// setupAgentTLS returns the factory of mTLS connections to mcing-agent,
// and the namespace where the certificates of mcing-agent are created.
func setupAgentTLS(config Config) (agent.Factory, string, error) {
	namespace := config.agentCertNamespace
	if namespace == "" {
		namespace = os.Getenv(podNamespaceEnv)
	}
	if namespace == "" {
		return nil, "", fmt.Errorf("--agent-cert-namespace or the %s environment variable is required", podNamespaceEnv)
	}
	clientCert, err := tlsconfig.NewSource(config.agentClientCertDir)
	if err != nil {
		return nil, "", fmt.Errorf("unable to load the client certificate for mcing-agent: %w", err)
	}
	return agent.NewFactory(clientCert), namespace, nil
}

func setupWebhookCertWatcher(
	config Config,
	setupLog logr.Logger,
) (*certwatcher.CertWatcher, []func(*tls.Config), error) {
	// Create watchers for metrics and webhooks certificates
	var webhookCertWatcher *certwatcher.CertWatcher
	var tlsOpts []func(*tls.Config)
	// Initial webhook TLS options
	webhookTLSOpts := tlsOpts

	if len(config.webhookCertPath) > 0 {
		setupLog.Info(
			"Initializing webhook certificate watcher using provided certificates",
			"webhook-cert-path",
			config.webhookCertPath,
			"webhook-cert-name",
			config.webhookCertName,
			"webhook-cert-key",
			config.webhookCertKey,
		)

		var err error
		webhookCertWatcher, err = certwatcher.New(
			filepath.Join(config.webhookCertPath, config.webhookCertName),
			filepath.Join(config.webhookCertPath, config.webhookCertKey),
		)
		if err != nil {
			return nil, nil, err
		}

		webhookTLSOpts = append(webhookTLSOpts, func(config *tls.Config) {
			config.GetCertificate = webhookCertWatcher.GetCertificate
		})
	}
	return webhookCertWatcher, webhookTLSOpts, nil
}
