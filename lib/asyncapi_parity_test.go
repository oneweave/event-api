package lib_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/broker"
	"github.com/oneweave/event-api/lib/build"
	"github.com/oneweave/event-api/lib/controller"
	"github.com/oneweave/event-api/lib/registry"
	"github.com/oneweave/event-api/lib/release"
	"github.com/oneweave/event-api/lib/tenant"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type asyncAPIDoc struct {
	Messages map[string]*asyncAPIMessage
	Schemas  map[string]*asyncAPISchema
}

type asyncAPIMessage struct {
	Name       string
	Title      string
	PayloadRef string
}

type asyncAPISchema struct {
	Ref        string
	Type       string
	Format     string
	Pattern    string
	Enum       []string
	MinItems   int
	Required   map[string]bool
	Properties map[string]*asyncAPISchema
	Items      *asyncAPISchema
}

func loadAsyncAPIDoc(t *testing.T) *asyncAPIDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "asyncapi.yaml"))
	require.NoError(t, err, "read asyncapi.yaml")

	var root map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &root), "unmarshal asyncapi.yaml")

	components, ok := root["components"].(map[string]any)
	require.True(t, ok, "components must be a map")

	doc := &asyncAPIDoc{
		Messages: map[string]*asyncAPIMessage{},
		Schemas:  map[string]*asyncAPISchema{},
	}

	if rawMsgs, ok := components["messages"].(map[string]any); ok {
		for name, v := range rawMsgs {
			m, ok := v.(map[string]any)
			require.True(t, ok, "message %s must be a map", name)
			msg := &asyncAPIMessage{
				Name:  asString(m["name"]),
				Title: asString(m["title"]),
			}
			if payload, ok := m["payload"].(map[string]any); ok {
				msg.PayloadRef = asString(payload["$ref"])
			}
			doc.Messages[name] = msg
		}
	}

	if rawSchemas, ok := components["schemas"].(map[string]any); ok {
		for name, v := range rawSchemas {
			s, ok := v.(map[string]any)
			require.True(t, ok, "schema %s must be a map", name)
			doc.Schemas[name] = parseSchema(s)
		}
	}

	return doc
}

func parseSchema(m map[string]any) *asyncAPISchema {
	s := &asyncAPISchema{
		Ref:        asString(m["$ref"]),
		Type:       asString(m["type"]),
		Format:     asString(m["format"]),
		Pattern:    asString(m["pattern"]),
		Required:   map[string]bool{},
		Properties: map[string]*asyncAPISchema{},
	}
	if minItems, ok := m["minItems"].(int); ok {
		s.MinItems = minItems
	}
	if rawEnum, ok := m["enum"].([]any); ok {
		for _, ev := range rawEnum {
			s.Enum = append(s.Enum, fmt.Sprint(ev))
		}
	}
	if rawReq, ok := m["required"].([]any); ok {
		for _, rv := range rawReq {
			s.Required[fmt.Sprint(rv)] = true
		}
	}
	if rawProps, ok := m["properties"].(map[string]any); ok {
		for propName, pv := range rawProps {
			if pm, ok := pv.(map[string]any); ok {
				s.Properties[propName] = parseSchema(pm)
			}
		}
	}
	if rawItems, ok := m["items"].(map[string]any); ok {
		s.Items = parseSchema(rawItems)
	}
	return s
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func resolveSchema(s *asyncAPISchema, all map[string]*asyncAPISchema) *asyncAPISchema {
	seen := map[string]bool{}
	cur := s
	for cur != nil && cur.Ref != "" {
		name := strings.TrimPrefix(cur.Ref, "#/components/schemas/")
		if seen[name] {
			break
		}
		seen[name] = true
		next, ok := all[name]
		if !ok {
			break
		}
		cur = next
	}
	return cur
}

type goFieldInfo struct {
	GoName       string
	JSONName     string
	ValidateTag  string
	ValidateToks []string
	FieldType    reflect.Type
}

func collectStructFields(t reflect.Type) map[string]goFieldInfo {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	fields := map[string]goFieldInfo{}
	collectStructFieldsInto(t, fields)
	return fields
}

func collectStructFieldsInto(t reflect.Type, out map[string]goFieldInfo) {
	// First collect embedded fields so outer fields override inner ones (Go shadowing rules).
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		jsonTag := f.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}
		if f.Anonymous {
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				collectStructFieldsInto(ft, out)
				continue
			}
		}
	}

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() || f.Anonymous {
			continue
		}
		jsonTag := f.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}
		jsonName := strings.Split(jsonTag, ",")[0]
		if jsonName == "" {
			jsonName = f.Name
		}
		valTag := f.Tag.Get("validate")
		var toks []string
		if valTag != "" {
			toks = strings.Split(valTag, ",")
		}
		out[jsonName] = goFieldInfo{
			GoName:       f.Name,
			JSONName:     jsonName,
			ValidateTag:  valTag,
			ValidateToks: toks,
			FieldType:    f.Type,
		}
	}
}

