# Mutual TLS for the gRPC connection to mcing-agent

- Status: Accepted
- See also: [ADR 0011](0011-agent-client-certificates.md) for clients other than the controller
- Date: 2026-12-20
- Related rules or tests: `pkg/tlsconfig/tlsconfig_test.go`, `pkg/agent/agent_test.go`, `internal/controller/minecraft_agent_cert_test.go`

## Context

The controller called mcing-agent over gRPC without TLS. Any Pod that could reach port 9080 could change the operators and the whitelist, or stop saving the world. cert-manager is already required for the webhook. See [Agent and periodic sync](../ai/agent-sync.md).

## Decision

- A self-signed Issuer signs a CA Certificate, and a namespaced CA Issuer `mcing-agent-ca-issuer` in the controller namespace signs a client certificate for the controller and one certificate for each agent
- The controller creates the Certificate of each agent in the controller namespace, copies the issued Secret to `mcing-<name>-agent-tls` next to the `Minecraft`, and deletes the Certificate with a finalizer
- The controller creates or updates the StatefulSet only after the certificate is issued
- The agent requires a client certificate with `client auth`. The controller dials the Pod IP and verifies the DNS name of the Pod in the headless Service
- Both sides reload the files when they change
- The agent also serves without TLS on `127.0.0.1:9081` for `kubectl mcing download` and the `preStop` hook of the `minecraft` container

## Reason

- A Certificate can only refer to an Issuer in its own namespace. A ClusterIssuer reads its CA from the cluster resource namespace of cert-manager, which depends on how cert-manager is installed. Copying the issued Secret keeps the CA key in the controller namespace and works with any installation
- Waiting for the Secret avoids a Pod that cannot start because its Secret volume is missing, and keeps existing Pods running until the new Pod can serve TLS
- Agent certificates are readable in the namespaces of the servers. Without `client auth`, they cannot be used to call other agents, and their DNS name only matches their own Pod
- Reading the files again avoids restarting the server to renew a certificate
- The CLI and the `preStop` hook have no client certificate. Port-forward reaches the loopback address of the Pod, and Kubernetes RBAC already authorizes it. Processes in the Pod could already use RCON with the password in their environment

## Consequences

- A new CA reaches the agents only when their certificates are renewed, so the CA is valid for 10 years. To replace it early, delete the issued Secrets in the controller namespace, so that cert-manager issues them again from the existing Certificates and the controller copies them. See [Replacing the CA](../product/setup.md#replacing-the-ca). Deleting the Certificates does not work, because the controller does not watch them
- The controller and `kubectl-mcing` must be upgraded together with the agent
- The controller may manage Certificates only in its own namespace, through a Role and not the ClusterRole. For another `--agent-cert-namespace`, the administrator creates the Role, the RoleBinding and the Issuer. The controller does not create them, because that would need the permission to grant roles. See [Another namespace for the agent certificates](../product/setup.md#another-namespace-for-the-agent-certificates)
