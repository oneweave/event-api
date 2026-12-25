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
	assert.NotNil(internal.Spec.Interfaces.REST.Endpoints.Public)
	assert.Len(internal.Spec.Interfaces.REST.Endpoints.Public, 0)
	assert.NotNil(internal.Spec.Interfaces.REST.Endpoints.Internal)
	assert.Len(internal.Spec.Interfaces.REST.Endpoints.Internal, 0)
	assert.NotNil(internal.Spec.Interfaces.Events.Events.Publishes)
	assert.Len(internal.Spec.Interfaces.Events.Events.Publishes, 0)
	assert.NotNil(internal.Spec.Interfaces.Events.Events.Consumes)
	assert.Len(internal.Spec.Interfaces.Events.Events.Consumes, 0)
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
	req.Len(internal.Spec.Interfaces.REST.Endpoints.Public, 1)
	assert.Equal("/healthz", internal.Spec.Interfaces.REST.Endpoints.Public[0].Path)
	assert.Equal([]string{"GET"}, internal.Spec.Interfaces.REST.Endpoints.Public[0].Methods)
	req.NotNil(internal.Spec.Interfaces.REST.Endpoints.Public[0].AllowAnonymous)
	assert.True(*internal.Spec.Interfaces.REST.Endpoints.Public[0].AllowAnonymous)

	req.Len(internal.Spec.Interfaces.REST.Endpoints.Internal, 1)
	assert.Equal("/internal/status", internal.Spec.Interfaces.REST.Endpoints.Internal[0].Path)
	assert.Equal([]string{"GET"}, internal.Spec.Interfaces.REST.Endpoints.Internal[0].Methods)

	req.Len(internal.Spec.Interfaces.Events.Events.Publishes, 1)
	assert.Equal("artifact.release.published.v1", internal.Spec.Interfaces.Events.Events.Publishes[0].Name)
	assert.Equal([]string{"oneweave.core.write"}, internal.Spec.Interfaces.Events.Events.Publishes[0].RequiresCapabilities)
	req.NotNil(internal.Spec.Interfaces.Events.Events.Publishes[0].Required)
	assert.True(*internal.Spec.Interfaces.Events.Events.Publishes[0].Required)

	req.Len(internal.Spec.Interfaces.Events.Events.Consumes, 1)
	assert.Equal("artifact.release.requested.v1", internal.Spec.Interfaces.Events.Events.Consumes[0].Name)
	assert.Equal([]string{"oneweave.core.read"}, internal.Spec.Interfaces.Events.Events.Consumes[0].RequiresCapabilities)
	req.NotNil(internal.Spec.Interfaces.Events.Events.Consumes[0].Required)
	assert.True(*internal.Spec.Interfaces.Events.Events.Consumes[0].Required)

	req.Len(internal.Spec.Dependencies.Services, 1)
	assert.Equal("api-gateway", internal.Spec.Dependencies.Services[0].Name)
	assert.Equal("1.0.0", internal.Spec.Dependencies.Services[0].Version)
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
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services:
      - name: telemetry-service
        version: "1.2"
        required: false
      - name: auth-service
        version: v1
        required: true
      - name: billing-service
        version: latest-compatible
        required: true
  configuration:
    environmentVariablesFromSecrets:
      - key: API_TOKEN
        secret: orders-api-token
