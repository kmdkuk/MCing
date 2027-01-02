# Cache only the Secrets of MCing, and keep write access in every namespace

- Status: Accepted
- Date: 2027-01-02
- Related rules or tests: `internal/controller/secret_cache_test.go`, `internal/controller/agent_client_controller_test.go`

## Context

The ClusterRole `manager-role` lets the controller read and write Secrets in every namespace. The controller also watched all of them, so it held the credentials of unrelated applications in memory ([#1237](https://github.com/kmdkuk/mcing/issues/1237)). [ADR 0008](0008-mutual-tls-for-agent-grpc.md) had already moved the permission for Certificates to a Role.

## Decision

- The cache of the controller has every Secret in the namespace of the agent certificates, and elsewhere only those with the label `app.kubernetes.io/created-by=mcing-controller`. The controller puts this label on every Secret that it creates outside that namespace
- When a Secret is not in the cache, the controller reads it by name from the API server before it decides that the Secret is missing
- `get`, `list`, `watch`, `create`, `update` and `delete` on Secrets stay in the ClusterRole. `patch` is removed, because nothing uses it

## Reason

- A `Minecraft`, and a client of mcing-agent, may be in any namespace, and the controller writes Secrets there. Which namespaces is not known at installation
- Administrators and cert-manager create Secrets in the namespace of the controller, such as those of clients. Caching all of them there needs no new label on them
- Earlier versions created the RCON Secret without labels. Without the direct read it would look missing, and creating it would fail with `AlreadyExists`. With it, the controller adds the label and keeps the password
- Rejected: no `list` and `watch` in the ClusterRole. The controller would no longer notice that a Secret was deleted or changed, and could not find old copies for clients. `get` would still allow reading any Secret by name
- Not decided here: a mode limited to chosen namespaces, with Roles. It also affects the webhooks, mc-router and the other permissions ([#1268](https://github.com/kmdkuk/mcing/issues/1268))

## Consequences

- This reduces what the controller holds, not what it may read. RBAC cannot restrict `list` and `watch` by label, so whoever takes over its ServiceAccount can still read and change every Secret
- Narrowing only the rule for Secrets would not prevent that either. The controller may create StatefulSets in any namespace, and a Pod can mount any Secret of its namespace
- A new kind of Secret that the controller creates outside its namespace needs the label. Otherwise the controller does not see its changes