func hasToken(toks []string, target string) bool {
	return slices.Contains(toks, target)
}

func hasTokenPrefix(toks []string, prefix string) (string, bool) {
	for _, tok := range toks {
		if strings.HasPrefix(tok, prefix) {
			return strings.TrimPrefix(tok, prefix), true
		}
	}
	return "", false
}

func isEmptyStruct(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind() == reflect.Struct && t.NumField() == 0
}

func goFieldCountsAsRequired(f goFieldInfo) bool {
	if hasToken(f.ValidateToks, "required") || hasToken(f.ValidateToks, "notnil") {
		return true
	}
	// Non-negative integer fields (e.g., MinReplicas/MaxReplicas) use gte=0 / gt=0 instead of required because 0 is valid.
	if f.FieldType.Kind() == reflect.Int {
		if _, ok := hasTokenPrefix(f.ValidateToks, "gte="); ok {
			return true
		}
		if _, ok := hasTokenPrefix(f.ValidateToks, "gt="); ok {
			return true
		}
	}
	// Non-pointer bool fields are always serialized in JSON (false is a valid value and cannot use validate:"required").
	if f.FieldType.Kind() == reflect.Bool {
		return true
	}
	// Empty structs (e.g., LivenessRequestedData) are always serialized as {} in JSON.
	if isEmptyStruct(f.FieldType) {
		return true
	}
	return false
}

