package lib

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testImagePullTarget() ReleaseImagePullTarget {
	target := NewReleaseSourceImagePullTarget()
	target.Name = "example-service"
	target.BaseURL = "europe-west3-docker.pkg.dev/"
	target.Namespace = "oneweave/functions/"
	target.Tags = []string{"v1"}
	return target
}

func TestParseAndNormalizeManifest_WeaveMin(t *testing.T) {
	assert := a.New(t)

	// Read the minimal example config
	path := filepath.Join("..", "examples", "weave-min.yaml")
	data, err := os.ReadFile(path)
	assert.NoError(err, "should read weave-min.yaml successfully")

	// Print raw data
	t.Logf("Raw YAML: %s", string(data))

	// Parse and normalize
	pullTarget := testImagePullTarget()
	internal, err := ParseAndConvertManifest(data, pullTarget)
	assert.NoError(err, "should parse and validate weave-min.yaml successfully")

	// Verify resulting internal manifest passes strict internal validation
	assert.NoError(ValidateStruct(&internal), "converted weave-min.yaml must pass ValidateStruct")

	// Verify Kind and APIVersion
	assert.Equal("InternalManifest", internal.Kind)
	assert.Equal("oneweave/v1alpha", internal.APIVersion)

	// Verify Metadata fields
	assert.Equal("example", internal.Metadata.Namespace)
	assert.Equal("example-service", internal.Metadata.Name)
	assert.Equal("1.0.0", internal.Metadata.Version)

	// Verify injected ImagePullTarget and forced unprivileged profile
	assert.Equal(pullTarget, internal.Spec.ImagePullTarget)
	assert.Equal(PlatformProfileTenantUnprivileged, internal.Spec.Permissions.PlatformProfile)

	// Verify that arrays/slices are non-nil (normalized to empty arrays instead of nil)
	assert.NotNil(internal.Spec.Interfaces.REST.Public)
	assert.Len(internal.Spec.Interfaces.REST.Public, 0)
	assert.NotNil(internal.Spec.Interfaces.REST.Internal)
	assert.Len(internal.Spec.Interfaces.REST.Internal, 0)
	assert.NotNil(internal.Spec.Interfaces.Events.Publishes)
	assert.Len(internal.Spec.Interfaces.Events.Publishes, 0)
	assert.NotNil(internal.Spec.Interfaces.Events.Consumes)
	assert.Len(internal.Spec.Interfaces.Events.Consumes, 0)
	assert.NotNil(internal.Spec.Dependencies.Services)
	assert.Len(internal.Spec.Dependencies.Services, 0)
	assert.NotNil(internal.Spec.Permissions.DataAccess.Owns)
	assert.Len(internal.Spec.Permissions.DataAccess.Owns, 0)
	assert.NotNil(internal.Spec.Permissions.DataAccess.DependsOn)
	assert.Len(internal.Spec.Permissions.DataAccess.DependsOn, 0)
	assert.NotNil(internal.Spec.Configuration.EnvironmentVariables)
	assert.Len(internal.Spec.Configuration.EnvironmentVariables, 0)
	assert.NotNil(internal.Spec.Configuration.EnvironmentVariablesFromSecrets)
	assert.Len(internal.Spec.Configuration.EnvironmentVariablesFromSecrets, 0)

	// Verify that defaults are populated
	assert.Equal(0, internal.Spec.Configuration.Replicas.MinReplicas)
	assert.Equal(5, internal.Spec.Configuration.Replicas.MaxReplicas)
	assert.Equal("1", internal.Spec.Configuration.Resources.CPU)
	assert.Equal("512Mi", internal.Spec.Configuration.Resources.Memory)
	assert.Equal("/live", internal.Spec.Configuration.Health.Liveness)
	assert.Equal("/ready", internal.Spec.Configuration.Health.Readiness)
	assert.Equal("/startup", internal.Spec.Configuration.Health.Startup)
}

