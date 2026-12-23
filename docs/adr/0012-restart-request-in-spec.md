# Request a restart with a time in the spec

- Status: Accepted
- Date: 2026-12-24
- Related rules or tests: `internal/controller/minecraft_restart_test.go`, `internal/cli/restart/restart_test.go`, `e2e/restart_test.go`

## Context

Some configuration takes effect only when the Pod starts, and users restarted a server by deleting its Pod or by suspending and resuming it. A client could not tell when the restart finished ([#1186](https://github.com/kmdkuk/mcing/issues/1186)).

## Decision

- Add `spec.restartRequestedAt`. A value other than the one the Pod started with restarts the server. The controller writes the value as an annotation on the Pod template, so the Pod records it
- While the Pod has another value, give the StatefulSet zero replicas, and one replica after the Pod has gone. Suspension still wins
- Report the restart with the reason `Restarting` of the `Ready` condition, without a new condition

## Reason

- A change of the spec increases `generation`, so `Ready=True` with the current `observedGeneration` means that the restart finished. An annotation on the `Minecraft` resource would not
- Deleting the Pod would need the permission to delete Pods in every namespace
- A rolling update caused by the annotation is not enough: with `OrderedReady`, a StatefulSet does not replace a Pod that is not Ready, so a hung or crash-looping server would never restart
- The request is level-based and idempotent: a repeated or restarted reconciliation does not restart the server again
- The value is only compared for equality, so the clocks of the client and the cluster do not matter

## Consequences

- The server is down from the request until the new Pod is ready
- A time in the future does not schedule a restart
- A tool that owns the spec, such as a GitOps tool, may revert a value set by hand, which restarts the server again if the tool puts back another value
