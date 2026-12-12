---
related:
  - kustomization.yaml
  - .goreleaser.yaml
  - .github/workflows/create-release-pr.yaml
  - .github/workflows/push-tag.yaml
  - .github/workflows/release.yaml
update_when: the release workflow or versioning changes
---

# Release procedure

Follow [semantic versioning 2.0.0](https://semver.org/spec/v2.0.0.html) to choose a new version number.

1. A release PR changes `newTag` in `kustomization.yaml`, on a branch named `release/v<version>`
2. Merging it pushes the tag `v<version>` automatically (`push-tag.yaml`). The branch name decides the tag
3. The tag starts `release.yaml`, which publishes the images, binaries, `install.yaml` and the GitHub release

## Creating the release PR

**Automatically**: `create-release-pr.yaml` runs every Monday. It creates a PR for a patch release if every PR merged since the last tag has the label `dependencies` or `dependencies/security`.

**With the workflow**: start `create-release-pr.yaml` manually to release other changes. Set `version` (e.g. `v0.8.0`), or `force` to increment the patch version without checking labels.

**By hand**:

```console
$ VERSION=1.2.3
$ git checkout -b release/v$VERSION origin/main
# Update newTag in kustomization.yaml
$ git commit -a -m "chore: bump image tag to $VERSION"
$ git push origin release/v$VERSION
```

## After the release

You may edit [the GitHub release page](https://github.com/kmdkuk/MCing/releases/latest) to add further details.
