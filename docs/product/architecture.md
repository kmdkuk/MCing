<!--
related:
  - internal/controller/
  - pkg/constants/constants.go
  - config/rbac/role.yaml
  - Dockerfile
update_when: containers, images, ports, the resources created by the controller, or its permission for Secrets change
-->

# Architecture

This document describes the architecture and components used by MCing.

## Overview

MCing is a Kubernetes operator that manages Minecraft servers. When you create a `Minecraft` custom resource, the controller creates and manages the following resources:

```mermaid
graph TD
    subgraph cluster ["Kubernetes Cluster"]
        subgraph mcing-system ["mcing-system namespace"]
            Controller["mcing-controller<br/>(Deployment)"]
        end

        subgraph user-namespace ["user namespace"]
            subgraph STS ["StatefulSet mcing-NAME"]
                subgraph Pod ["Pod"]
                    Init["init: mcing-init"]
                    Tools["init: mcing-install-tools"]
                    MC["minecraft<br/>(user image)"]
                    Agent["mcing-agent<br/>(sidecar)"]
                end
                Volumes["Volumes:<br/>minecraft-data PVC<br/>config ConfigMap<br/>mcing-tools emptyDir"]
            end

            Svc["Service mcing-NAME<br/>:25565 server-port<br/>:25575 rcon-port"]
            Headless["Service headless<br/>mcing-NAME-headless<br/>For StatefulSet DNS"]
        end

        subgraph mcing-gateway ["mcing-gateway namespace<br/>(if mc-router enabled)"]
            Router["mc-router<br/>(Deployment)"]
        end
    end

    %% Controller creates resources
    Controller -->|creates| STS
    Controller -->|creates| Svc
    Controller -->|creates| Headless
    Controller -.->|creates if enabled| Router

    %% mc-router routes to services
    Router -.->|routes by hostname| Svc

    %% StatefulSet uses headless for DNS
    STS -.->|serviceName| Headless

    %% Styling
    style mcing-system fill:#e8f4ea,stroke:#333
    style user-namespace fill:#fff,stroke:#333
    style mcing-gateway fill:#f0e8f4,stroke:#333
    style Controller fill:#2e7d32,color:#fff
    style Router fill:#7b1fa2,color:#fff
    style STS fill:#1565c0,color:#fff
    style Pod fill:#fff,stroke:#1565c0
    style Svc fill:#bbdefb,stroke:#1565c0
    style Headless fill:#bbdefb,stroke:#1565c0
```

## Components

### MCing Controller

The main controller that watches `Minecraft` custom resources and manages the lifecycle of Minecraft servers.

| Image                              | Description                          |
| ---------------------------------- | ------------------------------------ |
| `ghcr.io/kmdkuk/mcing-controller`  | MCing controller                     |

### Pod Containers

Each Minecraft server pod contains the following containers:

| Container     | Image                           | Description                                      |
| ------------- | ------------------------------- | ------------------------------------------------ |
| `mcing-init`  | `ghcr.io/kmdkuk/mcing-init`     | Init container that prepares config files        |
| `mcing-install-tools` | `ghcr.io/kmdkuk/mcing-agent` | Init container that copies `mcing-agent` for the `preStop` hook and for running lazymc. See [Graceful shutdown](shutdown.md) |
| `minecraft`   | User-specified (e.g., `itzg/minecraft-server`) | The actual Minecraft server       |
| `mcing-agent` | `ghcr.io/kmdkuk/mcing-agent`    | Sidecar for RCON operations and server management |

### External Dependencies

| Dependency                  | Purpose                                          | Used When                |
| --------------------------- | ------------------------------------------------ | ------------------------ |
| `itzg/minecraft-server`     | Recommended Minecraft server image               | User choice              |
| `itzg/mc-router`            | Hostname-based routing proxy, see [mc-router](mc-router.md) | `--enable-mc-router`     |
| [lazymc][]                  | Bundled in the mcing-init image for [auto-pause](auto-pause.md) | `autoPause.enabled=true` |

## Ports