`)

	internal, err := ParseAndConvertManifest(yamlData, testImagePullTarget())
	require.NoError(t, err)

	require.Len(t, internal.Spec.Dependencies.Services, 3)
	if assert.NotNil(internal.Spec.Dependencies.Services[0].Required) {
		assert.False(*internal.Spec.Dependencies.Services[0].Required)
	}
	assert.Equal("1.2", internal.Spec.Dependencies.Services[0].Version)
	if assert.NotNil(internal.Spec.Dependencies.Services[1].Required) {
		assert.True(*internal.Spec.Dependencies.Services[1].Required)
	}
	assert.Equal("v1", internal.Spec.Dependencies.Services[1].Version)
	if assert.NotNil(internal.Spec.Dependencies.Services[2].Required) {
		assert.True(*internal.Spec.Dependencies.Services[2].Required)
	}
	assert.Equal("latest-compatible", internal.Spec.Dependencies.Services[2].Version)

	require.Len(t, internal.Spec.Configuration.EnvironmentVariablesFromSecrets, 1)
	assert.Equal("latest", internal.Spec.Configuration.EnvironmentVariablesFromSecrets[0].Version)
}

func TestParseAndNormalizeManifest_OmittedOptionalSlicesNormalized(t *testing.T) {
	assert := a.New(t)

	yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: omitted-lists-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/omitted-lists-service
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
  permissions:
    dataAccess: {}
  configuration: {}
`)

	internal, err := ParseAndConvertManifest(yamlData, testImagePullTarget())
	require.NoError(t, err)

	assert.NotNil(internal.Spec.Interfaces.REST.Endpoints.Public)
	assert.NotNil(internal.Spec.Interfaces.REST.Endpoints.Internal)
	assert.NotNil(internal.Spec.Interfaces.Events.Events.Publishes)
	assert.NotNil(internal.Spec.Interfaces.Events.Events.Consumes)
	assert.NotNil(internal.Spec.Dependencies.Services)
	assert.NotNil(internal.Spec.Permissions.DataAccess.Owns)
	assert.NotNil(internal.Spec.Permissions.DataAccess.DependsOn)
	assert.NotNil(internal.Spec.Configuration.EnvironmentVariables)
	assert.NotNil(internal.Spec.Configuration.EnvironmentVariablesFromSecrets)
}

func TestParseAndConvertManifest_VendorExtensionsAndAnnotations(t *testing.T) {
	yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: billing
  name: invoice-service
  version: 1.2.0
  owner: billing-team
  documentation: https://docs.oneweave.io/services/invoice-service/1.2.0
  annotations:
    oneweave.io/bounded-context: billing
    x-preserved-annotation: keep-me
  x-cost-center: platform-billing
spec:
  x-spec-ext:
    nested: true
  interfaces:
    rest:
      spec: ./openapi.yaml
      x-rest-ext: true
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services:
      - name: payment-gateway
        version: "1.2"
        required: true
        x-dep-ext: enabled
x-extension-demo:
  tier: gold
`)

	internal, err := ParseAndConvertManifest(yamlData, testImagePullTarget())
	require.NoError(t, err)
	a.Equal(t, "invoice-service", internal.Metadata.Name)
	a.Equal(t, "billing", internal.Metadata.Annotations["oneweave.io/bounded-context"])
	a.Equal(t, "keep-me", internal.Metadata.Annotations["x-preserved-annotation"])
	require.Len(t, internal.Spec.Dependencies.Services, 1)
	a.Equal(t, "1.2", internal.Spec.Dependencies.Services[0].Version)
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
	require.Error(t, err)

	// 2. Missing required metadata namespace
	missingNamespace := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
`)
	_, err = ParseAndConvertManifest(missingNamespace, pullTarget)
	require.Error(t, err)
	assert.Contains(strings.ToLower(err.Error()), "namespace")

	// 3. Invalid replica settings (MinReplicas > MaxReplicas)
	invalidReplicas := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
  configuration:
    replicas:
      minReplicas: 5
      maxReplicas: 3
`)
	_, err = ParseAndConvertManifest(invalidReplicas, pullTarget)
	require.Error(t, err)
	assert.Contains(err.Error(), "MaxReplicas")
	assert.Contains(err.Error(), "gtefield")

	// 4. Invalid annotations (not a map of strings, e.g. integer value)
	invalidAnnotations := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
  annotations:
    env: 123
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
`)
	_, err = ParseAndConvertManifest(invalidAnnotations, pullTarget)
	require.Error(t, err)
	assert.Contains(err.Error(), "/metadata/annotations/env")

	// 5. Unknown field rejected
	unknownField := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
  unexpectedKey: true
