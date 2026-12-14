package lib_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/broker"
	"github.com/oneweave/event-api/lib/build"
	"github.com/oneweave/event-api/lib/controller"
	"github.com/oneweave/event-api/lib/registry"
	"github.com/oneweave/event-api/lib/release"
	"github.com/oneweave/event-api/lib/tenant"
)

type asyncAPIDoc struct {
	Components struct {
		Messages map[string]asyncAPIMessage `yaml:"messages"`
		Schemas  map[string]*asyncAPISchema `yaml:"schemas"`
	} `yaml:"components"`
}

type asyncAPIMessage struct {
	Name    string `yaml:"name"`
	Title   string `yaml:"title"`
	Payload struct {
		Ref string `yaml:"$ref"`
	} `yaml:"payload"`
}

type asyncAPISchema struct {
	Ref        string                     `yaml:"$ref"`
	Type       string                     `yaml:"type"`
	Required   []string                   `yaml:"required"`
	Properties map[string]*asyncAPISchema `yaml:"properties"`
	Enum       []string                   `yaml:"enum"`
	Nullable   bool                       `yaml:"nullable"`
	Format     string                     `yaml:"format"`
	Pattern    string                     `yaml:"pattern"`
	Items      *asyncAPISchema            `yaml:"items"`
}

type goFieldInfo struct {
	structFieldName string
	jsonName        string
	omitempty       bool
	goType          reflect.Type
	validateTag     string
}

type schemaRegistration struct {
	schemaName        string
	goType            reflect.Type
	expectedEventType string // non-empty for CloudEvent wrapper structs
}

type schemaDivergence struct {
	MissingInGo           map[string]string
	ExtraInGo             map[string]string
	OptionalityExceptions map[string]string
}

// knownDivergences documents intentional or downstream-coupled Go-to-AsyncAPI
// differences so that any new, undocumented drift fails CI immediately.
var knownDivergences = map[string]schemaDivergence{
	"ReleaseSource": {
		MissingInGo: map[string]string{
			"sourceRevisionRef": "Go uses SourceRevisionRev (json:sourceRevisionRev); consumed by oneweave/core/services/artifact-builder/app/consumers/build_requested_v1.go:L73",
		},
		ExtraInGo: map[string]string{
			"sourceRevisionRev": "Legacy field name retained for oneweave/core compatibility (AsyncAPI defines sourceRevisionRef)",
		},
	},
	"ArtifactBuildBaseData": {
		MissingInGo: map[string]string{
			"releaseId":  "ArtifactBuildBaseData currently carries only buildId in Go; tracked for coordinated oneweave/core migration",
			"sourceInfo": "BuildSourceInfo is not yet modeled in lib/build; tracked for coordinated oneweave/core migration",
		},
	},
	"ArtifactBuildRequestedData": {
		MissingInGo: map[string]string{
			"buildId":    "ArtifactBuildRequestedData omits buildId in Go; tracked for coordinated oneweave/core migration",
			"releaseId":  "ArtifactBuildRequestedData omits releaseId in Go; tracked for coordinated oneweave/core migration",
			"sourceInfo": "ArtifactBuildRequestedData omits sourceInfo in Go; tracked for coordinated oneweave/core migration",
		},
	},
	"ArtifactBuildStartedData": {
		MissingInGo: map[string]string{
			"releaseId":  "Inherited from ArtifactBuildBaseData divergence",
			"sourceInfo": "Inherited from ArtifactBuildBaseData divergence",
		},
		ExtraInGo: map[string]string{
			"releaseSource": "Go ArtifactBuildStartedData carries releaseSource for artifact-builder consumers",
			"releaseTarget": "Go ArtifactBuildStartedData carries releaseTarget for artifact-builder consumers",
			"manifest":      "Go ArtifactBuildStartedData carries manifest for artifact-builder consumers",
		},
	},
	"ArtifactBuildSucceededData": {
		MissingInGo: map[string]string{
			"releaseId":        "Inherited from ArtifactBuildBaseData divergence",
			"sourceInfo":       "Inherited from ArtifactBuildBaseData divergence",
			"imagePullTargets": "Go ArtifactBuildSucceededData carries releaseSource/releaseTarget instead of imagePullTargets",
		},
		ExtraInGo: map[string]string{
			"releaseSource": "Go ArtifactBuildSucceededData carries releaseSource for downstream consumers",
			"releaseTarget": "Go ArtifactBuildSucceededData carries releaseTarget for downstream consumers",
		},
	},
	"ArtifactBuildFailedData": {
		MissingInGo: map[string]string{
			"releaseId":  "Inherited from ArtifactBuildBaseData divergence",
			"sourceInfo": "Inherited from ArtifactBuildBaseData divergence",
		},
	},
	"TenantBaseData": {
		ExtraInGo: map[string]string{
			"status": "Go TenantBaseData includes TenantStatus wrapper consumed by oneweave/core/services/tenant-management",
		},
	},
	"TenantRegisteredData": {
		ExtraInGo: map[string]string{
			"status": "Inherited from TenantBaseData.Status consumed by oneweave/core/services/tenant-management",
		},
	},
	"PluginManifestDependency": {
		OptionalityExceptions: map[string]string{
			"required": "Internal PluginManifestDependency defaults Required=true as non-pointer bool",
		},
	},
	"PluginManifestEnvironmentVariableFromSecret": {
		OptionalityExceptions: map[string]string{
			"version": "Internal PluginManifestEnvironmentVariableFromSecret defaults Version='latest' as non-pointer string",
		},
	},
	"PluginManifestPermissionDataAccess": {
		OptionalityExceptions: map[string]string{
			"owns":      "Internal PluginManifest normalizes slices to non-nil empty slices with validate:required",
			"dependsOn": "Internal PluginManifest normalizes slices to non-nil empty slices with validate:required",
		},
	},
	"PluginManifestConfiguration": {
		OptionalityExceptions: map[string]string{
			"environmentVariables":            "Internal PluginManifest normalizes slices to non-nil empty slices with validate:required",
			"environmentVariablesFromSecrets": "Internal PluginManifest normalizes slices to non-nil empty slices with validate:required",
		},
	},
	"PluginManifestObservability": {
		OptionalityExceptions: map[string]string{
			"logs":                "Internal PluginManifestObservability uses concrete strings with empty defaults",
			"metrics":             "Internal PluginManifestObservability uses concrete strings with empty defaults",
			"tracing":             "Internal PluginManifestObservability uses concrete strings with empty defaults",
			"correlationIdHeader": "Internal PluginManifestObservability uses concrete strings with empty defaults",
		},
	},
}

