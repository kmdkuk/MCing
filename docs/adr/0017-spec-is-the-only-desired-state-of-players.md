# Take the desired operators and whitelist only from the spec

- Status: Accepted
- Date: 2027-01-01
- Related rules or tests: `internal/minecraft/process_test.go`, `pkg/server/sync_mode_test.go`, `api/v1alpha1/minecraft_types_sync_test.go`, `e2e/ops_whitelist_test.go`

## Context

The periodic sync made the operators and the whitelist match the spec exactly, also when the spec did not set them. So it removed the operators of `ops.json` in `otherConfigMapName` and those added in game, and switched the whitelist off ([#829](https://github.com/kmdkuk/mcing/issues/829)).

## Decision

- `spec.ops` and `spec.whitelist` are pointers. With nil, MCing does not manage the list and the sync sends no RPC
- Each has a `mode`. `Merge`, the default, only adds users. `Strict` also removes the users who are not in the spec
- The spec is the only desired state. The files of `otherConfigMapName` are copied at Pod start and never read by the sync
- The desired state must never be read from `/data`
- The mode is in the RPC, and its value 0 is `MERGE`

## Reason

- The server owns `/data/ops.json` and `/data/whitelist.json` after the start. If the ConfigMap were a desired state too, a user could not give only initial lists, and removing a user would need a change in two objects
- `/data/ops.json` is the current state ([ADR 0002](0002-read-ops-json-for-operators.md)). If it were the desired state too, the difference would always be empty
- A mistake that empties the list removes everyone with `Strict`, without a way back. Only users who ask for it get this
- `Strict` exists for users who keep the complete state of the server in the manifest
- The agent computes the difference, so the controller cannot express `Merge` by changing the users it sends. With 0 as `MERGE`, an older controller that does not send the mode removes nobody

## Consequences

- With `Merge`, removing a user from the spec does not remove the user from the server
- `whitelist.enabled` is applied in both modes
- Controllers before this decision stored `whitelist: {enabled: false}` in resources that did not set it, when they added the finalizer. It cannot be told apart from a value set by a user, so the whitelist stays managed until the user removes the field
- An agent older than the controller ignores the mode and removes users until its Pod restarts
