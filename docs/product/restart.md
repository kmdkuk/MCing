<!--
related:
  - api/v1alpha1/minecraft_types.go
  - internal/controller/minecraft_restart.go
  - cmd/kubectl-mcing/cmd/restart.go
  - internal/cli/restart/
update_when: the restartRequestedAt field, the Restarting reason, or the restart command changes
-->

# Restart

You can restart a server without deleting its Pod. The server is stopped with the usual [graceful shutdown](shutdown.md), which saves the world, and then started again. Use it to apply a configuration that needs a [restart](server-config.md#knowing-when-a-restart-is-required).

## Restarting a server

Use the [kubectl plugin](backup.md#installing-kubectl-mcing):

```console
$ kubectl mcing restart minecraft-sample -n default
minecraft default/minecraft-sample restart requested
```

Or set `spec.restartRequestedAt` to the current time:

```console
$ kubectl patch minecraft minecraft-sample -n default --type merge \
  -p "{\"spec\":{\"restartRequestedAt\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}}"
```

The server restarts once for each new value, even if the time is in the past or in the future. Values are compared in whole seconds. Removing the field does not restart it. The controller never changes the field.

## Waiting for the restart

The [`Ready` condition](monitoring.md#checking-whether-a-server-is-ready) becomes `True` again when the restarted server accepts players. You can wait for it right after the request:

```console
$ kubectl wait minecraft/minecraft-sample -n default --for=condition=Ready --timeout=15m
```

On the way, the condition is `False` with these reasons:

| Reason | Meaning |
| ------ | ------- |
| `Restarting` | The Pod from before the request is still there |
| `PodNotFound`, `PodStarting`, `ContainerNotReady` | The new Pod is starting |
| `PodFailed` | A container cannot start or has stopped with an error |

## Suspended servers

A [suspended](suspend.md) server stays stopped. The request takes effect when you resume it: the server starts once. `kubectl mcing restart` refuses a suspended server.

## Auto-pause

With [auto-pause](auto-pause.md), the restarted Pod does not start the Minecraft process until a player joins.

## GitOps

If a GitOps tool manages the `Minecraft` resource, it may own `spec.restartRequestedAt` and revert your change. Going back to an older value restarts the server again. Set the value in the repository instead, or tell the tool to ignore the field.
