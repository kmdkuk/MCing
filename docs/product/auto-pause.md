<!--
related:
  - internal/controller/lazymc.toml.tmpl
  - internal/controller/minecraft_containers.go
  - internal/controller/minecraft_configmap.go
  - cmd/mcing-agent/cmd/run_lazymc.go
  - pkg/serverstate/
  - Dockerfile
update_when: the autoPause fields, the lazymc configuration, the command of the minecraft container, or the ports and probes of a paused server change
-->

# Auto-pause

MCing can stop a server while nobody is playing, using [lazymc](https://github.com/timvisee/lazymc). This reduces the resources used by idle servers.

> [!NOTE]
> Auto-pause is enabled by default. Set `autoPause.enabled: false` to disable it.

```yaml
apiVersion: mcing.kmdkuk.com/v1alpha1
kind: Minecraft
metadata:
  name: minecraft-sample
spec:
  autoPause:
    enabled: true
    timeoutSeconds: 300  # Pause after 5 minutes of inactivity (default)
  # ... other fields
```

## How it works

1. The `mcing-init` container copies the lazymc binary bundled in its image, and the generated `lazymc.toml`, into a volume shared with the `minecraft` container.
2. lazymc runs in the `minecraft` container, listens on port 25565 and proxies connections to the Minecraft server.
3. The Minecraft server starts when a player connects.
4. After `timeoutSeconds` without players, lazymc stops the Minecraft server. It starts again when the next player connects.

The [`Ready` condition](monitoring.md#checking-whether-a-server-is-ready) stays `True` while the server sleeps, because a player who joins wakes it.
The [`Sleeping` condition](monitoring.md#checking-whether-a-server-is-sleeping) tells whether the server is sleeping:

```console
$ kubectl get minecraft minecraft-sample -o jsonpath='{.status.conditions[?(@.type=="Sleeping")].status}'
True
```

## What changes in the Pod

- The Minecraft server listens on port 25566 instead of 25565. MCing sets `SERVER_PORT=25566` on the `minecraft` container and overwrites any `SERVER_PORT` you specify.
- `command` and `args` of the `minecraft` container are replaced to run lazymc under `mcing-agent run-lazymc`, which stops it when the Pod is deleted. See [Graceful shutdown](shutdown.md#with-auto-pause). Your own `command` and `args`, or `/start` if `command` is not set, are used by lazymc to start the server.
- `mcing-agent run-lazymc` listens on `127.0.0.1:9082` and tells mcing-agent whether the server process exists. A plugin or mod of the server cannot use that port
- The startup, readiness and liveness probes check that port 25565 accepts TCP connections, because `mc-health` fails while the server is paused. Probes that you set yourself are kept. See [Health checks](monitoring.md#health-checks).
