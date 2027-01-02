<!--
related:
  - internal/minecraft/
  - pkg/server/sync.go
  - pkg/rcon/
update_when: the ops or whitelist fields, or the way they are synced, change
-->

# Operators and whitelist

MCing can manage the operators and the whitelist through `spec.ops` and `spec.whitelist` of the `Minecraft` resource.
Each of them is optional. If you do not set one, MCing does not touch that list: players added in game, over RCON or with the [JSON files of a ConfigMap](server-config.md#other-configuration-files) stay.

## Operators

```yaml
spec:
  ops:
    users:
      - player1
      - player2
```

MCing executes `/op` via RCON for the players in this list who are not operators yet.
By default, it does not remove anyone. See [Modes](#modes).

## Whitelist

```yaml
spec:
  whitelist:
    enabled: true
    users:
      - allowed_player1
      - allowed_player2
```

When `whitelist.enabled` is `true`, MCing executes `/whitelist on` and adds the players in this list with `/whitelist add`.
When it is `false`, the whitelist is turned off and its entries are left as they are.
This switch is applied in both [modes](#modes). To turn the whitelist on or off yourself, do not set `spec.whitelist`.

## Modes

`spec.ops.mode` and `spec.whitelist.mode` tell what happens to players who are not in the list, such as those added in game.

| Mode | Players in the list | Players not in the list |
| ---- | ------------------- | ----------------------- |
| `Merge` (default) | Added | Kept |
| `Strict` | Added | Removed with `/deop` or `/whitelist remove` |

With `Merge`, removing a player from the list does not remove the player from the server. Use `/deop` or `/whitelist remove` for that.

Use `Strict` to keep the complete list in the manifest:

```yaml
spec:
  ops:
    mode: Strict
    users:
      - player1
```

> [!WARNING]
> With `Strict`, an empty `users` removes everyone from the list.

## When changes are applied

The lists are synced at the interval set by the controller flag [`--check-interval`](setup.md#controller-flags), 1 minute by default.
