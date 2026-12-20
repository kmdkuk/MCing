---
related:
  - kustomization.yaml
  - .tagpr
  - .goreleaser.yaml
  - .github/release.yaml
  - .github/workflows/tagpr.yaml
  - .github/workflows/release-approval.yaml
  - .github/workflows/release.yaml
synced: ea1af23e6baa972cd6c8d168a17891cb2eb26f79
---

# Release procedure

Follow [semantic versioning 2.0.0](https://semver.org/spec/v2.0.0.html) to choose a new version number.

Releases are managed by [tagpr](https://github.com/Songmu/tagpr) (`tagpr.yaml`, configured in `.tagpr`).

1. While `main` has unreleased changes, tagpr keeps a release PR open on a branch named `tagpr-from-v<previous version>`. It changes `newTag` in `kustomization.yaml` and is updated on every push to `main`
2. Merging it pushes the tag `v<version>`, where the version is `newTag` in the merged `kustomization.yaml`
3. The tag starts `release.yaml`, which publishes the images, binaries, `install.yaml` and the GitHub release with GoReleaser. tagpr itself creates no GitHub release and does not update `CHANGELOG.md`

`tagpr.yaml` uses the GitHub App token (secrets `APP_ID` and `PRIVATE_KEY`). A tag or branch pushed with `GITHUB_TOKEN` would start neither `release.yaml` nor CI on the release PR.

## Choosing the version

tagpr proposes a minor release if a PR merged since the last tag has the label `enhancement`, and a patch release otherwise. It shows this with the label `tagpr:minor` on the release PR.

To choose another version, do one of these on the release PR before merging it:

- Add the label `tagpr:minor` or `tagpr:major`. tagpr updates the PR on its next run, which happens on the next push to `main`. To run it now, start the `tagpr` workflow from the Actions tab
- Change `newTag` in `kustomization.yaml` on the release PR branch. The edited version decides the tag

## Merging the release PR

The release PR runs the whole CI, including the end-to-end tests, each time it is updated. Merge it when you want to release; it can stay open while more changes are merged to `main`.

The release PR has the label `tagpr` and is created by the GitHub App, so it looks like a bot PR. Merging it releases, so do not merge it with tools that merge passing bot PRs. The label `tagpr` also keeps it out of the release notes (`.github/release.yaml`).

To prevent an accidental merge, the required check `Release approval` (`release-approval.yaml`) fails on the release PR until it has the label `release-approved`. To release, add that label and merge the PR after the check passes. The label stays when tagpr updates the PR, so remove it if you decide to wait.

## After the release

You may edit [the GitHub release page](https://github.com/kmdkuk/MCing/releases/latest) to add further details.
