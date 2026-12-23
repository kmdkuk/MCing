<!--
related:
  - internal/controller/gateway_controller.go
  - internal/controller/minecraft_service.go
  - internal/controller/minecraft_address.go
  - cmd/mcing-controller/cmd/root.go
  - config/rbac/mc_router_role_binding.yaml
  - charts/mcing/values.yaml
update_when: the mc-router flags, hostnames, or the gateway resources change
-->

# mc-router

[mc-router](https://github.com/itzg/mc-router) lets multiple Minecraft servers share a single external IP address and port. Players connect using hostnames like `survival.mc.example.com`.

## Enabling mc-router

Add flags to the controller deployment. See [Customizing Controller Settings](setup.md#customizing-controller-settings) for how to edit it. With Helm, set the `mcRouter.*` [values](setup.md#values) instead.

| Flag                             | Default                 | Description                                                        |
| -------------------------------- | ----------------------- | ------------------------------------------------------------------ |
| `--enable-mc-router`             | `false`                 | Enable mc-router gateway                                           |
| `--mc-router-default-domain`     | `minecraft.local`       | Default domain for FQDN generation (`<name>.<namespace>.<domain>`) |
| `--mc-router-namespace`          | `mcing-gateway`         | Namespace for mc-router deployment                                 |
| `--mc-router-service-account`    | `mc-router`             | Service account name for mc-router                                 |
| `--mc-router-service-type`       | `LoadBalancer`          | Service type (`LoadBalancer` or `NodePort`)                        |
| `--mc-router-image`              | `itzg/mc-router:latest` | mc-router container image                                          |
| `--mc-router-reconcile-interval` | `3m`                    | Interval for mc-router gateway reconciliation                      |

The manifests grant permissions to the service account `mc-router` in the namespace `mcing-gateway`. If you change either flag, change the subject of the `mcing-mc-router-rolebinding` ClusterRoleBinding too. The Helm chart does this for you.

Example deployment patch:

```yaml
spec:
  template:
    spec:
      containers:
      - name: manager
        args:
        - --leader-elect
        - --enable-mc-router
        - --mc-router-default-domain=mc.example.com
        - --mc-router-service-type=LoadBalancer
```

## Hostnames

Each server gets the hostname `<name>.<namespace>.<default-domain>`. To use another one, set `externalHostname`:

```yaml
spec:
  externalHostname: "survival.mc.example.com"
```

Point a wildcard DNS record to the external IP of the mc-router service:

```text
*.mc.example.com -> <mc-router-external-ip>
```

Players can then connect using hostnames like `survival.mc.example.com:25565`.
The hostname and port of each server are in [`status.address`](usage.md#finding-the-address-of-a-server). MCing does not check that the DNS record exists.

## How it works

1. The controller deploys mc-router in the `mcing-gateway` namespace.
2. The Service of each Minecraft server is annotated with its hostname, and its type is forced to `ClusterIP` even if `serviceTemplate` sets another one.
3. mc-router reads the annotations and routes connections by hostname.

```mermaid
graph TD
    Players["Players"]

    subgraph Internet
        Host1["server1.mc.example.com:25565"]
        Host2["server2.mc.example.com:25565"]
    end

    Router["mc-router (LoadBalancer)<br/>External IP: x.x.x.x:25565"]

    subgraph Kubernetes
        Server1["server1<br/>(ClusterIP)"]
        Server2["server2<br/>(ClusterIP)"]
    end

    Players --> Host1
    Players --> Host2
    Host1 --> Router
    Host2 --> Router
    Router -->|hostname: server1.*| Server1
    Router -->|hostname: server2.*| Server2

    style Router fill:#7b1fa2,color:#fff
    style Server1 fill:#1565c0,color:#fff
    style Server2 fill:#1565c0,color:#fff
    style Players fill:#fff,stroke:#333
```
