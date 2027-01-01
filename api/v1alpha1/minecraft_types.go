package v1alpha1

import (
	"maps"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// MinecraftSpec defines the desired state of Minecraft.
type MinecraftSpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// PodTemplate is a `Pod` template for Minecraft server container.
	PodTemplate PodTemplateSpec `json:"podTemplate"`

	// PersistentVolumeClaimSpec is a specification of `PersistentVolumeClaim` for persisting data in minecraft.
	// A claim named "minecraft-data" must be included in the list unless `existingDataClaimName` is set.
	// It must be empty when `existingDataClaimName` is set.
	// It cannot be changed after creation.
	// +kubebuilder:validation:MaxItems=1
	// +optional
	VolumeClaimTemplates []PersistentVolumeClaim `json:"volumeClaimTemplates,omitempty"`

	// ExistingDataClaimName is the name of an existing `PersistentVolumeClaim` in the same namespace.
	// It is mounted at /data instead of a claim created from `volumeClaimTemplates`.
	// Use it to bring existing world data into MCing. MCing does not own or delete this claim.
	// It cannot be set, changed or removed after creation.
	// +nullable
	// +optional
	ExistingDataClaimName *string `json:"existingDataClaimName,omitempty"`

	// ServiceTemplate is a `Service` template.
	// +optional
	ServiceTemplate *ServiceTemplate `json:"serviceTemplate,omitempty"`

	// operators on server. exec /op or /deop
	// +optional
	Ops Ops `json:"ops,omitempty"`

	// whitelist
	Whitelist Whitelist `json:"whitelist,omitempty"`

	// ServerPropertiesConfigMapName is a `ConfigMap` name of `server.properties`.
	// +nullable
	// +optional
	ServerPropertiesConfigMapName *string `json:"serverPropertiesConfigMapName,omitempty"`

	// OtherConfigMapName is a `ConfigMap` name of other configurations file(eg. banned-ips.json, ops.json etc)
	// +nullable
	// +optional
	OtherConfigMapName *string `json:"otherConfigMapName,omitempty"`

	// RconPasswordSecretName is a `Secret` name for RCON password.
	// +nullable
	// +optional
	RconPasswordSecretName *string `json:"rconPasswordSecretName,omitempty"`

	// AutoPause configuration
	// +optional
	AutoPause AutoPause `json:"autoPause,omitempty"`

	// Backup configuration
	// +optional
	Backup Backup `json:"backup,omitempty"`

	// ExternalHostname is the custom hostname for mc-router routing.
	// If not set, FQDN will be generated as `<name>.<namespace>.<default-domain>`.
	// Only used when mc-router is enabled on the controller.
	// +optional
	ExternalHostname *string `json:"externalHostname,omitempty"`

	// Suspend stops the server by scaling its StatefulSet to zero replicas while keeping its data.
	// Set it back to false to start the server again.
	// This field records the intent of a user; the controller never changes it.
	// +optional
	// +kubebuilder:default=false
	Suspend bool `json:"suspend,omitempty"`

	// RestartRequestedAt restarts the server when it is set to a new value, usually the current time.
	// The server is stopped gracefully and started again once for each new value, whatever the time is.
	// While the server is suspended, the request takes effect when it is resumed.
	// Removing the field does not restart the server.
	// This field records the intent of a user; the controller never changes it.
	// +nullable
	// +optional
	RestartRequestedAt *metav1.Time `json:"restartRequestedAt,omitempty"`
}

// Backup defines the backup configuration for the Minecraft server.
type Backup struct {
	// Excludes is a list of file patterns to exclude from the backup.
	// +optional
	Excludes []string `json:"excludes,omitempty"`
}

// AutoPause defines the auto-pause configuration for the Minecraft server.
type AutoPause struct {
	// Enabled enables the auto-pause function.
	// +optional
	// +kubebuilder:default=true
	Enabled *bool `json:"enabled,omitempty"`

	// TimeoutSeconds is the time in seconds to wait before pausing the server.
	// Default is 300 seconds.
	// +optional
	// +kubebuilder:default=300
	TimeoutSeconds int `json:"timeoutSeconds,omitempty"`
}

// Ops represents the ops.json file.
type Ops struct {
	// user name exec /op or /deop
	// +optional
	Users []string `json:"users,omitempty"`
}

// Whitelist represents the whitelist.json file.
type Whitelist struct {
	// exec /whitelist on
	Enabled bool `json:"enabled"`

	// user name exec /whitelist add or /whitelist remove
	// +optional
	Users []string `json:"users,omitempty"`
}

// PodTemplateSpec describes the data a pod should have when created from a template.
// This is slightly modified from corev1.PodTemplateSpec.
type PodTemplateSpec struct {
	// Standard object's metadata.  The name in this metadata is ignored.
	// +optional
	ObjectMeta `json:"metadata,omitempty"`

	// Specification of the desired behavior of the pod.
	// The name of the Minecraft server container in this spec must be `minecraft`.
	// The available fields follow the latest supported Kubernetes version. The API server silently drops a field
	// that its version does not know or whose feature gate is disabled, including security options such as
	// `bindMountOptions`, which needs Kubernetes 1.37 and the `VolumeBindMountOptions` feature gate.
	Spec corev1.PodSpec `json:"spec"`
}

