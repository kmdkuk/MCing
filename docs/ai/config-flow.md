---
related:
  - internal/controller/minecraft_configmap.go
  - internal/controller/lazymc.toml.tmpl
  - pkg/config/
  - pkg/watcher/
  - cmd/mcing-init/cmd/run.go
update_when: a configuration file, its path, or the way it reaches the server changes
---

# Config flow

How `server.properties` and the other files get from ConfigMaps to the server. For the user's view, see [Server configuration](../product/server-config.md).

```text
user ConfigMaps -> ConfigMap mcing-<name> -> /mcing-config -> mcing-init  -> /data          (Pod start)
                                                           -> mcing-agent -> /data, /reload (server.properties only)
```

1. **Generate** (`reconcileConfigMap`): `config.GenServerProps` merges the defaults, the user's properties and the fixed ones, in this order of increasing priority. `banned-ips.json`, `banned-players.json`, `ops.json` and `whitelist.json` are copied from the ConfigMap in `otherConfigMapName` if it has them. If the ConfigMap in `serverPropertiesConfigMapName` or `otherConfigMapName` cannot be read, reconciliation returns the error and is retried, leaving `mcing-<name>` unchanged. The result is stored in the ConfigMap `mcing-<name>`.
2. **Mount**: the ConfigMap is mounted at `/mcing-config` in all MCing-managed containers.
3. **Copy on start** (`cmd/mcing-init/cmd/run.go`): `server.properties` and the JSON files are copied to `/data`, the persistent volume, overwriting existing files. mcing-init reads `/mcing-config` before and after the copy, copies again if the kubelet updated it in between (up to three times), and then writes `config.HashConfigData` of the copied files to `/dev/termination-log`. If the files keep changing, it writes no hash, which the controller compares for the `RestartRequired` condition. See [Reconcile](reconcile.md#status).
4. **Reload** (`pkg/watcher`): mcing-agent compares `server.properties` every 10 seconds. On a change, it copies the file to `/data` and executes `/reload`. A failed `/reload` is logged and not retried, because the server reads the file at its next start. Other files are not watched.

## With auto-pause

- `server-port` in `server.properties` becomes 25566, because lazymc listens on 25565.
- `lazymc.toml` is rendered from `lazymc.toml.tmpl` into the same ConfigMap. All lazymc options are listed in its [default config](https://github.com/timvisee/lazymc/blob/master/res/lazymc.toml).
- The template has a dummy RCON password, so that the password does not leak into the ConfigMap. mcing-init replaces it with `RCON_PASSWORD` from the Secret and writes the file to `/opt/lazymc`.
