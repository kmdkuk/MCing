package v1alpha1

// Condition types of Minecraft.
const (
	// ConditionRestartRequired tells whether the server runs with an older configuration than the current one.
	// Configuration files are copied to the server only when its Pod starts, so a change takes effect after a restart.
	ConditionRestartRequired = "RestartRequired"
	// ConditionSuspended is True when the server is stopped on purpose: its StatefulSet has zero replicas and its Pod is gone.
	// When it is True, the reason tells who suspended it.
	ConditionSuspended = "Suspended"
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
	// SuspendedReasonSuspending means that the server is asked to stop and its Pod still exists.
	SuspendedReasonSuspending = "Suspending"
	// SuspendedReasonNotSuspended means that nothing suspends the server.
	SuspendedReasonNotSuspended = "NotSuspended"
)
