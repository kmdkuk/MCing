---
related:
  - internal/controller/minecraft_controller.go
  - internal/controller/minecraft_configmap.go
  - internal/controller/minecraft_statefulset.go
  - internal/controller/minecraft_containers.go
  - internal/controller/minecraft_service.go
  - internal/controller/minecraft_secret.go
  - internal/controller/minecraft_suspend.go
  - internal/controller/minecraft_restart.go
  - internal/controller/minecraft_status.go
  - internal/controller/minecraft_address.go
  - internal/controller/minecraft_agent_cert.go
  - internal/controller/agent_client_controller.go
  - internal/controller/secret_cache.go
  - api/v1alpha1/minecraft_validation.go
  - api/v1alpha1/minecraft_webhook.go
update_when: the order of reconciliation, created resources, watched objects, validation rules, or webhook behavior change
---

# Reconciling a Minecraft resource

A `Minecraft` resource first passes the webhook (`api/v1alpha1/minecraft_webhook.go`), which rejects invalid specs. The defaulting webhook sets nothing; defaults come from `+kubebuilder:default` markers in the CRD.

Validation requires:

- a volume claim template named `minecraft-data`, or `existingDataClaimName` instead. With `existingDataClaimName`, `volumeClaimTemplates` must be empty, the claim name must be a valid object name, and the pod template must not define a volume named `minecraft-data`
- on update, that `volumeClaimTemplates` is not changed, and `existingDataClaimName` is not set, changed or removed. See [ADR 0007](../adr/0007-existing-data-claim.md)
- a container named `minecraft` with the `EULA` environment variable
- that the container does not use the reserved ports 25565 and 25575, or their names

## Steps

`Reconcile` in `internal/controller/minecraft_controller.go` runs these in order and returns on the first error. If the resource is not found or is being deleted, it stops the periodic sync, removes the finalizer `mcing.kmdkuk.com/finalizer` if present, and returns.

