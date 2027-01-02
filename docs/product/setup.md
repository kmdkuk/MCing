<!--
related:
  - cmd/mcing-controller/cmd/root.go
  - config/
  - kustomization.yaml
  - charts/mcing/
update_when: the installation steps or controller flags change
-->

# Deploying MCing

You can install MCing with [Helm](#installing-with-helm) or with the [manifests](#installing-with-manifests).

## Installing with Helm

The chart is published as an OCI artifact on GitHub Container Registry. Its version is the version of MCing. Helm 3.8 or later is needed.

1. Install [cert-manager][]

    cert-manager is required. It issues the certificates of the admission webhooks, of the [metrics endpoint](monitoring.md#reading-the-metrics), and of the [connection between the controller and mcing-agent](architecture.md#connection-between-the-controller-and-mcing-agent).

    ```console
    $ kubectl apply -f https://github.com/cert-manager/cert-manager/releases/latest/download/cert-manager.yaml
    ```

2. Install the chart

    ```console
    $ helm install mcing oci://ghcr.io/kmdkuk/charts/mcing \
        --namespace mcing-system --create-namespace
    ```

    Add `--version <version>` to install a version other than the latest.

To upgrade, run `helm upgrade` with the same arguments. The chart upgrades the `Minecraft` CRD too.

`helm uninstall` keeps the CRD, so that it does not delete your `Minecraft` resources. Delete it yourself with `kubectl delete crd minecrafts.mcing.kmdkuk.com` if you want to remove them all.

### Values

The names of the resources start with `<fullname>`: the release name, followed by `-mcing` unless it already contains `mcing`. For the release `mcing`, it is `mcing`.

Show all values and their defaults with:

```console
$ helm show values oci://ghcr.io/kmdkuk/charts/mcing
```

| Value | Default | Description |
| ----- | ------- | ----------- |
| `image.repository` | `ghcr.io/kmdkuk/mcing-controller` | Image of the controller |
| `image.tag` | The version of the chart | Tag of the image |
| `resources` | 10m CPU and 64Mi memory requested | Resources of the controller |
| `crds.enabled` | `true` | Install the `Minecraft` CRD |
| `crds.keep` | `true` | Keep the CRD on `helm uninstall` |
| `controller.leaderElect` | `true` | `--leader-elect` |
| `controller.checkInterval` | `1m` | `--check-interval` |
| `controller.metricsBindAddress` | `:8443` | `--metrics-bind-address`. To disable it, use `--set-string controller.metricsBindAddress=0` |
| `controller.healthProbePort` | `8081` | Port of `--health-probe-bind-address` |
| `controller.initImage` | Same version as the controller | `--init-image-name` |
| `controller.agentImage` | Same version as the controller | `--agent-image-name` |
| `controller.extraArgs` | `[]` | Other flags, such as `--zap-log-level=debug` |
| `metrics.serviceMonitor.enabled` | `false` | Create a ServiceMonitor of the Prometheus Operator, see [Reading the metrics](monitoring.md#reading-the-metrics) |
| `metrics.serviceMonitor.labels` | `{}` | Additional labels of the ServiceMonitor |
| `metrics.serviceMonitor.interval` | | Scrape interval |
| `mcRouter.enabled` | `false` | `--enable-mc-router` |
| `mcRouter.defaultDomain` | `minecraft.local` | `--mc-router-default-domain` |
| `mcRouter.*` | | The other `--mc-router-*` flags, see [mc-router](mc-router.md#enabling-mc-router) |
| `webhook.certManager.enabled` | `true` | Issue the webhook certificate with cert-manager |
| `webhook.certManager.issuerRef` | A self-signed Issuer | Issuer of the webhook certificate |
| `webhook.secretName` | `<fullname>-webhook-server-cert` | Secret with the webhook certificate |
| `webhook.caBundle` | | CA of the webhook certificate, when `webhook.certManager.enabled` is false |
| `agentClients` | `[]` | [Clients of mcing-agent](agent-clients.md), each with a `name` and a `namespace` |

For example, to enable mc-router:

```console
$ helm upgrade --install mcing oci://ghcr.io/kmdkuk/charts/mcing \
    --namespace mcing-system --create-namespace \
    --set mcRouter.enabled=true \
    --set mcRouter.defaultDomain=mc.example.com
```

The chart grants permissions to the service account of mc-router in `mcRouter.namespace`, so you do not need to change any binding.

### Bringing your own webhook certificate

cert-manager is still needed for the certificates of mcing-agent and of the metrics endpoint. Only the webhook certificate is yours: set `webhook.certManager.enabled=false`. Then create a TLS Secret for the DNS name `<fullname>-webhook-service.<namespace>.svc` yourself, name it in `webhook.secretName`, and set `webhook.caBundle` to the base64 encoded CA certificate that signed it.

## Installing with manifests

1. Prepare cert-manager

    MCing depends on [cert-manager][] to issue the TLS certificates for the admission webhooks,
    for the [metrics endpoint](monitoring.md#reading-the-metrics), and for the [connection between the controller and mcing-agent](architecture.md#connection-between-the-controller-and-mcing-agent).
    If cert-manager is not installed on your cluster, install it as follows:

    ```console
    $ curl -fsLO https://github.com/jetstack/cert-manager/releases/latest/download/cert-manager.yaml
    $ kubectl apply -f cert-manager.yaml
    ```

2. Apply MCing manifests

    ```console
    $ curl -fsLO https://github.com/kmdkuk/MCing/releases/latest/download/install.yaml
    $ kubectl apply --server-side -f install.yaml
    ```

    Use `--server-side`. The `Minecraft` CRD is too large for client-side apply,
    which stores the whole object in the `kubectl.kubernetes.io/last-applied-configuration` annotation.

## Customizing Controller Settings

With Helm, set the [values](#values). With the manifests, download and edit `install.yaml` before applying:

```console
$ curl -fsLO https://github.com/kmdkuk/MCing/releases/latest/download/install.yaml
# Edit install.yaml to add/modify controller flags
$ kubectl apply --server-side -f install.yaml
```

### Controller Flags

The MCing controller supports the following flags:

| Flag                           | Default  | Description                                     |
| ------------------------------ | -------- | ----------------------------------------------- |
| `--metrics-bind-address`       | `:8443`  | The address of the [metrics endpoint](monitoring.md#reading-the-metrics) (HTTPS). `0` disables it |
| `--metrics-cert-path`          |          | Directory of the metrics certificate. A self-signed certificate is generated when empty |
| `--metrics-cert-name`          | `tls.crt` | File name of the metrics certificate           |
| `--metrics-cert-key`           | `tls.key` | File name of the metrics key                   |
| `--health-probe-bind-address`  | `:8081`  | The address the probe endpoint binds to         |
| `--leader-elect`               | `false`  | Enable leader election for HA                   |
| `--check-interval`             | `1m`     | Interval of Minecraft server maintenance checks |
| `--init-image-name`            | `ghcr.io/kmdkuk/mcing-init:<version>`   | Image of the `mcing-init` container   |
| `--agent-image-name`           | `ghcr.io/kmdkuk/mcing-agent:<version>`  | Image of the `mcing-agent` container  |
| `--webhook-cert-path`          | `/tmp/k8s-webhook-server/serving-certs` | Directory of the webhook certificate  |
| `--webhook-cert-name`          | `tls.crt` | File name of the webhook certificate           |
| `--webhook-cert-key`           | `tls.key` | File name of the webhook key                   |
| `--agent-client-cert-dir`      | `/etc/mcing/agent-client-tls` | Directory of `tls.crt`, `tls.key` and `ca.crt` of the client certificate for mcing-agent |
| `--agent-cert-namespace`       | `$POD_NAMESPACE` | Namespace of the Issuer and the Certificates of mcing-agent. Another namespace needs [its own resources](#another-namespace-for-the-agent-certificates) |
| `--agent-issuer-name`          | `mcing-agent-ca-issuer` | cert-manager Issuer that signs the certificates of mcing-agent |

If you use your own client certificate in `--agent-client-cert-dir`, its common name must be `mcing-controller`.
mcing-agent lets other names call only the [RPCs for clients](agent-clients.md#rpcs).

For the `--enable-mc-router` and `--mc-router-*` flags, see [mc-router](mc-router.md#enabling-mc-router).

### Another namespace for the agent certificates

MCing lets the controller manage cert-manager Certificates only in its own namespace.
If you set `--agent-cert-namespace` to another namespace, create these in that namespace yourself:

- A cert-manager Issuer with the name in `--agent-issuer-name`. It must sign with the same CA as the client certificate of the controller
- A Role and a RoleBinding for the ServiceAccount of the controller. Its name depends on how you installed MCing:
    - Manifests: `mcing-controller-manager`
    - Helm chart: `mcing` for the release `mcing`, or the value of `serviceAccount.name` if you set it. `kubectl -n <controller-namespace> get serviceaccounts` shows it

    ```yaml
    apiVersion: rbac.authorization.k8s.io/v1
    kind: Role
    metadata:
      name: mcing-agent-cert-role
      namespace: <agent-cert-namespace>
    rules:
      - apiGroups: ["cert-manager.io"]
        resources: ["certificates"]
        verbs: ["get", "create", "update", "patch", "delete"]
    ---
    apiVersion: rbac.authorization.k8s.io/v1
    kind: RoleBinding
    metadata:
      name: mcing-agent-cert-rolebinding
      namespace: <agent-cert-namespace>
    roleRef:
      apiGroup: rbac.authorization.k8s.io
      kind: Role
      name: mcing-agent-cert-role
    subjects:
      - kind: ServiceAccount
        name: <controller-service-account>
        namespace: <controller-namespace>
    ```

## Upgrading to the version with mutual TLS

From this version, the controller connects to mcing-agent over mutual TLS. Upgrading works as follows:

1. `install.yaml` creates the CA and the client certificate of the controller in `mcing-system`
2. For each `Minecraft`, the controller creates a Certificate and waits until cert-manager issues it.
   Until then, it does not change the existing StatefulSet
3. The controller updates the StatefulSet, which restarts the Pod with the new mcing-agent and its certificate

This section is about `install.yaml`. Every version of the Helm chart already has mutual TLS.

Between steps 1 and 3, the [periodic sync](players.md) of operators and the whitelist fails and is retried.
Use a `kubectl-mcing` of the same version, because `kubectl mcing download` connects to another port of the agent.

### Rolling back

Apply the `install.yaml` of the previous version. Its controller updates the StatefulSets back, so the Pods restart
with the agent without TLS. It does not delete what this version created; delete it if you do not upgrade again:

```console
$ kubectl -n mcing-system delete certificates.cert-manager.io -l mcing.kmdkuk.com/minecraft-name
$ kubectl -n mcing-system delete secrets -l mcing.kmdkuk.com/minecraft-name
$ kubectl -n mcing-system delete certificates.cert-manager.io mcing-agent-ca mcing-agent-client-cert
$ kubectl -n mcing-system delete issuers.cert-manager.io mcing-agent-ca-issuer
$ kubectl -n mcing-system delete secrets mcing-agent-ca mcing-agent-client-cert
```

The Secrets `mcing-<name>-agent-tls` in the namespaces of the servers are deleted with each `Minecraft`.
If you registered clients, also see [below](#clients-of-mcing-agent-and-versions).

## Clients of mcing-agent and versions

An agent of a version without [clients](agent-clients.md) allows every RPC to any client certificate.
After an upgrade, this stays so for each server until its Pod restarts with the new mcing-agent.

Before you roll back to such a version, remove the clients, because its controller does not delete their Secrets:

1. Delete the Certificates of the clients, or remove them from `agentClients`
2. Delete their issued Secrets:

    ```console
    $ kubectl -n mcing-system delete secrets -l mcing.kmdkuk.com/agent-client-namespace
    ```

3. Check that the controller has deleted the copies. This must list nothing:

    ```console
    $ kubectl get secrets -A -l mcing.kmdkuk.com/agent-client-copy=true
    ```

The old agent allows every RPC to a client that still has its certificate.
If a client may have kept it, also [replace the CA](#replacing-the-ca).

## Upgrading to the version with HTTPS metrics

From this version, `/metrics` is served over HTTPS on port 8443 and requires authentication and authorization.
Plain HTTP on port 8080 is gone, so change every reader of the metrics as described in [Reading the metrics](monitoring.md#reading-the-metrics):
use the URL of the metrics Service, send the token of a ServiceAccount that has the reader ClusterRole, and trust the CA.

- If you set `--metrics-bind-address=:8080` or `controller.metricsBindAddress: ":8080"` yourself, the endpoint now serves HTTPS on 8080
- The new Pod waits until cert-manager issues the certificate of the metrics endpoint
- With the manifests, `kubectl apply` does not delete the RBAC of the previous version. Delete it yourself:

    ```console
    $ kubectl delete clusterrolebinding mcing-proxy-rolebinding
    $ kubectl delete clusterrole mcing-proxy-role
    ```

- The Helm chart now creates a Service, a Certificate and ClusterRoles for the metrics endpoint, and lets the controller create TokenReviews and SubjectAccessReviews.
  The account that runs `helm upgrade` needs the permission to create them

## Upgrading to the version with a namespaced Certificate permission

From this version, the controller can manage cert-manager Certificates only in its own namespace, not in the whole cluster.
If you set `--agent-cert-namespace` to another namespace, create the [Role and RoleBinding](#another-namespace-for-the-agent-certificates) there before you upgrade.
Otherwise the controller can no longer manage the Certificates of mcing-agent, and it fails to reconcile and delete every `Minecraft`, including existing ones. With the default namespace, you do not have to do anything.

## Upgrading to the version with modes for operators and the whitelist

From this version, `spec.ops` and `spec.whitelist` have a [mode](players.md#modes), and the default `Merge` does not remove anyone.
Previous versions removed the players who were not in the list. To keep that, set the mode:

```yaml
spec:
  ops:
    mode: Strict
    users:
      - player1
  whitelist:
    mode: Strict
    enabled: true
    users:
      - player1
```

A field that is not set is not managed any more. However, previous versions stored `whitelist.enabled: false` in every `Minecraft` resource that did not set `spec.whitelist`, so MCing keeps turning the whitelist of these servers off.
To manage the whitelist yourself, remove the field once from each of them:

```console
$ kubectl patch minecraft <name> --type=merge -p '{"spec":{"whitelist":null}}'
```

They also stored an empty `ops`. With `Merge` it changes nothing, so you can leave it.

The controller restarts the Pods with the new mcing-agent. Until the Pod of a server has restarted, its previous agent still removes players who are not in the list.

## Replacing the CA

cert-manager renews the CA before it expires, but the certificates issued from the old CA are used until they are renewed.
To use a new CA at once, delete the issued Secrets in `mcing-system` after the CA Secret `mcing-agent-ca` is renewed:

```console
$ kubectl -n mcing-system delete secrets -l mcing.kmdkuk.com/minecraft-name
$ kubectl -n mcing-system delete secrets mcing-agent-client-cert metrics-server-cert
$ kubectl -n mcing-system delete secrets -l mcing.kmdkuk.com/agent-client-namespace
```

cert-manager issues them again, the controller copies the agent and client certificates, and both sides load the new files without restarts.
The periodic sync fails until all of them are issued again.
Give the new `ca.crt` to the readers of the [metrics](monitoring.md#reading-the-metrics) that have a copy of it.
The Secrets of [clients](agent-clients.md) in their namespaces disappear until then. Running Pods keep their files.

With Helm, the CA Secret is `<fullname>-agent-ca`, the client certificate Secret is `<fullname>-agent-client-cert` and the metrics certificate Secret is `<fullname>-metrics-server-cert`, in the release namespace.

[cert-manager]: https://cert-manager.io/
