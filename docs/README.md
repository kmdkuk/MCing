# MCing docs index

MCing is a Kubernetes operator for Minecraft servers. A `Minecraft` custom resource becomes a StatefulSet with the server, an init container that prepares its configuration, and an agent sidecar that controls it over RCON. Find the page you need below and read only that one.

`product/` is published at <https://kmdk.uk/MCing> with mdBook. The rest is for development and is not published.

## Common tasks

| Task | Read | Files to change |
| ---- | ---- | --------------- |
| Add a field to `Minecraft` | [Reconcile](tech/reconcile.md), [Generated files](dev/codegen.md) | `api/v1alpha1/minecraft_types.go`, `internal/controller/minecraft_*.go` |
| Change the Pod of a server | [Reconcile](tech/reconcile.md) | `internal/controller/minecraft_containers.go`, `minecraft_statefulset.go` |
| Change how `server.properties` is built or reloaded | [Config flow](tech/config-flow.md) | `pkg/config/`, `internal/controller/minecraft_configmap.go`, `pkg/watcher/` |
| Add an agent RPC or RCON command | [Agent and periodic sync](tech/agent-sync.md) | `pkg/proto/agentrpc.proto`, `pkg/server/`, `pkg/rcon/` |
| Add a controller flag | [Code map](tech/code-map.md) | `cmd/mcing-controller/cmd/`, [Deploying MCing](product/setup.md) |
| Run a single test | [Testing](dev/testing.md) | |

## product/: what MCing does

| Page | Content | Read when |
| ---- | ------- | --------- |
| [README](product/README.md) | Front page of the published site | Editing the site |
| [SUMMARY](product/SUMMARY.md) | Table of contents of the published site | Adding a page to `product/` |
| [Getting started](product/getting_started.md) | Entry to the installation steps | Editing the site |
| [Deploying MCing](product/setup.md) | Installation, controller flags | Changing flags or manifests |
| [Usage](product/usage.md) | Creating a server and connecting to it | Changing created resources or their names |
| [Server configuration](product/server-config.md) | `server.properties` and other files from ConfigMaps | Changing configuration behavior |
| [RCON](product/rcon.md) | RCON password Secret | Changing the Secret or who uses it |
| [Auto-pause](product/auto-pause.md) | Pausing idle servers with lazymc | Changing lazymc, ports or probes |
| [Operators and whitelist](product/players.md) | `spec.ops` and `spec.whitelist` | Changing the sync of players |
| [Backup and download](product/backup.md) | `kubectl mcing download` | Changing the kubectl plugin |
| [mc-router](product/mc-router.md) | Routing by hostname | Changing the gateway or hostnames |
| [Architecture](product/architecture.md) | Components, containers, ports | Getting an overview of the runtime |
| [Custom resources](product/crd.md) | Parent page of the CRD reference | Adding a custom resource |
| [Minecraft](product/crd_minecraft.md) | CRD field reference (generated) | Looking up a field |
| [Agent RPC](product/agentrpc.md) | gRPC reference (generated) | Looking up a message |

## tech/: how it is built

| Page | Content | Read when |
| ---- | ------- | --------- |
| [Code map](tech/code-map.md) | Role of each binary and package | Looking for where something is |
| [Reconcile](tech/reconcile.md) | Validation, reconciliation steps, triggers | Changing `internal/controller/minecraft_*.go` or the webhook |
| [Config flow](tech/config-flow.md) | From ConfigMaps to files in `/data` | Changing configuration files, mcing-init or the watcher |
| [Agent and periodic sync](tech/agent-sync.md) | Controller, agent gRPC and RCON | Changing the agent or the sync of players |
| [mc-router gateway](tech/gateway.md) | `GatewayReconciler` and Service annotations | Changing `gateway_controller.go` |

## dev/: developing and operating

| Page | Content | Read when |
| ---- | ------- | --------- |
| [Development environment](dev/setup.md) | aqua, Tilt, local cluster | Running MCing locally |
| [Testing](dev/testing.md) | Test levels, running one test, helpers | Writing or running tests |
| [Generated files](dev/codegen.md) | Generated files, their sources and commands | Changing the API, RBAC, webhook or proto |
| [Decisions](dev/decisions.md) | Decisions and their reasons | Wondering why something is done this way |
| [Release procedure](dev/release.md) | Versioning and release PRs | Releasing |

## Updating the docs

Do this before a commit or PR, and after moving or renaming files. Skip it if neither behavior nor structure changed.

1. List the changed files, including untracked ones
2. Read only the head of each page. Pick the pages whose `related` matches a changed file and whose `update_when` applies
3. Fix only what is outdated. Reflect moved files in `related`, and add new pages to this index

`related` and `update_when` are front matter in `tech/` and `dev/`. In `product/` they are in an HTML comment followed by a blank line, because mdBook would show front matter. Add new pages in `product/` to `SUMMARY.md` as well.
