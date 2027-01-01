# Ask run-lazymc whether the server sleeps

- Status: Accepted
- Date: 2027-01-01
- Related rules or tests: `pkg/serverstate`, `cmd/mcing-agent/cmd/run_lazymc_state_test.go`, `pkg/server/state_test.go`, `internal/minecraft/sleeping_test.go`, `internal/minecraft/sleeping_skip_test.go`, `internal/controller/minecraft_sleeping_test.go`, `e2e/autopause_test.go`

## Context

With auto-pause, lazymc stops the server process while nobody plays, and nothing outside the Pod knew it. The periodic sync tried RCON and logged an error at every interval. `kubectl mcing download` ran `pgrep java` in the server container, which depends on the image ([#1182](https://github.com/kmdkuk/mcing/issues/1182)).

## Decision

- `mcing-agent run-lazymc` tells on `127.0.0.1:9082` whether lazymc has a child process, and the agent reports it with the RPC `GetServerState`
- The periodic sync writes the `Sleeping` condition, and does not use RCON while the server sleeps
- `kubectl mcing download` calls the RPC itself through port-forward
- A state that cannot be determined is an error, `Unavailable` or `Unknown`, and never sleeping
- The condition has two writers. `Reconcile` writes what follows from the resource and the Pod: suspended, auto-pause disabled, and no running Pod to ask. The periodic sync writes what the agent tells. `Reconcile` leaves an observed value alone

## Reason

- The status message of lazymc (MOTD) can say that the server has stopped while it only answers slowly
- A refused connection to the server port or to RCON also happens while the server is starting
- The parent of the server process knows whether it exists, without anything from the server image
- A phase in `status` would mix this with the other states, which conditions report one by one. A reason of `Ready` cannot be used, because a sleeping server stays `Ready`
- The status can be out of date. A backup that skips `save-off` for a running server would be inconsistent, so the CLI asks the agent itself
- `Reconcile` cannot ask the agent without calling it at every reconciliation ([ADR 0001](0001-sync-players-outside-reconcile.md)), and the periodic sync does not run while the server is suspended. Both patch with an optimistic lock, so they do not remove each other's changes

## Consequences

- `run-lazymc` listens on port 9082 in the Pod. A mod of the server cannot use that port
- The condition is up to one `--check-interval` old. This includes a Pod that is replaced while the event of its deletion is missed
- An agent older than the controller has no RPC, and the condition is `Unknown`
