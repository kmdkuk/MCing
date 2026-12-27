---
related:
  - Makefile
  - hack/boilerplate.go.txt
  - api/v1alpha1/minecraft_types.go
  - pkg/proto/agentrpc.proto
  - .github/workflows/bot-autofix.yaml
  - renovate.json
  - .claude/hooks/block_generated.py
  - hack/sync-chart.sh
  - charts/mcing/
update_when: a generated file, its source, or a generation command is added or changed
---

# Generated files

Do not edit these by hand, and do not read them in full. Read the source, or search for the field you need.

| Generated | Source | Command |
| --------- | ------ | ------- |
| `config/crd/bases/*.yaml` (9,000+ lines) | `api/v1alpha1/minecraft_types.go` | `make manifests` |
| `config/rbac/role.yaml` (a `ClusterRole` and a `Role`) | `+kubebuilder:rbac` markers in `internal/controller/` | `make manifests` |
| `config/webhook/manifests.yaml` | `+kubebuilder:webhook` markers in `api/v1alpha1/minecraft_webhook.go` | `make manifests` |
| `api/v1alpha1/zz_generated.deepcopy.go` | `api/v1alpha1/` | `make generate` |
| `docs/product/crd_minecraft.md` | `api/v1alpha1/minecraft_types.go` | `make apidoc` |
| `pkg/proto/*.pb.go`, `docs/product/agentrpc.md` | `pkg/proto/agentrpc.proto` | `make proto` |
| `charts/mcing/files/generated/*.yaml` | The CRD, `role.yaml`, `leader_election_role.yaml`, `mc_router_role.yaml`, `metrics_auth_role.yaml`, `metrics_reader_role.yaml` and webhooks in `config/` | `make helm-chart` |

`.claude/hooks/block_generated.py` stops the Edit and Write tools of Claude Code from changing these files. It does not see writes by shell commands or other tools; `make check-generate` in CI is what detects those. Change the list in the hook together with this table.

## Regenerating

After changing a source, run all of them and include the updated files in your change:

```sh
make manifests generate apidoc proto helm-chart
```

- `make apidoc` reads only `minecraft_types.go`. Keep every API type in that file
- `make proto` compares timestamps and does nothing if the output is newer than `agentrpc.proto`. To force it, for example after a tool update, run `touch pkg/proto/agentrpc.proto` first

## Helm chart

`hack/sync-chart.sh` copies the manifests above from `config/` to `charts/mcing/files/generated/`. The templates read them with `.Files.Get` and set only the names, namespace, labels and certificate, so the rules and schemas are never written twice. Change `config/` and run `make helm-chart`; do not change the copies. Why the chart does this is in [ADR 0006](../adr/0006-helm-chart-from-config.md).

`config/rbac/role.yaml` holds the `ClusterRole` `manager-role` and, from the marker with `namespace=` and `roleName=`, the `Role` `agent-cert-role`. `hack/sync-chart.sh` splits it by kind into `manager-role.yaml` and `agent-cert-role.yaml`, because `fromYaml` in a template must get a single document. controller-gen does not write bindings, so `config/rbac/agent_cert_role_binding.yaml` is written by hand. A new marker with another `roleName` needs its own binding, `select` and template.

A hand-written file in `config/` that the chart needs, such as a new Role, needs a line in `hack/sync-chart.sh` and a template in `charts/mcing/templates/`. `hack/chart/` compares the rendered chart with `config/`.

The `version` and `appVersion` of `charts/mcing/Chart.yaml` must equal `newTag` of `kustomization.yaml`; `TestChartVersion` checks it. tagpr sets both in the release PR by running `make helm-chart-version` through `postVersionCommand` in `.tagpr`, and the release workflow packages the chart with the version of the tag.

## Check in CI

`make check-generate` regenerates everything, including the Helm chart, and fails if `git diff` is not empty, so it always fails while you have uncommitted changes. It is meant for CI; run it locally only after committing.

When Renovate updates `aqua.yaml`, `.github/workflows/bot-autofix.yaml` regenerates the files, including the Helm chart, and pushes them to the PR. `gitIgnoredAuthors` in `renovate.json` must contain the author of that commit. Otherwise Renovate treats the PR as edited by someone else and stops rebasing and closing it.
