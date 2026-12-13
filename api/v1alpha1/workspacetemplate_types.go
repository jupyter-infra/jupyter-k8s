/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package v1alpha1

import (
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// WorkspaceTemplateSpec defines the desired state of WorkspaceTemplate
type WorkspaceTemplateSpec struct {
	// DisplayName is the human-readable name of this template
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	DisplayName string `json:"displayName"`

	// Description provides additional information about this template
	// +kubebuilder:validation:MaxLength=500
	// +optional
	Description string `json:"description,omitempty"`

	// DefaultImage is the default container image for workspaces using this template
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=500
	DefaultImage string `json:"defaultImage"`

	// AllowedImages is a list of container images that can be used with this template
	// If empty, only DefaultImage is allowed (secure by default)
	// If populated, workspace can override image with any from this list
	// +kubebuilder:validation:MaxItems=50
	// +optional
	AllowedImages []string `json:"allowedImages,omitempty"`

	// AllowCustomImages allows workspaces to use any container image, bypassing the AllowedImages restriction
	// When true, workspaces can specify any image regardless of the AllowedImages list
	// +kubebuilder:default=false
	// +optional
	AllowCustomImages *bool `json:"allowCustomImages,omitempty"`

	// DefaultResources specifies the default resource requirements
	// +optional
	DefaultResources *corev1.ResourceRequirements `json:"defaultResources,omitempty"`

	// ResourceBounds defines the min/max boundaries for resource overrides
	// +optional
	ResourceBounds *ResourceBounds `json:"resourceBounds,omitempty"`

	// PrimaryStorage defines storage configuration
	// +optional
	PrimaryStorage *StorageConfig `json:"primaryStorage,omitempty"`

	// DefaultContainerConfig specifies default container command and args configuration
	// +optional
	DefaultContainerConfig *ContainerConfig `json:"defaultContainerConfig,omitempty"`

	// BaseEnv specifies environment variables to add to workspaces using this template
	// Variables are added during defaulting if no variable with the same name exists on the workspace
	// +kubebuilder:validation:MaxItems=50
	// +optional
	BaseEnv []corev1.EnvVar `json:"baseEnv,omitempty"`

	// EnvRequirements specifies validation rules for workspace environment variables
	// +kubebuilder:validation:MaxItems=50
	// +optional
	EnvRequirements []EnvRequirement `json:"envRequirements,omitempty"`

	// AllowSecondaryStorages controls whether workspaces using this template
	// can mount additional storage volumes beyond the primary storage
	// +kubebuilder:default=true
	// +optional
	AllowSecondaryStorages *bool `json:"allowSecondaryStorages,omitempty"`

	// DefaultVolumes specifies default additional volumes for workspaces using this template.
	// Each volume references either a pre-existing PVC in the workspace namespace or an emptyDir source.
	// The admission webhook copies them onto a workspace that declares no volumes of its own;
	// VolumeOverrides controls whether a workspace may drop or change them.
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:XValidation:rule="!self.exists(v, v.name == 'workspace-storage')",message="volume name 'workspace-storage' is reserved"
	// +kubebuilder:validation:XValidation:rule="!self.exists(v, v.name == 'workspace-shm')",message="volume name 'workspace-shm' is reserved"
	// +optional
	DefaultVolumes []TemplateVolumeSpec `json:"defaultVolumes,omitempty"`

	// VolumeOverrides controls whether a workspace may drop or change DefaultVolumes. When locked, the
	// volumes of any workspace referencing the template must include the template's defaults, exactly
	// as defined.
	// +optional
	VolumeOverrides *VolumeOverridePolicy `json:"volumeOverrides,omitempty"`

	// DefaultSharedMemory is the /dev/shm setting for workspaces using this template; set it, {} is
	// enough, to give every workspace of the template the enlarged /dev/shm. Copied in whole onto a
	// workspace that sets no sharedMemory.
	// +optional
	DefaultSharedMemory *SharedMemorySpec `json:"defaultSharedMemory,omitempty"`

	// SharedMemoryOverrides controls whether a workspace may deviate from DefaultSharedMemory, including
	// with a volume it mounts at /dev/shm itself.
	// +optional
	SharedMemoryOverrides *SharedMemoryOverridePolicy `json:"sharedMemoryOverrides,omitempty"`

	// DefaultNodeSelector specifies default node selection constraints
	// +optional
	DefaultNodeSelector map[string]string `json:"defaultNodeSelector,omitempty"`

	// DefaultAffinity specifies default node affinity and anti-affinity rules
	// +optional
	DefaultAffinity *corev1.Affinity `json:"defaultAffinity,omitempty"`

	// DefaultTolerations specifies default tolerations for scheduling on nodes with taints
	// +optional
	DefaultTolerations []corev1.Toleration `json:"defaultTolerations,omitempty"`

	// DefaultOwnershipType specifies default ownershipType for workspaces using this template
	// OwnershipType controls which users may edit/delete the workspace
	// +kubebuilder:validation:Enum=Public;OwnerOnly
	// +kubebuilder:default="Public"
	// +optional
	DefaultOwnershipType string `json:"defaultOwnershipType,omitempty"`

	// AllowCustomOwnershipType controls whether workspaces using this template may set an ownershipType
	// other than DefaultOwnershipType. When false, a workspace's ownershipType must equal
	// DefaultOwnershipType.
	// +kubebuilder:default=true
	// +optional
	AllowCustomOwnershipType *bool `json:"allowCustomOwnershipType,omitempty"`

	// BaseLabels specifies labels to add to workspaces using this template
	// Labels are added during defaulting if not already present on the workspace
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:XValidation:rule="self.all(l, !l.key.startsWith('workspace.jupyter.org/'))",message="baseLabels cannot use reserved prefix workspace.jupyter.org/"
	// +optional
	BaseLabels []TemplateLabel `json:"baseLabels,omitempty"`

	// LabelRequirements specifies validation rules for workspace labels
	// +kubebuilder:validation:MaxItems=50
	// +optional
	LabelRequirements []LabelRequirement `json:"labelRequirements,omitempty"`

	// DefaultIdleShutdown provides default idle shutdown configuration
	// Includes timeout, detection endpoint, and enable/disable
	// +optional
	DefaultIdleShutdown *IdleShutdownSpec `json:"defaultIdleShutdown,omitempty"`

	// IdleShutdownOverrides controls override behavior and bounds
	// +optional
	IdleShutdownOverrides *IdleShutdownOverridePolicy `json:"idleShutdownOverrides,omitempty"`

	// DefaultAccessType specifies the default accessType for workspaces using this template
	// AccessType controls which users may create connections to the workspace.
	// +kubebuilder:validation:Enum=Public;OwnerOnly
	// +kubebuilder:default="Public"
	// +optional
	DefaultAccessType string `json:"defaultAccessType,omitempty"`

	// AllowCustomAccessType controls whether workspaces using this template may set an accessType other
	// than DefaultAccessType. When false, a workspace's accessType must equal DefaultAccessType.
	// +kubebuilder:default=true
	// +optional
	AllowCustomAccessType *bool `json:"allowCustomAccessType,omitempty"`

	// DefaultAccessStrategy specifies the default access strategy for workspaces using this template
	// +optional
	DefaultAccessStrategy *AccessStrategyRef `json:"defaultAccessStrategy,omitempty"`

	// DefaultLifecycle specifies default lifecycle hooks for workspaces using this template
	// +optional
	DefaultLifecycle *corev1.Lifecycle `json:"defaultLifecycle,omitempty"`

	// DefaultReadinessProbe specifies the default readiness probe for the main workspace
	// container for workspaces using this template.
	// Applied only if the workspace does not specify its own readiness probe.
	// +optional
	DefaultReadinessProbe *corev1.Probe `json:"defaultReadinessProbe,omitempty"`

	// DefaultPodSecurityContext specifies default pod-level security context. Its identity fields
	// (runAsUser, runAsGroup, fsGroup, supplementalGroups) accept an integer or a Go template resolved
	// per workspace at admission, e.g. "{{ .User.Uid }}"; see TemplatedPodSecurityContext.
	// +optional
	DefaultPodSecurityContext *TemplatedPodSecurityContext `json:"defaultPodSecurityContext,omitempty"`

	// DefaultContainerSecurityContext specifies default container-level security context for the main
	// workspace container. Its identity fields (runAsUser, runAsGroup) accept an integer or a Go
	// template; see TemplatedSecurityContext.
	// +optional
	DefaultContainerSecurityContext *TemplatedSecurityContext `json:"defaultContainerSecurityContext,omitempty"`

	// PodSecurityContextOverrides controls whether a workspace may set its own podSecurityContext.
	// When locked, workspaces get DefaultPodSecurityContext, or no pod security context if unset.
	// +optional
	PodSecurityContextOverrides *SecurityContextOverridePolicy `json:"podSecurityContextOverrides,omitempty"`

	// ContainerSecurityContextOverrides controls whether a workspace may set its own
	// containerSecurityContext. When locked, workspaces get DefaultContainerSecurityContext, or no
	// container security context if unset.
	// +optional
	ContainerSecurityContextOverrides *SecurityContextOverridePolicy `json:"containerSecurityContextOverrides,omitempty"`

	// DefaultInitContainers specifies default init containers for workspaces using this template
	// Applied during defaulting if the workspace does not specify any init containers
	// +kubebuilder:validation:MaxItems=10
	// +optional
	DefaultInitContainers []corev1.Container `json:"defaultInitContainers,omitempty"`

	// AllowCustomInitContainers controls whether workspaces using this template
	// can specify custom init containers beyond the template defaults.
	// A custom init container carries its own securityContext and volumeMounts, which neither the
	// security context policies, identity templates included, nor VolumeOverrides apply to: keep it
	// false on a template that locks either.
	// +kubebuilder:default=false
	// +optional
	AllowCustomInitContainers *bool `json:"allowCustomInitContainers,omitempty"`

	// AppType specifies the application type for workspaces using this template
	// +optional
	AppType string `json:"appType,omitempty"`
}

// TemplateLabel defines a label key-value pair to add to workspaces
type TemplateLabel struct {
	// Key is the label key
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Key string `json:"key"`

	// Value is the label value
	// +kubebuilder:validation:Required
	Value string `json:"value"`
}

// LabelRequirement defines a validation rule for a workspace label
type LabelRequirement struct {
	// Key is the label key to validate
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Key string `json:"key"`

	// Required indicates whether the label must be present on the workspace
	// +kubebuilder:default=false
	// +optional
	Required *bool `json:"required,omitempty"`

	// Regex is a regular expression the label value must match
	// If empty, any value is accepted
	// +optional
	Regex string `json:"regex,omitempty"`
}

// EnvRequirement defines a validation rule for a workspace environment variable
type EnvRequirement struct {
	// Name is the environment variable name to validate
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Required indicates whether the environment variable must be present on the workspace
	// +kubebuilder:default=false
	// +optional
	Required *bool `json:"required,omitempty"`

	// Regex is a regular expression the environment variable value must match
	// If empty, any value is accepted
	// +optional
	Regex string `json:"regex,omitempty"`
}

// ResourceBounds defines minimum and maximum resource limits for any resource type.
// Uses Kubernetes ResourceName as keys to support vendor-agnostic resource specifications.
type ResourceBounds struct {
	// Resources defines min/max bounds for any resource type.
	// Map keys use Kubernetes resource names following these conventions:
	//
	// Standard resources (no vendor prefix):
	//   - cpu: CPU cores (e.g., "100m", "2")
	//   - memory: RAM (e.g., "128Mi", "4Gi")
	//
	// Extended resources (vendor-prefixed):
	//   - nvidia.com/gpu: NVIDIA GPUs
	//   - amd.com/gpu: AMD GPUs
	//   - intel.com/gpu: Intel GPUs
	//   - nvidia.com/mig-1g.5gb: NVIDIA MIG profile (1 GPU instance, 5GB)
	//   - nvidia.com/mig-2g.10gb: NVIDIA MIG profile (2 GPU instances, 10GB)
	//
	// Custom accelerators follow the pattern: vendor.example/resource-name
	// +optional
	Resources map[corev1.ResourceName]ResourceRange `json:"resources,omitempty"`
}

// ResourceRange defines min and max for a resource
// NOTE: CEL validation for min <= max is not possible due to resource.Quantity type limitations
// Consistency (min <= max) is enforced by the WorkspaceTemplate validating webhook
type ResourceRange struct {
	// Min is the minimum allowed value
	// +kubebuilder:validation:Required
	Min resource.Quantity `json:"min"`

	// Max is the maximum allowed value
	// +kubebuilder:validation:Required
	Max resource.Quantity `json:"max"`
}

// StorageConfig defines storage settings
// NOTE: CEL validation for minSize <= maxSize is not possible due to resource.Quantity type limitations
// Consistency (minSize <= maxSize) is enforced by the WorkspaceTemplate validating webhook
type StorageConfig struct {
	// DefaultSize is the default storage size
	// +kubebuilder:default="10Gi"
	// +optional
	DefaultSize resource.Quantity `json:"defaultSize,omitempty"`

	// MinSize is the minimum allowed storage size
	// +optional
	MinSize *resource.Quantity `json:"minSize,omitempty"`

	// MaxSize is the maximum allowed storage size
	// +optional
	MaxSize *resource.Quantity `json:"maxSize,omitempty"`

	// DefaultStorageClassName is the default storage class name
	// +optional
	DefaultStorageClassName *string `json:"defaultStorageClassName,omitempty"`

	// DefaultMountPath is the default mount path for the storage
	// +kubebuilder:default="/home/jovyan"
	// +optional
	DefaultMountPath string `json:"defaultMountPath,omitempty"`
}

// SharedMemoryOverridePolicy controls whether a workspace may deviate from the template's
// DefaultSharedMemory.
type SharedMemoryOverridePolicy struct {
	// Allow controls whether workspaces may set their own sharedMemory or mount their own volume at
	// /dev/shm. When false, workspaces get DefaultSharedMemory and nothing else, so a template that
	// sets it needs a DefaultSharedMemory.
	// +kubebuilder:default=true
	// +optional
	Allow *bool `json:"allow,omitempty"`
}

// Locked reports whether the policy holds workspaces to the template's DefaultSharedMemory: only when
// it is present and allow is false.
func (p *SharedMemoryOverridePolicy) Locked() bool {
	return p != nil && p.Allow != nil && !*p.Allow
}

// VolumeOverridePolicy controls whether a workspace may deviate from the template's DefaultVolumes.
type VolumeOverridePolicy struct {
	// Allow controls whether workspaces may drop or change the template's DefaultVolumes. When false, a
	// workspace must list every DefaultVolumes entry unchanged; a workspace that declares no volumes
	// receives them from the defaulter, and one that declares its own must include them alongside.
	// Set AllowSecondaryStorages to false as well to restrict workspaces to DefaultVolumes exactly as
	// defined; otherwise a workspace can add its own volume on a default volume's claim. Keep
	// AllowCustomInitContainers false as well: an init container mounts any volume of the pod, at any
	// subPath.
	// +kubebuilder:default=true
	// +optional
	Allow *bool `json:"allow,omitempty"`
}

// Locked reports whether the policy holds workspaces to the template's DefaultVolumes: only when it is
// present and allow is false.
func (p *VolumeOverridePolicy) Locked() bool {
	return p != nil && p.Allow != nil && !*p.Allow
}

// SecurityContextOverridePolicy controls whether a workspace may deviate from the template's default
// pod or container security context.
type SecurityContextOverridePolicy struct {
	// Allow controls whether workspaces may set their own security context. When false, a workspace's
	// security context must equal the template's default, which the defaulter copies onto it.
	// +kubebuilder:default=true
	// +optional
	Allow *bool `json:"allow,omitempty"`
}

// Locked reports whether the policy holds workspaces to the template's default security context: only
// when it is present and allow is false.
func (p *SecurityContextOverridePolicy) Locked() bool {
	return p != nil && p.Allow != nil && !*p.Allow
}

// HasIdentityTemplates reports whether a security context default holds a template in an identity field,
// or a default volume in its subPath.
func (s *WorkspaceTemplateSpec) HasIdentityTemplates() bool {
	return s.DefaultPodSecurityContext.HasTemplates() || s.DefaultContainerSecurityContext.HasTemplates() ||
		s.HasVolumeTemplates()
}

// HasVolumeTemplates reports whether a default volume's subPath holds a template.
func (s *WorkspaceTemplateSpec) HasVolumeTemplates() bool {
	for _, volume := range s.DefaultVolumes {
		if IsSubPathTemplate(volume.SubPath) {
			return true
		}
	}
	return false
}

// TemplateVolumeSpec is a template's default volume: a VolumeSpec whose subPath may hold identity
// templates, resolved for each workspace at admission.
// +kubebuilder:validation:XValidation:rule="(has(self.persistentVolumeClaimName) && !has(self.emptyDir)) || (!has(self.persistentVolumeClaimName) && has(self.emptyDir))",message="exactly one of persistentVolumeClaimName or emptyDir must be specified"
// +kubebuilder:validation:XValidation:rule="!has(self.subPath) || !has(self.emptyDir)",message="subPath applies to persistentVolumeClaimName volumes only, not to emptyDir"
type TemplateVolumeSpec struct {
	// Name is a unique identifier for this volume within the pod (maps to pod.spec.volumes[].name)
	Name string `json:"name"`

	// MountPath is the path where the volume should be mounted (Unix-style path, e.g. /data)
	MountPath string `json:"mountPath"`

	// PersistentVolumeClaimName is the name of the existing PVC to mount
	// +kubebuilder:validation:MinLength=1
	// +optional
	PersistentVolumeClaimName string `json:"persistentVolumeClaimName,omitempty"`

	// EmptyDir configures a pod-scoped ephemeral volume
	// +optional
	EmptyDir *corev1.EmptyDirVolumeSource `json:"emptyDir,omitempty"`

	// SubPath is a directory inside the claim that workspaces mount instead of the claim's root, as for
	// a workspace volume. It may hold identity templates, as the identity fields of
	// DefaultPodSecurityContext do: {{ .User.Uid }}, {{ .User.Gid }} and {{ .Namespace.Gid }}, e.g.
	// "users/{{ .User.Uid }}". The admission webhook resolves them for each workspace, which gets the
	// resolved path; it must be relative, without empty or '..' segments. The volume lock and
	// AllowSecondaryStorages compare workspaces against the resolved path.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=4096
	// +kubebuilder:validation:Pattern=`^(\.|\.\.[^/]+|\.[^/.][^/]*|[^/.][^/]*)(/(\.|\.\.[^/]+|\.[^/.][^/]*|[^/.][^/]*))*$`
	// +optional
	SubPath string `json:"subPath,omitempty"`

	// ReadOnly mounts the volume read-only, as for a workspace volume.
	// +optional
	ReadOnly bool `json:"readOnly,omitempty"`
}

// VolumeSpec returns the workspace volume of a default volume, its subPath unresolved. The conversion
// compiles only while both types have the same fields.
func (v *TemplateVolumeSpec) VolumeSpec() VolumeSpec {
	return VolumeSpec(*v.DeepCopy())
}

// subPathTemplateDelim opens a template action in a subPath.
const subPathTemplateDelim = "{{"

// IsSubPathTemplate reports whether a subPath holds a template action, which only a template's
// defaultVolumes may hold.
func IsSubPathTemplate(subPath string) bool {
	return strings.Contains(subPath, subPathTemplateDelim)
}

// AccessTypeLocked reports whether the template pins a workspace's accessType to DefaultAccessType.
func (s *WorkspaceTemplateSpec) AccessTypeLocked() bool {
	return s.AllowCustomAccessType != nil && !*s.AllowCustomAccessType
}

// OwnershipTypeLocked reports whether the template pins a workspace's ownershipType to
// DefaultOwnershipType.
func (s *WorkspaceTemplateSpec) OwnershipTypeLocked() bool {
	return s.AllowCustomOwnershipType != nil && !*s.AllowCustomOwnershipType
}

// IdleShutdownOverridePolicy defines idle shutdown override constraints
type IdleShutdownOverridePolicy struct {
	// Allow controls whether workspaces can override idle shutdown
	// +kubebuilder:default=true
	// +optional
	Allow *bool `json:"allow,omitempty"`

	// MinIdleTimeoutInMinutes is the minimum allowed timeout
	// +optional
	MinIdleTimeoutInMinutes *int `json:"minIdleTimeoutInMinutes,omitempty"`

	// MaxIdleTimeoutInMinutes is the maximum allowed timeout
	// +optional
	MaxIdleTimeoutInMinutes *int `json:"maxIdleTimeoutInMinutes,omitempty"`
}

// Locked reports whether the policy holds workspaces to the template's DefaultIdleShutdown: only when
// it is present and allow is false.
func (p *IdleShutdownOverridePolicy) Locked() bool {
	return p != nil && p.Allow != nil && !*p.Allow
}

// WorkspaceTemplateStatus defines the observed state of WorkspaceTemplate
// Follows Kubernetes API conventions for status reporting
type WorkspaceTemplateStatus struct {
	// ObservedGeneration reflects the generation of the most recently observed WorkspaceTemplate spec.
	// This field is used by controllers to determine if they need to reconcile the template.
	// When metadata.generation != status.observedGeneration, the controller has not yet processed the latest spec.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Display Name",type="string",JSONPath=".spec.displayName"
// +kubebuilder:printcolumn:name="Default Image",type="string",JSONPath=".spec.defaultImage"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// WorkspaceTemplate is the Schema for the workspacetemplates API
// Templates define reusable, secure-by-default configurations for workspaces.
// Template spec can be updated; existing workspaces keep their configuration (lazy application).
type WorkspaceTemplate struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   WorkspaceTemplateSpec   `json:"spec,omitempty"`
	Status WorkspaceTemplateStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// WorkspaceTemplateList contains a list of WorkspaceTemplate
type WorkspaceTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []WorkspaceTemplate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&WorkspaceTemplate{}, &WorkspaceTemplateList{})
}
