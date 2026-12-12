---
related:
  - aqua.yaml
  - Tiltfile
  - cluster.yaml
  - e2e/Makefile
update_when: the required tools or the way to run MCing locally changes
---

# Development environment

Requirements: Go (version in `go.mod`), Docker and [aqua](https://aquaproj.github.io/). aqua installs every other tool at the version pinned in `aqua.yaml`:

```sh
aqua i
```

## Running MCing with Tilt

```sh
make start  # create the kind cluster kind-mcing-dev with cert-manager
tilt up     # build, deploy, and redeploy on change
```

Open <http://localhost:10350> for build and controller logs. Tilt also applies `config/samples`.

To stop, exit `tilt up` with Ctrl-C, then:

```sh
tilt down
make stop
```

The [e2e tests](testing.md#end-to-end-tests) use another kind cluster, `mcing`.
