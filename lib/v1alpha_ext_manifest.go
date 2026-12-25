package lib

import (
	"encoding/json"
	"fmt"
)

const (
	extPluginManifestKind = "Manifest"
)

// When adding new fields to the manifest,
// - ensure that the default values are set in NewExtPluginManifestSpec() and that validation is added in ValidateStruct().
// - add the fields also to the InternalManifest v1alphamanifest.go

type ExtPluginManifestSpec struct {
	Profile       *ServiceProfile              `json:"profile,omitempty" bson:"profile,omitempty" validate:"omitnil,oneof=domain-service stateless-ingress"`
	Compatibility *PluginManifestCompatibility `json:"compatibility,omitempty" bson:"compatibility,omitempty"`
	Interfaces    *PluginManifestInterfaces    `json:"interfaces,omitempty" bson:"interfaces,omitempty"`
	Dependencies  *PluginManifestDependencies  `json:"dependencies,omitempty" bson:"dependencies,omitempty"`
	Permissions   *PluginManifestPermissions   `json:"permissions,omitempty" bson:"permissions,omitempty"`
	Configuration *PluginManifestConfiguration `json:"configuration,omitempty" bson:"configuration,omitempty"`
	Observability *PluginManifestObservability `json:"observability,omitempty" bson:"observability,omitempty"`
	Provenance    *PluginManifestProvenance    `json:"provenance,omitempty" bson:"provenance,omitempty"`
}

func NewExtPluginManifestSpec() ExtPluginManifestSpec {
	compatibility := NewPluginManifestCompatibility()
	interfaces := NewPluginManifestInterfaces()
	dependencies := NewPluginManifestDependencies()
	permissions := NewPluginManifestPermissions()
	configuration := NewPluginManifestConfiguration()
	observability := NewPluginManifestObservability()
	return ExtPluginManifestSpec{
		Compatibility: &compatibility,
		Interfaces:    &interfaces,
		Dependencies:  &dependencies,
		Permissions:   &permissions,
		Configuration: &configuration,
		Observability: &observability,
	}
}

type ExtPluginManifest struct {
	APIVersion string                 `json:"apiVersion" bson:"api_version" validate:"required,eq=oneweave/v1alpha"`
	Kind       string                 `json:"kind" bson:"kind" validate:"required,eq=Manifest"`
	Metadata   PluginManifestMetadata `json:"metadata" bson:"metadata" validate:"required"`
	Spec       ExtPluginManifestSpec  `json:"spec" bson:"spec" validate:"required"`
}

func NewExtPluginManifest() ExtPluginManifest {
	return ExtPluginManifest{
		APIVersion: v1alphaPluginManifestAPIVersion,
		Kind:       extPluginManifestKind,
		Metadata:   NewPluginManifestMetadata(),
		Spec:       NewExtPluginManifestSpec(),
	}
}

// ToInternal converts the external ExtPluginManifest to the internal PluginManifest.
// It uses a JSON round-trip marshalling trick to automatically map matching fields
// and merge them over the internal model's default values (such as pre-initialized slices and configuration defaults).
func (ext *ExtPluginManifest) ToInternal() (PluginManifest, error) {
	internal := NewPluginManifest()

	// Marshal external manifest to JSON
	data, err := json.Marshal(ext)
	if err != nil {
		return internal, fmt.Errorf("failed to marshal external manifest: %w", err)
	}

	// Unmarshal JSON onto the default-initialized internal manifest structure
	if err := json.Unmarshal(data, &internal); err != nil {
		return internal, fmt.Errorf("failed to unmarshal into internal manifest: %w", err)
	}

	// Ensure the Kind is set to the internal kind
	internal.Kind = pluginManifestKind

	// External user manifests are strictly forced to unprivileged tenant service profile
	internal.Spec.Permissions.PlatformProfile = PlatformProfileTenantUnprivileged

	normalizeManifestSections(
		&internal.Spec.Interfaces,
		&internal.Spec.Dependencies,
		&internal.Spec.Permissions,
		&internal.Spec.Configuration,
	)

	return internal, nil
}

func normalizeManifestSections(
	interfaces *PluginManifestInterfaces,
	dependencies *PluginManifestDependencies,
	permissions *PluginManifestPermissions,
	configuration *PluginManifestConfiguration,
) {
	if interfaces != nil {
		if interfaces.REST.Endpoints.Public == nil {
			interfaces.REST.Endpoints.Public = []PluginManifestRestEndpoint{}
		}
		if interfaces.REST.Endpoints.Internal == nil {
			interfaces.REST.Endpoints.Internal = []PluginManifestRestEndpoint{}
		}
		if interfaces.Events.Events.Publishes == nil {
			interfaces.Events.Events.Publishes = []PluginManifestEventDescriptor{}
		}
		for i := range interfaces.Events.Events.Publishes {
			if interfaces.Events.Events.Publishes[i].RequiresCapabilities == nil {
				interfaces.Events.Events.Publishes[i].RequiresCapabilities = []string{}
			}
		}
		if interfaces.Events.Events.Consumes == nil {
			interfaces.Events.Events.Consumes = []PluginManifestEventDescriptor{}
		}
		for i := range interfaces.Events.Events.Consumes {
			if interfaces.Events.Events.Consumes[i].RequiresCapabilities == nil {
				interfaces.Events.Events.Consumes[i].RequiresCapabilities = []string{}
			}
		}
	}
	if dependencies != nil {
		if dependencies.Services == nil {
			dependencies.Services = []PluginManifestDependency{}
		}
		for i := range dependencies.Services {
			if dependencies.Services[i].Required == nil {
				required := true
				dependencies.Services[i].Required = &required
			}
		}
	}
	if permissions != nil {
		if permissions.DataAccess.Owns == nil {
			permissions.DataAccess.Owns = []string{}
		}
		if permissions.DataAccess.DependsOn == nil {
			permissions.DataAccess.DependsOn = []string{}
		}
	}
	if configuration != nil {
		if configuration.EnvironmentVariables == nil {
			configuration.EnvironmentVariables = []PluginManifestEnvironmentVariable{}
		}
		if configuration.EnvironmentVariablesFromSecrets == nil {
			configuration.EnvironmentVariablesFromSecrets = []PluginManifestEnvironmentVariableFromSecret{}
		}
		for i := range configuration.EnvironmentVariablesFromSecrets {
			if configuration.EnvironmentVariablesFromSecrets[i].Version == "" {
				configuration.EnvironmentVariablesFromSecrets[i].Version = "latest"
			}
		}
	}
}