func verifySchemaParity(schemaName string, rawSchema *asyncAPISchema, structType reflect.Type, allSchemas map[string]*asyncAPISchema) []string {
	var errs []string
	schema := resolveSchema(rawSchema, allSchemas)
	if schema == nil {
		return []string{fmt.Sprintf("%s: could not resolve schema", schemaName)}
	}

	goFields := collectStructFields(structType)

	// 1. Check every schema property exists in Go struct and matches required, enum, format, and pattern rules.
	for propName, propSchema := range schema.Properties {
		gf, ok := goFields[propName]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s.%s: missing Go struct field with json tag %q", schemaName, propName, propName))
			continue
		}

		// Required flag parity
		schemaReq := schema.Required[propName]
		if schemaReq {
			if !goFieldCountsAsRequired(gf) {
				errs = append(errs, fmt.Sprintf("%s.%s: required in asyncapi.yaml but Go field %s lacks required validation (validate=%q)", schemaName, propName, gf.GoName, gf.ValidateTag))
			}
		} else {
			if hasToken(gf.ValidateToks, "required") {
				errs = append(errs, fmt.Sprintf("%s.%s: optional in asyncapi.yaml but Go field %s has validate:\"required\" (validate=%q)", schemaName, propName, gf.GoName, gf.ValidateTag))
			}
		}

		// EventID reference parity
		isEventID := propSchema.Ref == "#/components/schemas/EventID"
		_, hasEventIDPrefix := hasTokenPrefix(gf.ValidateToks, "eventid=")
		hasEventIDTag := hasToken(gf.ValidateToks, "eventid") || hasEventIDPrefix
		if isEventID && !hasEventIDTag {
			errs = append(errs, fmt.Sprintf("%s.%s: references EventID in asyncapi.yaml but Go field %s lacks eventid validator (validate=%q)", schemaName, propName, gf.GoName, gf.ValidateTag))
		}
		if !isEventID && hasEventIDTag {
			errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has eventid validator but asyncapi.yaml does not reference EventID", schemaName, propName, gf.GoName))
		}

		resolvedProp := resolveSchema(propSchema, allSchemas)

		// Enum parity
		if len(resolvedProp.Enum) > 0 {
			expected := append([]string(nil), resolvedProp.Enum...)
			slices.Sort(expected)

			if eqVal, ok := hasTokenPrefix(gf.ValidateToks, "eq="); ok {
				if len(expected) != 1 || expected[0] != eqVal {
					errs = append(errs, fmt.Sprintf("%s.%s: enum mismatch: asyncapi=%v go eq=%q", schemaName, propName, expected, eqVal))
				}
			} else if oneofVal, ok := hasTokenPrefix(gf.ValidateToks, "oneof="); ok {
				actual := strings.Fields(oneofVal)
				slices.Sort(actual)
				if !slices.Equal(expected, actual) {
					errs = append(errs, fmt.Sprintf("%s.%s: enum mismatch: asyncapi=%v go oneof=%v", schemaName, propName, expected, actual))
				}
			} else {
				errs = append(errs, fmt.Sprintf("%s.%s: has enum %v in asyncapi.yaml but Go field %s lacks eq=/oneof= validator (validate=%q)", schemaName, propName, expected, gf.GoName, gf.ValidateTag))
			}
		} else {
			if eqVal, ok := hasTokenPrefix(gf.ValidateToks, "eq="); ok {
				errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented eq=%q validator not in asyncapi.yaml", schemaName, propName, gf.GoName, eqVal))
			}
			if oneofVal, ok := hasTokenPrefix(gf.ValidateToks, "oneof="); ok {
				errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented oneof=%q validator not in asyncapi.yaml", schemaName, propName, gf.GoName, oneofVal))
			}
		}

		// Format parity
		switch resolvedProp.Format {
		case "date-time":
			if _, ok := hasTokenPrefix(gf.ValidateToks, "datetime="); !ok {
				errs = append(errs, fmt.Sprintf("%s.%s: format=date-time in asyncapi.yaml but Go field %s lacks datetime= validator", schemaName, propName, gf.GoName))
			}
		case "uri":
			if !hasToken(gf.ValidateToks, "uri") && !hasToken(gf.ValidateToks, "url") && !hasToken(gf.ValidateToks, "http_url") {
				errs = append(errs, fmt.Sprintf("%s.%s: format=uri in asyncapi.yaml but Go field %s lacks uri/url validator", schemaName, propName, gf.GoName))
			}
		case "email":
			if !hasToken(gf.ValidateToks, "email") {
				errs = append(errs, fmt.Sprintf("%s.%s: format=email in asyncapi.yaml but Go field %s lacks email validator", schemaName, propName, gf.GoName))
			}
		}

		// Reverse format / documented pattern checks
		if hasToken(gf.ValidateToks, "email") && resolvedProp.Format != "email" {
			errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented email validator", schemaName, propName, gf.GoName))
		}
		if hasToken(gf.ValidateToks, "sha256") && resolvedProp.Pattern != "^[a-fA-F0-9]{64}$" {
			errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented sha256 validator", schemaName, propName, gf.GoName))
		}
		if resolvedProp.Pattern == "^[a-fA-F0-9]{64}$" && !hasToken(gf.ValidateToks, "sha256") {
			errs = append(errs, fmt.Sprintf("%s.%s: sha256 pattern in asyncapi.yaml but Go field %s lacks sha256 validator", schemaName, propName, gf.GoName))
		}
		if hasToken(gf.ValidateToks, "endswith=/") && resolvedProp.Pattern != "/$" {
			errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented endswith=/ validator", schemaName, propName, gf.GoName))
		}
		if resolvedProp.Pattern == "/$" && !hasToken(gf.ValidateToks, "endswith=/") {
			errs = append(errs, fmt.Sprintf("%s.%s: trailing-slash pattern in asyncapi.yaml but Go field %s lacks endswith=/ validator", schemaName, propName, gf.GoName))
		}
		if hasToken(gf.ValidateToks, "dns1123label") && resolvedProp.Pattern != "^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$" {
			errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented dns1123label validator", schemaName, propName, gf.GoName))
		}
		if resolvedProp.Pattern == "^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$" && !hasToken(gf.ValidateToks, "dns1123label") {
			errs = append(errs, fmt.Sprintf("%s.%s: dns1123label pattern in asyncapi.yaml but Go field %s lacks dns1123label validator", schemaName, propName, gf.GoName))
		}
		if resolvedProp.MinItems > 0 {
			expectedMin := fmt.Sprintf("min=%d", resolvedProp.MinItems)
			if !hasToken(gf.ValidateToks, expectedMin) {
				errs = append(errs, fmt.Sprintf("%s.%s: minItems=%d in asyncapi.yaml but Go field %s lacks %s validator", schemaName, propName, resolvedProp.MinItems, gf.GoName, expectedMin))
			}
		}
		if hasToken(gf.ValidateToks, "alphanum") {
			errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented alphanum validator", schemaName, propName, gf.GoName))
		}
		if resolvedProp.Items != nil && resolvedProp.Items.Format == "uri" {
			if !hasToken(gf.ValidateToks, "uri") && !hasToken(gf.ValidateToks, "url") && !hasToken(gf.ValidateToks, "http_url") {
				errs = append(errs, fmt.Sprintf("%s.%s: items format=uri in asyncapi.yaml but Go field %s lacks uri/url validator", schemaName, propName, gf.GoName))
			}
		}
	}

	// 2. Check no undocumented extra Go struct fields exist.
	for jsonName, gf := range goFields {
		if _, ok := schema.Properties[jsonName]; !ok {
			errs = append(errs, fmt.Sprintf("%s.%s: Go field %s (json:%q) is not defined in asyncapi.yaml", schemaName, jsonName, gf.GoName, jsonName))
		}
	}

	return errs
}

