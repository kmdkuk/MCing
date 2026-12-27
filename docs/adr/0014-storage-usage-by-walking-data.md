# Measure the storage usage by walking the data directory

- Status: Accepted
- Date: 2026-12-27
- Related rules or tests: `pkg/server/storage_test.go`, `internal/minecraft/storage_test.go`

## Context

The controller exports how much storage each server uses (see [#1226](https://github.com/kmdkuk/mcing/issues/1226) and [ADR 0005](0005-export-metrics-from-controller.md)). The data volume can be of any type, including hostPath and an existing claim. The agent mounts it at `/data` and runs as uid 1000.

## Decision

- The agent RPC `GetStorageUsage` walks `/data` like `du` and sums the blocks allocated to the files and directories. The controller exports it as `mcing_storage_used_bytes`
- A directory that cannot be read fails the RPC, so there is no series. The exception is `lost+found` directly in the data directory when reading it is not permitted: only its own blocks are counted
- The walk runs at every `--check-interval`, as the last step after the whitelist and ops sync, with a deadline of half of the interval. There is no separate interval flag
- The agent stops the walk when the request is cancelled, allows one walk at a time, and answers `Unavailable` to a second one

## Reason

- Blocks are what the files take on the volume. The apparent size is too large for a sparse file
- `statfs` gives the usage of the whole file system, which for hostPath is the whole file system of the node
- The kubelet has no volume statistics for hostPath
- A `status` field would cost a write and a reconcile at each sync
- A partial value would look like less usage than there is
- ext4 creates `lost+found`, owned by root with mode 0700, so without the exception the metric would never appear on such a volume

## Consequences

- There is no value while the server is suspended, because there is no Pod
- The metric does not tell the capacity of the volume
- The walk reads the metadata of every file at each sync. `du` over 178,000 files and directories on a local SSD took 3.5 to 5 seconds (state of the page cache unknown). HDD and NFS were not measured. On a slow volume, a longer `--check-interval` gives the walk more time
- A system call can hang, for example on NFS, so a walk may outlive its request
- A plugin that keeps a directory of another user with mode 0700 hides the metric. The error of the agent names the path
- Files that change during the walk make the value approximate
- An agent older than the controller returns `Unimplemented`, which is not an error
