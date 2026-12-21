# Mount an existing claim for the data volume

- Status: Accepted
- Date: 2026-12-20
- Related rules or tests: `api/v1alpha1/minecraft_validation.go`, `api/v1alpha1/minecraft_webhook_test.go`

## Context

Users who already run a server have no way to bring its world data into MCing (issue #41). The data volume always came from `volumeClaimTemplates`, so the claim is created empty by the StatefulSet.

## Decision

`spec.existingDataClaimName` names a `PersistentVolumeClaim` in the same namespace. When it is set, the StatefulSet has no claim template, and the Pod mounts that claim as the volume `minecraft-data`. The webhook requires exactly one of the two, and rejects setting, changing or removing the field after creation.

## Reason

- A Pod volume keeps the rest of the Pod unchanged: every container still mounts `minecraft-data` at `/data`.
- MCing does not own the claim, so deleting the `Minecraft` resource keeps the data. Claims from the template are owned by the `Minecraft` resource and deleted with it.
- `volumeClaimTemplates` of a StatefulSet are immutable. Switching between a template and an existing claim would fail to update the StatefulSet, and switching the claim would replace the world. Users who need it recreate the `Minecraft` resource.