| Port  | Name          | Protocol | Description           |
| ----- | ------------- | -------- | --------------------- |
| 8443  | `https`       | TCP      | `/metrics` of the controller over HTTPS. See [Reading the metrics](monitoring.md#reading-the-metrics) |
| 25565 | `server-port` | TCP      | Minecraft server port |
| 25575 | `rcon-port`   | TCP      | RCON management port  |
| 9080  | `agent-port`  | TCP      | mcing-agent gRPC port with mutual TLS. See [Agent RPC](agentrpc.md) |
| 9081  | -             | TCP      | mcing-agent gRPC port without TLS on `127.0.0.1` only, for `kubectl mcing download` and the `preStop` hook of [graceful shutdown](shutdown.md) |
| 9082  | -             | TCP      | With [auto-pause](auto-pause.md), tells mcing-agent whether the server process exists, on `127.0.0.1` only |

With [auto-pause](auto-pause.md), lazymc listens on 25565 and the Minecraft server on 25566 inside the Pod.

## Connection between the controller and mcing-agent

The controller calls mcing-agent over gRPC with mutual TLS. [cert-manager][] issues all certificates from one CA:

| Resource in `mcing-system` | Role |
| -------------------------- | ---- |
| Certificate `mcing-agent-ca`, Issuer `mcing-agent-ca-issuer` | CA, signed by the self-signed issuer of the webhook |
| Certificate `mcing-agent-client-cert` | Client certificate of the controller, mounted at `/etc/mcing/agent-client-tls` |
| Certificate `metrics-cert` (Secret `metrics-server-cert`) | Server certificate of the [metrics endpoint](monitoring.md#reading-the-metrics) of the controller. It has only `server auth`, so it cannot call an agent |
| Certificate `mcing-agent.<namespace>.<name>` | Created by the controller for each `Minecraft`. Its DNS name is `mcing-<name>-0.mcing-<name>-headless.<namespace>.svc` |
| Certificates of [clients](agent-clients.md) | Created by an administrator. The controller copies each issued Secret to the namespace of the client |

The controller copies each issued agent certificate to the Secret `mcing-<name>-agent-tls` next to the `Minecraft`,
and mounts it into mcing-agent at `/etc/mcing-agent/tls`. It creates the StatefulSet only after the certificate is issued.
A finalizer on the `Minecraft` deletes the Certificate and its Secret in `mcing-system`.

- The agent accepts only client certificates with the `client auth` usage signed by the CA.
  Agent certificates have only `server auth`, so one agent cannot call another
- The agent authorizes each RPC by the common name of the client certificate. The controller (`mcing-controller`) may call
  every RPC, and [other clients](agent-clients.md) only `GetPlayerList`, `Kick`, `Say` and `Tell`
- The controller connects to the Pod IP and checks that the agent certificate has the DNS name of that Pod
- Both sides read the files again when they change, so renewed certificates are used without restarts.
  A new CA reaches an agent only when its certificate is renewed and copied, so the CA is valid for 10 years
- `kubectl mcing download` uses port-forward to the port 9081 without TLS, which listens only on `127.0.0.1`
  inside the Pod. Kubernetes RBAC for `pods/portforward` authorizes it.
  The `preStop` hook of the `minecraft` container uses the same port

## Access to Secrets

The controller can read, create, update and delete Secrets in every namespace, through the ClusterRole `mcing-manager-role` (`<fullname>-manager-role` with Helm).
It needs this because a `Minecraft` can be in any namespace, and the controller writes these Secrets:

| Secret | Namespace |
| ------ | --------- |
| `mcing-<name>-rcon-password` | That of the `Minecraft`. See [RCON](rcon.md) |
| `mcing-<name>-agent-tls` | That of the `Minecraft` |
| Copies of the certificates of [clients](agent-clients.md) | Those of the clients |

Outside its own namespace, the controller keeps only the Secrets with the label `app.kubernetes.io/created-by=mcing-controller` in memory, and not those of other applications.
This does not limit its permission, because Kubernetes RBAC cannot restrict access by label. Whoever can use the ServiceAccount of the controller can read and change every Secret in the cluster, so protect its namespace.

[cert-manager]: https://cert-manager.io/
[lazymc]: https://github.com/timvisee/lazymc
