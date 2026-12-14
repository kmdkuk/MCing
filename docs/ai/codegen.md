---
related:
  - Makefile
  - hack/boilerplate.go.txt
  - api/v1alpha1/minecraft_types.go
  - pkg/proto/agentrpc.proto
  - .github/workflows/bot-autofix.yaml
  - renovate.json
  - .claude/hooks/block_generated.py
update_when: a generated file, its source, or a generation command is added or changed
---

# Generated files

Do not edit these by hand, and do not read them in full. Read the source, or search for the field you need.

| Generated | Source | Command |
| --------- | ------ | ------- |
| `config/crd/bases/*.yaml` (9,000+ lines) | `api/v1alpha1/minecraft_types.go` | `make manifests` |
| `config/rbac/role.yaml` | `+kubebuilder:rbac` markers in `internal/controller/` | `make manifests` |
| `config/webhook/manifests.yaml` | `+kubebuilder:webhook` markers in `api/v1alpha1/minecraft_webhook.go` | `make manifests` |
| `api/v1alpha1/zz_generated.deepcopy.go` | `api/v1alpha1/` | `make generate` |
| `docs/product/crd_minecraft.md` | `api/v1alpha1/minecraft_types.go` | `make apidoc` |
| `pkg/proto/*.pb.go`, `docs/product/agentrpc.md` | `pkg/proto/agentrpc.proto` | `make proto` |

`.claude/hooks/block_generated.py` stops the Edit and Write tools of Claude Code from changing these files. It does not see writes by shell commands or other tools; `make check-generate` in CI is what detects those. Change the list in the hook together with this table.

## Regenerating

After changing a source, run all of them and include the updated files in your change:

```sh
make manifests generate apidoc proto
```

- `make apidoc` reads only `minecraft_types.go`. Keep every API type in that file
- `make proto` compares timestamps and does nothing if the output is newer than `agentrpc.proto`. To force it, for example after a tool update, run `touch pkg/proto/agentrpc.proto` first

## Check in CI

`make check-generate` regenerates everything and fails if `git diff` is not empty, so it always fails while you have uncommitted changes. It is meant for CI; run it locally only after committing.

When Renovate updates `aqua.yaml`, `.github/workflows/bot-autofix.yaml` regenerates the files and pushes them to the PR. `gitIgnoredAuthors` in `renovate.json` must contain the author of that commit. Otherwise Renovate treats the PR as edited by someone else and stops rebasing and closing it.