// ToCoreV1 converts the PodTemplateSpec to corev1.PodTemplateSpec.
func (p *PodTemplateSpec) ToCoreV1() corev1.PodTemplateSpec {
	podTemplateSpec := corev1.PodTemplateSpec{}
	podTemplateSpec.Name = p.Name
	if len(p.Labels) > 0 {
		podTemplateSpec.Labels = make(map[string]string)
		maps.Copy(podTemplateSpec.Labels, p.Labels)
	}
	if len(p.Annotations) > 0 {
		podTemplateSpec.Annotations = make(map[string]string)
		maps.Copy(podTemplateSpec.Annotations, p.Annotations)
	}
	podTemplateSpec.Spec = *p.Spec.DeepCopy()
	return podTemplateSpec
}

// PersistentVolumeClaim is a user's request for and claim to a persistent volume.
// This is slightly modified from corev1.PersistentVolumeClaim.
type PersistentVolumeClaim struct {
	// Standard object's metadata.
	ObjectMeta `json:"metadata"`

	// Spec defines the desired characteristics of a volume requested by a pod author.
	Spec corev1.PersistentVolumeClaimSpec `json:"spec"`
}

// ToCoreV1 converts the PersistentVolumeClaim to corev1.PersistentVolumeClaim.
func (p *PersistentVolumeClaim) ToCoreV1() corev1.PersistentVolumeClaim {
	claim := corev1.PersistentVolumeClaim{}
	claim.Name = p.Name
	if len(p.Labels) > 0 {
		claim.Labels = make(map[string]string)
		maps.Copy(claim.Labels, p.Labels)
	}
	if len(p.Annotations) > 0 {
		claim.Annotations = make(map[string]string)
		maps.Copy(claim.Annotations, p.Annotations)
	}
	claim.Spec = *p.Spec.DeepCopy()
	if claim.Spec.VolumeMode == nil {
		modeFilesystem := corev1.PersistentVolumeFilesystem
		claim.Spec.VolumeMode = &modeFilesystem
	}
	claim.Status.Phase = corev1.ClaimPending
	return claim
}

// ServiceTemplate define the desired spec and annotations of Service.
type ServiceTemplate struct {
	// Standard object's metadata. Only `annotations` and `labels` are valid.
	// +optional
	ObjectMeta `json:"metadata,omitempty"`

	// Spec is the ServiceSpec
	// +optional
	Spec *corev1.ServiceSpec `json:"spec,omitempty"`
}

// ObjectMeta is metadata of objects.
// This is partially copied from metav1.ObjectMeta.
type ObjectMeta struct {
	// Name is the name of the object.
	// +optional
	Name string `json:"name,omitempty"`

	// Labels is a map of string keys and values.
	// +optional
	Labels map[string]string `json:"labels,omitempty"`

	// Annotations is a map of string keys and values.
	// +optional
	Annotations map[string]string `json:"annotations,omitempty"`
}

// MinecraftStatus defines the observed state of Minecraft.
type MinecraftStatus struct {
	// Conditions represent the latest available observations of the Minecraft server.
	// The RestartRequired condition is True when the configuration has changed since the server started.
	// The Ready condition is True when players can join the server.
	// The Sleeping condition is True while auto-pause has stopped the server process.
	// +optional
	// +listType=map
	// +listMapKey=type
	// +patchStrategy=merge
	// +patchMergeKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type"`

	// Address is where players connect to the server.
	// It is not set while the server cannot be reached from outside the cluster, for example because its `Service`
	// is of type `ClusterIP`, or no address has been assigned yet.
	// It stays set while the server is stopped. The Ready condition tells whether players can join.
	// +optional
	Address *ServerAddress `json:"address,omitempty"`
}

// AddressType tells how the server is exposed to players.
// +kubebuilder:validation:Enum=MCRouter;LoadBalancer;NodePort
type AddressType string

const (
	// AddressTypeMCRouter means that players connect through mc-router, which routes them by the hostname.
	AddressTypeMCRouter AddressType = "MCRouter"
	// AddressTypeLoadBalancer means that players connect to the load balancer of the Service of the server.
	AddressTypeLoadBalancer AddressType = "LoadBalancer"
	// AddressTypeNodePort means that players connect to a port of the nodes.
	AddressTypeNodePort AddressType = "NodePort"
)

// ServerAddress is the address that players connect to.
type ServerAddress struct {
	// Type tells how the server is exposed: `MCRouter`, `LoadBalancer` or `NodePort`.
	Type AddressType `json:"type"`

	// Host is the hostname or IP address that players connect to.
	// It is not set when the type is `NodePort`, because the controller does not know which address of the nodes
	// players can reach.
	// +optional
	Host string `json:"host,omitempty"`

	// Port is the port that players connect to.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port"`
}

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
//+kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type==\"Ready\")].status"
//+kubebuilder:printcolumn:name="Sleeping",type="string",JSONPath=".status.conditions[?(@.type==\"Sleeping\")].status"
//+kubebuilder:printcolumn:name="Restart Required",type="string",JSONPath=".status.conditions[?(@.type==\"RestartRequired\")].status"
//+kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// Minecraft is the Schema for the minecrafts API.
type Minecraft struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MinecraftSpec   `json:"spec,omitempty"`
	Status MinecraftStatus `json:"status,omitempty"`
}

//+kubebuilder:object:root=true

// MinecraftList contains a list of Minecraft.
type MinecraftList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Minecraft `json:"items"`
}
