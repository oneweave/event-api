package lib

// When adding new fields to the manifest,
// - think whether the new fields are public API too, if yes, add them also to the v1alpha_ext_manifest.go
// - ensure that default values are set in corresponding New*() functions and that validation is added in ValidateStruct().

const (
	v1alphaPluginManifestAPIVersion = "oneweave/v1alpha"
	pluginManifestKind              = "InternalManifest"
)

type PlatformProfile string

// Note: When adding or changing PlatformProfile constants, ensure you also update
// the `validate:"required,oneof=..."` tag on PluginManifestPermissions.PlatformProfile below,
// as well as the enum in asyncapi.yaml.
const (
	PlatformProfileCoreServiceBroker     PlatformProfile = "ow-core-service-broker"
	PlatformProfileCoreServiceController PlatformProfile = "ow-core-service-controller"
	PlatformProfileTenantUnprivileged    PlatformProfile = "ow-tenant-unprivileged-service"
	// Deprecated: Use PlatformProfileTenantUnprivileged instead.
	PlatformProfileTenantUnprivilegedLegacy PlatformProfile = "ow-tenant-unpriviledged-service"
)

type PluginManifestMetadata struct {
	Namespace   string            `json:"namespace" bson:"namespace" validate:"required,dns1123label"`
	Name        string            `json:"name" bson:"name" validate:"required,dns1123label"`
	Version     string            `json:"version" bson:"version" validate:"required"`
	Description *string           `json:"description,omitempty" bson:"description,omitempty"`
	Owner       *string           `json:"owner,omitempty" bson:"owner,omitempty"`
	Annotations map[string]string `json:"annotations" bson:"annotations" validate:"notnil,dive"`
}

func NewPluginManifestMetadata() PluginManifestMetadata {
	return PluginManifestMetadata{
		Annotations: map[string]string{},
	}
}

type PluginManifestRestEndpoint struct {
	Path           string   `json:"path" bson:"path" validate:"required,startswith=/"`
	Methods        []string `json:"methods" bson:"methods" validate:"required,min=1,dive,required"`
	AllowAnonymous *bool    `json:"allowAnonymous,omitempty" bson:"allow_anonymous,omitempty"`
}

func NewPluginManifestRestEndpoint() PluginManifestRestEndpoint { return PluginManifestRestEndpoint{} }

type PluginManifestEventDescriptor struct {
	Name                 string   `json:"name" bson:"name" validate:"required"`
	RequiresCapabilities []string `json:"requiresCapabilities,omitempty" bson:"requires_capabilities,omitempty" validate:"omitempty,dive"`
	Required             *bool    `json:"required,omitempty" bson:"required,omitempty"`
}

func NewPluginManifestEventDescriptor() PluginManifestEventDescriptor {
	return PluginManifestEventDescriptor{
		RequiresCapabilities: []string{},
	}
}

type PluginManifestDependency struct {
	Name     string  `json:"name" bson:"name" validate:"required"`
	Version  *string `json:"version,omitempty" bson:"version,omitempty"`
	Required *bool   `json:"required,omitempty" bson:"required,omitempty" validate:"required"`
}

func NewPluginManifestDependency() PluginManifestDependency {
	required := true
	return PluginManifestDependency{
		Required: &required,
	}
}

type PluginManifestPermissionDataAccess struct {
	Owns      []string `json:"owns" bson:"owns" validate:"required,dive"`
	DependsOn []string `json:"dependsOn" bson:"depends_on" validate:"required,dive"`
}

func NewPluginManifestPermissionDataAccess() PluginManifestPermissionDataAccess {
	return PluginManifestPermissionDataAccess{
		Owns:      []string{},
		DependsOn: []string{},
	}
}

type PluginManifestEnvironmentVariable struct {
	Key         string  `json:"key" bson:"key" validate:"required"`
	Value       *string `json:"value,omitempty" bson:"value,omitempty"`
	Description *string `json:"description,omitempty" bson:"description,omitempty"`
}

func NewPluginManifestEnvironmentVariable() PluginManifestEnvironmentVariable {
	return PluginManifestEnvironmentVariable{}
}

type PluginManifestEnvironmentVariableFromSecret struct {
	Key         string  `json:"key" bson:"key" validate:"required"`
	Secret      string  `json:"secret" bson:"secret" validate:"required"`
	Version     string  `json:"version,omitempty" bson:"version,omitempty"`
	Description *string `json:"description,omitempty" bson:"description,omitempty"`
}

