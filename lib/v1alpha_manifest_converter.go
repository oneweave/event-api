package lib

import (
	"bytes"
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

// ParseAndConvertManifest parses YAML/JSON manifest data into the internal PluginManifest representation,
// rejecting unknown fields and privileged tenant profiles, applying defaults, normalizing explicit null slices
// to empty slices, injecting the build imagePullTarget, and validating the resulting internal PluginManifest.
func ParseAndConvertManifest(data []byte, imagePullTarget ReleaseImagePullTarget) (PluginManifest, error) {
	// 1. Unmarshal YAML into a generic map to handle yaml-to-json mapping of camelCase fields
	var generic map[string]any
	if err := yaml.Unmarshal(data, &generic); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to unmarshal yaml: %w", err)
	}
	if generic == nil {
		return PluginManifest{}, fmt.Errorf("manifest yaml is empty")
	}

	// 2. Marshal generic map to JSON
	jsonData, err := json.Marshal(generic)
	if err != nil {
		return PluginManifest{}, fmt.Errorf("failed to marshal intermediate json: %w", err)
	}

	// 3. Decode JSON strictly into the pre-initialized external manifest
	ext := NewExtPluginManifest()
	decoder := json.NewDecoder(bytes.NewReader(jsonData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ext); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to decode json into external manifest: %w", err)
	}

	// 4. Reject privilege escalation attempts on platformProfile
	if ext.Spec.Permissions != nil {
		profile := ext.Spec.Permissions.PlatformProfile
		if profile != "" &&
			profile != PlatformProfileTenantUnprivileged &&
			profile != PlatformProfileTenantUnprivilegedLegacy {
			return PluginManifest{}, fmt.Errorf("external manifest cannot declare privileged platformProfile %q", profile)
		}
	}

	// 5. Normalize explicit null sections/slices and default fields before external validation
	normalizeExtPluginManifest(&ext)

	// 6. Validate user input (external representation)
	if err := ValidateStruct(&ext); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to validate external manifest: %w", err)
	}

	// 7. Convert to internal manifest (merges with internal defaults)
	internal, err := ext.ToInternal()
	if err != nil {
		return PluginManifest{}, fmt.Errorf("failed to convert to internal manifest: %w", err)
	}

	// 8. Inject trusted build-time ImagePullTarget and validate internal manifest
	internal.Spec.ImagePullTarget = imagePullTarget
	if err := ValidateStruct(&internal); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to validate internal manifest: %w", err)
	}

	return internal, nil
}

func normalizeExtPluginManifest(ext *ExtPluginManifest) {
	if ext.Spec.Compatibility == nil {
		v := NewPluginManifestCompatibility()
		ext.Spec.Compatibility = &v
	}
	if ext.Spec.Interfaces == nil {
		v := NewPluginManifestInterfaces()
		ext.Spec.Interfaces = &v
	}
	if ext.Spec.Interfaces.REST.Public == nil {
		ext.Spec.Interfaces.REST.Public = []PluginManifestRestEndpoint{}
	}
	if ext.Spec.Interfaces.REST.Internal == nil {
		ext.Spec.Interfaces.REST.Internal = []PluginManifestRestEndpoint{}
	}
	if ext.Spec.Interfaces.Events.Publishes == nil {
		ext.Spec.Interfaces.Events.Publishes = []PluginManifestEventDescriptor{}
	}
	for i := range ext.Spec.Interfaces.Events.Publishes {
		if ext.Spec.Interfaces.Events.Publishes[i].RequiresCapabilities == nil {
			ext.Spec.Interfaces.Events.Publishes[i].RequiresCapabilities = []string{}
		}
	}
	if ext.Spec.Interfaces.Events.Consumes == nil {
		ext.Spec.Interfaces.Events.Consumes = []PluginManifestEventDescriptor{}
	}
	for i := range ext.Spec.Interfaces.Events.Consumes {
		if ext.Spec.Interfaces.Events.Consumes[i].RequiresCapabilities == nil {
			ext.Spec.Interfaces.Events.Consumes[i].RequiresCapabilities = []string{}
		}
	}
	if ext.Spec.Dependencies == nil {
		v := NewPluginManifestDependencies()
		ext.Spec.Dependencies = &v
	}
	if ext.Spec.Dependencies.Services == nil {
		ext.Spec.Dependencies.Services = []PluginManifestDependency{}
	}
	for i := range ext.Spec.Dependencies.Services {
		if ext.Spec.Dependencies.Services[i].Required == nil {
			required := true
			ext.Spec.Dependencies.Services[i].Required = &required
		}
	}
	if ext.Spec.Permissions == nil {
		v := NewPluginManifestPermissions()
		ext.Spec.Permissions = &v
	}
	if ext.Spec.Permissions.DataAccess.Owns == nil {
		ext.Spec.Permissions.DataAccess.Owns = []string{}
	}
	if ext.Spec.Permissions.DataAccess.DependsOn == nil {
		ext.Spec.Permissions.DataAccess.DependsOn = []string{}
	}
	if ext.Spec.Permissions.PlatformProfile == "" {
		ext.Spec.Permissions.PlatformProfile = PlatformProfileTenantUnprivileged
	}
	if ext.Spec.Configuration == nil {
		v := NewPluginManifestConfiguration()
		ext.Spec.Configuration = &v
	}
	if ext.Spec.Configuration.EnvironmentVariables == nil {
		ext.Spec.Configuration.EnvironmentVariables = []PluginManifestEnvironmentVariable{}
	}
	if ext.Spec.Configuration.EnvironmentVariablesFromSecrets == nil {
		ext.Spec.Configuration.EnvironmentVariablesFromSecrets = []PluginManifestEnvironmentVariableFromSecret{}
	}
	for i := range ext.Spec.Configuration.EnvironmentVariablesFromSecrets {
		if ext.Spec.Configuration.EnvironmentVariablesFromSecrets[i].Version == "" {
			ext.Spec.Configuration.EnvironmentVariablesFromSecrets[i].Version = "latest"
		}
	}
	if ext.Spec.Observability == nil {
		v := NewPluginManifestObservability()
		ext.Spec.Observability = &v
	}
}
