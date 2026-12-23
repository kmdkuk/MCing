# Client certificates of mcing-agent for registered clients

- Status: Accepted
- Date: 2026-12-23
- Related rules or tests: `pkg/server/authorize_test.go`, `cmd/mcing-agent/cmd/listen_test.go`, `internal/controller/agent_client_controller_test.go`, `internal/controller/agent_client_certificate_test.go`

## Context

Services in the cluster need to call mcing-agent, for example to send messages to players, without the RCON password and without permission to read Secrets. Only the controller had a client certificate, and the agent let any client certificate call every RPC ([#1189](https://github.com/kmdkuk/mcing/issues/1189)). See [ADR 0008](0008-mutual-tls-for-agent-grpc.md).

## Decision

- An administrator registers a client with a cert-manager Certificate in the controller namespace, issued by `mcing-agent-ca-issuer`. The label `mcing.kmdkuk.com/agent-client-namespace` in `spec.secretTemplate.labels` names the namespace of the client. The Helm value `agentClients` creates such Certificates
- The controller copies the issued Secret to that namespace under the same name, and follows renewals. It copies only a certificate whose only extended key usage is `client auth`, which is not a CA, and whose common name is not empty or `mcing-controller`. It never overwrites a Secret that it did not create
- On the listener with mutual TLS, the agent authorizes by the common name of the verified client certificate. `mcing-controller` may call every RPC. Any other name may call only `GetPlayerList`, `Kick`, `Say` and `Tell`. Everything else, including RPCs added later, is denied
- The listener on `127.0.0.1:9081` does not change

## Reason

- Whoever can create Certificates in the controller namespace can already get a client certificate, so registration there does not widen the trust boundary
- The client only mounts a Secret in its own namespace. It needs no permission in the Kubernetes API
- An agent certificate still has no `client auth`, so it cannot call another agent
- Rejected: a ServiceAccount token checked with TokenReview. The agent would need permission to create TokenReviews, and a connection to the API server
- Rejected: a CRD for clients. A Certificate already says everything that is needed
- Rejected: a proxy in the controller. Calls of all clients to all servers would go through the controller, which would then have to authenticate them

## Consequences

- There is no revocation list. A leaked certificate works until it expires, 90 days by default, or until the CA is replaced
- A registered client can call the four RPCs on every server
- The certificate is the only identity. Any Pod in the namespace of the client that can mount the Secret can use it, whatever its ServiceAccount, so a client should have its own namespace
- A controller of an earlier version does not delete the copies, and an agent of an earlier version allows every RPC to a client that still has its certificate. Before a rollback, delete the clients, and replace the CA if a client may have kept its certificate. See [Deploying MCing](../product/setup.md#clients-of-mcing-agent-and-versions)