func registeredSchemas() map[string]reflect.Type {
	return map[string]reflect.Type{
		// CloudEvent Envelopes - Release
		"ArtifactReleaseRequestedCloudEvent":  reflect.TypeOf(release.ArtifactReleaseRequestedCloudEvent{}),
		"ArtifactReleaseValidatedCloudEvent":  reflect.TypeOf(release.ArtifactReleaseValidatedCloudEvent{}),
		"ArtifactReleaseRejectedCloudEvent":   reflect.TypeOf(release.ArtifactReleaseRejectedCloudEvent{}),
		"ArtifactReleasePublishedCloudEvent":  reflect.TypeOf(release.ArtifactReleasePublishedCloudEvent{}),
		"ArtifactReleaseDeprecatedCloudEvent": reflect.TypeOf(release.ArtifactReleaseDeprecatedCloudEvent{}),
		"ArtifactReleaseRetiredCloudEvent":    reflect.TypeOf(release.ArtifactReleaseRetiredCloudEvent{}),

		// CloudEvent Envelopes - Build
		"ArtifactBuildRequestedCloudEvent": reflect.TypeOf(build.ArtifactBuildRequestedCloudEvent{}),
		"ArtifactBuildStartedCloudEvent":   reflect.TypeOf(build.ArtifactBuildStartedCloudEvent{}),
		"ArtifactBuildSucceededCloudEvent": reflect.TypeOf(build.ArtifactBuildSucceededCloudEvent{}),
		"ArtifactBuildFailedCloudEvent":    reflect.TypeOf(build.ArtifactBuildFailedCloudEvent{}),

		// CloudEvent Envelopes - Broker
		"BrokerUpdateRequestedCloudEvent": reflect.TypeOf(broker.BrokerUpdateRequestedCloudEvent{}),
		"BrokerUpdateSucceededCloudEvent": reflect.TypeOf(broker.BrokerUpdateSucceededCloudEvent{}),
		"BrokerUpdateFailedCloudEvent":    reflect.TypeOf(broker.BrokerUpdateFailedCloudEvent{}),
		"BrokerUpdateRejectedCloudEvent":  reflect.TypeOf(broker.BrokerUpdateRejectedCloudEvent{}),

		// CloudEvent Envelopes - Controller
		"ControllerUpdateRequestedCloudEvent": reflect.TypeOf(controller.ControllerUpdateRequestedCloudEvent{}),
		"ControllerUpdateSucceededCloudEvent": reflect.TypeOf(controller.ControllerUpdateSucceededCloudEvent{}),
		"ControllerUpdateFailedCloudEvent":    reflect.TypeOf(controller.ControllerUpdateFailedCloudEvent{}),
		"ControllerUpdateRejectedCloudEvent":  reflect.TypeOf(controller.ControllerUpdateRejectedCloudEvent{}),

		// CloudEvent Envelopes - Tenant
		"TenantRegisteredCloudEvent": reflect.TypeOf(tenant.TenantRegisteredCloudEvent{}),
		"TenantUpdatedCloudEvent":    reflect.TypeOf(tenant.TenantUpdatedCloudEvent{}),

		// CloudEvent Envelopes - Liveness
		"ArtifactBuilderLivenessRequestedCloudEvent":   reflect.TypeOf(build.ArtifactBuilderLivenessRequestedCloudEvent{}),
		"ArtifactBuilderLivenessPassedCloudEvent":      reflect.TypeOf(build.ArtifactBuilderLivenessPassedCloudEvent{}),
		"ArtifactBuilderLivenessFailedCloudEvent":      reflect.TypeOf(build.ArtifactBuilderLivenessFailedCloudEvent{}),
		"ArtifactRegistryLivenessRequestedCloudEvent":  reflect.TypeOf(release.ArtifactRegistryLivenessRequestedCloudEvent{}),
		"ArtifactRegistryLivenessPassedCloudEvent":     reflect.TypeOf(release.ArtifactRegistryLivenessPassedCloudEvent{}),
		"ArtifactRegistryLivenessFailedCloudEvent":     reflect.TypeOf(release.ArtifactRegistryLivenessFailedCloudEvent{}),
		"ServiceBrokerLivenessRequestedCloudEvent":     reflect.TypeOf(broker.ServiceBrokerLivenessRequestedCloudEvent{}),
		"ServiceBrokerLivenessPassedCloudEvent":        reflect.TypeOf(broker.ServiceBrokerLivenessPassedCloudEvent{}),
		"ServiceBrokerLivenessFailedCloudEvent":        reflect.TypeOf(broker.ServiceBrokerLivenessFailedCloudEvent{}),
		"ServiceControllerLivenessRequestedCloudEvent": reflect.TypeOf(controller.ServiceControllerLivenessRequestedCloudEvent{}),
		"ServiceControllerLivenessPassedCloudEvent":    reflect.TypeOf(controller.ServiceControllerLivenessPassedCloudEvent{}),
		"ServiceControllerLivenessFailedCloudEvent":    reflect.TypeOf(controller.ServiceControllerLivenessFailedCloudEvent{}),
		"ServiceRegistryLivenessRequestedCloudEvent":   reflect.TypeOf(registry.ServiceRegistryLivenessRequestedCloudEvent{}),
		"ServiceRegistryLivenessPassedCloudEvent":      reflect.TypeOf(registry.ServiceRegistryLivenessPassedCloudEvent{}),
		"ServiceRegistryLivenessFailedCloudEvent":      reflect.TypeOf(registry.ServiceRegistryLivenessFailedCloudEvent{}),
		"TenantManagementLivenessRequestedCloudEvent":  reflect.TypeOf(tenant.TenantManagementLivenessRequestedCloudEvent{}),
		"TenantManagementLivenessPassedCloudEvent":     reflect.TypeOf(tenant.TenantManagementLivenessPassedCloudEvent{}),
		"TenantManagementLivenessFailedCloudEvent":     reflect.TypeOf(tenant.TenantManagementLivenessFailedCloudEvent{}),

		// Data Payloads - Release
		"ArtifactReleaseBaseData":       reflect.TypeOf(release.ArtifactReleaseBaseData{}),
		"ArtifactReleaseValidatedData":  reflect.TypeOf(release.ArtifactReleaseValidatedData{}),
		"ArtifactReleaseRequestedData":  reflect.TypeOf(release.ArtifactReleaseRequestedData{}),
		"ArtifactReleaseRejectedData":   reflect.TypeOf(release.ArtifactReleaseRejectedData{}),
		"ArtifactReleasePublishedData":  reflect.TypeOf(release.ArtifactReleasePublishedData{}),
		"ArtifactReleaseDeprecatedData": reflect.TypeOf(release.ArtifactReleaseDeprecatedData{}),

		// Shared Models
		"ReleaseSource":           reflect.TypeOf(lib.ReleaseSource{}),
		"ReleaseSourceRepository": reflect.TypeOf(lib.ReleaseSourceRepository{}),
		"ReleaseSourceBuildArg":   reflect.TypeOf(lib.ReleaseSourceBuildArg{}),
		"ReleaseTarget":           reflect.TypeOf(lib.ReleaseTarget{}),
		"ImageTarget":             reflect.TypeOf(lib.ImageTarget{}),
		"ReleaseImagePushTarget":  reflect.TypeOf(lib.ReleaseImagePushTarget{}),
		"ReleaseImagePullTarget":  reflect.TypeOf(lib.ReleaseImagePullTarget{}),

		// Data Payloads - Build
		"ArtifactBuildBaseData":      reflect.TypeOf(build.ArtifactBuildBaseData{}),
		"BuildSourceInfo":            reflect.TypeOf(build.BuildSourceInfo{}),
		"ArtifactBuildRequestedData": reflect.TypeOf(build.ArtifactBuildRequestedData{}),
		"ArtifactBuildStartedData":   reflect.TypeOf(build.ArtifactBuildStartedData{}),
		"ArtifactBuildSucceededData": reflect.TypeOf(build.ArtifactBuildSucceededData{}),
		"ArtifactBuildFailedData":    reflect.TypeOf(build.ArtifactBuildFailedData{}),

		// Data Payloads - Broker
		"BrokerUpdateBaseData":      reflect.TypeOf(broker.BrokerUpdateBaseData{}),
		"BrokerUpdateRequestedData": reflect.TypeOf(broker.BrokerUpdateRequestedData{}),
		"BrokerUpdateSucceededData": reflect.TypeOf(broker.BrokerUpdateSucceededData{}),
		"BrokerUpdateFailedData":    reflect.TypeOf(broker.BrokerUpdateFailedData{}),
		"BrokerUpdateRejectedData":  reflect.TypeOf(broker.BrokerUpdateRejectedData{}),

		// Data Payloads - Controller
		"ControllerUpdateBaseData":      reflect.TypeOf(controller.ControllerUpdateBaseData{}),
		"ControllerUpdateRequestedData": reflect.TypeOf(controller.ControllerUpdateRequestedData{}),
		"ControllerUpdateSucceededData": reflect.TypeOf(controller.ControllerUpdateSucceededData{}),
		"ControllerUpdateFailedData":    reflect.TypeOf(controller.ControllerUpdateFailedData{}),
		"ControllerUpdateRejectedData":  reflect.TypeOf(controller.ControllerUpdateRejectedData{}),

		// Plugin Manifest
		"PluginManifest":                              reflect.TypeOf(lib.PluginManifest{}),
		"PluginManifestMetadata":                      reflect.TypeOf(lib.PluginManifestMetadata{}),
		"PluginManifestSpec":                          reflect.TypeOf(lib.PluginManifestSpec{}),
		"PluginManifestCompatibility":                 reflect.TypeOf(lib.PluginManifestCompatibility{}),
		"PluginManifestInterfaces":                    reflect.TypeOf(lib.PluginManifestInterfaces{}),
		"PluginManifestREST":                          reflect.TypeOf(lib.PluginManifestREST{}),
		"PluginManifestRestEndpoint":                  reflect.TypeOf(lib.PluginManifestRestEndpoint{}),
		"PluginManifestEvents":                        reflect.TypeOf(lib.PluginManifestEvents{}),
		"PluginManifestEventDescriptor":               reflect.TypeOf(lib.PluginManifestEventDescriptor{}),
		"PluginManifestDependencies":                  reflect.TypeOf(lib.PluginManifestDependencies{}),
		"PluginManifestDependency":                    reflect.TypeOf(lib.PluginManifestDependency{}),
		"PluginManifestPermissions":                   reflect.TypeOf(lib.PluginManifestPermissions{}),
		"PluginManifestPermissionDataAccess":          reflect.TypeOf(lib.PluginManifestPermissionDataAccess{}),
		"PluginManifestConfiguration":                 reflect.TypeOf(lib.PluginManifestConfiguration{}),
		"PluginManifestHealthProbes":                  reflect.TypeOf(lib.PluginManifestHealthProbes{}),
		"ReplicaConfiguration":                        reflect.TypeOf(lib.ReplicaConfiguration{}),
		"PluginManifestResources":                     reflect.TypeOf(lib.PluginManifestResources{}),
		"PluginManifestEnvironmentVariable":           reflect.TypeOf(lib.PluginManifestEnvironmentVariable{}),
		"PluginManifestEnvironmentVariableFromSecret": reflect.TypeOf(lib.PluginManifestEnvironmentVariableFromSecret{}),
		"PluginManifestObservability":                 reflect.TypeOf(lib.PluginManifestObservability{}),

		// Data Payloads - Tenant
		"TenantUser":           reflect.TypeOf(tenant.TenantUser{}),
		"TenantStatus":         reflect.TypeOf(tenant.TenantStatus{}),
		"TenantBaseData":       reflect.TypeOf(tenant.TenantBaseData{}),
		"TenantRegisteredData": reflect.TypeOf(tenant.TenantRegisteredData{}),

		// Data Payloads - Liveness
		"LivenessRequestedData": reflect.TypeOf(build.LivenessRequestedData{}),
		"LivenessPassedData":    reflect.TypeOf(build.LivenessPassedData{}),
		"LivenessFailedData":    reflect.TypeOf(build.LivenessFailedData{}),
	}
}

