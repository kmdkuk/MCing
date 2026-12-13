---
related:
  - internal/minecraft/
  - pkg/server/sync.go
update_when: a decision whose reason is not clear from the code is made or reversed
---

# Decisions

## Sync operators and whitelist outside Reconcile

**Decision**: one goroutine per `Minecraft` resource syncs them periodically. See [Agent and periodic sync](../tech/agent-sync.md).

**Reason**: on the first start, the server cannot accept the commands while `Reconcile` is running. Doing it there would make reconciliation fail in a loop until the server is up.

## Read ops.json to get the current operators

**Decision**: the agent parses `/data/ops.json`, while it uses `/whitelist list` for the whitelist.

**Reason**: Minecraft has no command that lists operators. The agent already mounts `/data`.
