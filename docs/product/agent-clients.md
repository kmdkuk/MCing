<!--
related:
  - internal/controller/agent_client_controller.go
  - pkg/server/authorize.go
  - pkg/agent/
  - pkg/tlsconfig/
  - charts/mcing/
update_when: the registration of clients, the RPCs they may call, or their certificates change
-->

# Clients of mcing-agent

A service in the cluster can call mcing-agent, for example to send messages to players, without the RCON password and without permission to read Secrets. An administrator registers it, and MCing puts a client certificate in a Secret in its namespace.

## Registering a client

The name of a client is the common name of its certificate. It must be a DNS label, and not `mcing-controller`.

### With Helm

Add the client to the value `agentClients`:

```yaml
agentClients:
  - name: sabawner
    namespace: sabawner
```

The Secret is `<fullname>-client-<name>`, for example `mcing-client-sabawner`. See [Values](setup.md#values) for `<fullname>`.

### With YAML

Create a [cert-manager][] Certificate in the namespace of the controller. The Secret in the namespace of the client has the same name as `secretName`.

```yaml
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: sabawner-mcing-client
  namespace: mcing-system
spec:
  commonName: sabawner
  usages:
    - client auth
    - digital signature
  secretName: sabawner-mcing-client
  secretTemplate:
    labels:
      mcing.kmdkuk.com/agent-client-namespace: sabawner # the namespace of the client
  privateKey:
    algorithm: ECDSA
    size: 256
    rotationPolicy: Always
  issuerRef:
    kind: Issuer
    name: mcing-agent-ca-issuer
```

The only extended key usage must be `client auth`. MCing does not copy other certificates, and the log of the controller says why.

MCing does not overwrite a Secret that it did not create. If the namespace does not exist yet, the Secret is copied within a minute or so after it is created.

## Mounting the Secret

The Secret has `tls.crt`, `tls.key` and `ca.crt`. Mount it as a volume, without `subPath`, so that renewed files reach the container:

```yaml
spec:
  containers:
    - name: sabawner
      volumeMounts:
        - name: mcing-client
          mountPath: /etc/mcing-client
          readOnly: true
  volumes:
    - name: mcing-client
      secret:
        secretName: mcing-client-sabawner
```

## Connecting

Connect to port 9080 of the server with mutual TLS (TLS 1.3), and verify the DNS name of the server, which is also its address:

```text
mcing-<name>-0.mcing-<name>-headless.<namespace>.svc:9080
```

With the Go packages of MCing:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/kmdkuk/mcing/pkg/agent"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/tlsconfig"
)

func say(ctx context.Context, factory agent.Factory, namespace, name, message string) error {
	host := fmt.Sprintf("mcing-%s-0.mcing-%s-headless.%s.svc", name, name, namespace)
	conn, err := factory.New(ctx, host, host)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Say(ctx, &proto.SayRequest{Message: message})
	return err
}

func main() {
	source, err := tlsconfig.NewSource("/etc/mcing-client")
	if err != nil {
		log.Fatal(err)
	}
	if err := say(context.Background(), agent.NewFactory(source), "default", "my-server", "hello"); err != nil {
		log.Fatal(err)
	}
}
```

cert-manager renews the certificate, and MCing copies it. `factory.New` reads the files when it is called, and a connection keeps them. So open a new connection from time to time, for example for each operation. A client in another language also has to read the files again.

## RPCs

| RPC | Purpose |
| --- | ------- |
| `GetPlayerList` | Players online |
| `Kick` | Kick a player |
| `Say` | Send a message to all players |
| `Tell` | Send a message to a player |

See [Agent RPC](agentrpc.md). Any other RPC returns `PermissionDenied`. Without a client certificate, the connection itself fails, so no RPC can be called.

## Removing a client

Delete the Certificate, or remove the client from `agentClients`, and then delete its Secret in the namespace of the controller, because cert-manager and Helm keep it:

```console
$ kubectl -n mcing-system delete certificates.cert-manager.io sabawner-mcing-client
$ kubectl -n mcing-system delete secrets sabawner-mcing-client
```

MCing then deletes the copy in the namespace of the client. A certificate that the client has kept still works, see [Limits](#limits).

## Limits

- There is no revocation list. A leaked certificate works until it expires, 90 days by default, or until you [replace the CA](setup.md#replacing-the-ca)
- The agent checks only the certificate, not the ServiceAccount of the caller. Any Pod in the namespace of the client that can mount the Secret can call these RPCs. So run the client in its own namespace, not in one where others can create Pods or read Secrets
- A client can call these RPCs on every server, in any namespace
- MCing authenticates the client, not the users of the client. The client must authenticate its own users before it acts for them

[cert-manager]: https://cert-manager.io/
