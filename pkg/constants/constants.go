package constants

// Metadata.
const (
	MetaPrefix = "mcing.kmdkuk.com/"
	Finalizer  = MetaPrefix + "finalizer"

	// AnnotationRestartRequestedAt records on a server Pod the restart request that it started with.
	AnnotationRestartRequestedAt = MetaPrefix + "restart-requested-at"

	// AnnotationSuspend on a Minecraft resource stops its server while the value is "true".
	// It is the lock of a restore. The controller only reads it.
	AnnotationSuspend = MetaPrefix + "suspend"

	LabelAppInstance  = "app.kubernetes.io/instance"
	LabelAppName      = "app.kubernetes.io/name"
	LabelAppComponent = "app.kubernetes.io/component"
	LabelAppCreatedBy = "app.kubernetes.io/created-by"

	// LabelMinecraftNamespace and LabelMinecraftName identify the Minecraft of a resource
	// in another namespace, such as the certificate of mcing-agent.
	LabelMinecraftNamespace = MetaPrefix + "minecraft-namespace"
	LabelMinecraftName      = MetaPrefix + "minecraft-name"

	// LabelAgentClientNamespace is on a Secret issued for a client of mcing-agent,
	// and tells the controller the namespace to copy it to.
	LabelAgentClientNamespace = MetaPrefix + "agent-client-namespace"
	// LabelAgentClientCopy is on each of those copies, with the value "true".
	LabelAgentClientCopy = MetaPrefix + "agent-client-copy"

	AppName            = "mcing"
	AppComponentServer = "server"
	AppComponentAgent  = "agent"
	ControllerName     = "mcing-controller"
)

// Container.
const (
	MinecraftContainerName = "minecraft"
	// HealthCommand is the health check command of the itzg/minecraft-server image.
	HealthCommand      = "mc-health"
	ServerPortName     = "server-port"
	ServerPort         = int32(25565)
	InternalServerPort = int32(25566)
	RconPortName       = "rcon-port"
	RconPort           = int32(25575)
	DataVolumeName     = "minecraft-data"
	DataPath           = "/data"
	ServerPropsName    = "server.properties"
	ServerPropsPath    = DataPath + "/" + ServerPropsName
	BanIPName          = "banned-ips.json"
	BanIPPath          = DataPath + "/" + BanIPName
	BanPlayerName      = "banned-players.json"
	BanPlayerPath      = DataPath + "/" + BanPlayerName
	OpsName            = "ops.json"
	OpsPath            = DataPath + "/" + OpsName
	WhiteListName      = "whitelist.json"
	WhiteListPath      = DataPath + "/" + WhiteListName
	ConfigVolumeName   = "config"
	ConfigPath         = "/mcing-config"

	LazymcVolumeName       = "lazymc"
	LazymcConfigVolumeName = "lazymc-config"
	LazymcInitPath         = "/lazymc"
	LazymcPath             = "/opt/lazymc"
	LazymcConfigName       = "lazymc.toml"
	LazymcBinName          = "lazymc"
	LazymcLicenseName      = "LICENSE"

	// AgentControllerCommonName is the common name of the client certificate of the controller,
	// which may call every RPC of mcing-agent.
	AgentControllerCommonName = "mcing-controller"

	AgentContainerName = "mcing-agent"
	AgentPort          = int32(9080)
	AgentPortName      = "agent-port"
	AgentBinName       = "mcing-agent"

	// InstallToolsContainerName is the init container that copies mcing-agent to ToolsPath,
	// so that the minecraft container can run it as its preStop hook.
	InstallToolsContainerName = "mcing-install-tools"
	ToolsVolumeName           = "mcing-tools"
	ToolsPath                 = "/mcing-tools"

	// AgentLocalPort is the port of the gRPC API without TLS on the loopback address, for
	// kubectl port-forward and the preStop hook of the minecraft container.
	AgentLocalPort = int32(9081)
	// ServerStateAddress is the address in the Pod where run-lazymc tells mcing-agent
	// whether the server process exists.
	ServerStateAddress = "127.0.0.1:9082"
	// AgentTLSVolumeName and AgentTLSPath are the volume and the mount path of the certificate of mcing-agent.
	AgentTLSVolumeName = "agent-tls"
	AgentTLSPath       = "/etc/mcing-agent/tls"

	InitContainerName  = "mcing-init"
	ImagePrefix        = "ghcr.io/kmdkuk/"
	InitContainerImage = "mcing-init"
	InitCommand        = "mcing-init"
	// InitTerminationMessagePath is where mcing-init writes the hash of the configuration it copied.
	// Kubernetes reports the content in the status of the init container.
	InitTerminationMessagePath = "/dev/termination-log"

	DefaultServerImage = "itzg/minecraft-server:java8"
)

const (
	// EulaEnvName is the environment variable name for EULA.
	EulaEnvName = "EULA"
	// RconPasswordEnvName is the environment variable name for RCON password.
	RconPasswordEnvName = "RCON_PASSWORD"
	// RconPasswordSecretKey is the secret key for RCON password.
	RconPasswordSecretKey = "rcon-password"
	// ServerPortEnvName is the environment variable name for server port.
	ServerPortEnvName = "SERVER_PORT"
)

// server.properties.
const (
	WhitelistProps = "white-list"
	RconPortProps  = "rcon.port"
)

// mc-router.
const (
	// MCRouterAnnotation is the annotation key for mc-router external server name.
	MCRouterAnnotation = "mc-router.itzg.me/externalServerName"
	// MCRouterAppName is the app name for mc-router.
	MCRouterAppName = "mc-router"
	// MCRouterAppComponent is the app component for mc-router.
	MCRouterAppComponent = "gateway"
	// MCRouterPort is the port for mc-router.
	MCRouterPort = int32(25565)
	// MCRouterPortName is the port name for mc-router.
	MCRouterPortName = "minecraft"
	// MCRouterAPIPort is the API port for mc-router.
	MCRouterAPIPort = int32(8080)
	// MCRouterAPIPortName is the API port name for mc-router.
	MCRouterAPIPortName = "api"
)
