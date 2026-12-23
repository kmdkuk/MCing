---
related:
  - internal/controller/gateway_controller.go
  - internal/controller/minecraft_service.go
  - internal/controller/minecraft_address.go
  - config/rbac/mc_router_role.yaml
  - config/rbac/mc_router_role_binding.yaml
update_when: the gateway resources, or the effect of mc-router on the Service of a server, change
---

# mc-router gateway

For the user's view and flags, see [mc-router](../product/mc-router.md). Both parts below depend on `GatewayConfig`, which is built from the flags in `cmd/mcing-controller/cmd/run.go`.

## GatewayReconciler

Registered only with `--enable-mc-router`. It creates cluster-wide resources, independent of which `Minecraft` resource triggered it:

1. Namespace `--mc-router-namespace`. Created if missing, never updated
2. ServiceAccount `--mc-router-service-account`
3. Deployment `mc-router`
4. Service `mc-router`. An assigned NodePort is kept

It is triggered by events of `Minecraft` resources, then runs again every `--mc-router-reconcile-interval`. Nothing is created until the first `Minecraft` resource exists. The resources have no owner, so they stay when all `Minecraft` resources are deleted or the flag is turned off.

The permission for mc-router to list Services is not created by the reconciler. It is in `config/rbac/mc_router_role*.yaml`, bound to the default namespace and service account.

## Service of each server

With mc-router enabled, `reconcileService` in `minecraft_service.go` changes the non-headless Service:

- sets the annotation `mc-router.itzg.me/externalServerName` to `externalHostname` or `<name>.<namespace>.<default-domain>`. A value in `serviceTemplate` is ignored
- forces the type to `ClusterIP` and clears NodePorts. Other settings in `serviceTemplate` are kept

`MinecraftReconciler` also reads the port of the Service `mc-router` for [`status.address`](reconcile.md#address).
