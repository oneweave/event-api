package lib

import (
	"encoding/json"
	"testing"

	a "github.com/stretchr/testify/assert"
)

func strPtr(value string) *string {
	return &value
}

func boolPtr(value bool) *bool {
	return &value
}

func TestExtPluginManifestDefaults(t *testing.T) {
	assert := a.New(t)

	manifest := NewExtPluginManifest()

	assert.Equal(v1alphaPluginManifestAPIVersion, manifest.APIVersion)
	assert.Equal(extPluginManifestKind, manifest.Kind)
	assert.Equal(PluginManifestMetadata{Annotations: map[string]string{}}, manifest.Metadata)
	assert.NotNil(manifest.Spec.Compatibility)
	assert.NotNil(manifest.Spec.Interfaces)
	assert.NotNil(manifest.Spec.Dependencies)
	assert.NotNil(manifest.Spec.Permissions)
	assert.NotNil(manifest.Spec.Configuration)
	assert.NotNil(manifest.Spec.Observability)
}

func TestExtPluginManifestSpecDefaults(t *testing.T) {
	assert := a.New(t)

	spec := NewExtPluginManifestSpec()

	assert.NotNil(spec.Compatibility)
	if assert.NotNil(spec.Compatibility) {
		assert.Equal(v1alphaPluginManifestAPIVersion, spec.Compatibility.PluginAPIVersion)
	}
	assert.NotNil(spec.Interfaces)
	assert.NotNil(spec.Dependencies)
	assert.NotNil(spec.Permissions)
	assert.NotNil(spec.Configuration)
	assert.NotNil(spec.Observability)
}

func TestExtPluginManifestValidation_Variants(t *testing.T) {
	tests := []struct {
		name     string
		manifest ExtPluginManifest
	}{
		{
			name: "minimal manifest",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Namespace = "test-ns"
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				manifest.Metadata.Owner = strPtr("platform-team")
				manifest.Metadata.Documentation = "https://docs.oneweave.io/services/test-plugin"
				return manifest
			}(),
		},
		{
			name: "manifest with populated configuration",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Namespace = "test-ns"
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				manifest.Metadata.Owner = strPtr("platform-team")
				manifest.Metadata.Documentation = "https://docs.oneweave.io/services/test-plugin"
				manifest.Spec.Interfaces.REST.Endpoints.Public = []PluginManifestRestEndpoint{}
				manifest.Spec.Interfaces.REST.Endpoints.Internal = []PluginManifestRestEndpoint{}
				manifest.Spec.Interfaces.Events.Events.Publishes = []PluginManifestEventDescriptor{}
				manifest.Spec.Interfaces.Events.Events.Consumes = []PluginManifestEventDescriptor{}
				manifest.Spec.Dependencies.Services = []PluginManifestDependency{}
				manifest.Spec.Configuration.EnvironmentVariables = []PluginManifestEnvironmentVariable{}
				manifest.Spec.Configuration.EnvironmentVariablesFromSecrets = []PluginManifestEnvironmentVariableFromSecret{}
				return manifest
			}(),
		},
		{
			name: "manifest with optional dependency Required=false",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Namespace = "test-ns"
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				manifest.Metadata.Owner = strPtr("platform-team")
				manifest.Metadata.Documentation = "https://docs.oneweave.io/services/test-plugin"
				manifest.Spec.Dependencies.Services = []PluginManifestDependency{
					{
						Name:     "optional-cache",
						Version:  "1.0.0",
						Required: boolPtr(false),
					},
				}
				return manifest
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert := a.New(t)
			data, err := json.Marshal(tt.manifest)
			assert.NoError(err)

			var deserialized ExtPluginManifest
			err = json.Unmarshal(data, &deserialized)
			assert.NoError(err)

			err = ValidateStruct(&deserialized)
			assert.NoError(err)
		})
	}
}

