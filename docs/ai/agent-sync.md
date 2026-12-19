---
related:
  - internal/minecraft/
  - pkg/agent/
  - pkg/server/
  - pkg/rcon/
  - pkg/proto/agentrpc.proto
  - cmd/mcing-agent/
update_when: the periodic sync, an agent RPC, or the RCON connection changes
---

# Agent and periodic sync

The controller never connects to RCON itself. It calls the mcing-agent sidecar over gRPC (port 9080), and the agent executes commands over RCON on `127.0.0.1`. For the RPCs, see [Agent RPC](../product/agentrpc.md).

| Caller | RPC | Purpose |
| ------ | --- | ------- |
| `MinecraftManager` (controller) | `SyncWhitelist`, `SyncOps` | Apply `spec.whitelist` and `spec.ops` |
| `kubectl mcing download` | `SaveOff`, `SaveAllFlush`, `SaveOn` | Consistent backup |
| `mcing-agent client stop` (`preStop` hook of `minecraft`) | `Stop` | [Graceful shutdown](../product/shutdown.md) |

Nothing in this repository calls `Reload`; the agent's own [watcher](config-flow.md) executes `/reload` directly.

## Periodic sync

`MinecraftManager.Update` starts one goroutine per `Minecraft` resource. At every `--check-interval` it reads the latest resource, connects to the IP of Pod `mcing-<name>-0`, and syncs the whitelist and then the operators. An error is logged and retried at the next interval. `Reconcile` calls `MinecraftManager.Stop` when the resource is not found or is being deleted, which ends the goroutine. It also calls `Stop` while the server is [suspended](reconcile.md#suspend), because there is no Pod to connect to. [Why not in `Reconcile`?](../adr/0001-sync-players-outside-reconcile.md)

- **Whitelist** (`pkg/server/sync.go`): switches the whitelist on or off if `white-list` in `/data/server.properties` differs from the spec. If enabled, adds and removes the difference between the spec and `/whitelist list`.
- **Operators**: adds and removes the difference between the spec and `/data/ops.json`. [Why read the file?](../adr/0002-read-ops-json-for-operators.md)

## Agent startup

The agent reads the RCON port from `/data/server.properties` and retries the connection with increasing waits, because the server takes time to open RCON. It serves gRPC only after the connection succeeds.

## RCON connection

The agent opens one RCON connection and wraps it in `rcon.SyncConsole`, shared by the gRPC handlers, the stopper and the watcher. The functions in `pkg/rcon` lock it for each command and its response, so concurrent RPCs do not get each other's responses. `rcon.Stop` keeps it locked until the server closes the connection.

## Shutdown

`server.Stopper` (`pkg/server/stop.go`) runs `save-all flush` and then `stop`, even if the save fails, and waits until the server closes the RCON connection. It runs at most once; later callers wait for the same result. Two triggers share it, because Kubernetes runs the `preStop` hook of `minecraft` and sends `SIGTERM` to the agent at the same time:

- the `Stop` RPC, called by `mcing-agent client stop` in the `preStop` hook
- `SIGTERM` to the agent. The agent stops serving gRPC only after the sequence ends, so the RPC is not cut off

The `minecraft` container runs the agent binary from the `mcing-tools` emptyDir, which the init container `mcing-install-tools` fills with `mcing-agent install-tools`. The agent never reconnects RCON, so after `Stop` it cannot control a restarted server until the agent itself restarts.

## Adding an RPC

1. Edit `pkg/proto/agentrpc.proto` and [regenerate](codegen.md)
2. Add the RCON command to `pkg/rcon` and the handler to `pkg/server`
3. Call it from `internal/minecraft` or the CLI
