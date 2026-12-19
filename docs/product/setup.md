<!--
related:
  - cmd/mcing-controller/cmd/root.go
  - config/
  - kustomization.yaml
update_when: the installation steps or controller flags change
-->

# Deploying MCing

## Basic Installation

1. (Optional) Prepare cert-manager

    MCing depends on [cert-manager][] to issue TLS certificate for admission webhooks.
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

For the `--enable-mc-router` and `--mc-router-*` flags, see [mc-router](mc-router.md#enabling-mc-router).

[cert-manager]: https://cert-manager.io/