func NewPluginManifestEnvironmentVariableFromSecret() PluginManifestEnvironmentVariableFromSecret {
	return PluginManifestEnvironmentVariableFromSecret{
		Version: "latest",
	}
}

type PluginManifestArtifactRegistry struct {
	Kind          string  `json:"kind" bson:"kind" validate:"required,oneof=oci-registry"`
	Protocol      string  `json:"protocol" bson:"protocol" validate:"required,oneof=oci https"`
	BaseURL       string  `json:"baseUrl" bson:"base_url" validate:"required"`
	Namespace     string  `json:"namespace" bson:"namespace" validate:"required"`
	CredentialRef *string `json:"credentialRef,omitempty" bson:"credential_ref,omitempty"`
}

func NewPluginManifestArtifactRegistry() PluginManifestArtifactRegistry {
	return PluginManifestArtifactRegistry{Kind: "oci-registry", Protocol: "oci"}
}

type PluginManifestResources struct {
	CPU    string `json:"cpu" bson:"cpu" validate:"required"`
	Memory string `json:"memory" bson:"memory" validate:"required"`
}

func NewPluginManifestResources() PluginManifestResources {
	return PluginManifestResources{CPU: "1", Memory: "512Mi"}
}

type PluginManifestHealthProbes struct {
	Liveness  string `json:"liveness" bson:"liveness" validate:"required,startswith=/"`
	Readiness string `json:"readiness" bson:"readiness" validate:"required,startswith=/"`
	Startup   string `json:"startup" bson:"startup" validate:"required,startswith=/"`
}

func NewPluginManifestHealthProbes() PluginManifestHealthProbes {
	return PluginManifestHealthProbes{
		Liveness:  "/live",
		Readiness: "/ready",
		Startup:   "/startup",
	}
}

type PluginManifestObservability struct {
	Logs                string `json:"logs" bson:"logs"`
	Metrics             string `json:"metrics" bson:"metrics"`
	Tracing             string `json:"tracing" bson:"tracing"`
	CorrelationIdHeader string `json:"correlationIdHeader" bson:"correlation_id_header"`
}

func NewPluginManifestObservability() PluginManifestObservability {
	return PluginManifestObservability{}
}

type PluginManifestCompatibility struct {
	PluginAPIVersion string `json:"pluginApiVersion" bson:"plugin_api_version" validate:"required"`
}

func NewPluginManifestCompatibility() PluginManifestCompatibility {
	return PluginManifestCompatibility{
		PluginAPIVersion: v1alphaPluginManifestAPIVersion,
	}
}

type PluginManifestREST struct {
	Public   []PluginManifestRestEndpoint `json:"public" bson:"public" validate:"omitempty,dive"`
	Internal []PluginManifestRestEndpoint `json:"internal" bson:"internal" validate:"omitempty,dive"`
}

func NewPluginManifestREST() PluginManifestREST {
	return PluginManifestREST{
		Public:   []PluginManifestRestEndpoint{},
		Internal: []PluginManifestRestEndpoint{},
	}
}

type PluginManifestEvents struct {
	Publishes []PluginManifestEventDescriptor `json:"publishes" bson:"publishes" validate:"omitempty,dive"`
	Consumes  []PluginManifestEventDescriptor `json:"consumes" bson:"consumes" validate:"omitempty,dive"`
}

func NewPluginManifestEvents() PluginManifestEvents {
	return PluginManifestEvents{
		Publishes: []PluginManifestEventDescriptor{},
		Consumes:  []PluginManifestEventDescriptor{},
	}
}

type PluginManifestInterfaces struct {
	REST   PluginManifestREST   `json:"rest" bson:"rest" validate:"required"`
	Events PluginManifestEvents `json:"events" bson:"events" validate:"required"`
}

func NewPluginManifestInterfaces() PluginManifestInterfaces {
	return PluginManifestInterfaces{
		REST:   NewPluginManifestREST(),
		Events: NewPluginManifestEvents(),
	}
}

type PluginManifestDependencies struct {
	Services []PluginManifestDependency `json:"services" bson:"services" validate:"omitempty,dive"`
}

func NewPluginManifestDependencies() PluginManifestDependencies {
	return PluginManifestDependencies{
		Services: []PluginManifestDependency{},
	}
}

