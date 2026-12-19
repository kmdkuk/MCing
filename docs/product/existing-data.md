<!--
related:
  - api/v1alpha1/minecraft_types.go
  - api/v1alpha1/minecraft_validation.go
  - internal/controller/minecraft_statefulset.go
update_when: the existingDataClaimName field, its validation, or the way the data volume is mounted changes
-->

# Bring existing data

By default, MCing creates the data volume from `volumeClaimTemplates`, so a new server starts with an empty world. To run a server on data you already have, put the data in a `PersistentVolumeClaim` and set `existingDataClaimName` instead.

```yaml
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
            - name: EULA
              value: "true"
  existingDataClaimName: world-data
```

- The claim must be in the same namespace as the `Minecraft` resource. It is mounted at `/data`
- Leave `volumeClaimTemplates` empty. Setting both is rejected
- `existingDataClaimName` cannot be set, changed or removed after the resource is created. To switch, delete the `Minecraft` resource and create it again
- MCing does not own the claim. Deleting the `Minecraft` resource keeps the claim and its data. A claim created from `volumeClaimTemplates` is deleted with the resource

## Migrating a server into MCing

1. Stop the old server, so that the world is not written while you copy it.
2. Create a claim for the data:

    ```yaml
    apiVersion: v1
    kind: PersistentVolumeClaim
    metadata:
      name: world-data
    spec:
      accessModes: ["ReadWriteOnce"]
      resources:
        requests:
          storage: 5Gi
    ```

    If the data is already on a volume that Kubernetes can use, such as an NFS share or a cloud disk, bind a `PersistentVolume` for it to the claim instead, and skip the next step.
3. Copy the server directory, which contains `world/` and the other files, into the claim through a temporary Pod:

    ```console
    kubectl run world-copy --image=busybox --restart=Never \
      --overrides='{"spec":{"containers":[{"name":"world-copy","image":"busybox","command":["sleep","3600"],"volumeMounts":[{"name":"data","mountPath":"/data"}]}],"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"world-data"}}]}}'
    kubectl wait --for=condition=Ready pod/world-copy
    kubectl cp ./server/. world-copy:/data
    kubectl delete pod world-copy
    ```

    The files must be at the top of the claim, for example `/data/world/level.dat`.
4. Create the `Minecraft` resource with `existingDataClaimName: world-data`.

On every start, MCing overwrites `server.properties`, and copies `banned-ips.json`, `banned-players.json`, `ops.json` and `whitelist.json` from `otherConfigMapName` if they are set. Move your settings into ConfigMaps first. See [Server configuration](server-config.md). If your world is not named `world`, set `level-name` there.

The image must match the server type and version of the data, for example with the `TYPE` and `VERSION` variables of `itzg/minecraft-server`.
