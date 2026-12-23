# Purpose-specific RPCs instead of running commands through mcing-agent

- Status: Accepted
- Date: 2026-12-23
- Related rules or tests: `pkg/rcon/player_test.go`, `pkg/server/player_commands_test.go`

## Context

Clients of mcing-agent need to kick a player and send messages without the RCON password. The agent shares one RCON connection among all callers, and the RCON library reads one packet of 4096 bytes for each response. See [Agent and periodic sync](../ai/agent-sync.md).

## Decision

- Add the RPCs `Kick`, `Say` and `Tell`, and no RPC that runs an arbitrary command
- Validate the player name, the message and the reason before the command is written
- `Tell` sends `tellraw` with the same text component that `tell` shows, not `tell`
- Return NotFound if the whole output of the command says that the player was not found

## Reason

- An RPC that runs any command would hand over the server console to every client
- The rest of a response longer than one packet would be read as the response to the next command. The agent can only keep responses short if it knows the command and its arguments
- The server writes the output of `tell` asynchronously, so it leaks into the response to the next command on the shared connection. `tellraw` prints nothing on success. For the same reason, an RCON command with asynchronous output must not be added
- The output of `kick` echoes the reason, so only the whole output can tell that the player was not found

## Consequences

- Each new operation needs its own RPC
- The not-found texts are the English ones of vanilla 1.12, and of 1.13 and later. Other servers can return a normal response with their own output
- Messages of `Say` and reasons of `Kick` with `@` followed by a, e, n, p, r or s are rejected, including addresses and mentions such as `@alice`. `Tell` accepts them
- Messages and reasons over 256 UTF-16 code units are rejected on every server, although 1.20.1 has no such limit
- The sender shown by `Tell` is always `Rcon`
- Clients other than the controller can call only the RPCs listed in [ADR 0010](0010-agent-client-certificates.md)
