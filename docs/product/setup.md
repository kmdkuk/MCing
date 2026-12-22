<!--
related:
  - cmd/mcing-controller/cmd/root.go
  - config/
  - kustomization.yaml
update_when: the installation steps or controller flags change
-->

# Deploying MCing

## Basic Installation

1. Prepare cert-manager

    MCing depends on [cert-manager][] to issue the TLS certificates for the admission webhooks
    and for the [connection between the controller and mcing-agent](architecture.md#connection-between-the-controller-and-mcing-agent).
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

To customize the MCing controller, download and edit `install.yaml` before applying:

```console
$ curl -fsLO https://github.com/kmdkuk/MCing/releases/latest/download/install.yaml
# Edit install.yaml to add/modify controller flags
$ kubectl apply --server-side -f install.yaml
```

### Controller Flags

The MCing controller supports the following flags:

| Flag                           | Default  | Description                                     |
| ------------------------------ | -------- | ----------------------------------------------- |
| `--metrics-bind-address`       | `:8080`  | The address the metric endpoint binds to        |
| `--health-probe-bind-address`  | `:8081`  | The address the probe endpoint binds to         |
| `--leader-elect`               | `false`  | Enable leader election for HA                   |
| `--check-interval`             | `1m`     | Interval of Minecraft server maintenance checks |
| `--init-image-name`            | `ghcr.io/kmdkuk/mcing-init:<version>`   | Image of the `mcing-init` container   |
| `--agent-image-name`           | `ghcr.io/kmdkuk/mcing-agent:<version>`  | Image of the `mcing-agent` container  |
| `--webhook-cert-path`          | `/tmp/k8s-webhook-server/serving-certs` | Directory of the webhook certificate  |
| `--webhook-cert-name`          | `tls.crt` | File name of the webhook certificate           |
| `--webhook-cert-key`           | `tls.key` | File name of the webhook key                   |
| `--agent-client-cert-dir`      | `/etc/mcing/agent-client-tls` | Directory of `tls.crt`, `tls.key` and `ca.crt` of the client certificate for mcing-agent |
| `--agent-cert-namespace`       | `$POD_NAMESPACE` | Namespace of the Issuer and the Certificates of mcing-agent |
| `--agent-issuer-name`          | `mcing-agent-ca-issuer` | cert-manager Issuer that signs the certificates of mcing-agent |

For the `--enable-mc-router` and `--mc-router-*` flags, see [mc-router](mc-router.md#enabling-mc-router).

## Upgrading to the version with mutual TLS

From this version, the controller connects to mcing-agent over mutual TLS. Upgrading works as follows:

1. `install.yaml` creates the CA and the client certificate of the controller in `mcing-system`
2. For each `Minecraft`, the controller creates a Certificate and waits until cert-manager issues it.
   Until then, it does not change the existing StatefulSet
3. The controller updates the StatefulSet, which restarts the Pod with the new mcing-agent and its certificate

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

## Replacing the CA

cert-manager renews the CA before it expires, but the certificates issued from the old CA are used until they are renewed.
To use a new CA at once, delete the issued Secrets in `mcing-system` after the CA Secret `mcing-agent-ca` is renewed:

```console
$ kubectl -n mcing-system delete secrets -l mcing.kmdkuk.com/minecraft-name
$ kubectl -n mcing-system delete secrets mcing-agent-client-cert
```

cert-manager issues them again, the controller copies the agent certificates, and both sides load the new files without restarts.
The periodic sync fails until all of them are issued again.

[cert-manager]: https://cert-manager.io/
