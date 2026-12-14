# Sync operators and whitelist outside Reconcile

- Status: Accepted
- Date: 2023-12-09
- Related rules or tests: none

## Context

`spec.ops` and `spec.whitelist` are applied with commands that the running Minecraft server has to accept. See [Agent and periodic sync](../ai/agent-sync.md).

## Decision

One goroutine per `Minecraft` resource syncs them periodically.

## Reason

On the first start, the server cannot accept the commands while `Reconcile` is running. Doing it there would make reconciliation fail in a loop until the server is up.