func loadAsyncAPIDoc(t *testing.T) *asyncAPIDoc {
	t.Helper()

	specPath := filepath.Join("..", "asyncapi.yaml")
	raw, err := os.ReadFile(specPath)
	require.NoError(t, err, "read asyncapi.yaml")

	var doc asyncAPIDoc
	err = yaml.Unmarshal(raw, &doc)
	require.NoError(t, err, "unmarshal asyncapi.yaml")
	require.NotEmpty(t, doc.Components.Schemas, "asyncapi.yaml should contain component schemas")
	require.NotEmpty(t, doc.Components.Messages, "asyncapi.yaml should contain component messages")

	return &doc
}

func resolveSchema(t *testing.T, doc *asyncAPIDoc, s *asyncAPISchema) *asyncAPISchema {
	t.Helper()
	visited := map[string]bool{}
	cur := s
	for cur != nil && cur.Ref != "" {
		require.True(t, strings.HasPrefix(cur.Ref, "#/components/schemas/"), "unsupported $ref %q", cur.Ref)
		name := strings.TrimPrefix(cur.Ref, "#/components/schemas/")
		require.False(t, visited[name], "cyclic $ref detected at %q", name)
		visited[name] = true
		next, ok := doc.Components.Schemas[name]
		require.True(t, ok, "referenced schema %q not found in asyncapi.yaml", name)
		cur = next
	}
	return cur
}

func collectGoStructFields(t reflect.Type) map[string]goFieldInfo {
	fields := make(map[string]goFieldInfo)
	collectGoStructFieldsInto(t, fields)
	return fields
}

func collectGoStructFieldsInto(t reflect.Type, out map[string]goFieldInfo) {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}

		jsonTag := f.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}

		parts := strings.Split(jsonTag, ",")
		jsonName := parts[0]
		inline := false
		omitempty := false
		for _, opt := range parts[1:] {
			switch opt {
			case "inline":
				inline = true
			case "omitempty":
				omitempty = true
			}
		}

		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}

		if f.Anonymous && (inline || jsonName == "") && ft.Kind() == reflect.Struct {
			collectGoStructFieldsInto(ft, out)
			continue
		}

		if jsonName == "" {
			jsonName = f.Name
		}

		out[jsonName] = goFieldInfo{
			structFieldName: f.Name,
			jsonName:        jsonName,
			omitempty:       omitempty,
			goType:          f.Type,
			validateTag:     f.Tag.Get("validate"),
		}
	}
}

func topLevelValidateRules(tag string) []string {
	if tag == "" {
		return nil
	}
	raw := strings.Split(tag, ",")
	rules := make([]string, 0, len(raw))
	for _, r := range raw {
		r = strings.TrimSpace(r)
		if r == "dive" {
			break
		}
		if r != "" {
			rules = append(rules, r)
		}
	}
	return rules
}

func hasRequiredValidation(field goFieldInfo) bool {
	for _, r := range topLevelValidateRules(field.validateTag) {
		switch {
		case r == "required", r == "notnil":
			return true
		case strings.HasPrefix(r, "min="), strings.HasPrefix(r, "gt="), strings.HasPrefix(r, "gte="):
			return true
		}
	}
	return false
}

func hasExplicitRequiredTag(field goFieldInfo) bool {
	for _, r := range topLevelValidateRules(field.validateTag) {
		if r == "required" {
			return true
		}
	}
	return false
}

func extractEqValidation(tag string) (string, bool) {
	for _, r := range topLevelValidateRules(tag) {
		if strings.HasPrefix(r, "eq=") {
			return strings.TrimPrefix(r, "eq="), true
		}
	}
	return "", false
}

func extractOneOfValidation(tag string) ([]string, bool) {
	for _, r := range topLevelValidateRules(tag) {
		if strings.HasPrefix(r, "oneof=") {
			vals := strings.Fields(strings.TrimPrefix(r, "oneof="))
			return vals, true
		}
	}
	return nil, false
}

func isOptionalFriendlyGoType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return true
	default:
		return false
	}
}

