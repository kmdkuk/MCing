---
related:
  - Makefile
  - e2e/
  - hack/verify/
  - hack/chart/
  - charts/mcing/ci/
  - internal/controller/suite_test.go
  - internal/controller/helper_test.go
  - api/v1alpha1/webhook_suite_test.go
  - .github/workflows/ci.yaml
update_when: a test command, test helper, or CI job changes
---

# Testing

| Level | Where | Needs |
| ----- | ----- | ----- |
| Unit | `*_test.go` in most packages (testify or Ginkgo) | Nothing |
| envtest | `internal/controller`, `api/v1alpha1` (Ginkgo) | `KUBEBUILDER_ASSETS` |
| End-to-end | `e2e/` (Ginkgo) | Docker, kind |
| Docs | `hack/verify/` | Nothing |
| Helm chart | `hack/chart/`, `make helm-lint` | `helm` from aqua |

## Commands

`make test` runs code generation including the Helm chart, `go vet`, golangci-lint with fixes, `make helm-lint`, the docs and chart checks, then the unit and envtest tests. It rewrites files. CI runs `make test LINT_TARGET=lint`, which only checks lint and formatting. Run `make setup` once before it.

For a quick check while editing:

```sh
go test ./pkg/config/ -run TestParseServerProps
go test -count=1 ./hack/verify/...
go test -count=1 ./hack/chart/...
make helm-lint
golangci-lint run ./internal/controller/...
```

envtest packages need the API server binaries. Use the version of `ENVTEST_K8S_VERSION` in the `Makefile`:

```sh
export KUBEBUILDER_ASSETS="$(setup-envtest use 1.37.0 -p path)"
go test ./internal/controller/ -ginkgo.focus 'RCON Secret'
```

## Writing tests

- Cover failure cases as well as successes
- Describe each step with `// Given:`, `// When:` and `// Then:` comments
- Put mocks in `mock_test.go` of the package
- When a function polled by `Eventually` or `Consistently` checks something, take `g Gomega` and assert with matchers. Do not compare by hand and build an error
- When it yields a single value, such as an error or a bool, return the value and match it: `Eventually(func() error { return k8sClient.Get(...) }).Should(Succeed())`

### Specs for MinecraftReconciler

Call `runMinecraftController(namespace, gatewayConfig)` in the `Describe` (`internal/controller/helper_test.go`). Before each spec it creates the namespace, deletes what is left in it, and starts a manager that watches only that namespace. It returns the mock `MinecraftManager`, so a spec can check which resources the periodic sync tracks.

- Use a different namespace for each top-level `Describe`. Ginkgo does not keep the order between them
- cert-manager does not run. A fake issuer creates the Secret of each Certificate. `runMinecraftController` uses the namespace also as the controller namespace; `runMinecraftControllerWith(namespace, certNamespace, gatewayConfig, issue)` uses another one, as in a real cluster, and can leave out the fake issuer. The Certificate CRD is in `internal/controller/testdata/crd/`
- envtest runs no controllers of Kubernetes itself: Pods are never created, and deleting an owner does not delete what it owns
- Test pure functions such as `makeMinecraftContainer` without the helper

### Helm chart

`make helm-lint` runs `helm lint --strict` and `helm template` with each `charts/mcing/ci/*-values.yaml`; add a file there for a new combination of values. `hack/chart/` renders the chart with `--set` and decodes the objects strictly into Kubernetes types, so add a spec there for a new value.

## End-to-end tests

```sh
cd e2e
make start                                   # build images and create the kind cluster "mcing"
make test                                    # all tests
make test GINKGO_OPT="--focus autopause"     # one feature, see suite_test.go for names
make bootstrap                               # only deploy MCing, through the "bootstrap" spec
make stop
```

They start real Minecraft servers and take minutes. The number of parallel processes is derived from the CPU count and available memory; limit it with `E2E_MAX_PROCS`. `make logs` exports the cluster logs.

To check what a server does while its Pod terminates, call `followLogs` (`e2e/helper_test.go`) before the restart and assert on the collected output, as `e2e/graceful_shutdown_test.go` does. The new Pod has the same name, so `kubectl logs` can no longer read the old one. Then wait with `waitPodReplaced`. Choose log lines that the server does not also write at startup: Paper logs `Saving chunks` there too. To check that the server was not killed, call `watchServerExit` before the restart.

CI runs them against three Kubernetes versions.
