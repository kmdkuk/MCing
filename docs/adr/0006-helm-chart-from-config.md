# Build the Helm chart from the manifests in config/

- Status: Accepted
- Date: 2026-12-20
- Related rules or tests: `hack/chart/`, `make check-generate`, `make helm-lint`

## Context

MCing is installed with `install.yaml`, which kustomize builds from `config/`. A Helm chart was requested (issue #38). controller-gen writes the CRD, the ClusterRole and the webhooks into `config/`, so a chart with its own copies would drift from them. See [Generated files](../ai/codegen.md#helm-chart).

## Decision

- The chart lives in `charts/mcing` in this repository
- `make helm-chart` copies the CRD, RBAC rules and webhooks from `config/` to `charts/mcing/files/generated/`. The templates read them with `.Files.Get` and add only names, namespace, labels and certificate settings. `make check-generate` fails when the copies are out of date, and `hack/chart/` compares the rendered chart with `config/`
- The CRD is a template, not a file in `crds/`, and has `helm.sh/resource-policy: keep` by default
- The CRD in the chart has no conversion webhook. `config/crd` adds one, but there is only one API version
- The release workflow pushes the chart to `oci://ghcr.io/kmdkuk/charts/mcing` with the version of the tag as `version` and `appVersion`. `Chart.yaml` in the repository follows `newTag` of `kustomization.yaml`

## Reason

- Copying the generated files keeps one source and needs only yq, which the project already uses. Rendering the chart with kustomize or helmify would replace the templates on every run and lose the values
- Helm does not upgrade CRDs in `crds/`, so a new field of `Minecraft` would never reach clusters that installed an older chart. Deleting the CRD would delete every `Minecraft` resource, so it is kept on uninstall
- Taking the version from the tag means a release cannot publish a chart for another version, whichever tool creates the tag
