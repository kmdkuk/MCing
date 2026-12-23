# Serve metrics over HTTPS with authentication and authorization

- Status: Accepted
- Date: 2026-12-23
- Related rules or tests: `cmd/mcing-controller/cmd/run_test.go`, `hack/chart/metrics_test.go`, `e2e/metrics_test.go`

## Context

The bundled metrics Service pointed to port 8443, where nothing listened, because the kube-rbac-proxy patch was disabled. The controller served `/metrics` over plain HTTP on port 8080, and the Helm chart had no Service ([#1196](https://github.com/kmdkuk/mcing/issues/1196)).

## Decision

- Serve `/metrics` over HTTPS with the secure serving of controller-runtime, and authenticate and authorize every request with TokenReview and SubjectAccessReview
- Offer no flag to serve plain HTTP
- Issue the certificate with cert-manager from the CA of mcing-agent, with the usage `server auth` only

## Reason

- The metrics show the names of the servers and their numbers of players, and any Pod could read them
- One configuration is all that has to be tested and documented
- A self-signed certificate changes what readers must trust on every renewal, so a reader in another namespace could not keep verifying it. The CA of mcing-agent is valid for 10 years
- mcing-agent requires `client auth`, so this certificate cannot be used to call an agent

## Consequences

- Reading the metrics needs a token, the reader ClusterRole and the CA
- The metrics endpoint depends on the API server
- This is a breaking change: readers of plain HTTP on port 8080 stop working
- The controller Pod waits until cert-manager issues the certificate
