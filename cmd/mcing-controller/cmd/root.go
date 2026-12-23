package cmd

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/kmdkuk/mcing/pkg/version"
)

const (
	defaultMCRouterReconcileInterval = 3 * time.Minute
	defaultAgentClientCertDir        = "/etc/mcing/agent-client-tls"
	podNamespaceEnv                  = "POD_NAMESPACE"
)

// Config represents the configuration for the controller.
type Config struct {
	metricsAddr          string
	metricsCertPath      string
	metricsCertName      string
	metricsCertKey       string
	probeAddr            string
	enableLeaderElection bool
	webhookCertPath      string
	webhookCertName      string
	webhookCertKey       string
	zapOpts              zap.Options
	initImageName        string
	agentImageName       string
	interval             time.Duration

	// mTLS between the controller and mcing-agent
	agentClientCertDir string
	agentCertNamespace string
	agentIssuerName    string

	// mc-router configuration
	enableMCRouter            bool
	mcRouterDefaultDomain     string
	mcRouterNamespace         string
	mcRouterServiceAccount    string
	mcRouterServiceType       string
	mcRouterImage             string
	mcRouterReconcileInterval time.Duration
}

// NewRootCmd represents the base command when called without any subcommands.
//
//nolint:funlen // flag setup requires many lines
func NewRootCmd() *cobra.Command {
	var (
		metricAddr           string
		metricsCertPath      string
		metricsCertName      string
		metricsCertKey       string
		probeAddr            string
		enableLeaderElection bool
		webhookCertPath      string
		webhookCertName      string
		webhookCertKey       string
		zapOpts              zap.Options
		initImageName        string
		agentImageName       string
		interval             time.Duration

		agentClientCertDir string
		agentCertNamespace string
		agentIssuerName    string

		// mc-router configuration
		enableMCRouter            bool
		mcRouterDefaultDomain     string
		mcRouterNamespace         string
		mcRouterServiceAccount    string
		mcRouterServiceType       string
		mcRouterImage             string
		mcRouterReconcileInterval time.Duration
	)

	rootCmd := &cobra.Command{
		Use:   "mcing-controller",
		Short: "mcing controller",
		Long:  "mcing controller",

		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg := Config{
				metricsAddr:               metricAddr,
				metricsCertPath:           metricsCertPath,
				metricsCertName:           metricsCertName,
				metricsCertKey:            metricsCertKey,
				probeAddr:                 probeAddr,
				enableLeaderElection:      enableLeaderElection,
				webhookCertPath:           webhookCertPath,
				webhookCertName:           webhookCertName,
				webhookCertKey:            webhookCertKey,
				zapOpts:                   zapOpts,
				initImageName:             initImageName,
				agentImageName:            agentImageName,
				interval:                  interval,
				agentClientCertDir:        agentClientCertDir,
				agentCertNamespace:        agentCertNamespace,
				agentIssuerName:           agentIssuerName,
				enableMCRouter:            enableMCRouter,
				mcRouterDefaultDomain:     mcRouterDefaultDomain,
				mcRouterNamespace:         mcRouterNamespace,
				mcRouterServiceAccount:    mcRouterServiceAccount,
				mcRouterServiceType:       mcRouterServiceType,
				mcRouterImage:             mcRouterImage,
				mcRouterReconcileInterval: mcRouterReconcileInterval,
			}
			return subMain(cfg)
		},
	}

	fs := rootCmd.Flags()
	fs.StringVar(&metricAddr, "metrics-bind-address", ":8443",
		"The address the metrics endpoint binds to. It serves HTTPS, "+
			"and requires authentication and authorization. Set 0 to disable it.")
	fs.StringVar(&metricsCertPath, "metrics-cert-path", "",
		"The directory that contains the metrics certificate. "+
			"A self-signed certificate is generated when it is empty.")
	fs.StringVar(&metricsCertName, "metrics-cert-name", "tls.crt", "The name of the metrics certificate file.")
	fs.StringVar(&metricsCertKey, "metrics-cert-key", "tls.key", "The name of the metrics key file.")
	fs.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	fs.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	fs.StringVar(
		&webhookCertPath,
		"webhook-cert-path",
		"/tmp/k8s-webhook-server/serving-certs",
		"The directory that contains the webhook certificate.",
	)
	fs.StringVar(&webhookCertName, "webhook-cert-name", "tls.crt", "The name of the webhook certificate file.")
	fs.StringVar(&webhookCertKey, "webhook-cert-key", "tls.key", "The name of the webhook key file.")
	fs.StringVar(
		&initImageName,
		"init-image-name",
		"ghcr.io/kmdkuk/mcing-init:"+strings.TrimPrefix(version.Version, "v"),
		"mcing-init image name",
	)
	fs.StringVar(
		&agentImageName,
		"agent-image-name",
		"ghcr.io/kmdkuk/mcing-agent:"+strings.TrimPrefix(version.Version, "v"),
		"mcing-agent image name",
	)
	fs.DurationVar(&interval, "check-interval", 1*time.Minute, "Interval of minecraft maintenance")
	fs.StringVar(&agentClientCertDir, "agent-client-cert-dir", defaultAgentClientCertDir,
		"Directory that contains tls.crt, tls.key and ca.crt of the client certificate for mcing-agent.")
	fs.StringVar(&agentCertNamespace, "agent-cert-namespace", "",
		"Namespace of the Issuer and the Certificates of mcing-agent. "+
			"Defaults to the value of the "+podNamespaceEnv+" environment variable.")
	fs.StringVar(&agentIssuerName, "agent-issuer-name", "mcing-agent-ca-issuer",
		"Name of the cert-manager Issuer that signs the certificates of mcing-agent.")

	// mc-router flags
	fs.BoolVar(&enableMCRouter, "enable-mc-router", false,
		"Enable mc-router gateway for hostname-based Minecraft server routing")
	fs.StringVar(&mcRouterDefaultDomain, "mc-router-default-domain", "minecraft.local",
		"Default domain for mc-router FQDN generation (<name>.<namespace>.<domain>)")
	fs.StringVar(&mcRouterNamespace, "mc-router-namespace", "mcing-gateway",
		"Namespace where mc-router gateway will be deployed")
	fs.StringVar(&mcRouterServiceAccount, "mc-router-service-account", "mc-router",
		"Service account name for mc-router")
	fs.StringVar(&mcRouterServiceType, "mc-router-service-type", "LoadBalancer",
		"Service type for mc-router gateway (LoadBalancer or NodePort)")
	fs.StringVar(&mcRouterImage, "mc-router-image", "itzg/mc-router:latest",
		"mc-router container image")
	fs.DurationVar(
		&mcRouterReconcileInterval,
		"mc-router-reconcile-interval",
		defaultMCRouterReconcileInterval,
		"Interval for mc-router gateway reconciliation",
	)

	goflags := flag.NewFlagSet("klog", flag.ExitOnError)
	klog.InitFlags(goflags)
	zapOpts.BindFlags(goflags)

	fs.AddGoFlagSet(goflags)

	return rootCmd
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	if err := NewRootCmd().Execute(); err != nil {
		//nolint:forbidigo // cli output
		fmt.Println(err)
		os.Exit(1)
	}
}
