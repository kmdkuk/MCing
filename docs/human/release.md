---
related:
  - kustomization.yaml
  - charts/mcing/Chart.yaml
  - hack/chart/version_test.go
  - .tagpr
  - .goreleaser.yaml
  - .github/release.yaml
  - .github/workflows/tagpr.yaml
  - .github/workflows/release-approval.yaml
  - .github/workflows/release.yaml
synced: 4f410eeba253826921ca87f224f168f69bde1b1a
---

# Release procedure

Follow [semantic versioning 2.0.0](https://semver.org/spec/v2.0.0.html) to choose a new version number.

Releases are managed by [tagpr](https://github.com/Songmu/tagpr) (`tagpr.yaml`, configured in `.tagpr`).

1. While `main` has unreleased changes, tagpr keeps a release PR open on a branch named `tagpr-from-v<previous version>`. It changes `newTag` in `kustomization.yaml` and the versions in `charts/mcing/Chart.yaml`, and is updated on every push to `main`
2. Merging it pushes the tag `v<version>`, where the version is `newTag` in the merged `kustomization.yaml`
3. The tag starts `release.yaml`, which publishes the images, binaries, `install.yaml` and the GitHub release with GoReleaser, and then the Helm chart to `oci://ghcr.io/kmdkuk/charts/mcing`. tagpr itself creates no GitHub release and does not update `CHANGELOG.md`

`tagpr.yaml` uses the GitHub App token (secrets `APP_ID` and `PRIVATE_KEY`). A tag or branch pushed with `GITHUB_TOKEN` would start neither `release.yaml` nor CI on the release PR.

## Choosing the version

MCing is on 0.x, so a change that breaks backward compatibility raises the minor version, and everything else is a patch release. A new feature that keeps compatibility does not raise the minor version.

tagpr proposes a minor release if a PR merged since the last tag has the label `breaking-change`, and a patch release otherwise. It shows this with the label `tagpr:minor` on the release PR.

So label a pull request `breaking-change` when users have to act on it, for example when it removes or renames a field of the `Minecraft` CRD or a flag of `kubectl mcing`, changes a default so that an existing resource behaves differently, or makes an upgrade need a manual step. Those pull requests get their own `Breaking Changes` section in the release notes (`.github/release.yaml`).

To choose another version, do one of these on the release PR before merging it. Prefer the labels when they give the version you want, because tagpr then updates both files itself:

- Add the label `tagpr:minor` or `tagpr:major`. tagpr updates the PR on its next run, which happens on the next push to `main`. To run it now, start the `tagpr` workflow from the Actions tab
- Set the version by hand on the release PR branch. The edited `newTag` decides the tag
  1. Change `newTag` in `kustomization.yaml`. Write it without a leading `v`, for example `1.2.3`, because `TestChartVersion` compares it to `Chart.yaml` as a string
  2. Run `make helm-chart-version CHART_VERSION=<version>`, which sets the same version in `charts/mcing/Chart.yaml`. tagpr does not do this for a version set by hand, and `TestChartVersion` fails if the two differ
  3. Commit both files in the same commit. On each update, tagpr starts again from the version given by the labels and reapplies the manual commits one by one, dropping any that conflict. One commit keeps the two files together
  4. Before merging, check that the release PR still has your version

## Merging the release PR

The release PR runs the whole CI, including the end-to-end tests, each time it is updated. Merge it when you want to release; it can stay open while more changes are merged to `main`.

The release PR has the label `tagpr` and is created by the GitHub App, so it looks like a bot PR. Merging it releases, so do not merge it with tools that merge passing bot PRs. The label `tagpr` also keeps it out of the release notes (`.github/release.yaml`).

To prevent an accidental merge, the required check `Release approval` (`release-approval.yaml`) fails on the release PR until it has the label `release-approved`. To release, add that label and merge the PR after the check passes. The label stays when tagpr updates the PR, so remove it if you decide to wait.

## After the release

You may edit [the GitHub release page](https://github.com/kmdkuk/MCing/releases/latest) to add further details.
