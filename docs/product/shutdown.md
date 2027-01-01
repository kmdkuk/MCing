<!--
related:
  - internal/controller/minecraft_containers.go
  - internal/controller/minecraft_statefulset.go
  - cmd/mcing-agent/
  - pkg/server/stop.go
update_when: the preStop hook, the shutdown sequence of the agent, or the default termination grace period change
-->

# Graceful shutdown

When a server Pod is deleted, for example by a [restart](restart.md), `kubectl rollout restart` or a node drain, MCing saves the world and stops the Minecraft server before Kubernetes sends `SIGTERM` to it.

1. The init container `mcing-install-tools` copies the `mcing-agent` binary to the `mcing-tools` volume, mounted at `/mcing-tools` in the `minecraft` container
2. When the Pod is deleted, the `preStop` hook of the `minecraft` container runs `/mcing-tools/mcing-agent client stop`
3. The command calls the `Stop` [RPC](agentrpc.md) of the `mcing-agent` sidecar, which runs `save-all flush` and then `stop` over RCON. It sends `stop` even if `save-all flush` fails, because the server also saves the world while it stops
4. The hook returns when the server has closed the RCON connection, that is, when it has stopped. Then Kubernetes sends `SIGTERM`

The `mcing-agent` sidecar also receives `SIGTERM` when the Pod is deleted. It runs the same sequence and exits only after the server has stopped, so the `Stop` call is not cut off. Both share one run of the sequence. If only the `minecraft` container restarts, for example after a failed liveness probe, the sequence runs again for the new server when the Pod is deleted later. If the new server does not accept RCON connections yet, it gets only `SIGTERM`. Without auto-pause, if the agent finishes the sequence and exits before the hook connects to it, the Pod gets a `FailedPreStopHook` event. The event is harmless, because the server has already stopped.

With a vanilla server, the log of the `minecraft` container shows the steps:

```text
[Server thread/INFO]: Saving the game (this may take a moment!)
[Server thread/INFO]: Stopping the server
```

## With auto-pause

With [auto-pause](auto-pause.md), lazymc runs the Minecraft server, and `mcing-agent run-lazymc` is the main process of the `minecraft` container. It makes lazymc exit when Kubernetes sends `SIGTERM`, which lazymc does not handle itself.

| Server when the Pod is deleted | What happens |
| ------------------------------ | ------------ |
| Running | The `preStop` hook saves the world and stops the server as above, then lazymc exits |
| Paused | The world was saved when the server was paused. The hook succeeds without doing anything, and lazymc exits at once |
| Starting | The server does not accept RCON connections yet, so the hook succeeds without doing anything. lazymc then stops the server and exits |

The `minecraft` container exits with code 0, usually within a few seconds.

## Termination grace period

Kubernetes kills every container when `terminationGracePeriodSeconds` has passed since the deletion, even if the server is still saving. MCing sets it to 30 seconds unless you set it in the Pod template. Raise it for large worlds:

```yaml
apiVersion: mcing.kmdkuk.com/v1alpha1
kind: Minecraft
metadata:
  name: minecraft-sample
spec:
  podTemplate:
    spec:
      terminationGracePeriodSeconds: 300
      containers:
        - name: minecraft
          image: itzg/minecraft-server
          env:
            - name: EULA
              value: "true"
  # ...
```

## Limitations

- MCing replaces the `lifecycle` of the `minecraft` container with its own `preStop` hook
- The `minecraft` image must be able to run a statically linked Linux binary, which most images can
- With auto-pause, a start script in `command` should run the server with `exec`. lazymc signals only the process it started, so a server that is still starting behind a script can be killed
- If the hook fails, for example because RCON rejects the password or, without auto-pause, the agent is not ready, Kubernetes records an event and sends `SIGTERM` as usual
