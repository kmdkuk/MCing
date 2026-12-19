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

Nothing in this repository calls `Reload`; the agent's own [watcher](config-flow.md) executes `/reload` directly.

## Periodic sync

`MinecraftManager.Update` starts one goroutine per `Minecraft` resource. At every `--check-interval` it reads the latest resource, connects to the IP of Pod `mcing-<name>-0`, and syncs the whitelist and then the operators. An error is logged and retried at the next interval. `Reconcile` calls `MinecraftManager.Stop` when the resource is not found or is being deleted, which ends the goroutine. It also calls `Stop` while the server is [suspended](reconcile.md#suspend), because there is no Pod to connect to. [Why not in `Reconcile`?](../adr/0001-sync-players-outside-reconcile.md)

- **Whitelist** (`pkg/server/sync.go`): switches the whitelist on or off if `white-list` in `/data/server.properties` differs from the spec. If enabled, adds and removes the difference between the spec and `/whitelist list`.
- **Operators**: adds and removes the difference between the spec and `/data/ops.json`. [Why read the file?](../adr/0002-read-ops-json-for-operators.md)

## Agent startup

The agent reads the RCON port from `/data/server.properties` and retries the connection with increasing waits, because the server takes time to open RCON. It serves gRPC only after the connection succeeds.

## Adding an RPC

1. Edit `pkg/proto/agentrpc.proto` and [regenerate](codegen.md)
2. Add the RCON command to `pkg/rcon` and the handler to `pkg/server`
3. Call it from `internal/minecraft` or the CLI