func TestParseAndNormalizeManifest_WeaveInternal(t *testing.T) {
	assert := a.New(t)
	req := require.New(t)

	// Read the fully configured example
	path := filepath.Join("..", "examples", "weave-max.yaml")
	data, err := os.ReadFile(path)
	req.NoError(err, "should read weave-max.yaml successfully")

	// Parse and normalize
	pullTarget := testImagePullTarget()
	internal, err := ParseAndConvertManifest(data, pullTarget)
	req.NoError(err, "should parse and validate weave-max.yaml successfully")
	assert.NoError(ValidateStruct(&internal), "converted weave-max.yaml must pass ValidateStruct")

	// Verify Kind and APIVersion
	assert.Equal("InternalManifest", internal.Kind)
	assert.Equal("oneweave/v1alpha", internal.APIVersion)

	// Verify Metadata fields are populated correctly
	assert.Equal("example", internal.Metadata.Namespace)
	assert.Equal("example-service", internal.Metadata.Name)
	assert.Equal("1.0.0", internal.Metadata.Version)
	req.NotNil(internal.Metadata.Description)
	assert.Equal("Example plugin manifest with optional fields populated", *internal.Metadata.Description)
	req.NotNil(internal.Metadata.Owner)
	assert.Equal("platform-team", *internal.Metadata.Owner)
	assert.Equal("dev", internal.Metadata.Annotations["env"])
	assert.Equal("core", internal.Metadata.Annotations["team"])

	// Verify interfaces and dependencies are parsed
	req.Len(internal.Spec.Interfaces.REST.Public, 1)
	assert.Equal("/healthz", internal.Spec.Interfaces.REST.Public[0].Path)
	assert.Equal([]string{"GET"}, internal.Spec.Interfaces.REST.Public[0].Methods)
	req.NotNil(internal.Spec.Interfaces.REST.Public[0].AllowAnonymous)
	assert.True(*internal.Spec.Interfaces.REST.Public[0].AllowAnonymous)

	req.Len(internal.Spec.Interfaces.REST.Internal, 1)
	assert.Equal("/internal/status", internal.Spec.Interfaces.REST.Internal[0].Path)
	assert.Equal([]string{"GET"}, internal.Spec.Interfaces.REST.Internal[0].Methods)

	req.Len(internal.Spec.Interfaces.Events.Publishes, 1)
	assert.Equal("artifact.release.published.v1", internal.Spec.Interfaces.Events.Publishes[0].Name)
	assert.Equal([]string{"oneweave.core.write"}, internal.Spec.Interfaces.Events.Publishes[0].RequiresCapabilities)
	req.NotNil(internal.Spec.Interfaces.Events.Publishes[0].Required)
	assert.True(*internal.Spec.Interfaces.Events.Publishes[0].Required)

	req.Len(internal.Spec.Interfaces.Events.Consumes, 1)
	assert.Equal("artifact.release.requested.v1", internal.Spec.Interfaces.Events.Consumes[0].Name)
	assert.Equal([]string{"oneweave.core.read"}, internal.Spec.Interfaces.Events.Consumes[0].RequiresCapabilities)
	req.NotNil(internal.Spec.Interfaces.Events.Consumes[0].Required)
	assert.True(*internal.Spec.Interfaces.Events.Consumes[0].Required)

	req.Len(internal.Spec.Dependencies.Services, 1)
	assert.Equal("api-gateway", internal.Spec.Dependencies.Services[0].Name)
	req.NotNil(internal.Spec.Dependencies.Services[0].Version)
	assert.Equal("1.0.0", *internal.Spec.Dependencies.Services[0].Version)
	if assert.NotNil(internal.Spec.Dependencies.Services[0].Required) {
		assert.True(*internal.Spec.Dependencies.Services[0].Required)
	}

	assert.Equal([]string{"releases"}, internal.Spec.Permissions.DataAccess.Owns)
	assert.Equal([]string{"artifacts"}, internal.Spec.Permissions.DataAccess.DependsOn)

	// Verify overridden defaults in configuration
	assert.Equal(1, internal.Spec.Configuration.Replicas.MinReplicas)
	assert.Equal(3, internal.Spec.Configuration.Replicas.MaxReplicas)
	assert.Equal("1", internal.Spec.Configuration.Resources.CPU)
	assert.Equal("512Mi", internal.Spec.Configuration.Resources.Memory)

	req.Len(internal.Spec.Configuration.EnvironmentVariables, 1)
	assert.Equal("LOG_LEVEL", internal.Spec.Configuration.EnvironmentVariables[0].Key)
	req.NotNil(internal.Spec.Configuration.EnvironmentVariables[0].Value)
	assert.Equal("info", *internal.Spec.Configuration.EnvironmentVariables[0].Value)

	req.Len(internal.Spec.Configuration.EnvironmentVariablesFromSecrets, 1)
	assert.Equal("DB_PASSWORD", internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Key)
	assert.Equal("db-password-secret", internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Secret)
	assert.Equal("latest", internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Version)
	req.NotNil(internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Description)
	assert.Equal("Database password secret reference", *internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Description)

	// Verify observability
	assert.Equal("stdout", internal.Spec.Observability.Logs)
	assert.Equal("/metrics", internal.Spec.Observability.Metrics)
	assert.Equal("otel", internal.Spec.Observability.Tracing)
	assert.Equal("x-correlation-id", internal.Spec.Observability.CorrelationIdHeader)
}

