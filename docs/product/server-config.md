<!--
related:
  - internal/controller/minecraft_configmap.go
  - pkg/config/server_props.go
  - pkg/watcher/
  - cmd/mcing-init/
  - internal/controller/minecraft_status.go
update_when: the ConfigMap fields, default or fixed properties, or reload behavior change
-->

# Server configuration

## server.properties

Put properties in a ConfigMap and name it in `.spec.serverPropertiesConfigMapName`.

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: mcing-server-props
data:
  motd: "A Vanilla Minecraft Server powered by MCing"
  pvp: "true"
  difficulty: "hard"
```

MCing merges them over its default properties. `server-port`, `query.port` and `rcon.port` are fixed by MCing and cannot be changed.

When you edit the ConfigMap, MCing replaces `server.properties` in the running server and executes the `/reload` command.
Some properties are not applied by `/reload`. (With `TYPE=SPIGOT`, we have confirmed that the configuration is updated automatically.)

## Other configuration files

The following JSON files can be supplied by another ConfigMap, named in `.spec.otherConfigMapName`.

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: other-props
data:
  banned-ips.json: |
    []
  banned-players.json: |
    []
  whitelist.json: |
    []
  ops.json: |
    []
```

These files are copied only when the Pod starts. Editing this ConfigMap does not reload a running server.

`ops.json` and `whitelist.json` are only the initial lists of the Pod. If you set `spec.ops` or `spec.whitelist`, MCing applies it on top of them, and with the mode `Strict` it removes the players who are only in the file.
To manage a list with these files or in game, do not set the field. See [Operators and whitelist](players.md).

This ConfigMap must exist. Until MCing can read it, MCing does not create or update the generated ConfigMap and the rest of the resources, and retries with backoff. MCing does not watch this ConfigMap, so creating it later takes effect only at the next retry.

> [!WARNING]
> Currently, these files are **overwritten** by the ConfigMap content on every Pod startup.
> This means any in-game changes (e.g. `/ban`, `/op`) that are not reflected in the ConfigMap will be lost when the Pod restarts.
> This behavior is a known issue.

## Knowing when a restart is required

MCing does not restart the server when the configuration changes. Instead, the `RestartRequired` condition of the `Minecraft` resource tells whether the configuration has changed since the Pod started.

```console
$ kubectl get minecraft
NAME              READY   SLEEPING   RESTART REQUIRED   AGE
minecraft-sample  True    False      True               3d
$ kubectl get minecraft minecraft-sample -o jsonpath='{.status.conditions[?(@.type=="RestartRequired")].message}'
```

| Status | Meaning |
| ------ | ------- |
| `True` | The configuration has changed since the Pod started. [Restart the server](restart.md) to apply it |
| `False` | The Pod runs with the current configuration, or will start with it |
| `Unknown` | The Pod was started by an older MCing that did not record its configuration. Restart it once |

The condition covers `server.properties`, the JSON files and the lazymc configuration. It stays `True` after a change of `server.properties`, even if `/reload` has already applied some properties.
MCing does not watch the ConfigMap in `.spec.otherConfigMapName`, so a change of it shows up only at the next reconciliation of the `Minecraft` resource.

To manage operators and the whitelist without JSON files, see [Operators and whitelist](players.md).
