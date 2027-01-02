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
kubectl mcing download <minecraft-name> [flags]
```

| Flag | Default | Description |
| ---- | ------- | ----------- |
| `-o`, `--output` | `<minecraft-name>-data.tar.gz` | Output file |
| `-n`, `--namespace` | The namespace of the current context | Namespace of the `Minecraft` resource |
| `-c`, `--container` | `minecraft` | Container that runs `tar`. It must mount `/data` |
| `-e`, `--exclude` | None | Pattern to exclude. Can be repeated, for example `-e logs -e "*.jar"` |

The command first asks mcing-agent whether [auto-pause](auto-pause.md) has stopped the server. It does not rely on the status of the `Minecraft` resource, which can be out of date. If the agent cannot tell, the command fails. An agent that is too old to be asked is taken for one with a running server, so the command fails at `save-off` if that server is paused. For a running server, it:

1. Executes `save-off` to disable auto-save
2. Executes `save-all flush` to ensure all data is written
3. Compresses and downloads the `/data` directory with `tar` in the Pod, into a temporary file next to the output file
4. Executes `save-on` to re-enable auto-save
5. Reads the whole downloaded archive, without extracting it, and renames it to the output file if it is complete

The command sends the commands to mcing-agent through a port-forward to the port 9081 on the loopback address of the Pod, which needs no client certificate, so the user needs permission to create `pods/portforward` and `pods/exec`, and to get `minecrafts` and `statefulsets`.

If the server does not accept commands, for example while it is starting, the command fails at step 1 without changing auto-save. Try again later.

Once step 1 may have reached the server, step 4 always runs, even when a step fails or the command is interrupted with Ctrl+C or `SIGTERM`. An interrupt also stops the command while it is still connecting to mcing-agent. If step 4 itself fails, the command exits with an error that shows how to run `save-on` by hand. Step 5 still runs then, so a complete archive is kept.

Step 5 fails if the archive is incomplete or broken, for example because its end was lost on the way. Run the command again in that case. It does not keep auto-save disabled. If the download or step 5 fails or is interrupted, no partial archive is left and an existing file at the output path is not changed.

If the server is paused by auto-pause, only steps 3 and 5 are executed. If the server is [suspended](suspend.md), that is, its StatefulSet has zero replicas, it has no Pod and the command fails without doing anything. Resume the server first.

The plugin also has the `suspend` and `resume` commands. See [Suspend and resume](suspend.md).

Use the same version of `kubectl-mcing` as the controller.

## Excluding files

`session.lock` is always excluded. The command passes each pattern to `tar --exclude` in the container. With GNU tar, a pattern without `/` matches a file or directory of that name at any depth.

To exclude files at every download, add patterns to the `backup.excludes` field:

```yaml
spec:
  backup:
    excludes:
      - "*.jar"
      - "logs"
      - "cache"
```

To exclude more files at one download, add `--exclude`. The command uses `session.lock`, the patterns in `backup.excludes` and the patterns of `--exclude` together.
