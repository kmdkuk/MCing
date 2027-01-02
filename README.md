# MCing

[![CI](https://github.com/kmdkuk/mcing/actions/workflows/ci.yaml/badge.svg)](https://github.com/kmdkuk/mcing/actions/workflows/ci.yaml)

MCing is a Kubernetes operator for Minecraft server.

## Supported software

- Support Server Image: [itzg/minecraft-server](https://hub.docker.com/r/itzg/minecraft-server)
- Kubernetes: 1.35 1.36 1.37

## kubectl plugin installation

### go install

```bash
go install github.com/kmdkuk/mcing/cmd/kubectl-mcing@latest
```

### Binary

Download the binary from [GitHub Releases](https://github.com/kmdkuk/mcing/releases).

## Quick start

You can quickly run MCing using [kind](https://kind.sigs.k8s.io/).

```sh
$ cd e2e
$ make start bootstrap
$ cat <<EOF > minecraft-sample.yaml
apiVersion: mcing.kmdkuk.com/v1alpha1
kind: Minecraft
metadata:
  name: minecraft-sample
spec:
  # whitelist:
  #   mode: Merge # or Strict, to also remove the players who are not listed
  #   enabled: true
  #   users:
  #     - <invite player name>
  # ops:
  #   mode: Merge # or Strict, to also remove the players who are not listed
  #   users:
  #     - <operator player name>
  podTemplate:
    spec:
      containers:
      - name: minecraft
        image: itzg/minecraft-server
        env:
        - name: TYPE
          value: "PAPER"
        - name: EULA
          value: "true"
  serviceTemplate:
    spec:
      type: NodePort
  volumeClaimTemplates:
  - metadata:
      name: minecraft-data
    spec:
      accessModes: [ "ReadWriteOnce" ]
      storageClassName: standard
      resources:
        requests:
          storage: 1Gi
  serverPropertiesConfigMapName: mcing-server-props
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: mcing-server-props
data:
  motd: "[this is test]A Vanilla Minecraft Server powered by MCing"
  pvp: "true"
  difficulty: "hard"
EOF
$ kubectl --kubeconfig .kubeconfig apply -f minecraft-sample.yaml
$ kubectl --kubeconfig .kubeconfig port-forward svc/mcing-minecraft-sample 25565:25565
```

## Documentation

See <https://kmdk.uk/MCing>

## Development

See [docs/human/README.md](docs/human/README.md) for the development environment and release procedure, and [docs/ai/README.md](docs/ai/README.md) for the code structure and tests.

## Docker images

Docker images are available on [ghcr.io/kmdkuk/mcing](https://github.com/kmdkuk/packages/container/package/mcing).