func TestParseAndNormalizeManifest_OptionalDependenciesAndDefaults(t *testing.T) {
	assert := a.New(t)

	yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: orders-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/orders-service
spec:
  dependencies:
    services:
      - name: telemetry-service
        version: 1.0.0
        required: false
      - name: auth-service
        version: latest-compatible
  configuration:
    environmentVariablesFromSecrets:
      - key: API_TOKEN
        secret: orders-api-token
`)

	internal, err := ParseAndConvertManifest(yamlData, testImagePullTarget())
	assert.NoError(err)

	assert.Len(internal.Spec.Dependencies.Services, 2)
	if assert.NotNil(internal.Spec.Dependencies.Services[0].Required) {
		assert.False(*internal.Spec.Dependencies.Services[0].Required)
	}
	if assert.NotNil(internal.Spec.Dependencies.Services[1].Required) {
		assert.True(*internal.Spec.Dependencies.Services[1].Required)
	}

	assert.Len(internal.Spec.Configuration.EnvironmentVariablesFromSecrets, 1)
	assert.Equal("latest", internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Version)
}

func TestParseAndNormalizeManifest_NullSlicesNormalized(t *testing.T) {
	assert := a.New(t)

	yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: null-lists-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/null-lists-service
spec:
  interfaces:
    rest:
      public: null
      internal: null
    events:
      publishes: null
      consumes: null
  dependencies:
    services: null
  permissions:
    dataAccess:
      owns: null
      dependsOn: null
  configuration:
    environmentVariables: null
    environmentVariablesFromSecrets: null
`)

	internal, err := ParseAndConvertManifest(yamlData, testImagePullTarget())
	assert.NoError(err)

	assert.NotNil(internal.Spec.Interfaces.REST.Public)
	assert.NotNil(internal.Spec.Interfaces.REST.Internal)
	assert.NotNil(internal.Spec.Interfaces.Events.Publishes)
	assert.NotNil(internal.Spec.Interfaces.Events.Consumes)
	assert.NotNil(internal.Spec.Dependencies.Services)
	assert.NotNil(internal.Spec.Permissions.DataAccess.Owns)
	assert.NotNil(internal.Spec.Permissions.DataAccess.DependsOn)
	assert.NotNil(internal.Spec.Configuration.EnvironmentVariables)
	assert.NotNil(internal.Spec.Configuration.EnvironmentVariablesFromSecrets)
}

