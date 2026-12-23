# Take the tick rate from /tps, or convert /tick query

- Status: Accepted
- Date: 2026-12-24
- Related rules or tests: `pkg/rcon/tick_test.go`, `pkg/server/tick_test.go`, `internal/minecraft/tick_test.go`

## Context

The controller exports the tick rate of each server (see [#1190](https://github.com/kmdkuk/mcing/issues/1190) and [ADR 0005](0005-export-metrics-from-controller.md)). No single command reports it on every server. Spigot and Paper have `/tps`, which gives measured averages. Vanilla has no `/tps`; since 1.20.3 it has `/tick query`, which gives the average time per tick, not a rate. Earlier vanilla versions have neither.

## Decision

- Use the 1-minute value of `/tps` if the server answers it, even over 20
- Otherwise convert the output of `/tick query`: `min(target, 1000 / average milliseconds)`, without the limit while the game is sprinting
- Export both as `mcing_ticks_per_second`
- If neither gives a value, the agent returns Unimplemented and the controller exports no series

## Reason

- A measured value is closer to what the metric name says, so it has priority
- With one metric, the same dashboards and alerts work for every type of server
- A filler such as 0 or 20 would look like a stopped or a healthy server
- Unimplemented is also what an agent older than the controller returns, so the controller handles both alike

## Consequences

- One metric holds measured and converted values. A converted value covers recent ticks only and never exceeds the target unless the game is sprinting
- While the game is frozen, the converted value stays at the rate of the server loop
- Servers without `/tps` get two commands at each sync, and servers with neither command do too
- The patterns match the English output of the two commands. A server or plugin that prints something else gets no series