func TestExtPluginManifestValidation_FullyConfigured(t *testing.T) {
	assert := a.New(t)

	manifest := NewExtPluginManifest()
	manifest.Metadata.Namespace = "example"
	manifest.Metadata.Name = "example-service"
	manifest.Metadata.Version = "1.0.0"
	manifest.Metadata.Description = strPtr("Example plugin manifest with optional fields populated")
	manifest.Metadata.Owner = strPtr("platform-team")
	manifest.Metadata.Documentation = "https://docs.oneweave.io/services/example-service"
	manifest.Metadata.Annotations = map[string]string{
		"env":  "dev",
		"team": "core",
	}

	manifest.Spec.Compatibility.PluginAPIVersion = v1alphaPluginManifestAPIVersion
	manifest.Spec.Interfaces.REST.Endpoints.Public = []PluginManifestRestEndpoint{
		{
			Path:           "/healthz",
			Methods:        []string{"GET"},
			AllowAnonymous: boolPtr(true),
		},
	}
	manifest.Spec.Interfaces.REST.Endpoints.Internal = []PluginManifestRestEndpoint{
		{
			Path:    "/internal/status",
			Methods: []string{"GET"},
		},
	}
	manifest.Spec.Interfaces.Events.Events.Publishes = []PluginManifestEventDescriptor{
		{
			Name:                 "artifact.release.published.v1",
			RequiresCapabilities: []string{"oneweave.core.write"},
			Required:             boolPtr(true),
		},
	}
	manifest.Spec.Interfaces.Events.Events.Consumes = []PluginManifestEventDescriptor{
		{
			Name:                 "artifact.release.requested.v1",
			RequiresCapabilities: []string{"oneweave.core.read"},
			Required:             boolPtr(true),
		},
	}
	manifest.Spec.Dependencies.Services = []PluginManifestDependency{
		{
			Name:              "api-gateway",
			Version:           "1.0.0",
			Required:          boolPtr(true),
			CompatibilityRule: strPtr("minor"),
		},
	}
	manifest.Spec.Permissions.DataAccess.Owns = []string{"releases"}
	manifest.Spec.Permissions.DataAccess.DependsOn = []string{"artifacts"}
	manifest.Spec.Configuration.Health = PluginManifestHealthProbes{
		Liveness:  "/live",
		Readiness: "/ready",
		Startup:   "/startup",
	}
	manifest.Spec.Configuration.Replicas = ReplicaConfiguration{
		MinReplicas: 1,
		MaxReplicas: 3,
	}
	manifest.Spec.Configuration.Resources = PluginManifestResources{
		CPU:    "1",
		Memory: "512Mi",
	}
	manifest.Spec.Configuration.EnvironmentVariables = []PluginManifestEnvironmentVariable{
		{
			Key:         "LOG_LEVEL",
			Value:       strPtr("info"),
			Description: strPtr("Log verbosity for the service"),
		},
	}
	manifest.Spec.Configuration.EnvironmentVariablesFromSecrets = []PluginManifestEnvironmentVariableFromSecret{
		{
			Key:         "DB_PASSWORD",
			Secret:      "db-password-secret",
			Version:     "latest",
			Description: strPtr("Database password secret reference"),
		},
	}
	manifest.Spec.Observability.Logs = "stdout"
	manifest.Spec.Observability.Metrics = "/metrics"
	manifest.Spec.Observability.Tracing = "otel"
	manifest.Spec.Observability.CorrelationIdHeader = "x-correlation-id"

	data, err := json.Marshal(manifest)
	assert.NoError(err)

	var deserialized ExtPluginManifest
	err = json.Unmarshal(data, &deserialized)
	assert.NoError(err)

	assert.Equal("example", deserialized.Metadata.Namespace)
	assert.Equal("example-service", deserialized.Metadata.Name)
	assert.Equal("1.0.0", deserialized.Metadata.Version)
	if assert.NotNil(deserialized.Metadata.Description) {
		assert.Equal("Example plugin manifest with optional fields populated", *deserialized.Metadata.Description)
	}
	if assert.NotNil(deserialized.Metadata.Owner) {
		assert.Equal("platform-team", *deserialized.Metadata.Owner)
	}
	assert.Equal(map[string]string{"env": "dev", "team": "core"}, deserialized.Metadata.Annotations)

	err = ValidateStruct(&deserialized)
	assert.NoError(err)
}

func TestExtPluginManifestValidation_Invalid(t *testing.T) {
	tests := []struct {
		name     string
		manifest ExtPluginManifest
	}{
		{
			name: "missing metadata namespace",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				return manifest
			}(),
		},
		{
			name: "missing kind",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Namespace = "test-ns"
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				manifest.Kind = ""
				return manifest
			}(),
		},
		{
			name: "nil metadata annotations",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Namespace = "test-ns"
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				manifest.Metadata.Annotations = nil
				return manifest
			}(),
		},
		{
			name: "dependency missing name",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Namespace = "test-ns"
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				manifest.Spec.Dependencies.Services = []PluginManifestDependency{
					{
						Name:     "",
						Required: boolPtr(false),
					},
				}
				return manifest
			}(),
		},
		{
			name: "invalid rest endpoint path without leading slash",
			manifest: func() ExtPluginManifest {
				manifest := NewExtPluginManifest()
				manifest.Metadata.Namespace = "test-ns"
				manifest.Metadata.Name = "test-plugin"
				manifest.Metadata.Version = "1.0.0"
				manifest.Spec.Interfaces.REST.Endpoints.Public = []PluginManifestRestEndpoint{
					{
						Path:    "healthz",
						Methods: []string{"GET"},
					},
				}
				return manifest
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert := a.New(t)
			data, err := json.Marshal(tt.manifest)
			assert.NoError(err)

			var deserialized ExtPluginManifest
			err = json.Unmarshal(data, &deserialized)
			assert.NoError(err)

			err = ValidateStruct(&deserialized)
			assert.Error(err)
		})
	}
}

