# FailedPrecondition when save-off is not sent

- Status: Accepted
- Date: 2027-01-02
- Related rules or tests: `pkg/server/save_test.go`, `internal/cli/download/autosave_test.go`

## Context

`kubectl mcing download` sends `save-on` after a failed `save-off`, because the server may have received `save-off` even if the call returns an error. While the server is starting, RCON refuses the connection and both fail. The command then said that auto-save stays disabled, although `save-off` was never sent ([#1261](https://github.com/kmdkuk/mcing/issues/1261)). The agent returned `Unknown`, so the client could not tell the two cases apart.

## Decision

- The RPC `SaveOff` returns `FailedPrecondition` if the agent has no RCON connection and cannot make one, and for no other reason
- On this code, `kubectl mcing download` does not send `save-on`, and says that auto-save is unchanged
- After any other error, it sends `save-on` and reports a failure of that, as before
- The other RPCs keep their codes

## Reason

- gRPC itself never generates `FailedPrecondition`, so it always comes from the agent
- `Unavailable` fits a server that is starting, but gRPC also generates it when a connection breaks, which can be after `save-off` was sent
- `GetServerState` answers that the server runs while it is starting. A new state for this would change the API for all clients, and the server could still change between the two calls
- No caller needs the difference for the other RPCs, and some of them send several commands, so a missing connection does not mean that nothing was sent

## Consequences

- `SaveOff` must not return `FailedPrecondition` for an error after which the server may have received the command
- The code also covers a rejected RCON password, so the message says only that the server may still be starting, and includes the cause
- With an agent older than `kubectl-mcing`, the command behaves as before
