<!--
related:
  - internal/controller/minecraft_secret.go
  - internal/controller/minecraft_containers.go
update_when: the RCON Secret name, key, or the containers that receive it change
-->

# RCON

By default, the controller automatically generates a Secret named `mcing-<name>-rcon-password` containing a random password for RCON.
The password is stored in the key `rcon-password`.
The controller injects this password as the environment variable `RCON_PASSWORD` into these containers:

| Container     | Purpose                                                                    |
| ------------- | -------------------------------------------------------------------------- |
| `minecraft`   | The server's RCON password                                                 |
| `mcing-agent` | Connects to the server over RCON                                           |
| `mcing-init`  | Writes the password to the lazymc config. Only with [auto-pause](auto-pause.md) |

If you want to use your own password, you can specify an existing Secret name in `.spec.rconPasswordSecretName`.

```yaml
apiVersion: mcing.kmdkuk.com/v1alpha1
kind: Minecraft
metadata:
  name: minecraft-sample
spec:
  rconPasswordSecretName: my-rcon-secret
  # ... other fields
```

The Secret must contain the key `rcon-password`.

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: my-rcon-secret
stringData:
  rcon-password: "your-super-strong-password"
```