func cloudEventRegistrations() []schemaRegistration {
	return []schemaRegistration{
		// Release domain
		{"ArtifactReleaseRequestedCloudEvent", reflect.TypeOf(release.ArtifactReleaseRequestedCloudEvent{}), release.ArtifactReleaseRequestedV1Type},
		{"ArtifactReleaseValidatedCloudEvent", reflect.TypeOf(release.ArtifactReleaseValidatedCloudEvent{}), release.ArtifactReleaseValidatedV1Type},
		{"ArtifactReleaseRejectedCloudEvent", reflect.TypeOf(release.ArtifactReleaseRejectedCloudEvent{}), release.ArtifactReleaseRejectedV1Type},
		{"ArtifactReleasePublishedCloudEvent", reflect.TypeOf(release.ArtifactReleasePublishedCloudEvent{}), release.ArtifactReleasePublishedV1Type},
		{"ArtifactReleaseDeprecatedCloudEvent", reflect.TypeOf(release.ArtifactReleaseDeprecatedCloudEvent{}), release.ArtifactReleaseDeprecatedV1Type},
		{"ArtifactReleaseRetiredCloudEvent", reflect.TypeOf(release.ArtifactReleaseRetiredCloudEvent{}), release.ArtifactReleaseRetiredV1Type},

		// Build domain
		{"ArtifactBuildRequestedCloudEvent", reflect.TypeOf(build.ArtifactBuildRequestedCloudEvent{}), build.ArtifactBuildRequestedV1Type},
		{"ArtifactBuildStartedCloudEvent", reflect.TypeOf(build.ArtifactBuildStartedCloudEvent{}), build.ArtifactBuildStartedV1Type},
		{"ArtifactBuildSucceededCloudEvent", reflect.TypeOf(build.ArtifactBuildSucceededCloudEvent{}), build.ArtifactBuildSucceededV1Type},
		{"ArtifactBuildFailedCloudEvent", reflect.TypeOf(build.ArtifactBuildFailedCloudEvent{}), build.ArtifactBuildFailedV1Type},

		// Broker domain
		{"BrokerUpdateRequestedCloudEvent", reflect.TypeOf(broker.BrokerUpdateRequestedCloudEvent{}), broker.BrokerUpdateRequestedV1Type},
		{"BrokerUpdateSucceededCloudEvent", reflect.TypeOf(broker.BrokerUpdateSucceededCloudEvent{}), broker.BrokerUpdateSucceededV1Type},
		{"BrokerUpdateFailedCloudEvent", reflect.TypeOf(broker.BrokerUpdateFailedCloudEvent{}), broker.BrokerUpdateFailedV1Type},
		{"BrokerUpdateRejectedCloudEvent", reflect.TypeOf(broker.BrokerUpdateRejectedCloudEvent{}), broker.BrokerUpdateRejectedV1Type},

		// Controller domain
		{"ControllerUpdateRequestedCloudEvent", reflect.TypeOf(controller.ControllerUpdateRequestedCloudEvent{}), controller.ControllerUpdateRequestedV1Type},
		{"ControllerUpdateSucceededCloudEvent", reflect.TypeOf(controller.ControllerUpdateSucceededCloudEvent{}), controller.ControllerUpdateSucceededV1Type},
		{"ControllerUpdateFailedCloudEvent", reflect.TypeOf(controller.ControllerUpdateFailedCloudEvent{}), controller.ControllerUpdateFailedV1Type},
		{"ControllerUpdateRejectedCloudEvent", reflect.TypeOf(controller.ControllerUpdateRejectedCloudEvent{}), controller.ControllerUpdateRejectedV1Type},

		// Tenant domain
		{"TenantRegisteredCloudEvent", reflect.TypeOf(tenant.TenantRegisteredCloudEvent{}), tenant.TenantRegisteredV1Type},
		{"TenantUpdatedCloudEvent", reflect.TypeOf(tenant.TenantUpdatedCloudEvent{}), tenant.TenantUpdatedV1Type},

		// Liveness domain
		{"ArtifactBuilderLivenessRequestedCloudEvent", reflect.TypeOf(build.ArtifactBuilderLivenessRequestedCloudEvent{}), build.ArtifactBuilderLivenessRequestedType},
		{"ArtifactBuilderLivenessPassedCloudEvent", reflect.TypeOf(build.ArtifactBuilderLivenessPassedCloudEvent{}), build.ArtifactBuilderLivenessPassedType},
		{"ArtifactBuilderLivenessFailedCloudEvent", reflect.TypeOf(build.ArtifactBuilderLivenessFailedCloudEvent{}), build.ArtifactBuilderLivenessFailedType},

		{"ArtifactRegistryLivenessRequestedCloudEvent", reflect.TypeOf(release.ArtifactRegistryLivenessRequestedCloudEvent{}), release.ArtifactRegistryLivenessRequestedType},
		{"ArtifactRegistryLivenessPassedCloudEvent", reflect.TypeOf(release.ArtifactRegistryLivenessPassedCloudEvent{}), release.ArtifactRegistryLivenessPassedType},
		{"ArtifactRegistryLivenessFailedCloudEvent", reflect.TypeOf(release.ArtifactRegistryLivenessFailedCloudEvent{}), release.ArtifactRegistryLivenessFailedType},

		{"ServiceBrokerLivenessRequestedCloudEvent", reflect.TypeOf(broker.ServiceBrokerLivenessRequestedCloudEvent{}), broker.ServiceBrokerLivenessRequestedType},
		{"ServiceBrokerLivenessPassedCloudEvent", reflect.TypeOf(broker.ServiceBrokerLivenessPassedCloudEvent{}), broker.ServiceBrokerLivenessPassedType},
		{"ServiceBrokerLivenessFailedCloudEvent", reflect.TypeOf(broker.ServiceBrokerLivenessFailedCloudEvent{}), broker.ServiceBrokerLivenessFailedType},

		{"ServiceControllerLivenessRequestedCloudEvent", reflect.TypeOf(controller.ServiceControllerLivenessRequestedCloudEvent{}), controller.ServiceControllerLivenessRequestedType},
		{"ServiceControllerLivenessPassedCloudEvent", reflect.TypeOf(controller.ServiceControllerLivenessPassedCloudEvent{}), controller.ServiceControllerLivenessPassedType},
		{"ServiceControllerLivenessFailedCloudEvent", reflect.TypeOf(controller.ServiceControllerLivenessFailedCloudEvent{}), controller.ServiceControllerLivenessFailedType},

		{"ServiceRegistryLivenessRequestedCloudEvent", reflect.TypeOf(registry.ServiceRegistryLivenessRequestedCloudEvent{}), registry.ServiceRegistryLivenessRequestedType},
		{"ServiceRegistryLivenessPassedCloudEvent", reflect.TypeOf(registry.ServiceRegistryLivenessPassedCloudEvent{}), registry.ServiceRegistryLivenessPassedType},
		{"ServiceRegistryLivenessFailedCloudEvent", reflect.TypeOf(registry.ServiceRegistryLivenessFailedCloudEvent{}), registry.ServiceRegistryLivenessFailedType},

		{"TenantManagementLivenessRequestedCloudEvent", reflect.TypeOf(tenant.TenantManagementLivenessRequestedCloudEvent{}), tenant.TenantManagementLivenessRequestedType},
		{"TenantManagementLivenessPassedCloudEvent", reflect.TypeOf(tenant.TenantManagementLivenessPassedCloudEvent{}), tenant.TenantManagementLivenessPassedType},
		{"TenantManagementLivenessFailedCloudEvent", reflect.TypeOf(tenant.TenantManagementLivenessFailedCloudEvent{}), tenant.TenantManagementLivenessFailedType},
	}
}

