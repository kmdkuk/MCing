<!--
related:
  - cmd/mcing-controller/cmd/run.go
  - config/rbac/
  - config/certmanager/metrics_certificate.yaml
  - config/prometheus/monitor.yaml
  - charts/mcing/templates/metrics.yaml
  - internal/controller/minecraft_containers.go
  - internal/minecraft/metrics.go
  - internal/controller/minecraft_status.go
  - api/v1alpha1/minecraft_conditions.go
  - internal/minecraft/process.go
  - internal/minecraft/sleeping.go
  - pkg/rcon/rcon.go
  - pkg/rcon/tick.go
  - pkg/server/storage.go
update_when: the probes of the minecraft container, the Ready or Sleeping condition, the metrics exported by the controller, or the way to read them, change
-->

# Health checks and metrics

## Health checks

MCing sets a startup, a readiness and a liveness probe on the `minecraft` container.
A probe that you set on the `minecraft` container in `spec.podTemplate` is kept as is, so you can replace any of the three.

Without [auto-pause](auto-pause.md), the probes run `mc-health` of the [itzg/minecraft-server](https://docker-minecraft-server.readthedocs.io/en/latest/misc/healthcheck/) image, which pings the server with a status request.
If you use another image, set your own probes or provide an `mc-health` command.

| Probe | Period | Failures allowed | Effect |
| ----- | ------ | ---------------- | ------ |
| Startup | 10s | 90 (15 minutes) | The other probes start after the server answers once. A server that does not answer within 15 minutes is restarted |
| Readiness | 10s | 3 | The Pod is removed from the Service endpoints while the server does not answer |
| Liveness | 30s | 4 (2 minutes) | The container is restarted when the server stops answering |

Each probe times out after 10 seconds. If the first start of your server takes longer than 15 minutes, for example with many mods, set your own `startupProbe`:

```yaml
spec:
  podTemplate:
    spec:
      containers:
        - name: minecraft
          image: itzg/minecraft-server
          startupProbe:
            exec:
              command: ["mc-health"]
            periodSeconds: 10
            timeoutSeconds: 10
            failureThreshold: 180  # 30 minutes
```

With auto-pause, the Minecraft server is stopped while nobody plays, so `mc-health` would fail.
The probes then check that lazymc accepts TCP connections on port 25565.
lazymc starts the server only when a player joins, so the probes do not wake it.

## Checking whether a server is ready

The `Ready` condition of the `Minecraft` resource is `True` when players can join the server. You do not need to read the Pod or the Services.

```console
$ kubectl get minecraft
NAME               READY   SLEEPING   RESTART REQUIRED   AGE
minecraft-sample   True    False      False              3d
$ kubectl wait minecraft/minecraft-sample --for=condition=Ready --timeout=15m
```

The reason of the condition tells why the server is not ready. When several apply, the first in this table is reported.

| Status | Reason | Meaning |
| ------ | ------ | ------- |
| `False` | `Suspended` | The server is [suspended](suspend.md) |
| `False` | `PodNotFound` | The Pod of the server does not exist yet, or has gone |
| `False` | `Restarting` | A [restart](restart.md) was requested and the old Pod is still there |
| `False` | `PodTerminating` | The Pod is stopping |
| `True` | `ServerReady` | The Pod is ready |
| `False` | `PodFailed` | A container cannot start or has stopped with an error, or the Pod has failed |
| `False` | `PodStarting` | The containers have not all started yet |
| `False` | `ContainerNotReady` | The containers have started but the Pod is not ready, for example because the readiness probe fails |

While a container crash loops, the reason alternates between `PodFailed` and `PodStarting`.

With [auto-pause](auto-pause.md), the server stays `Ready` while it sleeps, because a player who joins wakes it.
The condition follows the readiness of the Pod, so a probe that you set yourself decides it.

## Checking whether a server is sleeping

The `Sleeping` condition is `True` while [auto-pause](auto-pause.md) has stopped the server process. A player who joins starts it.

| Status | Reason | Meaning |
| ------ | ------ | ------- |
| `True` | `AutoPaused` | The server process is stopped |
| `False` | `ServerRunning` | The server process exists, including while it starts or stops |
| `False` | `AutoPauseDisabled` | Auto-pause is disabled |
| `False` | `Suspended` | The server is [suspended](suspend.md) |
| `Unknown` | `AgentUnavailable` | mcing-agent has not told the state, for example because the Pod does not exist or is stopping, or the agent cannot be reached or is older than the controller |

The controller asks mcing-agent at every `--check-interval`, so the condition can be that old.
While the server sleeps, the controller does not use RCON, and applies changes of the whitelist and the operators after the server has started.

## Metrics

The controller exports the following metrics on its metrics endpoint (`--metrics-bind-address`, `/metrics`), see [Reading the metrics](#reading-the-metrics).
They are updated at every `--check-interval` by the periodic sync, which asks the agent for the players and the tick rate over RCON, and for the storage usage, which it reads from the data volume.

| Metric | Type | Labels | Description |
| ------ | ---- | ------ | ----------- |
| `mcing_players_online` | Gauge | `name`, `namespace` | Number of players online |
| `mcing_players_max` | Gauge | `name`, `namespace` | Maximum number of players |
| `mcing_ticks_per_second` | Gauge | `name`, `namespace` | Number of ticks per second, [measured or converted](#tick-rate) |
| `mcing_storage_used_bytes` | Gauge | `name`, `namespace` | Storage [used by the files](#storage-usage) in the data volume, in bytes |

The labels are the name and namespace of the `Minecraft` resource.
The players come from `/list`. Each metric is removed on its own when the controller cannot get its value, for example while the server starts.
While the server sleeps with auto-pause, there are no series of the players and the tick rate.
All series of a server are removed when the `Minecraft` resource is deleted.

### Tick rate

`mcing_ticks_per_second` holds one of two kinds of values, depending on what the server answers.

| Server | Command | Value |
| ------ | ------- | ----- |
| Spigot, Paper and others with `/tps` | `/tps` | Measured by the server, the average of the last minute. It can be a little over 20 |
| Vanilla 1.20.3 and later | `/tick query` | Converted from the average time per tick of recent ticks (100 in the output): `min(target, 1000 / milliseconds)` |
| Vanilla before 1.20.3 | None | No series |

A converted value tells what the server can keep up with, so it reacts faster than the 1-minute value and never exceeds the target tick rate. Keep this in mind when you compare servers of different types.

- While the game is sprinting (`/tick sprint`), the converted value has no upper limit
- While the game is frozen (`/tick freeze`), the converted value is normally the target, 20 by default. It is the rate of the server loop, not of the frozen world

A server without a value has no series. It is never 0 or 20 as a filler.

### Storage usage

`mcing_storage_used_bytes` is the sum of the blocks allocated to the files and directories in `/data`, like `du`.
The holes of sparse files are not counted, a file with several hard links is counted once, and symbolic links are not followed.
It does not tell the capacity of the volume.

It does not use RCON, so it is exported while the server sleeps with [auto-pause](auto-pause.md).
There is no series:

- While the server is [suspended](suspend.md)
- When a directory in `/data` cannot be read, for example one that a plugin creates for another user with mode 0700. The log of the controller has the path. `lost+found` directly in `/data` is an exception: if it cannot be read, its contents are not counted
- When reading the files takes longer than half of `--check-interval`, which is 30 seconds by default. Raise the interval on a slow volume with many files

## Reading the metrics

`/metrics` is served over HTTPS. Every request is authenticated and authorized by the Kubernetes API server.

| | Manifests (`install.yaml`) | Helm chart |
| - | - | - |
| Service, port 8443 | `mcing-controller-manager-metrics-service` | `<fullname>-metrics-service` |
| Secret of the certificate | `metrics-server-cert` | `<fullname>-metrics-server-cert` |
| ClusterRole of the readers | `mcing-metrics-reader` | `<fullname>-metrics-reader` |

`<fullname>` is described in [Deploying MCing](setup.md#values). The names below are those of the manifests.

A reader needs:

- The token of a ServiceAccount, sent as `Authorization: Bearer <token>`. Without it, the answer is `401`
- The ClusterRole `mcing-metrics-reader` bound to that ServiceAccount. Without it, the answer is `403`
- The CA that signed the certificate. The certificate has the DNS name `mcing-controller-manager-metrics-service.mcing-system.svc`

The certificate is signed by the [CA of mcing-agent](architecture.md#connection-between-the-controller-and-mcing-agent), which is valid for 10 years, so the CA does not change when the certificate is renewed.
It is the key `ca.crt` of the Secret `metrics-server-cert`. A reader in another namespace needs a copy of it, for example in a ConfigMap.
Share only `ca.crt`. Never share the Secret `mcing-agent-ca` (`<fullname>-agent-ca` with Helm), which has the private key of the CA.

For example, to read the metrics with a ServiceAccount `metrics-reader` in the namespace `default`:

```console
$ kubectl create serviceaccount metrics-reader -n default
$ kubectl create clusterrolebinding metrics-reader \
    --clusterrole=mcing-metrics-reader --serviceaccount=default:metrics-reader
$ kubectl -n mcing-system get secret metrics-server-cert -o jsonpath='{.data.ca\.crt}' | base64 -d > ca.crt
$ kubectl -n mcing-system port-forward svc/mcing-controller-manager-metrics-service 8443 &
$ curl --cacert ca.crt \
    --resolve mcing-controller-manager-metrics-service.mcing-system.svc:8443:127.0.0.1 \
    -H "Authorization: Bearer $(kubectl create token metrics-reader -n default)" \
    https://mcing-controller-manager-metrics-service.mcing-system.svc:8443/metrics
```

Set `--metrics-bind-address=0` to disable the endpoint.

### Prometheus Operator

With Helm, set `metrics.serviceMonitor.enabled=true` to create a ServiceMonitor. Add the labels that your Prometheus selects with `metrics.serviceMonitor.labels`:

```console
$ helm upgrade --install mcing oci://ghcr.io/kmdkuk/charts/mcing \
    --namespace mcing-system --create-namespace \
    --set metrics.serviceMonitor.enabled=true \
    --set metrics.serviceMonitor.labels.release=prometheus
```

With the manifests, `install.yaml` has no ServiceMonitor; download [config/prometheus/monitor.yaml](https://github.com/kmdkuk/MCing/blob/main/config/prometheus/monitor.yaml), change its namespace from `system` to `mcing-system`, and apply it.

The ServiceMonitor sends the token of the Prometheus ServiceAccount, so bind the reader ClusterRole to that ServiceAccount too.
It reads the CA from the Secret of the certificate, so the Prometheus Operator must be able to read that Secret in the namespace of the controller.
It sets `honorLabels`, so `namespace` stays the namespace of the `Minecraft` resource, as in the [table above](#metrics).

If you enable the ServiceMonitor before cert-manager has issued the certificate, the Prometheus Operator rejects it with `InvalidConfiguration` in its status until the Secret exists.
If it is still rejected after that, change the ServiceMonitor, for example `metrics.serviceMonitor.interval`, to make the operator read it again.
