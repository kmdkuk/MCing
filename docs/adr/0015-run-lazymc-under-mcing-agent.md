# Run lazymc under mcing-agent to stop it on SIGTERM

- Status: Accepted
- Date: 2027-01-01
- Related rules or tests: `cmd/mcing-agent/cmd/run_lazymc_test.go`, `pkg/server/stop_test.go`, `e2e/graceful_shutdown_test.go`

## Context

With auto-pause, which is the default, lazymc was the main process of the `minecraft` container. lazymc 0.2.11, the latest release, handles only `SIGINT`, and the kernel does not deliver a signal without a handler to the first process of a container. So each Pod ran until the end of its termination grace period and was killed with exit code 137, in every state of the server. A player who joined after the server had stopped could start it again just before the kill. While the server was paused, the `preStop` hook also failed, because RCON refused connections ([#1181](https://github.com/kmdkuk/mcing/issues/1181)).

## Decision

- Run lazymc as a child of `mcing-agent run-lazymc`, which sends it `SIGINT` on `SIGTERM`
- Send `SIGINT` again only when lazymc has no child process. The first one makes lazymc stop a running server, and the next one makes lazymc exit
- With auto-pause, the `preStop` hook succeeds if RCON refuses connections or if the agent has already exited. Other errors, such as a failed authentication, still fail

## Reason

- A `SIGINT` from the `preStop` hook would need the process ID of lazymc, which is not 1 if the Pod shares its process namespace, and would end the container while its hook runs
- `lifecycle.stopSignal` of Kubernetes is not available in all supported versions. One `SIGINT` is also not enough for a running server
- lazymc sends `SIGTERM` to a server that is still stopping when it gets another `SIGINT`. This could end a start script before the server has saved the world
- A paused server was saved when lazymc stopped it. The agent cannot tell it from a starting one, but lazymc stops both on the signal
- The agent gets `SIGTERM` together with the hook. With nothing to stop, it exits before the hook connects

## Consequences

- A Pod with a paused server ends within seconds, and its container exits with code 0
- The command of the `minecraft` container changed, so upgrading MCing restarts each server with auto-pause once
- If the agent has crashed, the hook does not report it. lazymc still stops the server
- If lazymc handles `SIGTERM` in a later release, `run-lazymc` can be removed