`)
	_, err = ParseAndConvertManifest(unknownField, pullTarget)
	require.Error(t, err)
	assert.Contains(err.Error(), "unexpectedKey")

	// 6. External manifest specifying imagePullTarget rejected
	withImagePullTarget := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  imagePullTarget:
    name: hacked
    kind: oci-registry
    protocol: oci
    baseUrl: gcr.io/
    namespace: evil/
    tags:
      - latest
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
`)
	_, err = ParseAndConvertManifest(withImagePullTarget, pullTarget)
	require.Error(t, err)
	assert.Contains(err.Error(), "service-manifest.schema.json")

	// 7. External manifest specifying kind: InternalManifest rejected
	internalKind := []byte(`
apiVersion: oneweave/v1alpha
kind: InternalManifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
`)
	_, err = ParseAndConvertManifest(internalKind, pullTarget)
	require.Error(t, err)
	assert.Contains(err.Error(), "ExtPluginManifest.Kind")
	assert.Contains(err.Error(), "eq")

	// 8. External manifest specifying privileged platformProfile rejected
	privilegedProfile := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
  permissions:
    dataAccess: {}
    platformProfile: ow-core-service-controller
`)
	_, err = ParseAndConvertManifest(privilegedProfile, pullTarget)
	require.Error(t, err)
	assert.Contains(err.Error(), "privileged platformProfile")

	// 8b. External manifest specifying legacy misspelled platformProfile rejected
	legacyMisspelledProfile := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
  permissions:
    dataAccess: {}
    platformProfile: ow-tenant-unpriviledged-service
`)
	_, err = ParseAndConvertManifest(legacyMisspelledProfile, pullTarget)
	require.Error(t, err)
	assert.Contains(err.Error(), "/spec/permissions/platformProfile")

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
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
`)
	_, err = ParseAndConvertManifest(validYAML, ReleaseImagePullTarget{})
	require.Error(t, err)
	assert.Contains(err.Error(), "internal manifest")
}

func TestParseAndConvertManifest_OptionalInterfacesAndDependencies(t *testing.T) {
	pullTarget := testImagePullTarget()
	cases := []struct {
		name string
		spec string
	}{
		{
			name: "omits both interfaces and dependencies",
			spec: "spec: {}",
		},
		{
			name: "empty interfaces block omits rest, events, and dependencies",
			spec: `spec:
  interfaces: {}`,
		},
		{
			name: "interfaces with only rest omits events and dependencies",
			spec: `spec:
  interfaces:
    rest:
      spec: ./openapi.yaml`,
		},
		{
			name: "interfaces with only events omits rest and dependencies",
			spec: `spec:
  interfaces:
    events:
      spec: ./asyncapi.yaml`,
		},
		{
			name: "empty dependencies block omits interfaces and services",
			spec: `spec:
  dependencies: {}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert := a.New(t)
			yamlData := []byte(fmt.Sprintf(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: example
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
%s
`, tc.spec))

			internal, err := ParseAndConvertManifest(yamlData, pullTarget)
			require.NoError(t, err)
			assert.NoError(ValidateStruct(&internal))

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
		})
	}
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
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services:
      - name: optional-service
        version: 1.0.0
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
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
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
  owner: platform-team
  documentation: https://docs.oneweave.io/services/test
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
`)
		_, err := ParseAndConvertManifest(injectedYAML, pullTarget)
		require.Error(t, err)
		a.Contains(t, err.Error(), "/metadata/name")
	})

	t.Run("rejects invalid metadata namespace and name values", func(t *testing.T) {
		invalidCases := []struct {
			value                    string
			expectedNameSubstrs      []string
			expectedNamespaceSubstrs []string
		}{
			{
				value:                    "projects/other-project/locations/us-central1/services/canary-core-svc",
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
			{
				value:                    "../traversal",
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
			{
				value:                    "UpperCase",
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
			{
				value:                    "-leading-hyphen",
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
			{
				value:                    "trailing-hyphen-",
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
			{
				value:                    "has.dot",
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
			{
				value:                    "has space",
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
			{
				value:                    strings.Repeat("a", 64),
				expectedNameSubstrs:      []string{"service-manifest.schema.json", "/metadata/name"},
				expectedNamespaceSubstrs: []string{"service-manifest.schema.json", "/metadata/namespace"},
			},
		}

		for _, tc := range invalidCases {
			badNameYAML := []byte(fmt.Sprintf(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: %q
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/test
spec: {}
`, tc.value))
			_, err := ParseAndConvertManifest(badNameYAML, pullTarget)
			require.Error(t, err, "expected validation error for metadata.name=%q", tc.value)
			for _, substr := range tc.expectedNameSubstrs {
				a.Contains(t, err.Error(), substr, "unexpected error for metadata.name=%q", tc.value)
			}

			badNamespaceYAML := []byte(fmt.Sprintf(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: %q
  name: valid-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/test
spec: {}
`, tc.value))
			_, err = ParseAndConvertManifest(badNamespaceYAML, pullTarget)
			require.Error(t, err, "expected validation error for metadata.namespace=%q", tc.value)
			for _, substr := range tc.expectedNamespaceSubstrs {
				a.Contains(t, err.Error(), substr, "unexpected error for metadata.namespace=%q", tc.value)
			}
		}
	})
}

func TestParseAndConvertManifest_ContractRefs(t *testing.T) {
	pullTarget := testImagePullTarget()

	t.Run("preserves non-empty rest.spec and events.spec", func(t *testing.T) {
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
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services: []
`)
		internal, err := ParseAndConvertManifest(yamlData, pullTarget)
		require.NoError(t, err)
		require.NotNil(t, internal.Spec.Interfaces.REST.Spec)
		a.Equal(t, "./openapi.yaml", *internal.Spec.Interfaces.REST.Spec)
		require.NotNil(t, internal.Spec.Interfaces.Events.Spec)
		a.Equal(t, "./asyncapi.yaml", *internal.Spec.Interfaces.Events.Spec)
	})

	t.Run("allows omitted and explicit null spec when inline endpoints or events are declared", func(t *testing.T) {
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
      spec: null
      endpoints:
        public:
          - path: /v1/items
            methods:
              - GET
    events:
      spec: null
      events:
        publishes:
          - name: tenant.item.created.v1
  dependencies:
    services: []
`)
		internal, err := ParseAndConvertManifest(yamlData, pullTarget)
		require.NoError(t, err)
		a.Nil(t, internal.Spec.Interfaces.REST.Spec)
		a.Nil(t, internal.Spec.Interfaces.Events.Spec)
		a.Len(t, internal.Spec.Interfaces.REST.Endpoints.Public, 1)
		a.Len(t, internal.Spec.Interfaces.Events.Events.Publishes, 1)

		omittedSpec := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: refs-omitted-spec-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/refs-omitted-spec-service
spec:
  interfaces:
    rest:
      endpoints:
        internal:
          - path: /internal/health
            methods:
              - GET
    events:
      events:
        consumes:
          - name: tenant.item.requested.v1
  dependencies:
    services: []
`)
		internalOmitted, err := ParseAndConvertManifest(omittedSpec, pullTarget)
		require.NoError(t, err)
		a.Nil(t, internalOmitted.Spec.Interfaces.REST.Spec)
		a.Nil(t, internalOmitted.Spec.Interfaces.Events.Spec)
		a.Len(t, internalOmitted.Spec.Interfaces.REST.Endpoints.Internal, 1)
		a.Len(t, internalOmitted.Spec.Interfaces.Events.Events.Consumes, 1)
	})

	t.Run("rejects omitted or null spec when inline endpoints or events are empty", func(t *testing.T) {
		cases := []struct {
			name string
			yaml string
		}{
			{
				name: "rest with null spec and empty endpoints",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: empty-rest-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/empty-rest-service
spec:
  interfaces:
    rest:
      spec: null
      endpoints:
        public: []
        internal: []
`,
			},
			{
				name: "rest with omitted spec and empty endpoints",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: empty-rest-omitted-spec
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/empty-rest-omitted-spec
spec:
  interfaces:
    rest:
      endpoints:
        public: []
        internal: []
`,
			},
			{
				name: "bare empty rest block",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: bare-empty-rest
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/bare-empty-rest
spec:
  interfaces:
    rest: {}
`,
			},
			{
				name: "events with null spec and empty declarations",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: empty-events-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/empty-events-service
spec:
  interfaces:
    events:
      spec: null
      events:
        publishes: []
        consumes: []
`,
			},
			{
				name: "events with omitted spec and empty declarations",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: empty-events-omitted-spec
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/empty-events-omitted-spec
spec:
  interfaces:
    events:
      events:
        publishes: []
        consumes: []
`,
			},
			{
				name: "bare empty events block",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: bare-empty-events
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/bare-empty-events
spec:
  interfaces:
    events: {}
`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := ParseAndConvertManifest([]byte(tc.yaml), pullTarget)
				require.Error(t, err)
			})
		}
	})

	t.Run("rejects empty string rest.spec and events.spec", func(t *testing.T) {
		emptyOpenAPI := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: refs-empty-rest
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/refs-empty-rest
spec:
  interfaces:
    rest:
      spec: ""
`)
		_, err := ParseAndConvertManifest(emptyOpenAPI, pullTarget)
		require.Error(t, err)
		a.Contains(t, err.Error(), "/spec/interfaces/rest/spec")
		a.Contains(t, err.Error(), "minLength")

		emptyAsyncAPI := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: refs-empty-events
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/refs-empty-events
spec:
  interfaces:
    events:
      spec: ""
`)
		_, err = ParseAndConvertManifest(emptyAsyncAPI, pullTarget)
		require.Error(t, err)
		a.Contains(t, err.Error(), "/spec/interfaces/events/spec")
		a.Contains(t, err.Error(), "minLength")
	})

	t.Run("rejects legacy openApiRef and asyncApiRef fields", func(t *testing.T) {
		legacyOpenAPI := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: legacy-rest-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/legacy-rest-service
spec:
  interfaces:
    rest:
      openApiRef: ./openapi.yaml
`)
		_, err := ParseAndConvertManifest(legacyOpenAPI, pullTarget)
		require.Error(t, err)
		a.Contains(t, err.Error(), "openApiRef")

		legacyAsyncAPI := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: legacy-events-service
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/legacy-events-service
spec:
  interfaces:
    events:
      asyncApiRef: ./asyncapi.yaml
`)
		_, err = ParseAndConvertManifest(legacyAsyncAPI, pullTarget)
		require.Error(t, err)
		a.Contains(t, err.Error(), "asyncApiRef")
	})

	t.Run("rejects legacy flat rest endpoints and event declarations", func(t *testing.T) {
		cases := []struct {
			name        string
			wantField   string
			yamlContent string
		}{
			{
				name:      "flat rest.public",
				wantField: "public",
				yamlContent: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: legacy-flat-rest-public
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/legacy-flat-rest-public
spec:
  interfaces:
    rest:
      public:
        - path: /v1/items
          methods:
            - GET
`,
			},
			{
				name:      "flat rest.internal",
				wantField: "internal",
				yamlContent: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: legacy-flat-rest-internal
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/legacy-flat-rest-internal
spec:
  interfaces:
    rest:
      internal:
        - path: /internal/status
          methods:
            - GET
`,
			},
			{
				name:      "flat events.publishes",
				wantField: "publishes",
				yamlContent: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: legacy-flat-events-publishes
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/legacy-flat-events-publishes
spec:
  interfaces:
    events:
      publishes:
        - name: tenant.item.created.v1
`,
			},
			{
				name:      "flat events.consumes",
				wantField: "consumes",
				yamlContent: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: tenant-a
  name: legacy-flat-events-consumes
  version: "1.0.0"
  owner: platform-team
  documentation: https://docs.oneweave.io/services/legacy-flat-events-consumes
spec:
  interfaces:
    events:
      consumes:
        - name: tenant.item.requested.v1
`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := ParseAndConvertManifest([]byte(tc.yamlContent), pullTarget)
				require.Error(t, err)
				a.Contains(t, err.Error(), tc.wantField)
			})
		}
	})
}
