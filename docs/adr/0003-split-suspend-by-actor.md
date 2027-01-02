# Split suspension by who requests it

- Status: Accepted
- Date: 2026-12-20
- Related rules or tests: `internal/controller/minecraft_suspend.go`, `internal/controller/minecraft_suspend_test.go`

## Context

Several features need to stop a server by scaling its StatefulSet to zero replicas while keeping its data:

- A user stops and starts a server by hand
- The controller stops an idle server and starts it again ([#831](https://github.com/kmdkuk/MCing/issues/831), [#51](https://github.com/kmdkuk/MCing/issues/51))
- `kubectl mcing restore` stops the server while it writes the backup to the volume ([#40](https://github.com/kmdkuk/MCing/issues/40))

If all of them used one flag, each actor could undo the others. An automatic resume would start a server that the user stopped, and the end of a restore would start a server that was suspended before it.

## Decision

Each actor records its request in its own place:

| Actor | Where | Reason of the `Suspended` condition |
| ----- | ----- | ----------------------------------- |
| User | `spec.suspend` | `Manual` |
| Controller, for idle servers | `status`, written only by the controller | `Idle` |
| `kubectl mcing restore` | Annotation `mcing.kmdkuk.com/suspend`, removed when the restore ends | `Restore` |

The controller stops the server if any of them asks for it, and only these actors change their own place. The `Suspended` condition in `status.conditions` reports whether the server is suspended and which request wins. The annotation wins over `spec.suspend`, so that a lock, even one left behind, is visible. While the Pod is still stopping, the reason is `Suspending` and the message names the request ([#1172](https://github.com/kmdkuk/MCing/issues/1172)). The reason `Idle` does not exist yet; it is added with its feature.

## Reason

- The intent of a user is desired state, so it belongs in the spec. Kubernetes does the same with `spec.suspend` of Job and CronJob and `spec.paused` of Deployment, and Flux with `spec.suspend`
- A spec field is validated by the CRD schema, has a default, and is listed by `kubectl explain` and in the [API reference](../product/crd_minecraft.md). An annotation has none of these
- The controller should not write the spec, because it would conflict with the user and with tools such as GitOps that apply the spec. Automatic suspension is observed state, so it goes in the status
- A restore is a short operation of a tool. An annotation lets it lock the server without touching the intent of the user, and removing it restores the previous state
- With one place per actor, a flag is never fought over by several actors, and an automatic resume never overrides a manual suspend