type PluginManifestPermissions struct {
	DataAccess      PluginManifestPermissionDataAccess `json:"dataAccess" bson:"data_access" validate:"required"`
	PlatformProfile PlatformProfile                    `json:"platformProfile" bson:"platform_profile" validate:"required,oneof=ow-core-service-broker ow-core-service-controller ow-tenant-unprivileged-service ow-tenant-unpriviledged-service"`
}

func NewPluginManifestPermissions() PluginManifestPermissions {
	return PluginManifestPermissions{
		DataAccess:      NewPluginManifestPermissionDataAccess(),
		PlatformProfile: PlatformProfileTenantUnprivileged,
	}
}

type ReplicaConfiguration struct {
	MinReplicas int `json:"minReplicas" bson:"min_replicas" validate:"gte=0"`
	MaxReplicas int `json:"maxReplicas" bson:"max_replicas" validate:"gt=0,gtefield=MinReplicas"`
}

func NewReplicaConfiguration() ReplicaConfiguration {
	return ReplicaConfiguration{
		MinReplicas: 0,
		MaxReplicas: 5,
	}
}

type PluginManifestConfiguration struct {
	Health                          PluginManifestHealthProbes                    `json:"health" bson:"health" validate:"required"`
	Replicas                        ReplicaConfiguration                          `json:"replicas" bson:"replicas" validate:"required"`
	Resources                       PluginManifestResources                       `json:"resources" bson:"resources" validate:"required"`
	EnvironmentVariables            []PluginManifestEnvironmentVariable           `json:"environmentVariables" bson:"environment_variables" validate:"required,dive"`
	EnvironmentVariablesFromSecrets []PluginManifestEnvironmentVariableFromSecret `json:"environmentVariablesFromSecrets" bson:"environment_variables_from_secrets" validate:"required,dive"`
}

func NewPluginManifestConfiguration() PluginManifestConfiguration {
	return PluginManifestConfiguration{
		Health:                          NewPluginManifestHealthProbes(),
		Replicas:                        NewReplicaConfiguration(),
		Resources:                       NewPluginManifestResources(),
		EnvironmentVariables:            []PluginManifestEnvironmentVariable{},
		EnvironmentVariablesFromSecrets: []PluginManifestEnvironmentVariableFromSecret{},
	}
}

type PluginManifestSpec struct {
	Compatibility   PluginManifestCompatibility `json:"compatibility" bson:"compatibility" validate:"required"`
	Interfaces      PluginManifestInterfaces    `json:"interfaces" bson:"interfaces" validate:"required"`
	Dependencies    PluginManifestDependencies  `json:"dependencies" bson:"dependencies" validate:"required"`
	Permissions     PluginManifestPermissions   `json:"permissions" bson:"permissions" validate:"required"`
	Configuration   PluginManifestConfiguration `json:"configuration" bson:"configuration" validate:"required"`
	ImagePullTarget ReleaseImagePullTarget      `json:"imagePullTarget" bson:"image_pull_target" validate:"required"`
	Observability   PluginManifestObservability `json:"observability" bson:"observability"`
}

func NewPluginManifestSpec() PluginManifestSpec {
	return PluginManifestSpec{
		Compatibility:   NewPluginManifestCompatibility(),
		Interfaces:      NewPluginManifestInterfaces(),
		Dependencies:    NewPluginManifestDependencies(),
		Permissions:     NewPluginManifestPermissions(),
		Configuration:   NewPluginManifestConfiguration(),
		ImagePullTarget: NewReleaseSourceImagePullTarget(),
		Observability:   NewPluginManifestObservability(),
	}
}

type PluginManifest struct {
	APIVersion string                 `json:"apiVersion" bson:"api_version" validate:"required,eq=oneweave/v1alpha"`
	Kind       string                 `json:"kind" bson:"kind" validate:"required,eq=InternalManifest"`
	Metadata   PluginManifestMetadata `json:"metadata" bson:"metadata" validate:"required"`
	Spec       PluginManifestSpec     `json:"spec" bson:"spec" validate:"required"`
}

func NewV1AlphaPluginManifest() PluginManifest {
	return PluginManifest{
		APIVersion: v1alphaPluginManifestAPIVersion,
		Kind:       pluginManifestKind,
		Metadata:   NewPluginManifestMetadata(),
		Spec:       NewPluginManifestSpec(),
	}
}

func NewPluginManifest() PluginManifest {
	return NewV1AlphaPluginManifest()
}