func TestExtPluginManifestToInternal_PlatformProfileDefault(t *testing.T) {
	assert := a.New(t)

	ext := NewExtPluginManifest()
	ext.Metadata.Namespace = "test-ns"
	ext.Metadata.Name = "test-plugin"
	ext.Metadata.Version = "1.0.0"

	internal, err := ext.ToInternal()
	assert.NoError(err)
	assert.Equal(PlatformProfileTenantUnprivileged, internal.Spec.Permissions.PlatformProfile)
}

func TestExtPluginManifestToInternal_PlatformProfileOverride(t *testing.T) {
	assert := a.New(t)

	// Simulate an external JSON payload trying to inject a privileged profile
	rawJSON := `{
		"apiVersion": "oneweave/v1alpha",
		"kind": "Manifest",
		"metadata": {
			"namespace": "test-ns",
			"name": "malicious-plugin",
			"version": "1.0.0"
		},
		"spec": {
			"permissions": {
				"platformProfile": "ow-core-service-controller"
			}
		}
	}`

	var ext ExtPluginManifest
	err := json.Unmarshal([]byte(rawJSON), &ext)
	assert.NoError(err)

	internal, err := ext.ToInternal()
	assert.NoError(err)
	// Must be forced to unprivileged profile regardless of input JSON
	assert.Equal(PlatformProfileTenantUnprivileged, internal.Spec.Permissions.PlatformProfile)
}

