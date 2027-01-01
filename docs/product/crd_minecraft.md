
### Custom Resources

* [Minecraft](#minecraft)

### Sub Resources

* [AutoPause](#autopause)
* [Backup](#backup)
* [MinecraftList](#minecraftlist)
* [MinecraftSpec](#minecraftspec)
* [MinecraftStatus](#minecraftstatus)
* [ObjectMeta](#objectmeta)
* [Ops](#ops)
* [PersistentVolumeClaim](#persistentvolumeclaim)
* [PodTemplateSpec](#podtemplatespec)
* [ServerAddress](#serveraddress)
* [ServiceTemplate](#servicetemplate)
* [Whitelist](#whitelist)

#### AutoPause

AutoPause defines the auto-pause configuration for the Minecraft server.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| enabled | Enabled enables the auto-pause function. | *bool | false |
| timeoutSeconds | TimeoutSeconds is the time in seconds to wait before pausing the server. Default is 300 seconds. | int | false |

[Back to Custom Resources](#custom-resources)

#### Backup

Backup defines the backup configuration for the Minecraft server.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| excludes | Excludes is a list of file patterns to exclude from the backup. | []string | false |

[Back to Custom Resources](#custom-resources)

#### Minecraft

Minecraft is the Schema for the minecrafts API.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| metadata |  | metav1.ObjectMeta | false |
| spec |  | [MinecraftSpec](#minecraftspec) | false |
| status |  | [MinecraftStatus](#minecraftstatus) | false |

[Back to Custom Resources](#custom-resources)

#### MinecraftList

MinecraftList contains a list of Minecraft.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| metadata |  | metav1.ListMeta | false |
| items |  | [][Minecraft](#minecraft) | true |

[Back to Custom Resources](#custom-resources)

#### MinecraftSpec

MinecraftSpec defines the desired state of Minecraft.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| podTemplate | PodTemplate is a `Pod` template for Minecraft server container. | [PodTemplateSpec](#podtemplatespec) | true |
| volumeClaimTemplates | PersistentVolumeClaimSpec is a specification of `PersistentVolumeClaim` for persisting data in minecraft. A claim named \"minecraft-data\" must be included in the list unless `existingDataClaimName` is set. It must be empty when `existingDataClaimName` is set. It cannot be changed after creation. | [][PersistentVolumeClaim](#persistentvolumeclaim) | false |
| existingDataClaimName | ExistingDataClaimName is the name of an existing `PersistentVolumeClaim` in the same namespace. It is mounted at /data instead of a claim created from `volumeClaimTemplates`. Use it to bring existing world data into MCing. MCing does not own or delete this claim. It cannot be set, changed or removed after creation. | *string | false |
| serviceTemplate | ServiceTemplate is a `Service` template. | *[ServiceTemplate](#servicetemplate) | false |
| ops | Ops is the operators of the server. MCing runs `/op` and `/deop`. If not set, MCing does not manage the operators. | *[Ops](#ops) | false |
| whitelist | Whitelist is the whitelist of the server. MCing runs `/whitelist`. If not set, MCing does not manage the whitelist. | *[Whitelist](#whitelist) | false |
| serverPropertiesConfigMapName | ServerPropertiesConfigMapName is a `ConfigMap` name of `server.properties`. | *string | false |
| otherConfigMapName | OtherConfigMapName is a `ConfigMap` name of other configurations file(eg. banned-ips.json, ops.json etc) | *string | false |
| rconPasswordSecretName | RconPasswordSecretName is a `Secret` name for RCON password. | *string | false |
| autoPause | AutoPause configuration | [AutoPause](#autopause) | false |
| backup | Backup configuration | [Backup](#backup) | false |
| externalHostname | ExternalHostname is the custom hostname for mc-router routing. If not set, FQDN will be generated as `<name>.<namespace>.<default-domain>`. Only used when mc-router is enabled on the controller. | *string | false |
| suspend | Suspend stops the server by scaling its StatefulSet to zero replicas while keeping its data. Set it back to false to start the server again. This field records the intent of a user; the controller never changes it. | bool | false |
| restartRequestedAt | RestartRequestedAt restarts the server when it is set to a new value, usually the current time. The server is stopped gracefully and started again once for each new value, whatever the time is. While the server is suspended, the request takes effect when it is resumed. Removing the field does not restart the server. This field records the intent of a user; the controller never changes it. | *metav1.Time | false |

[Back to Custom Resources](#custom-resources)

#### MinecraftStatus

MinecraftStatus defines the observed state of Minecraft.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| conditions | Conditions represent the latest available observations of the Minecraft server. The RestartRequired condition is True when the configuration has changed since the server started. The Ready condition is True when players can join the server. The Sleeping condition is True while auto-pause has stopped the server process. | []metav1.Condition | false |
| address | Address is where players connect to the server. It is not set while the server cannot be reached from outside the cluster, for example because its `Service` is of type `ClusterIP`, or no address has been assigned yet. It stays set while the server is stopped. The Ready condition tells whether players can join. | *[ServerAddress](#serveraddress) | false |

[Back to Custom Resources](#custom-resources)

#### ObjectMeta

ObjectMeta is metadata of objects. This is partially copied from metav1.ObjectMeta.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| name | Name is the name of the object. | string | false |
| labels | Labels is a map of string keys and values. | map[string]string | false |
| annotations | Annotations is a map of string keys and values. | map[string]string | false |

[Back to Custom Resources](#custom-resources)

#### Ops

Ops represents the ops.json file.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| mode | Mode tells how the list is applied. `Merge` only adds the users of the list. `Strict` also removes the users who are not in the list. With `Strict`, an empty list removes every operator. | SyncMode | false |
| users | user name exec /op or /deop | []string | false |

[Back to Custom Resources](#custom-resources)

#### PersistentVolumeClaim

PersistentVolumeClaim is a user's request for and claim to a persistent volume. This is slightly modified from corev1.PersistentVolumeClaim.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| metadata | Standard object's metadata. | [ObjectMeta](#objectmeta) | true |
| spec | Spec defines the desired characteristics of a volume requested by a pod author. | corev1.PersistentVolumeClaimSpec | true |

[Back to Custom Resources](#custom-resources)

#### PodTemplateSpec

PodTemplateSpec describes the data a pod should have when created from a template. This is slightly modified from corev1.PodTemplateSpec.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| metadata | Standard object's metadata.  The name in this metadata is ignored. | [ObjectMeta](#objectmeta) | false |
| spec | Specification of the desired behavior of the pod. The name of the Minecraft server container in this spec must be `minecraft`. The available fields follow the latest supported Kubernetes version. The API server silently drops a field that its version does not know or whose feature gate is disabled, including security options such as `bindMountOptions`, which needs Kubernetes 1.37 and the `VolumeBindMountOptions` feature gate. | corev1.PodSpec | true |

[Back to Custom Resources](#custom-resources)

#### ServerAddress

ServerAddress is the address that players connect to.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| type | Type tells how the server is exposed: `MCRouter`, `LoadBalancer` or `NodePort`. | AddressType | true |
| host | Host is the hostname or IP address that players connect to. It is not set when the type is `NodePort`, because the controller does not know which address of the nodes players can reach. | string | false |
| port | Port is the port that players connect to. | int32 | true |

[Back to Custom Resources](#custom-resources)

#### ServiceTemplate

ServiceTemplate define the desired spec and annotations of Service.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| metadata | Standard object's metadata. Only `annotations` and `labels` are valid. | [ObjectMeta](#objectmeta) | false |
| spec | Spec is the ServiceSpec | *corev1.ServiceSpec | false |

[Back to Custom Resources](#custom-resources)

#### Whitelist

Whitelist represents the whitelist.json file.

| Field | Description | Scheme | Required |
| ----- | ----------- | ------ | -------- |
| mode | Mode tells how the list is applied. `Merge` only adds the users of the list. `Strict` also removes the users who are not in the list. `enabled` is applied in both modes. | SyncMode | false |
| enabled | exec /whitelist on | bool | true |
| users | user name exec /whitelist add or /whitelist remove | []string | false |

[Back to Custom Resources](#custom-resources)
