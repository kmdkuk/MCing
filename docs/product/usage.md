<!--
related:
  - config/samples/
  - internal/controller/minecraft_statefulset.go
  - internal/controller/minecraft_service.go
  - internal/controller/minecraft_address.go
  - api/v1alpha1/minecraft_validation.go
update_when: the resources created for a server, their names, the way to reach a server, or the validation of volumeClaimTemplates change
-->

# Usage

## Starting simple server

1. Apply Minecraft Custom Resource

    ```console
    $ cat <<EOF > minecraft-sample.yaml
    apiVersion: mcing.kmdkuk.com/v1alpha1
    kind: Minecraft
    metadata:
      name: minecraft-sample
    spec:
      podTemplate:
        spec:
          containers:
            - name: minecraft
              image: itzg/minecraft-server
              env:
                - name: TYPE
                  value: "SPIGOT"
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
    $ kubectl apply -f minecraft-sample.yaml

    # check resources
    $ kubectl get minecrafts.mcing.kmdkuk.com minecraft-sample
    NAME               READY   SLEEPING   RESTART REQUIRED   AGE
    minecraft-sample   True    False      False              2m41s

    $ kubectl get statefulsets.apps mcing-minecraft-sample
    NAME               READY   AGE
    mcing-minecraft-sample   1/1     2m47s

    $ kubectl get persistentvolumeclaims minecraft-data-mcing-minecraft-sample-0
    NAME                                STATUS   VOLUME                                     CAPACITY   ACCESS MODES   STORAGECLASS   AGE
    minecraft-data-mcing-minecraft-sample-0   Bound    pvc-220c9ba1-2395-48ed-a18a-c9d3d7788a6c   1Gi        RWO            standard       3h58m

    $ kubectl get service
    NAME                              TYPE        CLUSTER-IP     EXTERNAL-IP   PORT(S)                           AGE
    kubernetes                        ClusterIP   10.96.0.1      <none>        443/TCP                           12m
    mcing-minecraft-sample            NodePort    10.96.232.50   <none>        25565:30088/TCP,25575:30446/TCP   103s
    mcing-minecraft-sample-headless   ClusterIP   None           <none>        25565/TCP,25575/TCP               103s

    $ kubectl get configmaps
    NAME                     DATA   AGE
    kube-root-ca.crt         1      13m
    mcing-minecraft-sample   2      2m47s
    mcing-server-props       3      2m47s
    ```

    When you apply Minecraft Custom Resource, several resources will be created.

    The example uses the image without a tag, so it runs the latest Minecraft release on the Java version that release needs. To stay on one Minecraft version, set the `VERSION` environment variable and choose the [image tag](https://docker-minecraft-server.readthedocs.io/en/latest/versions/java/) with the Java version it needs. A server does not start when its Java version is too old.

2. Access the server

    You can customize the Service (e.g. change type to LoadBalancer) using `ServiceTemplate` in the Minecraft Custom Resource to access the server.
    Alternatively, you can use port-forward to verify access quickly.

    ```console
    kubectl port-forward svc/mcing-minecraft-sample 25565:25565
    ```

## Finding the address of a server

`status.address` of the `Minecraft` resource tells where players connect, with or without [mc-router](mc-router.md). You do not need to read the Services.

```console
$ kubectl get minecraft minecraft-sample -o jsonpath='{.status.address}'
{"port":30088,"type":"NodePort"}
```

| `type` | `host` | `port` |
| ------ | ------ | ------ |
| `MCRouter` | The [hostname](mc-router.md#hostnames) of the server | The port of mc-router |
| `LoadBalancer` | The hostname or IP address of the load balancer | 25565 |
| `NodePort` | Not set. Use an address of a node that players can reach | The node port of the server |

`address` is not set when the server cannot be reached from outside the cluster, for example with a `ClusterIP` Service, or while its address is not assigned yet.
It stays set while the server is stopped. To know whether players can join, see [the `Ready` condition](monitoring.md#checking-whether-a-server-is-ready).

## Changing the data volume

`volumeClaimTemplates` cannot be changed after the `Minecraft` resource is created, because Kubernetes does not allow it for a StatefulSet. Such an update is rejected.

To grow the volume, edit the `PersistentVolumeClaim` directly. Its storage class must have `allowVolumeExpansion: true`:

```console
kubectl patch persistentvolumeclaims minecraft-data-mcing-minecraft-sample-0 \
  -p '{"spec":{"resources":{"requests":{"storage":"5Gi"}}}}'
```

After that, `volumeClaimTemplates` still shows the old size and no longer matches the real claim. This is expected: leave it as it is. MCing does not change the size of an existing claim.

For any other change, such as the storage class, delete the `Minecraft` resource and create it again. This deletes the claim and the world in it, so [download the data](backup.md) first. To start the new server with that world, see [Bring existing data](existing-data.md).

## Features

| Page | What you can do |
| ---- | --------------- |
| [Server configuration](server-config.md) | Set `server.properties`, ban lists, `ops.json` and `whitelist.json` from ConfigMaps |
| [RCON](rcon.md) | Use your own RCON password |
| [Auto-pause](auto-pause.md) | Stop the server while nobody is playing |
| [Suspend and resume](suspend.md) | Stop a server and start it again later, keeping its data |
| [Restart](restart.md) | Restart a server, for example to apply a changed configuration |
| [Operators and whitelist](players.md) | Manage operators and allowed players in the `Minecraft` resource |
| [Backup and download](backup.md) | Download server data with the kubectl plugin |
| [Bring existing data](existing-data.md) | Run a server on an existing `PersistentVolumeClaim` with your world data |
| [Health checks and metrics](monitoring.md) | Change the probes of the server and scrape the number of players |
| [mc-router](mc-router.md) | Share one external IP between servers by hostname |
| [Graceful shutdown](shutdown.md) | Save the world and stop the server before the Pod is deleted |

See the [Minecraft custom resource](crd_minecraft.md) for every field.
