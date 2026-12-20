# Record the configuration hash in the termination message of mcing-init

- Status: Accepted
- Date: 2026-12-20
- Related rules or tests: `internal/controller/minecraft_status_test.go`, `cmd/mcing-init/cmd/run_test.go`

## Context

mcing-init copies the files of the ConfigMap `mcing-<name>` to `/data` only when the Pod starts. See [Config flow](../ai/config-flow.md). Users need to know when a change of the configuration waits for a restart, but MCing must not restart the server by itself.

The `RestartRequired` condition compares a hash of the current ConfigMap with a hash of the configuration that the running Pod started with. The second hash has to be recorded somewhere.

## Decision

mcing-init hashes the files it reads from `/mcing-config` with `config.HashConfigData` and writes the hash to `/dev/termination-log`. The kubelet copies it to `status.initContainerStatuses[].state.terminated.message` of the Pod. The controller hashes the data it generates with the same function and compares the two.

The kubelet can switch the mounted ConfigMap to a new version while mcing-init copies it. mcing-init therefore reads `/mcing-config` before and after the copy and copies again until the two match, so that the hash describes the files that were copied. If they still differ after a few attempts, it records no hash.

## Reason

- An annotation on the Pod template would change the template whenever the configuration changes, which makes the StatefulSet restart the Pod. Automatic restart was rejected
- An annotation that the controller puts on the Pod after it starts can record a newer configuration than the one copied, if the ConfigMap changes in between. It also needs the `patch` permission on Pods
- The termination message is written by the process that copied the files, needs no permission, and survives restarts of the other containers, which do not run mcing-init again

A Pod started by an mcing-init without this feature has no hash. The condition is then `Unknown` until the Pod restarts.
