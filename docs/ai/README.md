# Map pages

MCing is a Kubernetes operator for Minecraft servers. A `Minecraft` custom resource becomes a StatefulSet with the server, an init container that prepares its configuration, and an agent sidecar that controls it over RCON. Read these pages before a change that spans several files.

| Page | Content | Read when |
| ---- | ------- | --------- |
| [Code map](code-map.md) | Role of each binary and package | Looking for where something is |
| [Reconcile](reconcile.md) | Validation, reconciliation steps, triggers | Changing `internal/controller/minecraft_*.go` or the webhook |
| [Config flow](config-flow.md) | From ConfigMaps to files in `/data` | Changing configuration files, mcing-init or the watcher |
| [Agent and periodic sync](agent-sync.md) | Controller, agent gRPC and RCON | Changing the agent or the sync of players |
| [mc-router gateway](gateway.md) | `GatewayReconciler` and Service annotations | Changing `gateway_controller.go` |
| [Go style](go-style.md) | Early returns, shallow nesting, `//nolint:nestif` | Writing Go in `api/`, `cmd/`, `internal/` or `pkg/` |
| [Testing](testing.md) | Test levels, running one test, helpers | Writing or running tests |
| [Generated files](codegen.md) | Generated files, their sources and commands | Changing the API, RBAC, webhook or proto |

Decisions and their reasons are in `docs/adr/`. The user documentation in [docs/product/](../product/SUMMARY.md) is published at <https://kmdk.uk/MCing> with mdBook.

## Common tasks

| Task | Read | Files to change |
| ---- | ---- | --------------- |
| Add a field to `Minecraft` | [Reconcile](reconcile.md), [Generated files](codegen.md) | `api/v1alpha1/minecraft_types.go`, `internal/controller/minecraft_*.go` |
| Change the Pod of a server | [Reconcile](reconcile.md) | `internal/controller/minecraft_containers.go`, `minecraft_statefulset.go` |
| Change how `server.properties` is built or reloaded | [Config flow](config-flow.md) | `pkg/config/`, `internal/controller/minecraft_configmap.go`, `pkg/watcher/` |
| Add an agent RPC or RCON command | [Agent and periodic sync](agent-sync.md) | `pkg/proto/agentrpc.proto`, `pkg/server/`, `pkg/rcon/` |
| Add a controller flag | [Code map](code-map.md) | `cmd/mcing-controller/cmd/`, [Deploying MCing](../product/setup.md), `charts/mcing/values.yaml`, `charts/mcing/templates/deployment.yaml` |
| Change the Helm chart | [Generated files](codegen.md#helm-chart) | `charts/mcing/`, `hack/chart/` |
| Run a single test | [Testing](testing.md) | |

## Updating

Change these pages, and those in `docs/product/`, in the same change as the code. Do this before a commit or PR, and after moving or renaming files. Skip it if neither behavior nor structure changed.

1. List the changed files, including untracked ones
2. Read only the head of each page. Pick the pages whose `related` matches a changed file and whose `update_when` applies
3. Fix only what is outdated. Reflect moved files in `related`, and add new pages to this index

`related` and `update_when` are front matter here. In `product/` they are in an HTML comment followed by a blank line, because mdBook would show front matter. Add new pages in `product/` to `SUMMARY.md`.
