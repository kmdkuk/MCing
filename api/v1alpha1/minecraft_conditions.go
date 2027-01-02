package v1alpha1

// Condition types of Minecraft.
const (
	// ConditionRestartRequired tells whether the server runs with an older configuration than the current one.
	// Configuration files are copied to the server only when its Pod starts, so a change takes effect after a restart.
	ConditionRestartRequired = "RestartRequired"
	// ConditionSuspended is True when the server is stopped on purpose: its StatefulSet has zero replicas and its Pod is gone.
	// When it is True, the reason tells who suspended it.
	ConditionSuspended = "Suspended"
	// ConditionReady tells whether players can join the server.
	// It stays True while AutoPause has put the server to sleep, because a player who joins wakes it.
	ConditionReady = "Ready"
	// ConditionSleeping is True while AutoPause has stopped the server process. A player who joins starts it.
	ConditionSleeping = "Sleeping"
)

// Reasons of the RestartRequired condition.
const (
	// ReasonConfigChanged means that the configuration has changed since the Pod started.
	ReasonConfigChanged = "ConfigChanged"
	// ReasonConfigUpToDate means that the Pod started with the current configuration.
	ReasonConfigUpToDate = "ConfigUpToDate"
	// ReasonPodNotStarted means that the Pod does not exist or has not finished mcing-init yet.
	// The Pod will start with the current configuration.
	ReasonPodNotStarted = "PodNotStarted"
	// ReasonConfigHashUnknown means that mcing-init did not record the hash of the configuration it copied,
	// for example because the Pod started with an older version of mcing-init.
	ReasonConfigHashUnknown = "ConfigHashUnknown"
)

// Reasons of the Suspended condition.
const (
	// SuspendedReasonManual means that spec.suspend is true and the server has stopped.
	SuspendedReasonManual = "Manual"
	// SuspendedReasonRestore means that the annotation mcing.kmdkuk.com/suspend, the lock of a restore,
	// is "true" and the server has stopped. It takes precedence over SuspendedReasonManual.
	SuspendedReasonRestore = "Restore"
	// SuspendedReasonSuspending means that the server is asked to stop and its Pod still exists.
	// The message tells what asked for it.
	SuspendedReasonSuspending = "Suspending"
	// SuspendedReasonNotSuspended means that nothing suspends the server.
	SuspendedReasonNotSuspended = "NotSuspended"
)

// Reasons of the Ready condition.
const (
	// ReadyReasonServerReady means that the Pod of the server is ready.
	ReadyReasonServerReady = "ServerReady"
	// ReadyReasonSuspended means that the server is suspended, whether its Pod still exists or not.
	ReadyReasonSuspended = "Suspended"
	// ReadyReasonRestarting means that the server is asked to restart and the Pod from before the request still exists.
	ReadyReasonRestarting = "Restarting"
	// ReadyReasonPodNotFound means that the Pod of the server does not exist.
	ReadyReasonPodNotFound = "PodNotFound"
	// ReadyReasonPodTerminating means that the Pod of the server is being deleted.
	ReadyReasonPodTerminating = "PodTerminating"
	// ReadyReasonPodFailed means that the Pod, or one of its containers, has failed to start or has stopped with an error.
	ReadyReasonPodFailed = "PodFailed"
	// ReadyReasonPodStarting means that the containers of the Pod have not all started yet.
	ReadyReasonPodStarting = "PodStarting"
	// ReadyReasonContainerNotReady means that the containers have started but the Pod is not ready.
	ReadyReasonContainerNotReady = "ContainerNotReady"
)

// Reasons of the Sleeping condition.
const (
	// SleepingReasonAutoPaused means that AutoPause has stopped the server process.
	SleepingReasonAutoPaused = "AutoPaused"
	// SleepingReasonServerRunning means that the server process exists, including while it starts or stops.
	SleepingReasonServerRunning = "ServerRunning"
	// SleepingReasonAutoPauseDisabled means that AutoPause is disabled, so the server never sleeps.
	SleepingReasonAutoPauseDisabled = "AutoPauseDisabled"
	// SleepingReasonSuspended means that the server is suspended.
	SleepingReasonSuspended = "Suspended"
	// SleepingReasonAgentUnavailable means that mcing-agent has not told the state of the server.
	SleepingReasonAgentUnavailable = "AgentUnavailable"
)
