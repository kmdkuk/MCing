<!--
related:
  - internal/controller/
  - pkg/constants/constants.go
  - Dockerfile
update_when: containers, images, ports, or the resources created by the controller change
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
| `mcing-install-tools` | `ghcr.io/kmdkuk/mcing-agent` | Init container that copies `mcing-agent` for the `preStop` hook. See [Graceful shutdown](shutdown.md) |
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
| 25565 | `server-port` | TCP      | Minecraft server port |
| 25575 | `rcon-port`   | TCP      | RCON management port  |
| 9080  | `agent-port`  | TCP      | mcing-agent gRPC port. See [Agent RPC](agentrpc.md) |

With [auto-pause](auto-pause.md), lazymc listens on 25565 and the Minecraft server on 25566 inside the Pod.

[lazymc]: https://github.com/timvisee/lazymc