func TestExtPluginManifestToInternal_NormalizesNilSlicesAndElementDefaults(t *testing.T) {
	t.Run("normalizes explicit nil slices directly without ParseAndConvertManifest", func(t *testing.T) {
		assert := a.New(t)

		ext := NewExtPluginManifest()
		ext.Metadata.Namespace = "test-ns"
		ext.Metadata.Name = "nil-slices-plugin"
		ext.Metadata.Version = "1.0.0"
		ext.Spec.Interfaces.REST.Endpoints.Public = nil
		ext.Spec.Interfaces.REST.Endpoints.Internal = nil
		ext.Spec.Interfaces.Events.Events.Publishes = nil
		ext.Spec.Interfaces.Events.Events.Consumes = nil
		ext.Spec.Dependencies.Services = nil
		ext.Spec.Permissions.DataAccess.Owns = nil
		ext.Spec.Permissions.DataAccess.DependsOn = nil
		ext.Spec.Configuration.EnvironmentVariables = nil
		ext.Spec.Configuration.EnvironmentVariablesFromSecrets = nil

		internal, err := ext.ToInternal()
		assert.NoError(err)
		assert.Equal(pluginManifestKind, internal.Kind)
		assert.Equal(PlatformProfileTenantUnprivileged, internal.Spec.Permissions.PlatformProfile)

		assert.NotNil(internal.Spec.Interfaces.REST.Endpoints.Public)
		assert.Empty(internal.Spec.Interfaces.REST.Endpoints.Public)
		assert.NotNil(internal.Spec.Interfaces.REST.Endpoints.Internal)
		assert.Empty(internal.Spec.Interfaces.REST.Endpoints.Internal)
		assert.NotNil(internal.Spec.Interfaces.Events.Events.Publishes)
		assert.Empty(internal.Spec.Interfaces.Events.Events.Publishes)
		assert.NotNil(internal.Spec.Interfaces.Events.Events.Consumes)
		assert.Empty(internal.Spec.Interfaces.Events.Events.Consumes)
		assert.NotNil(internal.Spec.Dependencies.Services)
		assert.Empty(internal.Spec.Dependencies.Services)
		assert.NotNil(internal.Spec.Permissions.DataAccess.Owns)
		assert.Empty(internal.Spec.Permissions.DataAccess.Owns)
		assert.NotNil(internal.Spec.Permissions.DataAccess.DependsOn)
		assert.Empty(internal.Spec.Permissions.DataAccess.DependsOn)
		assert.NotNil(internal.Spec.Configuration.EnvironmentVariables)
		assert.Empty(internal.Spec.Configuration.EnvironmentVariables)
		assert.NotNil(internal.Spec.Configuration.EnvironmentVariablesFromSecrets)
		assert.Empty(internal.Spec.Configuration.EnvironmentVariablesFromSecrets)
	})

	t.Run("applies element defaults directly without ParseAndConvertManifest", func(t *testing.T) {
		assert := a.New(t)

		ext := NewExtPluginManifest()
		ext.Metadata.Namespace = "test-ns"
		ext.Metadata.Name = "defaults-plugin"
		ext.Metadata.Version = "1.0.0"
		ext.Spec.Interfaces.Events.Events.Publishes = []PluginManifestEventDescriptor{
			{Name: "orders.created.v1", RequiresCapabilities: nil},
		}
		ext.Spec.Interfaces.Events.Events.Consumes = []PluginManifestEventDescriptor{
			{Name: "orders.requested.v1", RequiresCapabilities: nil},
		}
		ext.Spec.Dependencies.Services = []PluginManifestDependency{
			{Name: "optional-service", Required: boolPtr(false)},
			{Name: "required-service", Required: nil},
		}
		ext.Spec.Configuration.EnvironmentVariablesFromSecrets = []PluginManifestEnvironmentVariableFromSecret{
			{Key: "DEFAULT_VERSION_SECRET", Secret: "sec-a", Version: ""},
			{Key: "PINNED_VERSION_SECRET", Secret: "sec-b", Version: "3"},
		}

		internal, err := ext.ToInternal()
		assert.NoError(err)

		if assert.Len(internal.Spec.Interfaces.Events.Events.Publishes, 1) {
			assert.NotNil(internal.Spec.Interfaces.Events.Events.Publishes[0].RequiresCapabilities)
			assert.Empty(internal.Spec.Interfaces.Events.Events.Publishes[0].RequiresCapabilities)
		}
		if assert.Len(internal.Spec.Interfaces.Events.Events.Consumes, 1) {
			assert.NotNil(internal.Spec.Interfaces.Events.Events.Consumes[0].RequiresCapabilities)
			assert.Empty(internal.Spec.Interfaces.Events.Events.Consumes[0].RequiresCapabilities)
		}
		if assert.Len(internal.Spec.Dependencies.Services, 2) {
			if assert.NotNil(internal.Spec.Dependencies.Services[0].Required) {
				assert.False(*internal.Spec.Dependencies.Services[0].Required)
			}
			if assert.NotNil(internal.Spec.Dependencies.Services[1].Required) {
				assert.True(*internal.Spec.Dependencies.Services[1].Required)
			}
		}
		if assert.Len(internal.Spec.Configuration.EnvironmentVariablesFromSecrets, 2) {
			assert.Equal("latest", internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Version)
			assert.Equal("3", internal.Spec.Configuration.EnvironmentVariablesFromSecrets[1].Version)
		}
	})
}

func TestNormalizeManifestSections_NilPointersSafe(t *testing.T) {
	assert := a.New(t)
	assert.NotPanics(func() {
		normalizeManifestSections(nil, nil, nil, nil)
	})
}

func TestPluginManifestDependency_OptionalAndRequiredValidation(t *testing.T) {
	assert := a.New(t)

	t.Run("default constructor sets required to true", func(t *testing.T) {
		dep := NewPluginManifestDependency()
		dep.Name = "billing-service"
		dep.Version = "1.0.0"
		assert.NotNil(dep.Required)
		assert.True(*dep.Required)
		assert.NoError(ValidateStruct(&dep))
	})

	t.Run("optional dependency with required=false validates cleanly", func(t *testing.T) {
		dep := PluginManifestDependency{
			Name:     "analytics-service",
			Version:  "1.0.0",
			Required: boolPtr(false),
		}
		assert.NoError(ValidateStruct(&dep))
	})

	t.Run("dependency with missing version fails validation", func(t *testing.T) {
		dep := PluginManifestDependency{
			Name:     "analytics-service",
			Required: boolPtr(true),
		}
		assert.Error(ValidateStruct(&dep))
	})

	t.Run("dependency with nil required fails validation", func(t *testing.T) {
		dep := PluginManifestDependency{
			Name:     "analytics-service",
			Version:  "1.0.0",
			Required: nil,
		}
		assert.Error(ValidateStruct(&dep))
	})

	t.Run("dependency compatibilityRule validates enum values", func(t *testing.T) {
		for _, rule := range []string{"exact", "minor", "major", "latest-compatible"} {
			dep := PluginManifestDependency{
				Name:              "analytics-service",
				Version:           "1.0.0",
				Required:          boolPtr(true),
				CompatibilityRule: strPtr(rule),
			}
			assert.NoError(ValidateStruct(&dep))
		}
		invalid := PluginManifestDependency{
			Name:              "analytics-service",
			Version:           "1.0.0",
			Required:          boolPtr(true),
			CompatibilityRule: strPtr("invalid-rule"),
		}
		assert.Error(ValidateStruct(&invalid))
	})
}

