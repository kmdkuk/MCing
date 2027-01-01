---
related:
  - cmd/
  - api/
  - internal/
  - pkg/
  - config/
  - e2e/
  - hack/
  - charts/
update_when: a package or binary is added, removed, renamed, or takes on another role
---

# Code map

## Binaries

| Path | Runs as | Role |
| ---- | ------- | ---- |
| `cmd/mcing-controller` | Deployment in `mcing-system` | Operator: reconcilers, webhook, periodic sync. Flags in `cmd/root.go`, wiring in `cmd/run.go` |
| `cmd/mcing-init` | Init container of each server Pod | Copies config files to `/data`, installs lazymc, records the hash of the config in its termination message |
| `cmd/mcing-agent` | Sidecar of each server Pod | gRPC server that talks RCON, and config file watcher. Also `client stop` for the `preStop` hook, `run-lazymc` as the main process of `minecraft` with auto-pause, and `install-tools` for the init container that copies the binary |
| `cmd/kubectl-mcing` | kubectl plugin | `download`, `suspend`, `resume` and `restart` commands |

## Packages

| Path | Role |
| ---- | ---- |
| `api/v1alpha1` | `Minecraft` type (`minecraft_types.go`), condition types and reasons (`minecraft_conditions.go`), names of the resources and the hostname (`minecraft_names.go`), validation rules (`minecraft_validation.go`), webhook (`minecraft_webhook.go`) |
| `internal/controller` | `MinecraftReconciler` (`minecraft_*.go`, one file per resource), `AgentClientReconciler` and `GatewayReconciler` |
| `internal/minecraft` | `MinecraftManager`: one goroutine per server that calls the agent periodically, and the player, tick rate and storage metrics |
| `internal/cli/download` | Logic of `kubectl mcing download` |
| `internal/cli/suspend` | Logic of `kubectl mcing suspend` and `resume` |
| `internal/cli/restart` | Logic of `kubectl mcing restart` |
| `pkg/agent` | gRPC client for mcing-agent |
| `pkg/server` | gRPC server implementation of mcing-agent |
| `pkg/serverstate` | Tells mcing-agent on a loopback address of the Pod whether lazymc runs the server. Served by `run-lazymc` |
| `pkg/watcher` | Detects changes of `server.properties` in the agent |
| `pkg/rcon` | RCON commands |
| `pkg/config` | Generates and parses `server.properties`, renders templates, hashes the generated config |
| `pkg/constants` | Names, ports, paths and labels shared by all binaries. Add new ones here |
| `pkg/kube` | Port-forward and exec for the CLI |
| `pkg/log` | Simple leveled logger used by mcing-agent |
| `pkg/version` | Version, revision and build date, set by ldflags at build time |
| `pkg/proto` | gRPC definition and [generated code](codegen.md) |
| `pkg/tlsconfig` | Mutual TLS configurations of the agent and the controller, reloaded when the certificate files change. `tlsconfigtest` issues certificates for tests |

## Others

| Path | Role |
| ---- | ---- |
| `config/` | Kustomize manifests. `config/samples` is also used by Tilt and the e2e setup |
| `charts/mcing/` | Helm chart. Its CRD, RBAC rules and webhooks come from `config/`, see [Generated files](codegen.md#helm-chart) |
| `hack/chart/` | Tests that render the Helm chart and compare it with `config/` |
| `e2e/` | [End-to-end tests](testing.md#end-to-end-tests) on kind |
| `hack/verify/` | Checks of the Markdown files: links, `related` paths and indexes |
| `.claude/hooks/` | Hook that stops Claude Code from editing [generated files](codegen.md) |
| `Dockerfile` | Images of the controller, init (with the lazymc binary) and agent |