func TestParseAndNormalizeManifest_InvalidYAML(t *testing.T) {
	assert := a.New(t)
	pullTarget := testImagePullTarget()

	// 1. Completely invalid YAML syntax
	invalidYAML := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: [invalid
`)
	_, err := ParseAndConvertManifest(invalidYAML, pullTarget)
	assert.Error(err)

	// 2. Missing required metadata namespace
	missingNamespace := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  name: example-service
  version: v1
spec: {}
`)
	_, err = ParseAndConvertManifest(missingNamespace, pullTarget)
	assert.Error(err)
	assert.Contains(err.Error(), "Namespace")

	// 3. Invalid replica settings (MinReplicas > MaxReplicas)
	invalidReplicas := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: v1
spec:
  configuration:
    replicas:
      minReplicas: 5
      maxReplicas: 3
`)
	_, err = ParseAndConvertManifest(invalidReplicas, pullTarget)
	assert.Error(err)

	// 4. Invalid annotations (not a map of strings, e.g. integer value)
	invalidAnnotations := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: v1
  annotations:
    env: 123
`)
	_, err = ParseAndConvertManifest(invalidAnnotations, pullTarget)
	assert.Error(err)

	// 5. Unknown field rejected
	unknownField := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: v1
spec:
  unexpectedKey: true
`)
	_, err = ParseAndConvertManifest(unknownField, pullTarget)
	assert.Error(err)
	assert.Contains(err.Error(), "unknown field")

	// 6. External manifest specifying imagePullTarget rejected
	withImagePullTarget := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: v1
spec:
  imagePullTarget:
    name: hacked
    baseUrl: gcr.io/
    namespace: evil/
    tags:
      - latest
`)
	_, err = ParseAndConvertManifest(withImagePullTarget, pullTarget)
	assert.Error(err)
	assert.Contains(err.Error(), "unknown field")

	// 7. External manifest specifying kind: InternalManifest rejected
	internalKind := []byte(`
apiVersion: oneweave/v1alpha
kind: InternalManifest
metadata:
  namespace: example
  name: example-service
  version: v1
spec: {}
`)
	_, err = ParseAndConvertManifest(internalKind, pullTarget)
	assert.Error(err)

	// 8. External manifest specifying privileged platformProfile rejected
	privilegedProfile := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: v1
spec:
  permissions:
    platformProfile: ow-core-service-controller
`)
	_, err = ParseAndConvertManifest(privilegedProfile, pullTarget)
	assert.Error(err)
	assert.Contains(err.Error(), "privileged platformProfile")

	// 8b. External manifest specifying legacy misspelled platformProfile rejected
	legacyMisspelledProfile := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: v1
spec:
  permissions:
    platformProfile: ow-tenant-unpriviledged-service
`)
	_, err = ParseAndConvertManifest(legacyMisspelledProfile, pullTarget)
	assert.Error(err)

	// 9. Invalid injected ImagePullTarget rejected by internal validation
	validYAML := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec: {}
`)
	_, err = ParseAndConvertManifest(validYAML, ReleaseImagePullTarget{})
	assert.Error(err)
	assert.Contains(err.Error(), "internal manifest")
}

func TestParseAndNormalizeManifest_OptionalDependencyRequiredFalse(t *testing.T) {
	assert := a.New(t)
	req := require.New(t)

	yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  dependencies:
    services:
      - name: optional-service
        required: false
`)
	internal, err := ParseAndConvertManifest(yamlData, testImagePullTarget())
	req.NoError(err)
	req.Len(internal.Spec.Dependencies.Services, 1)
	assert.Equal("optional-service", internal.Spec.Dependencies.Services[0].Name)
	req.NotNil(internal.Spec.Dependencies.Services[0].Required)
	assert.False(*internal.Spec.Dependencies.Services[0].Required)
}

