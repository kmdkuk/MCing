<!--
related:
  - internal/controller/minecraft_configmap.go
  - pkg/config/server_props.go
  - pkg/watcher/
  - cmd/mcing-init/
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

This ConfigMap must exist. Until MCing can read it, MCing does not create or update the generated ConfigMap and the rest of the resources, and retries with backoff. MCing does not watch this ConfigMap, so creating it later takes effect only at the next retry.

> [!WARNING]
> Currently, these files are **overwritten** by the ConfigMap content on every Pod startup.
> This means any in-game changes (e.g. `/ban`, `/op`) that are not reflected in the ConfigMap will be lost when the Pod restarts.
> This behavior is a known issue.

To manage operators and the whitelist without JSON files, see [Operators and whitelist](players.md).
