<!--
related:
  - cmd/kubectl-mcing/
  - internal/cli/download/
update_when: the kubectl plugin commands, flags, or backup steps change
-->

# Backup and download

The kubectl plugin `kubectl-mcing` downloads the server data as a compressed archive.

## Installing kubectl-mcing

```console
go install github.com/kmdkuk/mcing/cmd/kubectl-mcing@latest
```

Or download from [GitHub Releases](https://github.com/kmdkuk/mcing/releases).

## Downloading server data

```console
kubectl mcing download <minecraft-name> [-o output.tar.gz] [-n namespace]
```

The default output file is `<minecraft-name>-data.tar.gz`. This command:

1. Executes `save-off` to disable auto-save
2. Executes `save-all flush` to ensure all data is written
3. Compresses and downloads the `/data` directory
4. Executes `save-on` to re-enable auto-save

If the server is paused by [auto-pause](auto-pause.md), only step 3 is executed. A [suspended](suspend.md) server has no Pod, so resume it before downloading.

The plugin also has the `suspend` and `resume` commands. See [Suspend and resume](suspend.md).

## Excluding files

`session.lock` is always excluded. Add file patterns to the `backup.excludes` field to exclude more:

```yaml
spec:
  backup:
    excludes:
      - "*.jar"
      - "logs/*"
      - "cache/*"
```