func TestParseAndConvertManifest_DNS1123MetadataValidation(t *testing.T) {
	pullTarget := testImagePullTarget()

	t.Run("accepts valid RFC 1123 DNS labels in metadata", func(t *testing.T) {
		validCases := []struct {
			namespace string
			name      string
		}{
			{namespace: "a", name: "1"},
			{namespace: "tenant-a", name: "orders-service"},
			{namespace: strings.Repeat("n", 63), name: strings.Repeat("s", 63)},
		}

		for _, tc := range validCases {
			yamlData := []byte(fmt.Sprintf(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: %q
  name: %q
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/test
spec: {}
`, tc.namespace, tc.name))

			internal, err := ParseAndConvertManifest(yamlData, pullTarget)
			require.NoError(t, err, "expected valid metadata namespace=%q name=%q", tc.namespace, tc.name)
			a.Equal(t, tc.namespace, internal.Metadata.Namespace)
			a.Equal(t, tc.name, internal.Metadata.Name)
		}
	})

	t.Run("rejects injected GCP resource path in metadata.name", func(t *testing.T) {
		injectedYAML := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: projects/other-project/locations/us-central1/services/canary-core-svc
  version: "1.0.0"
spec: {}
`)
		_, err := ParseAndConvertManifest(injectedYAML, pullTarget)
		require.Error(t, err)
		a.Contains(t, err.Error(), "dns1123label")
	})

	t.Run("rejects invalid metadata namespace and name values", func(t *testing.T) {
		invalidValues := []string{
			"projects/other-project/locations/us-central1/services/canary-core-svc",
			"../traversal",
			"UpperCase",
			"-leading-hyphen",
			"trailing-hyphen-",
			"has.dot",
			"has space",
			strings.Repeat("a", 64),
		}

		for _, invalid := range invalidValues {
			badNameYAML := []byte(fmt.Sprintf(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: %q
  version: "1.0.0"
spec: {}
`, invalid))
			_, err := ParseAndConvertManifest(badNameYAML, pullTarget)
			a.Error(t, err, "expected validation error for metadata.name=%q", invalid)

			badNamespaceYAML := []byte(fmt.Sprintf(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: %q
  name: valid-service
  version: "1.0.0"
spec: {}
`, invalid))
			_, err = ParseAndConvertManifest(badNamespaceYAML, pullTarget)
			a.Error(t, err, "expected validation error for metadata.namespace=%q", invalid)
		}
	})
}

func TestParseAndConvertManifest_ContractRefs(t *testing.T) {
	pullTarget := testImagePullTarget()

	t.Run("preserves non-empty openApiRef and asyncApiRef", func(t *testing.T) {
		yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: refs-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/refs-service
spec:
  interfaces:
    rest:
      openApiRef: ./openapi.yaml
    events:
      asyncApiRef: ./asyncapi.yaml
`)
		internal, err := ParseAndConvertManifest(yamlData, pullTarget)
		require.NoError(t, err)
		require.NotNil(t, internal.Spec.Interfaces.REST.OpenAPIRef)
		a.Equal(t, "./openapi.yaml", *internal.Spec.Interfaces.REST.OpenAPIRef)
		require.NotNil(t, internal.Spec.Interfaces.Events.AsyncAPIRef)
		a.Equal(t, "./asyncapi.yaml", *internal.Spec.Interfaces.Events.AsyncAPIRef)
	})

	t.Run("allows omitted and explicit null contract refs", func(t *testing.T) {
		yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: refs-null-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/refs-null-service
spec:
  interfaces:
    rest:
      openApiRef: null
    events:
      asyncApiRef: null
`)
		internal, err := ParseAndConvertManifest(yamlData, pullTarget)
		require.NoError(t, err)
		a.Nil(t, internal.Spec.Interfaces.REST.OpenAPIRef)
		a.Nil(t, internal.Spec.Interfaces.Events.AsyncAPIRef)
	})

	t.Run("rejects empty string openApiRef and asyncApiRef", func(t *testing.T) {
		emptyOpenAPI := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: refs-empty-rest
  version: "1.0.0"
spec:
  interfaces:
    rest:
      openApiRef: ""
`)
		_, err := ParseAndConvertManifest(emptyOpenAPI, pullTarget)
		require.Error(t, err)

		emptyAsyncAPI := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: refs-empty-events
  version: "1.0.0"
spec:
  interfaces:
    events:
      asyncApiRef: ""
`)
		_, err = ParseAndConvertManifest(emptyAsyncAPI, pullTarget)
		require.Error(t, err)
	})
}
