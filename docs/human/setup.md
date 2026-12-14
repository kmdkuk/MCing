---
related:
  - Makefile
  - lefthook.yml
  - aqua.yaml
  - Tiltfile
  - cluster.yaml
  - e2e/Makefile
synced: 6565c29f4912c7c250c06528c4e30c224b45b2a5
---

# Development environment

Requirements: Go (version in `go.mod`), Docker and [aqua](https://aquaproj.github.io/). aqua installs every other tool at the version pinned in `aqua.yaml`. Set up each clone or worktree with:

```sh
make setup
```

It installs the tools, the Go modules and the API server binaries for the tests, and the Git hooks of [Lefthook](https://lefthook.dev/). The pre-commit hook formats and lints the staged Go files. The hooks are shared by the worktrees of a clone.

[Claude Code](https://claude.com/claude-code) also runs a hook from `.claude/settings.json` that needs `python3`.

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

The [e2e tests](../ai/testing.md#end-to-end-tests) use another kind cluster, `mcing`.
