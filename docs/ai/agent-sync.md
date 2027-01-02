---
related:
  - internal/minecraft/
  - pkg/agent/
  - pkg/server/
  - pkg/rcon/
  - pkg/proto/agentrpc.proto
  - pkg/tlsconfig/
  - pkg/serverstate/
  - cmd/mcing-agent/
update_when: the periodic sync, an agent RPC, the RCON connection, or the TLS of the gRPC connection changes
---

# Agent and periodic sync

The controller never connects to RCON itself. It calls the mcing-agent sidecar over gRPC (port 9080), and the agent executes commands over RCON on `127.0.0.1`. For the RPCs, see [Agent RPC](../product/agentrpc.md).

## TLS

The agent serves the same gRPC service on two listeners ([Why?](../adr/0008-mutual-tls-for-agent-grpc.md)):

| Listener | Flag | Security | Used by |
| -------- | ---- | -------- | ------- |
| `:9080` | `--address`, `--tls-cert-dir` | Mutual TLS and [authorization](#authorization). Without `--tls-cert-dir`, neither | Controller and [registered clients](../product/agent-clients.md) |
| `127.0.0.1:9081` | `--local-address` | None, loopback only | `kubectl mcing download` through port-forward, and the `preStop` hook of `minecraft` |

`pkg/tlsconfig` builds both TLS configurations from `tls.crt`, `tls.key` and `ca.crt` in a directory and reloads them when the files change. The agent requires a client certificate with the `client auth` usage. The controller (`pkg/agent`) dials the Pod IP and verifies `Minecraft.AgentDNSName()`. Where the certificates come from: [Reconcile](reconcile.md). Tests issue certificates with `pkg/tlsconfig/tlsconfigtest`.

| Caller | RPC | Purpose |
| ------ | --- | ------- |
| `MinecraftManager` (controller) | `GetServerState` | Whether auto-pause has stopped the server process, for the [`Sleeping` condition](reconcile.md#status). No RCON |
| `MinecraftManager` (controller) | `SyncWhitelist`, `SyncOps` | Apply `spec.whitelist` and `spec.ops` with their mode. Not called for a field that is not set |
| `MinecraftManager` (controller) | `GetPlayerList` | Players online, from `/list`, for [metrics](#metrics) |
| `MinecraftManager` (controller) | `GetTickRate` | Ticks per second, from `/tps` or `/tick query`, for [metrics](#metrics). `Unimplemented` if the server has neither |
| `MinecraftManager` (controller) | `GetStorageUsage` | Bytes of the blocks used in `/data`, for [metrics](#metrics). No RCON |
| `kubectl mcing download` | `GetServerState`, then `SaveOff`, `SaveAllFlush`, `SaveOn` unless the server sleeps | Consistent backup |
| `mcing-agent client stop` (`preStop` hook of `minecraft`) | `Stop` | [Graceful shutdown](../product/shutdown.md) |

`SaveOff` returns `FailedPrecondition` only if it did not send `save-off`, because there is no RCON connection. `kubectl mcing download` then sends no `save-on`. After any other error of `SaveOff`, it sends `save-on`, because the server may have received `save-off`. [Why this code?](../adr/0018-failed-precondition-when-save-off-is-not-sent.md)

Nothing in this repository calls `Reload`; the agent's own [watcher](config-flow.md) executes `/reload` directly. Nothing in this repository calls `Kick`, `Say` or `Tell` either, except the end-to-end tests; they are for other clients of the agent. [Why one RPC for each operation?](../adr/0009-purpose-specific-agent-rpcs.md)

## Authorization

On the listener with TLS, the interceptors in `pkg/server/authorize.go` authorize each RPC by the common name of the verified client certificate ([Why?](../adr/0011-agent-client-certificates.md)). `mcing-controller` (`constants.AgentControllerCommonName`) may call every RPC, any other name only `GetPlayerList`, `Kick`, `Say` and `Tell`. The log of each call has the name in the field `client`. The listener on `127.0.0.1:9081` authorizes nothing.

The controller copies the certificates of other clients to their namespaces, see [Reconcile](reconcile.md#clients-of-mcing-agent).

## Periodic sync

`MinecraftManager.Update` starts one goroutine per `Minecraft` resource, and `MinecraftManager.Stop` cancels it. At every `--check-interval` the goroutine reads the latest resource, connects to the IP of Pod `mcing-<name>-0` over mutual TLS, [asks whether the server sleeps](#sleeping-servers), updates the player and tick rate metrics, syncs the whitelist and then the operators, and updates the storage metric last, with a deadline of half of the interval, because reading a slow volume can take long. The connection is created and closed at every sync, not reused, so a renewed client certificate and a new Pod IP are used from the next interval. A failure of one metric does not skip the others or the sync. An error is logged and retried at the next interval. `Reconcile` calls `Stop` when the resource is not found or is being deleted, which ends the goroutine and removes the metrics of the server. It also calls `Stop` while the server is [suspended](reconcile.md#suspend), because there is no Pod to connect to. [Why not in `Reconcile`?](../adr/0001-sync-players-outside-reconcile.md)

- **Whitelist** (`pkg/server/sync.go`): switches the whitelist on or off if `white-list` in `/data/server.properties` differs from the spec. This does not depend on the mode. If enabled, applies the difference between the spec and `/whitelist list`.
- **Operators**: applies the difference between the spec and `/data/ops.json`. [Why read the file?](../adr/0002-read-ops-json-for-operators.md)

The agent computes the difference, so the request has the mode: `Merge` only adds users, `Strict` also removes them. Anything else, including no value, is `Merge`. If `spec.ops` or `spec.whitelist` is nil, MCing does not manage that list and sends no RPC. The sync reads no ConfigMap: `ops.json` and `whitelist.json` of `otherConfigMapName` are only copied at Pod start ([Config flow](config-flow.md)). [Why?](../adr/0017-spec-is-the-only-desired-state-of-players.md)

### Sleeping servers

With auto-pause, the sync first calls `GetServerState` and writes the `Sleeping` condition (`internal/minecraft/sleeping.go`). If the server sleeps, it removes the player and tick rate series and does everything that needs no RCON, that is, only the storage metric. Any other answer, including an error, runs the whole sync, and an unknown state is `Unknown`, never sleeping. `Unimplemented` of an older agent is not an error. [Why?](../adr/0016-ask-run-lazymc-whether-server-sleeps.md)

The agent gets the state from `run-lazymc` on `127.0.0.1:9082` (`pkg/serverstate`), which answers whether lazymc has a child process. Without `--auto-pause`, it answers that the server runs.

## Metrics

`GetPlayerList` in `internal/minecraft/players.go` returns the players online, so that other features such as idle detection can reuse it. `internal/minecraft/metrics.go` registers `mcing_players_online`, `mcing_players_max`, `mcing_ticks_per_second` and `mcing_storage_used_bytes` to the controller-runtime registry, served on `/metrics` of the controller. [Why the controller?](../adr/0005-export-metrics-from-controller.md)

The goroutine removes the series of a metric when it cannot get its value, so that no stale value is exported, and all series of its resource when it quits. It removes them itself, after its last operation, so that an operation running during `Stop` cannot set them again. `pkg/rcon` parses the output of `/list` in the formats of 1.16 and later, of 1.13 to 1.15, and of earlier versions.

`rcon.TickRate` (`pkg/rcon/tick.go`) sends `tps`, and `tick query` only if the output of `tps` has no value. If neither has one, the agent returns `Unimplemented`, which the controller logs without an error. An agent older than the controller returns the same code. [Why two commands?](../adr/0013-tick-rate-from-tps-or-tick-query.md) RCON joins the messages of one command without a newline, and some servers add `§` formatting codes, so the patterns do not depend on line breaks and remove the codes first.

`GetStorageUsage` (`pkg/server/storage.go`) walks `/data` and sums the allocated blocks, counting hard links once and not following symbolic links. It fails if a directory cannot be read, except `lost+found` directly in `/data`, and answers `Unavailable` while another walk runs. An `Unimplemented` answer of an older agent is logged without an error. [Why walk the files?](../adr/0014-storage-usage-by-walking-data.md)

## Agent startup

The agent serves gRPC at once and does not connect to RCON at startup. With [auto-pause](config-flow.md#with-auto-pause), the server may not run for a long time, and RCON refuses connections until it does.

## RCON connection

The agent wraps one `rcon.ReconnectingConsole` in `rcon.SyncConsole`, shared by the gRPC handlers, the stopper and the watcher. The functions in `pkg/rcon` lock it for each command and its response, so concurrent RPCs do not get each other's responses. `rcon.Stop` keeps it locked until the server closes the connection.

`ReconnectingConsole` connects when a command is written, and reads the RCON port from `/data/server.properties` each time. It connects again after a write or read error, including a timeout, and after a response to another request, but keeps the connection when a command is rejected for being too long, because nothing was sent. No command is sent twice, so the first command after a broken connection fails and the next one reconnects. There is no backoff between failed attempts, so that the shutdown sequence always tries to reach a server that has just woken up.

Minecraft splits a response into packets of 4096 UTF-16 code units, and nothing marks the last one. When the first packet is full, `readResponse` in `pkg/rcon/rcon.go` sends `mcing-end-of-response`, a command that does not exist, and reads until the response to that. It cannot send the marker together with the command, because Minecraft closes the connection when it receives two requests in one read. The RCON client in `pkg/rcon/client.go` accepts response packets larger than 4096 bytes so that full packets containing non-ASCII UTF-8 characters are read completely, and `readResponse` compares byte length so both 4096-character and 4096-byte splits trigger the end marker.

`pkg/rcon/player.go` validates the arguments before it writes the command:

- A player name is 1 to 36 characters of an unquoted Minecraft argument, so it cannot be a selector
- A message or reason has no control characters and is at most 256 UTF-16 code units. 26.4.1 rejects a longer one with a normal output, so the RPC would look successful
- A message of `Say` or a reason of `Kick` has no `@` followed by a selector letter (`a`, `e`, `n`, `p`, `r`, `s`), even within a word. Minecraft replaces selectors there, and repeated ones can make the message very long
- The command is at most 1014 bytes, the limit enforced by `pkg/rcon/client.go`

`Tell` sends `tellraw`, which does not replace selectors, instead of `tell`. The server writes the output of `tell` asynchronously, so it can be added to the response of the next command on the shared connection. Do not add an RCON command with asynchronous output.

## Shutdown

`server.Stopper` (`pkg/server/stop.go`) runs `save-all flush` and then `stop`, even if the save fails, and waits until the server closes the RCON connection. Concurrent callers share one run. Two triggers share it, because Kubernetes runs the `preStop` hook of `minecraft` and sends `SIGTERM` to the agent at the same time:

- the `Stop` RPC, called by `mcing-agent client stop` in the `preStop` hook
- `SIGTERM` to the agent. The agent stops serving gRPC only after the sequence ends, so the RPC is not cut off

The `minecraft` container runs the agent binary from the `mcing-tools` emptyDir, which the init container `mcing-install-tools` fills with `mcing-agent install-tools`. The `minecraft` container can restart while the agent keeps running, for example after a failed liveness probe, so a call after the end of a run starts the sequence again. If the previous run stopped the server and the RCON port now refuses connections, there is nothing to send, and the call returns the result of that run. So the hook succeeds even if it calls `Stop` after the sequence of `SIGTERM` has ended. A server that is still starting again cannot be told apart from a stopped one, and gets only the `SIGTERM` of Kubernetes.

### With auto-pause

lazymc ignores `SIGTERM`, so the main process of `minecraft` is `mcing-agent run-lazymc` (`cmd/mcing-agent/cmd/run_lazymc.go`) with lazymc as its child. On `SIGTERM` it sends `SIGINT` to lazymc, and sends it again only when lazymc has no child process, that is, when the server has ended. [Why?](../adr/0015-run-lazymc-under-mcing-agent.md)

While the server is paused, RCON refuses connections. The flag `--auto-pause` of the agent keeps this normal shutdown from being reported as a failure:

- `Stop` succeeds if RCON refuses connections. Other errors still fail
- On `SIGTERM`, the agent keeps serving until the `Stop` RPC is called, up to 5 seconds. With nothing to stop, it would otherwise exit before the hook connects

## Adding an RPC

1. Edit `pkg/proto/agentrpc.proto` and [regenerate](codegen.md)
2. Add the RCON command to `pkg/rcon` and the handler to `pkg/server`. No command may write its output asynchronously, see [RCON connection](#rcon-connection)
3. Decide whether clients other than the controller may call it. It is denied by default; to allow it, add it to `authorize` in `pkg/server/authorize.go`, and update [ADR 0011](../adr/0011-agent-client-certificates.md) and [Clients of mcing-agent](../product/agent-clients.md)
4. Call it from `internal/minecraft` or the CLI
