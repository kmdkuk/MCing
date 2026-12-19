# Export player metrics from the controller

- Status: Accepted
- Date: 2026-12-20
- Related rules or tests: `internal/minecraft/metrics_test.go`

## Context

Users want the number of players online as a Prometheus metric. The agent sidecar is the only component that talks RCON, and the controller already calls it periodically. See [Agent and periodic sync](../ai/agent-sync.md).

## Decision

The controller asks the agent for the player list with the `GetPlayerList` RPC in the periodic sync, and exports `mcing_players_online` and `mcing_players_max` on its own `/metrics`. The agent does not serve metrics.

## Reason

One scrape target covers every server, with no Service, port or scrape configuration per server Pod. The labels come from the `Minecraft` resource, and the series can be removed when the resource is deleted. The player count is also needed by the controller for idle detection, so it has to reach the controller anyway.

The cost is that the values are only as fresh as `--check-interval`, and are missing while the controller cannot reach the agent.