func TestAsyncAPISchemaParity(t *testing.T) {
	doc := loadAsyncAPIDoc(t)
	reg := registeredSchemas()

	// Verify every message references a registered CloudEvent schema and its title matches the type enum.
	for msgName, msg := range doc.Messages {
		t.Run("message/"+msgName, func(t *testing.T) {
			assert := a.New(t)
			schemaName := strings.TrimPrefix(msg.PayloadRef, "#/components/schemas/")
			require.NotEmpty(t, schemaName, "message %s missing payload $ref", msgName)

			_, registered := reg[schemaName]
			assert.True(registered, "message %s payload schema %s is not registered in Go parity map", msgName, schemaName)

			schema, ok := doc.Schemas[schemaName]
			require.True(t, ok, "schema %s not found in asyncapi.yaml", schemaName)
			typeProp, ok := schema.Properties["type"]
			require.True(t, ok, "schema %s missing type property", schemaName)
			assert.Equal([]string{msg.Title}, typeProp.Enum, "message %s title must match schema type enum", msgName)
		})
	}

	// Verify every object schema in asyncapi.yaml is registered and matches its Go struct.
	for schemaName, schema := range doc.Schemas {
		if schemaName == "EventID" {
			continue // primitive string pattern schema
		}
		t.Run("schema/"+schemaName, func(t *testing.T) {
			goType, ok := reg[schemaName]
			require.True(t, ok, "schema %s in asyncapi.yaml has no registered Go struct", schemaName)

			mismatches := verifySchemaParity(schemaName, schema, goType, doc.Schemas)
			a.Empty(t, mismatches, "schema parity mismatches for %s:\n%s", schemaName, strings.Join(mismatches, "\n"))
		})
	}

	// Verify every registered Go struct corresponds to an actual schema in asyncapi.yaml.
	for schemaName := range reg {
		_, ok := doc.Schemas[schemaName]
		a.True(t, ok, "registered Go struct for %s has no matching schema in asyncapi.yaml", schemaName)
	}
}

