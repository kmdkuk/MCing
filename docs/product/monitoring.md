<!--
related:
  - internal/controller/minecraft_containers.go
  - internal/minecraft/metrics.go
  - internal/controller/minecraft_status.go
  - api/v1alpha1/minecraft_conditions.go
  - internal/minecraft/process.go
  - pkg/rcon/rcon.go
update_when: the probes of the minecraft container, the Ready condition, or the metrics exported by the controller, change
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
NAME               READY   RESTART REQUIRED   AGE
minecraft-sample   True    False              3d
$ kubectl wait minecraft/minecraft-sample --for=condition=Ready --timeout=15m
```

The reason of the condition tells why the server is not ready. When several apply, the first in this table is reported.

| Status | Reason | Meaning |
| ------ | ------ | ------- |
| `False` | `Suspended` | The server is [suspended](suspend.md) |
| `False` | `PodNotFound` | The Pod of the server does not exist yet, or has gone |
| `False` | `PodTerminating` | The Pod is stopping |
| `True` | `ServerReady` | The Pod is ready |
| `False` | `PodFailed` | A container cannot start or has stopped with an error, or the Pod has failed |
| `False` | `PodStarting` | The containers have not all started yet |
| `False` | `ContainerNotReady` | The containers have started but the Pod is not ready, for example because the readiness probe fails |

While a container crash loops, the reason alternates between `PodFailed` and `PodStarting`.

With [auto-pause](auto-pause.md), the server stays `Ready` while it sleeps, because a player who joins wakes it.
The condition follows the readiness of the Pod, so a probe that you set yourself decides it.

## Metrics

The controller exports the following metrics on its metrics endpoint (`--metrics-bind-address`, `/metrics`).
They are updated at every `--check-interval` by the periodic sync, which asks the agent for the result of `/list` over RCON.

| Metric | Type | Labels | Description |
| ------ | ---- | ------ | ----------- |
| `mcing_players_online` | Gauge | `name`, `namespace` | Number of players online |
| `mcing_players_max` | Gauge | `name`, `namespace` | Maximum number of players |

The labels are the name and namespace of the `Minecraft` resource.
A series is removed when the controller cannot get the number of players, for example while the server starts or is paused by auto-pause, and when the `Minecraft` resource is deleted.
