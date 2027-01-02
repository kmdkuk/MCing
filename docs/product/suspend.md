<!--
related:
  - api/v1alpha1/minecraft_types.go
  - internal/controller/minecraft_suspend.go
  - cmd/kubectl-mcing/cmd/suspend.go
  - internal/cli/suspend/
update_when: the suspend field, the Suspended condition, or the suspend and resume commands change
-->

# Suspend and resume

You can stop a server and start it again later without losing its data. While a server is suspended, its StatefulSet has zero replicas, so the server uses no CPU or memory. The PersistentVolumeClaim, the Services and the ConfigMaps are kept.

Suspend is different from [auto-pause](auto-pause.md). Auto-pause keeps the Pod running and starts the Minecraft process when a player connects. A suspended server has no Pod, and players cannot connect until you resume it.

## Suspending a server

Set `spec.suspend` to `true`:

```yaml
apiVersion: mcing.kmdkuk.com/v1alpha1
kind: Minecraft
metadata:
  name: minecraft-sample
spec:
  suspend: true
  # ...
```

Or use the [kubectl plugin](backup.md#installing-kubectl-mcing):

```console
$ kubectl mcing suspend minecraft-sample -n default
minecraft default/minecraft-sample suspended
```

Once you ask to suspend the server, its [`Ready` condition](monitoring.md#checking-whether-a-server-is-ready) becomes `False` with reason `Suspended`.

The command returns at once. The server stops when its Pod ends (see [Checking the state](#checking-the-state)).

The controller scales the StatefulSet `mcing-<name>` to zero replicas. It stops the server with the usual `preStop` hook, which saves the world. It also stops syncing [operators and whitelist](players.md) until the server is resumed.

## Resuming a server

Set `spec.suspend` to `false`, or run:

```console
$ kubectl mcing resume minecraft-sample -n default
minecraft default/minecraft-sample resumed
```

The controller scales the StatefulSet back to one replica.

## Checking the state

The `Suspended` condition in the status shows whether the server is suspended and why. It becomes `True` only after the Pod has stopped, so `preStop` has saved the world. Wait for it before you act on the volume:

```console
$ kubectl wait minecraft/minecraft-sample -n default --for=condition=Suspended
```

```console
$ kubectl get minecraft minecraft-sample -o jsonpath='{.status.conditions[?(@.type=="Suspended")]}'
{"lastTransitionTime":"2026-12-20T00:00:00Z","message":"The server is stopped and its StatefulSet has zero replicas","observedGeneration":2,"reason":"Manual","status":"True","type":"Suspended"}
```

| Status | Reason | Meaning |
| ------ | ------ | ------- |
| `True` | `Manual` | `spec.suspend` is `true` and the Pod has stopped |
| `True` | `Restore` | The annotation `mcing.kmdkuk.com/suspend` is `"true"` and the Pod has stopped. See [The restore lock](#the-restore-lock) |
| `False` | `Suspending` | The server is asked to stop and its Pod is still stopping. The message tells whether `spec.suspend` or the annotation asked for it |
| `False` | `NotSuspended` | The server runs |

The controller never changes `spec.suspend` or the annotation.

## The restore lock

The annotation `mcing.kmdkuk.com/suspend: "true"` on the `Minecraft` resource also stops the server. It is a lock for restoring a backup: it keeps the server stopped while something writes to the volume, without changing `spec.suspend`. Use `spec.suspend` to stop a server for any other purpose.

Set it before you write to the volume by hand, and remove it when you have finished:

```console
$ kubectl annotate minecraft minecraft-sample -n default mcing.kmdkuk.com/suspend=true
$ kubectl wait minecraft/minecraft-sample -n default --for=condition=Suspended
$ kubectl annotate minecraft minecraft-sample -n default mcing.kmdkuk.com/suspend-
```

The server stays stopped while either the annotation or `spec.suspend` asks for it. If both do, the reason is `Restore`, and it becomes `Manual` when the annotation is removed.
