<!--
related:
  - internal/minecraft/
  - pkg/server/sync.go
  - pkg/rcon/
update_when: the ops or whitelist fields, or the way they are synced, change
-->

# Operators and whitelist

MCing can manage operators and whitelist through the Minecraft CR spec.

## Operators

```yaml
spec:
  ops:
    users:
      - player1
      - player2
```

MCing executes `/op` or `/deop` via RCON until the server's operators match this list.
Operators who are not in the list, such as those added in game, are removed.

## Whitelist

```yaml
spec:
  whitelist:
    enabled: true
    users:
      - allowed_player1
      - allowed_player2
```

When `whitelist.enabled` is `true`, MCing executes `/whitelist on` and manages the whitelist via `/whitelist add` and `/whitelist remove`.
When it is `false`, the whitelist is turned off and its entries are left as they are.

## When changes are applied

The lists are synced at the interval set by the controller flag [`--check-interval`](setup.md#controller-flags), 1 minute by default.