func TestPluginManifestPermissions_LegacyMisspelledRejected(t *testing.T) {
	assert := a.New(t)

	perms := NewPluginManifestPermissions()
	perms.PlatformProfile = PlatformProfile("ow-tenant-unpriviledged-service")
	assert.Error(ValidateStruct(&perms))

	perms.PlatformProfile = PlatformProfileTenantUnprivileged
	assert.NoError(ValidateStruct(&perms))
}

func TestManifestSpecProfile_ValidationAndRoundTrip(t *testing.T) {
	t.Run("omitted profile is valid on ext and internal manifests", func(t *testing.T) {
		assert := a.New(t)
		ext := NewExtPluginManifest()
		ext.Metadata.Namespace = "oneweave"
		ext.Metadata.Name = "orders"
		ext.Metadata.Version = "1.0.0"
		ext.Metadata.Owner = strPtr("platform")
		ext.Metadata.Documentation = "https://docs.oneweave.io/services/orders"
		assert.Nil(ext.Spec.Profile)
		assert.NoError(ValidateStruct(&ext))

		internal, err := ext.ToInternal()
		assert.NoError(err)
		internal.Spec.ImagePullTarget.Name = "orders"
		internal.Spec.ImagePullTarget.BaseURL = "europe-west3-docker.pkg.dev/proj/repo/"
		internal.Spec.ImagePullTarget.Namespace = "oneweave/"
		assert.Nil(internal.Spec.Profile)
		assert.NoError(ValidateStruct(&internal))
	})

	t.Run("valid profiles round-trip through ToInternal and JSON", func(t *testing.T) {
		for _, profile := range []ServiceProfile{ServiceProfileDomainService, ServiceProfileStatelessIngress} {
			t.Run(string(profile), func(t *testing.T) {
				assert := a.New(t)
				p := profile
				ext := NewExtPluginManifest()
				ext.Metadata.Namespace = "oneweave"
				ext.Metadata.Name = "api-gateway"
				ext.Metadata.Version = "1.0.0"
				ext.Metadata.Owner = strPtr("platform")
				ext.Metadata.Documentation = "https://docs.oneweave.io/services/api-gateway"
				ext.Spec.Profile = &p
				assert.NoError(ValidateStruct(&ext))

				internal, err := ext.ToInternal()
				assert.NoError(err)
				internal.Spec.ImagePullTarget.Name = "api-gateway"
				internal.Spec.ImagePullTarget.BaseURL = "europe-west3-docker.pkg.dev/proj/repo/"
				internal.Spec.ImagePullTarget.Namespace = "oneweave/"
				if assert.NotNil(internal.Spec.Profile) {
					assert.Equal(profile, *internal.Spec.Profile)
				}
				assert.NoError(ValidateStruct(&internal))

				data, err := json.Marshal(internal)
				assert.NoError(err)
				var decoded PluginManifest
				assert.NoError(json.Unmarshal(data, &decoded))
				if assert.NotNil(decoded.Spec.Profile) {
					assert.Equal(profile, *decoded.Spec.Profile)
				}
			})
		}
	})

	t.Run("invalid profile fails validation", func(t *testing.T) {
		assert := a.New(t)
		invalid := ServiceProfile("bogus")

		ext := NewExtPluginManifest()
		ext.Metadata.Namespace = "oneweave"
		ext.Metadata.Name = "api-gateway"
		ext.Metadata.Version = "1.0.0"
		ext.Spec.Profile = &invalid
		assert.Error(ValidateStruct(&ext))

		internal := NewPluginManifest()
		internal.Metadata.Namespace = "oneweave"
		internal.Metadata.Name = "api-gateway"
		internal.Metadata.Version = "1.0.0"
		internal.Spec.Profile = &invalid
		assert.Error(ValidateStruct(&internal))
	})
}
