# Read ops.json to get the current operators

- Status: Accepted
- Date: 2023-12-10
- Related rules or tests: none

## Context

The periodic sync needs the current operators and whitelist to apply only the difference from the spec.

## Decision

The agent parses `/data/ops.json`, while it uses `/whitelist list` for the whitelist.

## Reason

Minecraft has no command that lists operators. The agent already mounts `/data`.