func TestAsyncAPIParity_DetectsMismatches(t *testing.T) {
	doc := loadAsyncAPIDoc(t)
	assert := a.New(t)

	t.Run("detects missing required validator tag", func(t *testing.T) {
		type brokenReleaseBase struct {
			ReleaseID  string `json:"releaseId" validate:"eventid"` // missing required
			ArtifactID string `json:"artifactId" validate:"required,eventid"`
		}
		errs := verifySchemaParity(
			"ArtifactReleaseBaseData",
			doc.Schemas["ArtifactReleaseBaseData"],
			reflect.TypeOf(brokenReleaseBase{}),
			doc.Schemas,
		)
		assert.NotEmpty(errs)
		assert.Contains(strings.Join(errs, "\n"), "lacks required validation")
	})

	t.Run("detects json tag typo mismatch", func(t *testing.T) {
		type brokenReleaseSource struct {
			Repository        lib.ReleaseSourceRepository `json:"repository" validate:"required"`
			SourceRevisionRev string                      `json:"sourceRevisionRev"` // typo
			SourceRevision    string                      `json:"sourceRevision" validate:"required"`
			ManifestFilePath  *string                     `json:"manifestFilePath,omitempty"`
			DockerContextPath *string                     `json:"dockerContextPath,omitempty"`
			DockerfilePath    *string                     `json:"dockerfilePath,omitempty"`
			BuildArgs         []lib.ReleaseSourceBuildArg `json:"buildArgs,omitempty"`
		}
		errs := verifySchemaParity(
			"ReleaseSource",
			doc.Schemas["ReleaseSource"],
			reflect.TypeOf(brokenReleaseSource{}),
			doc.Schemas,
		)
		assert.NotEmpty(errs)
		assert.Contains(strings.Join(errs, "\n"), "sourceRevisionRef")
		assert.Contains(strings.Join(errs, "\n"), "sourceRevisionRev")
	})

	t.Run("detects enum mismatch", func(t *testing.T) {
		type brokenStatus struct {
			Value string `json:"value" validate:"required,oneof=active deleted"`
		}
		errs := verifySchemaParity(
			"TenantStatus",
			doc.Schemas["TenantStatus"],
			reflect.TypeOf(brokenStatus{}),
			doc.Schemas,
		)
		assert.NotEmpty(errs)
		assert.Contains(strings.Join(errs, "\n"), "enum mismatch")
	})

	t.Run("detects format mismatch", func(t *testing.T) {
		type brokenTenantUser struct {
			UserID     string `json:"userId" validate:"required,eventid"`
			FirstName  string `json:"firstName" validate:"required"`
			SecondName string `json:"secondName" validate:"required"`
			Email      string `json:"email" validate:"required"` // missing email format
		}
		errs := verifySchemaParity(
			"TenantUser",
			doc.Schemas["TenantUser"],
			reflect.TypeOf(brokenTenantUser{}),
			doc.Schemas,
		)
		assert.NotEmpty(errs)
		assert.Contains(strings.Join(errs, "\n"), "lacks email validator")
	})
}

func TestAsyncAPI_CanonicalDataSchemaRegistryParity(t *testing.T) {
	doc := loadAsyncAPIDoc(t)
	checked := 0
	for schemaName, schema := range doc.Schemas {
		typeProp, ok := schema.Properties["type"]
		if !ok || len(typeProp.Enum) == 0 {
			continue
		}
		for _, eventType := range typeProp.Enum {
			got, exists := lib.DefaultDataSchema(eventType)
			require.True(t, exists, "asyncapi schema %s event type %q missing from lib.DefaultDataSchema", schemaName, eventType)
			a.Equal(t, lib.DefaultDataSchemaPrefix+eventType, got)
			checked++
		}
	}
	require.GreaterOrEqual(t, checked, 38, "expected all canonical AsyncAPI event types to be verified")
}