func payloadRegistrations() []schemaRegistration {
	return []schemaRegistration{
		// Release payloads
		{"ArtifactReleaseBaseData", reflect.TypeOf(release.ArtifactReleaseBaseData{}), ""},
		{"ArtifactReleaseValidatedData", reflect.TypeOf(release.ArtifactReleaseValidatedData{}), ""},
		{"ArtifactReleaseRequestedData", reflect.TypeOf(release.ArtifactReleaseRequestedData{}), ""},
		{"ArtifactReleaseRejectedData", reflect.TypeOf(release.ArtifactReleaseRejectedData{}), ""},
		{"ArtifactReleasePublishedData", reflect.TypeOf(release.ArtifactReleasePublishedData{}), ""},
		{"ArtifactReleaseDeprecatedData", reflect.TypeOf(release.ArtifactReleaseDeprecatedData{}), ""},

		// Build payloads
		{"ArtifactBuildBaseData", reflect.TypeOf(build.ArtifactBuildBaseData{}), ""},
		{"ArtifactBuildRequestedData", reflect.TypeOf(build.ArtifactBuildRequestedData{}), ""},
		{"ArtifactBuildStartedData", reflect.TypeOf(build.ArtifactBuildStartedData{}), ""},
		{"ArtifactBuildSucceededData", reflect.TypeOf(build.ArtifactBuildSucceededData{}), ""},
		{"ArtifactBuildFailedData", reflect.TypeOf(build.ArtifactBuildFailedData{}), ""},

		// Broker payloads
		{"BrokerUpdateBaseData", reflect.TypeOf(broker.BrokerUpdateBaseData{}), ""},
		{"BrokerUpdateRequestedData", reflect.TypeOf(broker.BrokerUpdateRequestedData{}), ""},
		{"BrokerUpdateSucceededData", reflect.TypeOf(broker.BrokerUpdateSucceededData{}), ""},
		{"BrokerUpdateFailedData", reflect.TypeOf(broker.BrokerUpdateFailedData{}), ""},
		{"BrokerUpdateRejectedData", reflect.TypeOf(broker.BrokerUpdateRejectedData{}), ""},

		// Controller payloads
		{"ControllerUpdateBaseData", reflect.TypeOf(controller.ControllerUpdateBaseData{}), ""},
		{"ControllerUpdateRequestedData", reflect.TypeOf(controller.ControllerUpdateRequestedData{}), ""},
		{"ControllerUpdateSucceededData", reflect.TypeOf(controller.ControllerUpdateSucceededData{}), ""},
		{"ControllerUpdateFailedData", reflect.TypeOf(controller.ControllerUpdateFailedData{}), ""},
		{"ControllerUpdateRejectedData", reflect.TypeOf(controller.ControllerUpdateRejectedData{}), ""},

		// Tenant payloads
		{"TenantUser", reflect.TypeOf(tenant.TenantUser{}), ""},
		{"TenantBaseData", reflect.TypeOf(tenant.TenantBaseData{}), ""},
		{"TenantRegisteredData", reflect.TypeOf(tenant.TenantRegisteredData{}), ""},

		// Liveness payloads across all 6 domain packages
		{"LivenessRequestedData", reflect.TypeOf(broker.LivenessRequestedData{}), ""},
		{"LivenessPassedData", reflect.TypeOf(broker.LivenessPassedData{}), ""},
		{"LivenessFailedData", reflect.TypeOf(broker.LivenessFailedData{}), ""},
		{"LivenessRequestedData", reflect.TypeOf(build.LivenessRequestedData{}), ""},
		{"LivenessPassedData", reflect.TypeOf(build.LivenessPassedData{}), ""},
		{"LivenessFailedData", reflect.TypeOf(build.LivenessFailedData{}), ""},
		{"LivenessRequestedData", reflect.TypeOf(controller.LivenessRequestedData{}), ""},
		{"LivenessPassedData", reflect.TypeOf(controller.LivenessPassedData{}), ""},
		{"LivenessFailedData", reflect.TypeOf(controller.LivenessFailedData{}), ""},
		{"LivenessRequestedData", reflect.TypeOf(registry.LivenessRequestedData{}), ""},
		{"LivenessPassedData", reflect.TypeOf(registry.LivenessPassedData{}), ""},
		{"LivenessFailedData", reflect.TypeOf(registry.LivenessFailedData{}), ""},
		{"LivenessRequestedData", reflect.TypeOf(release.LivenessRequestedData{}), ""},
		{"LivenessPassedData", reflect.TypeOf(release.LivenessPassedData{}), ""},
		{"LivenessFailedData", reflect.TypeOf(release.LivenessFailedData{}), ""},
		{"LivenessRequestedData", reflect.TypeOf(tenant.LivenessRequestedData{}), ""},
		{"LivenessPassedData", reflect.TypeOf(tenant.LivenessPassedData{}), ""},
		{"LivenessFailedData", reflect.TypeOf(tenant.LivenessFailedData{}), ""},

		// Shared models
		{"ReleaseSource", reflect.TypeOf(lib.ReleaseSource{}), ""},
		{"ReleaseSourceRepository", reflect.TypeOf(lib.ReleaseSourceRepository{}), ""},
		{"ReleaseSourceBuildArg", reflect.TypeOf(lib.ReleaseSourceBuildArg{}), ""},
		{"ReleaseTarget", reflect.TypeOf(lib.ReleaseTarget{}), ""},
		{"ImageTarget", reflect.TypeOf(lib.ImageTarget{}), ""},
		{"ReleaseImagePushTarget", reflect.TypeOf(lib.ReleaseImagePushTarget{}), ""},
		{"ReleaseImagePullTarget", reflect.TypeOf(lib.ReleaseImagePullTarget{}), ""},

		// Manifest models
		{"PluginManifest", reflect.TypeOf(lib.PluginManifest{}), ""},
		{"PluginManifestMetadata", reflect.TypeOf(lib.PluginManifestMetadata{}), ""},
		{"PluginManifestSpec", reflect.TypeOf(lib.PluginManifestSpec{}), ""},
		{"PluginManifestCompatibility", reflect.TypeOf(lib.PluginManifestCompatibility{}), ""},
		{"PluginManifestInterfaces", reflect.TypeOf(lib.PluginManifestInterfaces{}), ""},
		{"PluginManifestREST", reflect.TypeOf(lib.PluginManifestREST{}), ""},
		{"PluginManifestRestEndpoint", reflect.TypeOf(lib.PluginManifestRestEndpoint{}), ""},
		{"PluginManifestEvents", reflect.TypeOf(lib.PluginManifestEvents{}), ""},
		{"PluginManifestEventDescriptor", reflect.TypeOf(lib.PluginManifestEventDescriptor{}), ""},
		{"PluginManifestDependencies", reflect.TypeOf(lib.PluginManifestDependencies{}), ""},
		{"PluginManifestDependency", reflect.TypeOf(lib.PluginManifestDependency{}), ""},
		{"PluginManifestPermissions", reflect.TypeOf(lib.PluginManifestPermissions{}), ""},
		{"PluginManifestPermissionDataAccess", reflect.TypeOf(lib.PluginManifestPermissionDataAccess{}), ""},
		{"PluginManifestConfiguration", reflect.TypeOf(lib.PluginManifestConfiguration{}), ""},
		{"PluginManifestHealthProbes", reflect.TypeOf(lib.PluginManifestHealthProbes{}), ""},
		{"ReplicaConfiguration", reflect.TypeOf(lib.ReplicaConfiguration{}), ""},
		{"PluginManifestResources", reflect.TypeOf(lib.PluginManifestResources{}), ""},
		{"PluginManifestEnvironmentVariable", reflect.TypeOf(lib.PluginManifestEnvironmentVariable{}), ""},
		{"PluginManifestEnvironmentVariableFromSecret", reflect.TypeOf(lib.PluginManifestEnvironmentVariableFromSecret{}), ""},
		{"PluginManifestObservability", reflect.TypeOf(lib.PluginManifestObservability{}), ""},
	}
}