| Step | File | Result |
| ---- | ---- | ------ |
| 0 | `minecraft_controller.go` | Adds the finalizer `mcing.kmdkuk.com/finalizer` if it is missing |
| 1 | `minecraft_configmap.go` | ConfigMap `mcing-<name>`. See [Config flow](config-flow.md) |
| 2 | `minecraft_secret.go` | Secret `mcing-<name>-rcon-password`. Skipped if `rconPasswordSecretName` is set. An existing password is kept |
| 3 | `minecraft_service.go` | Services `mcing-<name>-headless` and `mcing-<name>` |
| 4 | `minecraft_agent_cert.go` | cert-manager Certificate `mcing-agent.<namespace>.<name>` in the controller namespace, and its issued Secret copied to `mcing-<name>-agent-tls`. Until cert-manager issues it, `Reconcile` writes the status of steps 6 and 7, stops here and requeues after 10 seconds |
| 5 | `minecraft_statefulset.go`, `minecraft_containers.go` | StatefulSet `mcing-<name>` with one replica, or zero if [suspended](#suspend) or [restarting](#restart). Mounts `mcing-<name>-agent-tls` into mcing-agent |
| 6 | `minecraft_suspend.go` | `Suspended` condition in `status.conditions`. It is `True` only when the Pod is gone |
| 7 | `minecraft_status.go`, `minecraft_address.go` | Conditions `RestartRequired`, `Ready` and `Sleeping` in `status.conditions`, and [`status.address`](#address), patched together through the status subresource |
| 8 | `internal/minecraft/manager.go` | Starts the [periodic sync](agent-sync.md) if it is not running yet, or stops it if suspended |

Steps 1 to 5 use `ctrl.CreateOrUpdate`. Except for the Certificate and its Secret in the controller namespace, they set the `Minecraft` resource as the owner. With `--zap-log-level=debug`, steps 3 and 5 log a diff of the changed spec.

On deletion, the finalizer deletes the Certificate and the issued Secret in the controller namespace, because owner references cannot cross namespaces. The Certificate is handled as `unstructured`, so the cert-manager Go module is not a dependency. Why this layout: [ADR 0008](../adr/0008-mutual-tls-for-agent-grpc.md).

## Data volume

With `volumeClaimTemplates`, the StatefulSet creates the claim `minecraft-data-mcing-<name>-0`, owned by the `Minecraft` resource. With `existingDataClaimName`, the StatefulSet has no claim template, and the Pod gets a volume `minecraft-data` that refers to that claim. MCing never owns or deletes it.

## Suspend

`suspendReason` in `minecraft_suspend.go` decides whether the server must be stopped and the reason of the `Suspended` condition. Only `spec.suspend` (reason `Manual`) exists now. Automatic suspension and the lock of restore will add their own sources there, without writing the spec. [Why split by actor?](../adr/0003-split-suspend-by-actor.md)

The condition is `True` only when Pod `mcing-<name>-0` is gone. Until then the reason is `Suspending`. The deletion of the Pod triggers the reconcile that sets it to `True`, through the Pod watch.

The condition is written with a merge patch of the status subresource, only when it changes. `status.conditions` is a list of `metav1.Condition` keyed by `type`; add other conditions to it.

## Restart

The controller writes `spec.restartRequestedAt` (UTC, RFC 3339) to the annotation `mcing.kmdkuk.com/restart-requested-at` of the Pod template, so a Pod records the request that it started with. `restartPending` in `minecraft_restart.go` is true while the Pod exists with another value. The StatefulSet then has zero replicas, and one again when the deletion of the Pod triggers a reconcile. Removing the field keeps the annotation and restarts nothing. [Why?](../adr/0012-restart-request-in-spec.md)

## Pod template

The StatefulSet is built from `spec.podTemplate`. Only the container named `minecraft` is taken from its `containers`; any other container is dropped, and `mcing-agent` is added. `mcing-init` and then `mcing-install-tools` run before the init containers of the user. The `lifecycle` of `minecraft` is replaced by a `preStop` hook for [graceful shutdown](../product/shutdown.md). With `autoPause`, its command is `mcing-agent run-lazymc`, see [Shutdown](agent-sync.md#with-auto-pause). `terminationGracePeriodSeconds` defaults to 30 when the template does not set it.

`setDefaultProbes` in `minecraft_containers.go` sets the startup, readiness and liveness probes of the `minecraft` container, keeping any probe that the user set. They run `mc-health` of the itzg image. With `autoPause`, they open a TCP connection to port 25565 instead, because `mc-health` checks `SERVER_PORT`, which is the server behind lazymc and is stopped while lazymc sleeps. See [Health checks](../product/monitoring.md#health-checks).

## Status

`RestartRequired` compares `config.HashConfigData` of the ConfigMap `mcing-<name>` with the hash that mcing-init wrote to its termination message when the Pod `mcing-<name>-0` started. See [ADR 0004](../adr/0004-record-config-hash-in-init-termination-message.md).

| Status | Reason | When |
| ------ | ------ | ---- |
| `True` | `ConfigChanged` | The hashes differ |
| `False` | `ConfigUpToDate` | The hashes are equal |
| `False` | `PodNotStarted` | The Pod does not exist, or mcing-init has not succeeded yet |
| `Unknown` | `ConfigHashUnknown` | mcing-init succeeded without a hash, for example an older image |

`Ready` tells whether players can join. It is derived from the `Minecraft` resource and the Pod by `readyCondition`. The rows are checked from the top, and the first that matches wins.

| Status | Reason | When |
| ------ | ------ | ---- |
| `False` | `Suspended` | `suspendReason` asks to stop the server, whatever the Pod is |
| `False` | `PodNotFound` | The Pod does not exist |
| `False` | `Restarting` | `restartPending`: the Pod started before the current restart request |
| `False` | `PodTerminating` | The Pod is being deleted |
| `True` | `ServerReady` | The `Ready` condition of the Pod is `True` |
| `False` | `PodFailed` | An init or other container waits for a reason other than none, `ContainerCreating` or `PodInitializing`, or has terminated with a non-zero exit code, or the Pod phase is `Failed` |
| `False` | `PodStarting` | A container of the Pod has not started |
| `False` | `ContainerNotReady` | Otherwise |

The message never includes the message of the kubelet, which keeps changing during a back-off.

`Sleeping` tells whether auto-pause has stopped the server process. It has two writers: `sleepingCondition` here, and the [periodic sync](agent-sync.md#sleeping-servers), which writes what mcing-agent tells. The rows are checked from the top. [Why?](../adr/0016-ask-run-lazymc-whether-server-sleeps.md)

| Status | Reason | When | Writer |
| ------ | ------ | ---- | ------ |
| `False` | `Suspended` | `suspendReason` asks to stop the server | `Reconcile` |
| `False` | `AutoPauseDisabled` | `spec.autoPause.enabled` is `false` | `Reconcile` |
| `Unknown` | `AgentUnavailable` | The Pod does not exist or is being deleted | `Reconcile` |
| `Unknown` | `AgentUnavailable` | There is no condition yet, or its reason is `Suspended` or `AutoPauseDisabled` | `Reconcile` |
| `True` | `AutoPaused` | The agent says that the server sleeps | Periodic sync |
| `False` | `ServerRunning` | The agent says that the server process exists | Periodic sync |
| `Unknown` | `AgentUnavailable` | The agent cannot be asked, or cannot tell | Periodic sync |

Otherwise `Reconcile` leaves the condition as it is, including its `observedGeneration`.

### Address

`serverAddress` in `minecraft_address.go` sets `status.address` to where players connect, whether the server is running or not.

| Type | Host | Port | Read from |
| ---- | ---- | ---- | --------- |
| `MCRouter` | `externalHostname` or `<name>.<namespace>.<default-domain>` | The node port if the Service is a `NodePort`, otherwise its port | Service `mc-router`, when mc-router is enabled |
| `LoadBalancer` | Hostname or IP of the first ingress that has one | 25565 | Service `mcing-<name>` |
| `NodePort` | Empty, because the controller cannot know which address of the nodes players can reach | The node port | Service `mcing-<name>` |

The address is not set for a `ClusterIP` Service without mc-router, or while the Service, the node port or the load balancer address does not exist yet.

## What triggers reconciliation

- Changes of a `Minecraft` resource, or of the StatefulSet, Services, ConfigMap and Secrets it owns
- Changes of a Pod with the labels of MCing, mapped by `app.kubernetes.io/instance`. The Pod is owned by the StatefulSet. An update passes only if the configuration hash, or the status, reason or message of `Ready` that follow from the Pod, change
- With mc-router enabled, changes of the Service `mc-router`, mapped to every `Minecraft` resource. An update passes only if the port that players connect to changes
- Changes of a Secret in the controller namespace with the labels `mcing.kmdkuk.com/minecraft-namespace` and `mcing.kmdkuk.com/minecraft-name`, which cert-manager issues for mcing-agent
- Changes of the ConfigMap named in `serverPropertiesConfigMapName`. The one named in `otherConfigMapName` is not watched

## Cache of Secrets

`NewCacheOptions` in `secret_cache.go` limits the Secrets in the cache of the manager: all of them in the controller namespace, and elsewhere only those with the label `app.kubernetes.io/created-by=mcing-controller`. Put this label on every Secret that the controller creates in another namespace, or its changes trigger nothing.

Both reconcilers of Secrets use `secretClient`, whose `Get` reads from the API server when the Secret is not in the cache. `List` reads only the cache. [Why?](../adr/0021-cache-only-managed-secrets.md)

## Clients of mcing-agent

`AgentClientReconciler` in `agent_client_controller.go` is a separate controller, named `agent-client`. It watches only Secrets:

- a Secret in the controller namespace with the label `mcing.kmdkuk.com/agent-client-namespace`, which cert-manager issues for a registered client
- a copy of it in another namespace, with the label `mcing.kmdkuk.com/agent-client-copy=true`

It copies the issued Secret to the namespace in the label, under the same name, and deletes the copies with that name in other namespaces. The copies are not owned by anything, so it deletes them when the issued Secret or its label is removed. It copies only a certificate of a client (`validateClientCertificate`), and never overwrites a Secret that is not a copy. If the copy cannot be made because of such a Secret or a missing namespace, it tries again after a minute. [Why?](../adr/0011-agent-client-certificates.md)

## Pitfall

Some code dereferences `spec.autoPause.enabled` without a nil check, relying on the CRD default. Set it explicitly in unit tests that do not go through the API server. New code uses `Minecraft.AutoPauseEnabled`, which treats nil as enabled.
