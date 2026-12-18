package lib

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/oneweave/event-api/v2/schemas"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

var serviceManifestSchema *jsonschema.Schema

func init() {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemas.ServiceManifestSchemaJSON))
	if err != nil {
		panic(fmt.Sprintf("failed to decode embedded service-manifest.schema.json: %v", err))
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	const resourceURI = "https://oneweave.io/schemas/service-manifest.schema.json"
	if err := compiler.AddResource(resourceURI, doc); err != nil {
		panic(fmt.Sprintf("failed to register embedded service-manifest.schema.json: %v", err))
	}
	compiled, err := compiler.Compile(resourceURI)
	if err != nil {
		panic(fmt.Sprintf("failed to compile embedded service-manifest.schema.json: %v", err))
	}
	serviceManifestSchema = compiled
}

// ParseAndConvertManifest parses YAML/JSON manifest data into the internal PluginManifest representation,
// validating against the embedded service-manifest.schema.json, stripping x-* vendor extensions before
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

	normalizedGeneric := normalizeYAMLValue(generic)

	// 2. Marshal generic map to JSON and validate raw input against service-manifest.schema.json
	rawJSONData, err := json.Marshal(normalizedGeneric)
	if err != nil {
		return PluginManifest{}, fmt.Errorf("failed to marshal intermediate json: %w", err)
	}

	schemaInstance, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawJSONData))
	if err != nil {
		return PluginManifest{}, fmt.Errorf("failed to decode intermediate json for schema validation: %w", err)
	}
	if err := serviceManifestSchema.Validate(schemaInstance); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to validate manifest against service-manifest.schema.json: %w", err)
	}

	// 3. Strip x-* vendor extension properties recursively before strict Go JSON decoding
	cleaned := stripVendorExtensions(normalizedGeneric)
	jsonData, err := json.Marshal(cleaned)
	if err != nil {
		return PluginManifest{}, fmt.Errorf("failed to marshal cleaned json: %w", err)
	}

	// 4. Decode JSON strictly into the pre-initialized external manifest
	ext := NewExtPluginManifest()
	decoder := json.NewDecoder(bytes.NewReader(jsonData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ext); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to decode json into external manifest: %w", err)
	}

	// 5. Reject privilege escalation attempts on platformProfile
	if ext.Spec.Permissions != nil {
		profile := ext.Spec.Permissions.PlatformProfile
		if profile != "" &&
			profile != PlatformProfileTenantUnprivileged {
			return PluginManifest{}, fmt.Errorf("external manifest cannot declare privileged platformProfile %q", profile)
		}
	}

	// 6. Normalize explicit null sections/slices and default fields before external validation
	normalizeExtPluginManifest(&ext)

	// 7. Validate user input (external representation)
	if err := ValidateStruct(&ext); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to validate external manifest: %w", err)
	}

	// 8. Convert to internal manifest (merges with internal defaults)
	internal, err := ext.ToInternal()
	if err != nil {
		return PluginManifest{}, fmt.Errorf("failed to convert to internal manifest: %w", err)
	}

	// 9. Inject trusted build-time ImagePullTarget and validate internal manifest
	internal.Spec.ImagePullTarget = imagePullTarget
	if err := ValidateStruct(&internal); err != nil {
		return PluginManifest{}, fmt.Errorf("failed to validate internal manifest: %w", err)
	}

	return internal, nil
}

func normalizeYAMLValue(v any) any {
	switch val := v.(type) {
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[fmt.Sprint(k)] = normalizeYAMLValue(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeYAMLValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeYAMLValue(item)
		}
		return out
	default:
		return v
	}
}

func stripVendorExtensions(v any) any {
	return stripVendorExtensionsAt(v, nil)
}

func stripVendorExtensionsAt(v any, path []string) any {
	switch val := v.(type) {
	case map[string]any:
		isAnnotations := len(path) == 2 && path[0] == "metadata" && path[1] == "annotations"
		out := make(map[string]any, len(val))
		for k, item := range val {
			if !isAnnotations && strings.HasPrefix(k, "x-") {
				continue
			}
			nextPath := append(path[:len(path):len(path)], k)
			out[k] = stripVendorExtensionsAt(item, nextPath)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = stripVendorExtensionsAt(item, path)
		}
		return out
	default:
		return v
	}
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
	if ext.Spec.Dependencies == nil {
		v := NewPluginManifestDependencies()
		ext.Spec.Dependencies = &v
	}
	if ext.Spec.Permissions == nil {
		v := NewPluginManifestPermissions()
		ext.Spec.Permissions = &v
	}
	if ext.Spec.Permissions.PlatformProfile == "" {
		ext.Spec.Permissions.PlatformProfile = PlatformProfileTenantUnprivileged
	}
	if ext.Spec.Configuration == nil {
		v := NewPluginManifestConfiguration()
		ext.Spec.Configuration = &v
	}
	if ext.Spec.Observability == nil {
		v := NewPluginManifestObservability()
		ext.Spec.Observability = &v
	}
	normalizeManifestSections(
		ext.Spec.Interfaces,
		ext.Spec.Dependencies,
		ext.Spec.Permissions,
		ext.Spec.Configuration,
	)
}