func TestAsyncAPIContractConformance(t *testing.T) {
	doc := loadAsyncAPIDoc(t)

	// 1. Ensure every message defined in asyncapi.yaml is registered in cloudEventRegistrations.
	t.Run("AllAsyncAPIMessagesRegistered", func(t *testing.T) {
		registered := make(map[string]schemaRegistration)
		for _, reg := range cloudEventRegistrations() {
			registered[reg.schemaName] = reg
		}

		for msgName, msg := range doc.Components.Messages {
			require.True(t, strings.HasPrefix(msg.Payload.Ref, "#/components/schemas/"),
				"message %s payload $ref %q must point to #/components/schemas/", msgName, msg.Payload.Ref)
			schemaName := strings.TrimPrefix(msg.Payload.Ref, "#/components/schemas/")
			reg, ok := registered[schemaName]
			assert.True(t, ok, "AsyncAPI message %s references schema %s which is not registered in cloudEventRegistrations()", msgName, schemaName)
			if ok {
				assert.Equal(t, msg.Title, reg.expectedEventType, "message %s title should match Go event type constant", msgName)
			}
		}
	})

	// 2. Verify every CloudEvent wrapper struct and payload/shared struct against asyncapi.yaml.
	allRegs := append(cloudEventRegistrations(), payloadRegistrations()...)
	for _, reg := range allRegs {
		testName := reg.schemaName + "/" + reg.goType.PkgPath() + "." + reg.goType.Name()
		t.Run(testName, func(t *testing.T) {
			rawSchema, ok := doc.Components.Schemas[reg.schemaName]
			require.True(t, ok, "schema %s missing from asyncapi.yaml", reg.schemaName)
			schema := resolveSchema(t, doc, rawSchema)
			require.NotNil(t, schema)

			goFields := collectGoStructFields(reg.goType)
			div := knownDivergences[reg.schemaName]

			requiredSet := make(map[string]bool, len(schema.Required))
			for _, req := range schema.Required {
				requiredSet[req] = true
			}

			// Check every AsyncAPI property exists in Go and matches required/optional/enum rules.
			for propName, propSchema := range schema.Properties {
				resolvedProp := resolveSchema(t, doc, propSchema)

				if reason, ignored := div.MissingInGo[propName]; ignored {
					_, exists := goFields[propName]
					assert.False(t, exists, "allowlisted missing field %s.%s now exists in Go (remove from knownDivergences; reason was: %s)", reg.schemaName, propName, reason)
					continue
				}

				goField, exists := goFields[propName]
				if !assert.True(t, exists, "schema %s property %q is missing from Go struct %s", reg.schemaName, propName, reg.goType.Name()) {
					continue
				}

				isRequired := requiredSet[propName]

				// CloudEvent Envelope-level known exceptions:
				// - dataschema is optional in lib.Envelope (`omitempty,uri`)
				// - LivenessRequestedCloudEvent.Data is an empty struct (cannot use validate:"required" with WithRequiredStructEnabled)
				isCloudEventOptionalityException := reg.expectedEventType != "" &&
					(propName == "dataschema" || (propName == "data" && goField.goType.Kind() == reflect.Struct && goField.goType.NumField() == 0))

				if _, optIgnored := div.OptionalityExceptions[propName]; !optIgnored && !isCloudEventOptionalityException {
					if isRequired {
						assert.True(t, hasRequiredValidation(goField),
							"schema %s requires property %q, but Go field %s.%s has validate tag %q without required/notnil/min/gt/gte",
							reg.schemaName, propName, reg.goType.Name(), goField.structFieldName, goField.validateTag)
					} else {
						assert.False(t, hasExplicitRequiredTag(goField),
							"schema %s marks property %q optional, but Go field %s.%s has validate:\"required\" (%q)",
							reg.schemaName, propName, reg.goType.Name(), goField.structFieldName, goField.validateTag)
						assert.True(t, isOptionalFriendlyGoType(goField.goType),
							"schema %s marks property %q optional, but Go field %s.%s has non-pointer/non-nillable type %s",
							reg.schemaName, propName, reg.goType.Name(), goField.structFieldName, goField.goType.String())
					}
				}

				// Check enum rules: single-value enum -> eq=<val> or oneof=<val>; multi-value enum -> oneof=...
				if resolvedProp != nil && len(resolvedProp.Enum) == 1 {
					expectedVal := resolvedProp.Enum[0]
					if eqVal, ok := extractEqValidation(goField.validateTag); ok {
						assert.Equal(t, expectedVal, eqVal,
							"schema %s.%s enum [%s] does not match Go eq=%s", reg.schemaName, propName, expectedVal, eqVal)
					} else if oneOfVals, ok := extractOneOfValidation(goField.validateTag); ok {
						assert.Equal(t, []string{expectedVal}, oneOfVals,
							"schema %s.%s enum [%s] does not match Go oneof=%v", reg.schemaName, propName, expectedVal, oneOfVals)
					} else {
						assert.Failf(t, "missing enum validation",
							"schema %s.%s defines enum [%s], but Go field %s.%s has validate tag %q",
							reg.schemaName, propName, expectedVal, reg.goType.Name(), goField.structFieldName, goField.validateTag)
					}

					if reg.expectedEventType != "" && propName == "type" {
						assert.Equal(t, reg.expectedEventType, expectedVal,
							"schema %s type enum %q must match Go event type constant %q", reg.schemaName, expectedVal, reg.expectedEventType)
					}
				} else if resolvedProp != nil && len(resolvedProp.Enum) > 1 {
					oneOfVals, ok := extractOneOfValidation(goField.validateTag)
					if assert.True(t, ok, "schema %s.%s defines enum %v, but Go field %s.%s lacks oneof= in validate tag %q",
						reg.schemaName, propName, resolvedProp.Enum, reg.goType.Name(), goField.structFieldName, goField.validateTag) {
						expectedSorted := append([]string(nil), resolvedProp.Enum...)
						actualSorted := append([]string(nil), oneOfVals...)
						sort.Strings(expectedSorted)
						sort.Strings(actualSorted)
						assert.Equal(t, expectedSorted, actualSorted,
							"schema %s.%s enum values mismatch Go oneof values", reg.schemaName, propName)
					}
				}
			}

			// Check for extra Go fields not present in AsyncAPI.
			for goJSONName, goField := range goFields {
				if _, exists := schema.Properties[goJSONName]; exists {
					continue
				}
				if _, allowed := div.ExtraInGo[goJSONName]; allowed {
					continue
				}
				assert.Failf(t, "unexpected Go struct field",
					"Go struct %s has field %s (json:%q) not defined in AsyncAPI schema %s",
					reg.goType.Name(), goField.structFieldName, goJSONName, reg.schemaName)
			}
		})
	}
}

func makeValidEnvelope(t *testing.T, subjectPrefix string) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(subjectPrefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "/oneweave/contract-test"
	env.Subject = subjectID
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func makeValidPluginManifest() lib.PluginManifest {
	m := lib.NewPluginManifest()
	m.Metadata.Namespace = "core"
	m.Metadata.Name = "sample-service"
	m.Metadata.Version = "1.0.0"
	m.Spec.ImagePullTarget.Name = "sample-service"
	m.Spec.ImagePullTarget.BaseURL = "registry.example.com/"
	m.Spec.ImagePullTarget.Namespace = "oneweave/"
	m.Spec.ImagePullTarget.Tags = []string{"1.0.0"}
	m.Spec.Observability.Logs = "json"
	return m
}

func makeValidReleaseSource() lib.ReleaseSource {
	src := lib.NewReleaseSource()
	src.Repository.URL = "https://github.com/oneweave/sample.git"
	src.SourceRevision = "0123456789abcdef0123456789abcdef01234567"
	return src
}

func makeValidReleaseTarget() lib.ReleaseTarget {
	target := lib.NewReleaseTarget()
	target.PublicVersion = "1.0.0"
	target.ImagePushTarget.Name = "sample-service"
	target.ImagePushTarget.BaseURL = "registry.example.com/"
	target.ImagePushTarget.Namespace = "oneweave/"
	target.ImagePushTarget.Tags = []string{"1.0.0"}
	return target
}

func mustEventID(t *testing.T, prefix string) string {
	t.Helper()
	id, err := eventid.New(prefix)
	require.NoError(t, err)
	return id
}

const sampleSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func verifyCloudEventRoundTrip[E any, D any](t *testing.T, env lib.Envelope, eventType string, evt E, data D) {
	t.Helper()

	// 1. Validate the CloudEvent wrapper struct directly.
	require.NoError(t, lib.ValidateStruct(&evt), "ValidateStruct should pass on valid %T", evt)

	// 2. JSON round-trip of the full CloudEvent wrapper struct.
	encoded, err := json.Marshal(evt)
	require.NoError(t, err, "json.Marshal %T", evt)

	var decoded E
	require.NoError(t, json.Unmarshal(encoded, &decoded), "json.Unmarshal %T", evt)
	assert.Equal(t, evt, decoded, "JSON round-trip mismatch for %T", evt)
	require.NoError(t, lib.ValidateStruct(&decoded), "ValidateStruct after JSON round-trip for %T", evt)

	// 3. Build a cloudevents.Event and verify lib.ParseAndValidate[D].
	ce, err := lib.NewCloudEventBuilder(&env).
		WithEventType(eventType).
		WithEventSource(env.Source).
		WithSubject(env.Subject).
		WithPayload(data).
		Build()
	require.NoError(t, err, "CloudEventBuilder.Build for %s", eventType)

	parsed, err := lib.ParseAndValidate[D](*ce)
	require.NoError(t, err, "ParseAndValidate[%T] for %s", data, eventType)
	assert.Equal(t, data, parsed, "ParseAndValidate payload mismatch for %s", eventType)
}

func TestDomainCloudEventRoundTripAndValidation(t *testing.T) {
	// --- Release domain ---
	t.Run("ArtifactReleaseRequestedCloudEvent", func(t *testing.T) {
		evt := release.NewArtifactReleaseRequestedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, release.Prefix)
		evt.Data.ReleaseID = mustEventID(t, release.Prefix)
		evt.Data.ArtifactID = mustEventID(t, "art")
		evt.Data.ReleaseSource = makeValidReleaseSource()
		evt.Data.ReleaseTarget = makeValidReleaseTarget()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactReleaseValidatedCloudEvent", func(t *testing.T) {
		evt := release.NewArtifactReleaseValidatedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, release.Prefix)
		evt.Data.ReleaseID = mustEventID(t, release.Prefix)
		evt.Data.ArtifactID = mustEventID(t, "art")
		evt.Data.Manifest = makeValidPluginManifest()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactReleaseRejectedCloudEvent", func(t *testing.T) {
		evt := release.NewArtifactReleaseRejectedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, release.Prefix)
		evt.Data.ReleaseID = mustEventID(t, release.Prefix)
		evt.Data.ArtifactID = mustEventID(t, "art")
		evt.Data.Reason = "invalid manifest"
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactReleasePublishedCloudEvent", func(t *testing.T) {
		evt := release.NewArtifactReleasePublishedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, release.Prefix)
		evt.Data.ReleaseID = mustEventID(t, release.Prefix)
		evt.Data.ArtifactID = mustEventID(t, "art")
		evt.Data.ReleaseTarget = makeValidReleaseTarget()
		evt.Data.Manifest = makeValidPluginManifest()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactReleaseDeprecatedCloudEvent", func(t *testing.T) {
		evt := release.NewArtifactReleaseDeprecatedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, release.Prefix)
		evt.Data.ReleaseID = mustEventID(t, release.Prefix)
		evt.Data.ArtifactID = mustEventID(t, "art")
		evt.Data.Reason = "superseded by 2.0.0"
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactReleaseRetiredCloudEvent", func(t *testing.T) {
		evt := release.NewArtifactReleaseRetiredCloudEvent()
		evt.Envelope = makeValidEnvelope(t, release.Prefix)
		evt.Data.ReleaseID = mustEventID(t, release.Prefix)
		evt.Data.ArtifactID = mustEventID(t, "art")
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	// --- Build domain ---
	t.Run("ArtifactBuildRequestedCloudEvent", func(t *testing.T) {
		evt := build.NewArtifactBuildRequestedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, build.Prefix)
		evt.Data.ReleaseSource = makeValidReleaseSource()
		evt.Data.ReleaseTarget = makeValidReleaseTarget()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactBuildStartedCloudEvent", func(t *testing.T) {
		evt := build.NewArtifactBuildStartedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, build.Prefix)
		evt.Data.BuildID = mustEventID(t, build.Prefix)
		evt.Data.ReleaseSource = makeValidReleaseSource()
		evt.Data.ReleaseTarget = makeValidReleaseTarget()
		evt.Data.Manifest = makeValidPluginManifest()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactBuildSucceededCloudEvent", func(t *testing.T) {
		evt := build.NewArtifactBuildSucceededCloudEvent()
		evt.Envelope = makeValidEnvelope(t, build.Prefix)
		evt.Data.BuildID = mustEventID(t, build.Prefix)
		evt.Data.ReleaseSource = makeValidReleaseSource()
		evt.Data.ReleaseTarget = makeValidReleaseTarget()
		evt.Data.Manifest = makeValidPluginManifest()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ArtifactBuildFailedCloudEvent", func(t *testing.T) {
		evt := build.NewArtifactBuildFailedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, build.Prefix)
		evt.Data.BuildID = mustEventID(t, build.Prefix)
		evt.Data.FailureCode = "BUILD_ERROR"
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	// --- Broker domain ---
	t.Run("BrokerUpdateRequestedCloudEvent", func(t *testing.T) {
		evt := broker.NewBrokerUpdateRequestedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, broker.Prefix)
		evt.Data.BrokerID = mustEventID(t, broker.Prefix)
		evt.Data.ServiceID = mustEventID(t, "svc")
		evt.Data.ServiceVersionHash = sampleSHA256
		evt.Data.Manifest = makeValidPluginManifest()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("BrokerUpdateSucceededCloudEvent_WithoutManifest", func(t *testing.T) {
		evt := broker.NewBrokerUpdateSucceededCloudEvent()
		evt.Envelope = makeValidEnvelope(t, broker.Prefix)
		evt.Data.BrokerID = mustEventID(t, broker.Prefix)
		evt.Data.ServiceID = mustEventID(t, "svc")
		evt.Data.ServiceVersionHash = sampleSHA256
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("BrokerUpdateSucceededCloudEvent_WithManifest", func(t *testing.T) {
		evt := broker.NewBrokerUpdateSucceededCloudEvent()
		evt.Envelope = makeValidEnvelope(t, broker.Prefix)
		evt.Data.BrokerID = mustEventID(t, broker.Prefix)
		evt.Data.ServiceID = mustEventID(t, "svc")
		evt.Data.ServiceVersionHash = sampleSHA256
		manifest := makeValidPluginManifest()
		evt.Data.Manifest = &manifest
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("BrokerUpdateFailedCloudEvent", func(t *testing.T) {
		evt := broker.NewBrokerUpdateFailedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, broker.Prefix)
		evt.Data.BrokerID = mustEventID(t, broker.Prefix)
		evt.Data.ServiceID = mustEventID(t, "svc")
		evt.Data.ServiceVersionHash = sampleSHA256
		evt.Data.FailureCode = "BROKER_ERROR"
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("BrokerUpdateRejectedCloudEvent", func(t *testing.T) {
		evt := broker.NewBrokerUpdateRejectedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, broker.Prefix)
		evt.Data.RequestID = mustEventID(t, "req")
		evt.Data.Payload.BrokerID = mustEventID(t, broker.Prefix)
		evt.Data.Payload.ServiceID = mustEventID(t, "svc")
		evt.Data.Payload.ServiceVersionHash = sampleSHA256
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	// --- Controller domain ---
	t.Run("ControllerUpdateRequestedCloudEvent", func(t *testing.T) {
		evt := controller.NewControllerUpdateRequestedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, controller.Prefix)
		evt.Data.Manifest = makeValidPluginManifest()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ControllerUpdateSucceededCloudEvent", func(t *testing.T) {
		evt := controller.NewControllerUpdateSucceededCloudEvent()
		evt.Envelope = makeValidEnvelope(t, controller.Prefix)
		evt.Data.Tags = []string{"v1.0.0"}
		evt.Data.MainUri = "https://service.example.com"
		evt.Data.Uris = []string{"https://service.example.com", "http://service.internal"}
		evt.Data.Manifest = makeValidPluginManifest()
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ControllerUpdateFailedCloudEvent", func(t *testing.T) {
		evt := controller.NewControllerUpdateFailedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, controller.Prefix)
		evt.Data.ControllerUpdateID = mustEventID(t, controller.Prefix)
		evt.Data.FailureCode = "DEPLOY_FAILED"
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("ControllerUpdateRejectedCloudEvent", func(t *testing.T) {
		evt := controller.NewControllerUpdateRejectedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, controller.Prefix)
		evt.Data.ControllerUpdateID = mustEventID(t, controller.Prefix)
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	// --- Tenant domain ---
	t.Run("TenantRegisteredCloudEvent", func(t *testing.T) {
		evt := tenant.NewTenantRegisteredCloudEvent()
		evt.Envelope = makeValidEnvelope(t, tenant.Prefix)
		evt.Data.TenantID = mustEventID(t, tenant.Prefix)
		evt.Data.Name = "Acme Corp"
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	t.Run("TenantUpdatedCloudEvent", func(t *testing.T) {
		evt := tenant.NewTenantUpdatedCloudEvent()
		evt.Envelope = makeValidEnvelope(t, tenant.Prefix)
		evt.Data.TenantID = mustEventID(t, tenant.Prefix)
		evt.Data.Name = "Acme Corp Updated"
		verifyCloudEventRoundTrip(t, evt.Envelope, evt.Type, evt, evt.Data)
	})

	// --- Liveness domain (all 6 services x 3 events = 18) ---
	t.Run("ArtifactBuilderLiveness", func(t *testing.T) {
		req := build.NewArtifactBuilderLivenessRequestedCloudEvent()
		req.Envelope = makeValidEnvelope(t, build.Prefix)
		verifyCloudEventRoundTrip(t, req.Envelope, req.Type, req, req.Data)

		passed := build.NewArtifactBuilderLivenessPassedCloudEvent()
		passed.Envelope = makeValidEnvelope(t, build.Prefix)
		verifyCloudEventRoundTrip(t, passed.Envelope, passed.Type, passed, passed.Data)

		failed := build.NewArtifactBuilderLivenessFailedCloudEvent("timeout")
		failed.Envelope = makeValidEnvelope(t, build.Prefix)
		verifyCloudEventRoundTrip(t, failed.Envelope, failed.Type, failed, failed.Data)
	})

	t.Run("ArtifactRegistryLiveness", func(t *testing.T) {
		req := release.NewArtifactRegistryLivenessRequestedCloudEvent()
		req.Envelope = makeValidEnvelope(t, release.Prefix)
		verifyCloudEventRoundTrip(t, req.Envelope, req.Type, req, req.Data)

		passed := release.NewArtifactRegistryLivenessPassedCloudEvent()
		passed.Envelope = makeValidEnvelope(t, release.Prefix)
		verifyCloudEventRoundTrip(t, passed.Envelope, passed.Type, passed, passed.Data)

		failed := release.NewArtifactRegistryLivenessFailedCloudEvent("db unreachable")
		failed.Envelope = makeValidEnvelope(t, release.Prefix)
		verifyCloudEventRoundTrip(t, failed.Envelope, failed.Type, failed, failed.Data)
	})

	t.Run("ServiceBrokerLiveness", func(t *testing.T) {
		req := broker.NewServiceBrokerLivenessRequestedCloudEvent()
		req.Envelope = makeValidEnvelope(t, broker.Prefix)
		verifyCloudEventRoundTrip(t, req.Envelope, req.Type, req, req.Data)

		passed := broker.NewServiceBrokerLivenessPassedCloudEvent()
		passed.Envelope = makeValidEnvelope(t, broker.Prefix)
		verifyCloudEventRoundTrip(t, passed.Envelope, passed.Type, passed, passed.Data)

		failed := broker.NewServiceBrokerLivenessFailedCloudEvent("queue error")
		failed.Envelope = makeValidEnvelope(t, broker.Prefix)
		verifyCloudEventRoundTrip(t, failed.Envelope, failed.Type, failed, failed.Data)
	})

	t.Run("ServiceControllerLiveness", func(t *testing.T) {
		req := controller.NewServiceControllerLivenessRequestedCloudEvent()
		req.Envelope = makeValidEnvelope(t, controller.Prefix)
		verifyCloudEventRoundTrip(t, req.Envelope, req.Type, req, req.Data)

		passed := controller.NewServiceControllerLivenessPassedCloudEvent()
		passed.Envelope = makeValidEnvelope(t, controller.Prefix)
		verifyCloudEventRoundTrip(t, passed.Envelope, passed.Type, passed, passed.Data)

		failed := controller.NewServiceControllerLivenessFailedCloudEvent("k8s unreachable")
		failed.Envelope = makeValidEnvelope(t, controller.Prefix)
		verifyCloudEventRoundTrip(t, failed.Envelope, failed.Type, failed, failed.Data)
	})

	t.Run("ServiceRegistryLiveness", func(t *testing.T) {
		req := registry.NewServiceRegistryLivenessRequestedCloudEvent()
		req.Envelope = makeValidEnvelope(t, "reg")
		verifyCloudEventRoundTrip(t, req.Envelope, req.Type, req, req.Data)

		passed := registry.NewServiceRegistryLivenessPassedCloudEvent()
		passed.Envelope = makeValidEnvelope(t, "reg")
		verifyCloudEventRoundTrip(t, passed.Envelope, passed.Type, passed, passed.Data)

		failed := registry.NewServiceRegistryLivenessFailedCloudEvent("store error")
		failed.Envelope = makeValidEnvelope(t, "reg")
		verifyCloudEventRoundTrip(t, failed.Envelope, failed.Type, failed, failed.Data)
	})

	t.Run("TenantManagementLiveness", func(t *testing.T) {
		req := tenant.NewTenantManagementLivenessRequestedCloudEvent()
		req.Envelope = makeValidEnvelope(t, tenant.Prefix)
		verifyCloudEventRoundTrip(t, req.Envelope, req.Type, req, req.Data)

		passed := tenant.NewTenantManagementLivenessPassedCloudEvent()
		passed.Envelope = makeValidEnvelope(t, tenant.Prefix)
		verifyCloudEventRoundTrip(t, passed.Envelope, passed.Type, passed, passed.Data)

		failed := tenant.NewTenantManagementLivenessFailedCloudEvent("auth error")
		failed.Envelope = makeValidEnvelope(t, tenant.Prefix)
		verifyCloudEventRoundTrip(t, failed.Envelope, failed.Type, failed, failed.Data)
	})
}
