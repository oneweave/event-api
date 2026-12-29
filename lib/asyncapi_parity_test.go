package lib_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/broker"
	"github.com/oneweave/event-api/v2/lib/build"
	"github.com/oneweave/event-api/v2/lib/controller"
	"github.com/oneweave/event-api/v2/lib/infra"
	"github.com/oneweave/event-api/v2/lib/registry"
	"github.com/oneweave/event-api/v2/lib/release"
	"github.com/oneweave/event-api/v2/lib/tenant"
	"github.com/oneweave/event-api/v2/lib/vcs"
	eventid "github.com/oneweave/event-id"
	"github.com/santhosh-tekuri/jsonschema/v6"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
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

		// Enum parity (check field-level tokens before `dive`, and item-level tokens after `dive`)
		fieldToks := gf.ValidateToks
		var itemToks []string
		if diveIdx := slices.Index(gf.ValidateToks, "dive"); diveIdx >= 0 {
			fieldToks = gf.ValidateToks[:diveIdx]
			itemToks = gf.ValidateToks[diveIdx+1:]
		}
		if len(resolvedProp.Enum) > 0 {
			expected := append([]string(nil), resolvedProp.Enum...)
			slices.Sort(expected)

			if eqVal, ok := hasTokenPrefix(fieldToks, "eq="); ok {
				if len(expected) != 1 || expected[0] != eqVal {
					errs = append(errs, fmt.Sprintf("%s.%s: enum mismatch: asyncapi=%v go eq=%q", schemaName, propName, expected, eqVal))
				}
			} else if oneofVal, ok := hasTokenPrefix(fieldToks, "oneof="); ok {
				actual := strings.Fields(oneofVal)
				slices.Sort(actual)
				if !slices.Equal(expected, actual) {
					errs = append(errs, fmt.Sprintf("%s.%s: enum mismatch: asyncapi=%v go oneof=%v", schemaName, propName, expected, actual))
				}
			} else {
				errs = append(errs, fmt.Sprintf("%s.%s: has enum %v in asyncapi.yaml but Go field %s lacks eq=/oneof= validator (validate=%q)", schemaName, propName, expected, gf.GoName, gf.ValidateTag))
			}
		} else {
			if eqVal, ok := hasTokenPrefix(fieldToks, "eq="); ok {
				errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented eq=%q validator not in asyncapi.yaml", schemaName, propName, gf.GoName, eqVal))
			}
			if oneofVal, ok := hasTokenPrefix(fieldToks, "oneof="); ok {
				errs = append(errs, fmt.Sprintf("%s.%s: Go field %s has undocumented oneof=%q validator not in asyncapi.yaml", schemaName, propName, gf.GoName, oneofVal))
			}
		}
		if resolvedProp.Items != nil && len(resolvedProp.Items.Enum) > 0 {
			expected := append([]string(nil), resolvedProp.Items.Enum...)
			slices.Sort(expected)
			if eqVal, ok := hasTokenPrefix(itemToks, "eq="); ok {
				if len(expected) != 1 || expected[0] != eqVal {
					errs = append(errs, fmt.Sprintf("%s.%s.items: enum mismatch: asyncapi=%v go eq=%q", schemaName, propName, expected, eqVal))
				}
			} else if oneofVal, ok := hasTokenPrefix(itemToks, "oneof="); ok {
				actual := strings.Fields(oneofVal)
				slices.Sort(actual)
				if !slices.Equal(expected, actual) {
					errs = append(errs, fmt.Sprintf("%s.%s.items: enum mismatch: asyncapi=%v go oneof=%v", schemaName, propName, expected, actual))
				}
			} else {
				errs = append(errs, fmt.Sprintf("%s.%s.items: has enum %v in asyncapi.yaml but Go field %s lacks post-dive eq=/oneof= validator (validate=%q)", schemaName, propName, expected, gf.GoName, gf.ValidateTag))
			}
		} else {
			if eqVal, ok := hasTokenPrefix(itemToks, "eq="); ok {
				errs = append(errs, fmt.Sprintf("%s.%s.items: Go field %s has undocumented post-dive eq=%q validator not in asyncapi.yaml", schemaName, propName, gf.GoName, eqVal))
			}
			if oneofVal, ok := hasTokenPrefix(itemToks, "oneof="); ok {
				errs = append(errs, fmt.Sprintf("%s.%s.items: Go field %s has undocumented post-dive oneof=%q validator not in asyncapi.yaml", schemaName, propName, gf.GoName, oneofVal))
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
		"ArtifactRegisteredCloudEvent":        reflect.TypeOf(release.ArtifactRegisteredCloudEvent{}),
		"ArtifactUpdatedCloudEvent":           reflect.TypeOf(release.ArtifactUpdatedCloudEvent{}),
		"ArtifactDeletedCloudEvent":           reflect.TypeOf(release.ArtifactDeletedCloudEvent{}),
		"ArtifactReleaseCreatedCloudEvent":    reflect.TypeOf(release.ArtifactReleaseCreatedCloudEvent{}),
		"ArtifactReleaseUpdatedCloudEvent":    reflect.TypeOf(release.ArtifactReleaseUpdatedCloudEvent{}),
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
		"BrokerUpdateRequestedCloudEvent":  reflect.TypeOf(broker.BrokerUpdateRequestedCloudEvent{}),
		"BrokerUpdateSucceededCloudEvent":  reflect.TypeOf(broker.BrokerUpdateSucceededCloudEvent{}),
		"BrokerUpdateFailedCloudEvent":     reflect.TypeOf(broker.BrokerUpdateFailedCloudEvent{}),
		"BrokerUpdateRejectedCloudEvent":   reflect.TypeOf(broker.BrokerUpdateRejectedCloudEvent{}),
		"BrokerRemovalRequestedCloudEvent": reflect.TypeOf(broker.BrokerRemovalRequestedCloudEvent{}),
		"BrokerRemovalSucceededCloudEvent": reflect.TypeOf(broker.BrokerRemovalSucceededCloudEvent{}),
		"BrokerRemovalFailedCloudEvent":    reflect.TypeOf(broker.BrokerRemovalFailedCloudEvent{}),
		"BrokerRemovalRejectedCloudEvent":  reflect.TypeOf(broker.BrokerRemovalRejectedCloudEvent{}),

		// CloudEvent Envelopes - Controller
		"ControllerDeploymentRequestedCloudEvent":        reflect.TypeOf(controller.ControllerDeploymentRequestedCloudEvent{}),
		"ControllerDeploymentStartedCloudEvent":          reflect.TypeOf(controller.ControllerDeploymentStartedCloudEvent{}),
		"ControllerDeploymentSucceededCloudEvent":        reflect.TypeOf(controller.ControllerDeploymentSucceededCloudEvent{}),
		"ControllerDeploymentFailedCloudEvent":           reflect.TypeOf(controller.ControllerDeploymentFailedCloudEvent{}),
		"ControllerDeploymentRetiredCloudEvent":          reflect.TypeOf(controller.ControllerDeploymentRetiredCloudEvent{}),
		"ControllerDeploymentRejectedCloudEvent":         reflect.TypeOf(controller.ControllerDeploymentRejectedCloudEvent{}),
		"ControllerDeploymentRemovalRequestedCloudEvent": reflect.TypeOf(controller.ControllerDeploymentRemovalRequestedCloudEvent{}),
		"ControllerDeploymentRemovalSucceededCloudEvent": reflect.TypeOf(controller.ControllerDeploymentRemovalSucceededCloudEvent{}),
		"ControllerDeploymentRemovalFailedCloudEvent":    reflect.TypeOf(controller.ControllerDeploymentRemovalFailedCloudEvent{}),
		"ControllerDeploymentRemovalRejectedCloudEvent":  reflect.TypeOf(controller.ControllerDeploymentRemovalRejectedCloudEvent{}),

		// CloudEvent Envelopes - Tenant
		"TenantRegisteredCloudEvent": reflect.TypeOf(tenant.TenantRegisteredCloudEvent{}),
		"TenantUpdatedCloudEvent":    reflect.TypeOf(tenant.TenantUpdatedCloudEvent{}),

		// CloudEvent Envelopes - Registry
		"RegistryServiceUpdatedCloudEvent": reflect.TypeOf(registry.RegistryServiceUpdatedCloudEvent{}),
		"RegistryServiceRetiredCloudEvent": reflect.TypeOf(registry.RegistryServiceRetiredCloudEvent{}),

		// CloudEvent Envelopes - VCS
		"VcsTagCreatedCloudEvent":       reflect.TypeOf(vcs.VcsTagCreatedCloudEvent{}),
		"VcsReleasePublishedCloudEvent": reflect.TypeOf(vcs.VcsReleasePublishedCloudEvent{}),
		"VcsBranchPushedCloudEvent":     reflect.TypeOf(vcs.VcsBranchPushedCloudEvent{}),

		// CloudEvent Envelopes - Infra
		"InfraUpdateRequestedCloudEvent":  reflect.TypeOf(infra.InfraUpdateRequestedCloudEvent{}),
		"InfraUpdateStartedCloudEvent":    reflect.TypeOf(infra.InfraUpdateStartedCloudEvent{}),
		"InfraUpdateSucceededCloudEvent":  reflect.TypeOf(infra.InfraUpdateSucceededCloudEvent{}),
		"InfraUpdateFailedCloudEvent":     reflect.TypeOf(infra.InfraUpdateFailedCloudEvent{}),
		"InfraRemovalRequestedCloudEvent": reflect.TypeOf(infra.InfraRemovalRequestedCloudEvent{}),
		"InfraRemovalStartedCloudEvent":   reflect.TypeOf(infra.InfraRemovalStartedCloudEvent{}),
		"InfraRemovalSucceededCloudEvent": reflect.TypeOf(infra.InfraRemovalSucceededCloudEvent{}),
		"InfraRemovalFailedCloudEvent":    reflect.TypeOf(infra.InfraRemovalFailedCloudEvent{}),

		// CloudEvent Envelopes - Liveness
		"ArtifactBuilderLivenessRequestedCloudEvent":   reflect.TypeOf(build.ArtifactBuilderLivenessRequestedCloudEvent{}),
		"ArtifactBuilderLivenessPassedCloudEvent":      reflect.TypeOf(build.ArtifactBuilderLivenessPassedCloudEvent{}),
		"ArtifactBuilderLivenessFailedCloudEvent":      reflect.TypeOf(build.ArtifactBuilderLivenessFailedCloudEvent{}),
		"ArtifactRegistryLivenessRequestedCloudEvent":  reflect.TypeOf(release.ArtifactRegistryLivenessRequestedCloudEvent{}),
		"ArtifactRegistryLivenessPassedCloudEvent":     reflect.TypeOf(release.ArtifactRegistryLivenessPassedCloudEvent{}),
		"ArtifactRegistryLivenessFailedCloudEvent":     reflect.TypeOf(release.ArtifactRegistryLivenessFailedCloudEvent{}),
		"InfraManagementLivenessRequestedCloudEvent":   reflect.TypeOf(infra.InfraManagementLivenessRequestedCloudEvent{}),
		"InfraManagementLivenessPassedCloudEvent":      reflect.TypeOf(infra.InfraManagementLivenessPassedCloudEvent{}),
		"InfraManagementLivenessFailedCloudEvent":      reflect.TypeOf(infra.InfraManagementLivenessFailedCloudEvent{}),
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
		"ServiceVcsLivenessRequestedCloudEvent":        reflect.TypeOf(vcs.ServiceVcsLivenessRequestedCloudEvent{}),
		"ServiceVcsLivenessPassedCloudEvent":           reflect.TypeOf(vcs.ServiceVcsLivenessPassedCloudEvent{}),
		"ServiceVcsLivenessFailedCloudEvent":           reflect.TypeOf(vcs.ServiceVcsLivenessFailedCloudEvent{}),

		// Data Payloads - Release
		"ArtifactRegisteredData":        reflect.TypeOf(release.ArtifactRegisteredData{}),
		"ArtifactUpdatedData":           reflect.TypeOf(release.ArtifactUpdatedData{}),
		"ArtifactDeletedData":           reflect.TypeOf(release.ArtifactDeletedData{}),
		"ArtifactReleaseCreatedData":    reflect.TypeOf(release.ArtifactReleaseCreatedData{}),
		"ArtifactReleaseUpdatedData":    reflect.TypeOf(release.ArtifactReleaseUpdatedData{}),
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
		"BrokerUpdateBaseData":       reflect.TypeOf(broker.BrokerUpdateBaseData{}),
		"BrokerUpdateRequestedData":  reflect.TypeOf(broker.BrokerUpdateRequestedData{}),
		"BrokerUpdateSucceededData":  reflect.TypeOf(broker.BrokerUpdateSucceededData{}),
		"BrokerUpdateFailedData":     reflect.TypeOf(broker.BrokerUpdateFailedData{}),
		"BrokerUpdateRejectedData":   reflect.TypeOf(broker.BrokerUpdateRejectedData{}),
		"BrokerRemovalBaseData":      reflect.TypeOf(broker.BrokerRemovalBaseData{}),
		"BrokerRemovalRequestedData": reflect.TypeOf(broker.BrokerRemovalRequestedData{}),
		"BrokerRemovalSucceededData": reflect.TypeOf(broker.BrokerRemovalSucceededData{}),
		"BrokerRemovalFailedData":    reflect.TypeOf(broker.BrokerRemovalFailedData{}),
		"BrokerRemovalRejectedData":  reflect.TypeOf(broker.BrokerRemovalRejectedData{}),

		// Data Payloads - Controller
		"ControllerDeploymentBaseData":             reflect.TypeOf(controller.ControllerDeploymentBaseData{}),
		"ControllerDeploymentRequestedData":        reflect.TypeOf(controller.ControllerDeploymentRequestedData{}),
		"ControllerDeploymentStartedData":          reflect.TypeOf(controller.ControllerDeploymentStartedData{}),
		"ControllerDeploymentSucceededData":        reflect.TypeOf(controller.ControllerDeploymentSucceededData{}),
		"ControllerDeploymentFailedData":           reflect.TypeOf(controller.ControllerDeploymentFailedData{}),
		"ControllerDeploymentRetiredData":          reflect.TypeOf(controller.ControllerDeploymentRetiredData{}),
		"ControllerDeploymentRejectedData":         reflect.TypeOf(controller.ControllerDeploymentRejectedData{}),
		"ControllerDeploymentRemovalRequestedData": reflect.TypeOf(controller.ControllerDeploymentRemovalRequestedData{}),
		"ControllerDeploymentRemovalSucceededData": reflect.TypeOf(controller.ControllerDeploymentRemovalSucceededData{}),
		"ControllerDeploymentRemovalFailedData":    reflect.TypeOf(controller.ControllerDeploymentRemovalFailedData{}),
		"ControllerDeploymentRemovalRejectedData":  reflect.TypeOf(controller.ControllerDeploymentRemovalRejectedData{}),

		// Plugin Manifest
		"PluginManifest":                              reflect.TypeOf(lib.PluginManifest{}),
		"PluginManifestMetadata":                      reflect.TypeOf(lib.PluginManifestMetadata{}),
		"PluginManifestSpec":                          reflect.TypeOf(lib.PluginManifestSpec{}),
		"PluginManifestCompatibility":                 reflect.TypeOf(lib.PluginManifestCompatibility{}),
		"PluginManifestInterfaces":                    reflect.TypeOf(lib.PluginManifestInterfaces{}),
		"PluginManifestREST":                          reflect.TypeOf(lib.PluginManifestREST{}),
		"PluginManifestRESTEndpoints":                 reflect.TypeOf(lib.PluginManifestRESTEndpoints{}),
		"PluginManifestRestEndpoint":                  reflect.TypeOf(lib.PluginManifestRestEndpoint{}),
		"PluginManifestEvents":                        reflect.TypeOf(lib.PluginManifestEvents{}),
		"PluginManifestEventDeclarations":             reflect.TypeOf(lib.PluginManifestEventDeclarations{}),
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
		"PluginManifestProvenance":                    reflect.TypeOf(lib.PluginManifestProvenance{}),

		// Data Payloads - Tenant
		"TenantUser":           reflect.TypeOf(tenant.TenantUser{}),
		"TenantStatus":         reflect.TypeOf(tenant.TenantStatus{}),
		"TenantBaseData":       reflect.TypeOf(tenant.TenantBaseData{}),
		"TenantRegisteredData": reflect.TypeOf(tenant.TenantRegisteredData{}),

		// Data Payloads - Registry
		"RegistryServiceVersion":     reflect.TypeOf(registry.RegistryServiceVersion{}),
		"RegistryServiceUpdatedData": reflect.TypeOf(registry.RegistryServiceUpdatedData{}),
		"RegistryServiceRetiredData": reflect.TypeOf(registry.RegistryServiceRetiredData{}),

		// Data Payloads - VCS
		"VcsBaseData":             reflect.TypeOf(vcs.VcsBaseData{}),
		"VcsReleasePublishedData": reflect.TypeOf(vcs.VcsReleasePublishedData{}),
		"VcsBranchPushedData":     reflect.TypeOf(vcs.VcsBranchPushedData{}),

		// Data Payloads - Infra
		"InfraPubSubTopicOperation":      reflect.TypeOf(infra.InfraPubSubTopicOperation{}),
		"InfraPubSubIamBindingOperation": reflect.TypeOf(infra.InfraPubSubIamBindingOperation{}),
		"InfraUpdateBaseData":            reflect.TypeOf(infra.InfraUpdateBaseData{}),
		"InfraUpdateRequestedData":       reflect.TypeOf(infra.InfraUpdateRequestedData{}),
		"InfraUpdateStartedData":         reflect.TypeOf(infra.InfraUpdateStartedData{}),
		"InfraUpdateSucceededData":       reflect.TypeOf(infra.InfraUpdateSucceededData{}),
		"InfraUpdateFailedData":          reflect.TypeOf(infra.InfraUpdateFailedData{}),
		"InfraRemovalBaseData":           reflect.TypeOf(infra.InfraRemovalBaseData{}),
		"InfraRemovalRequestedData":      reflect.TypeOf(infra.InfraRemovalRequestedData{}),
		"InfraRemovalStartedData":        reflect.TypeOf(infra.InfraRemovalStartedData{}),
		"InfraRemovalSucceededData":      reflect.TypeOf(infra.InfraRemovalSucceededData{}),
		"InfraRemovalFailedData":         reflect.TypeOf(infra.InfraRemovalFailedData{}),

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
		if schemaName == "EventID" || schemaName == "ReleaseStatus" ||
			schemaName == "InfraPubSubTopicAction" || schemaName == "InfraPubSubIamRole" || schemaName == "InfraPubSubIamAction" {
			continue // primitive string schema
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

const parityTestSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func normalizeNullableSchemas(v any) {
	switch node := v.(type) {
	case map[string]any:
		if nullable, ok := node["nullable"].(bool); ok && nullable {
			if t, ok := node["type"].(string); ok {
				node["type"] = []any{t, "null"}
			}
		}
		for _, child := range node {
			normalizeNullableSchemas(child)
		}
	case []any:
		for _, item := range node {
			normalizeNullableSchemas(item)
		}
	}
}

func newAsyncAPISchemaCompiler(t *testing.T) *jsonschema.Compiler {
	t.Helper()
	rawYAML, err := os.ReadFile(filepath.Join("..", "asyncapi.yaml"))
	require.NoError(t, err, "read asyncapi.yaml")

	var root map[string]any
	require.NoError(t, yaml.Unmarshal(rawYAML, &root), "unmarshal asyncapi.yaml")
	normalizeNullableSchemas(root)

	rawJSON, err := json.Marshal(root)
	require.NoError(t, err, "marshal asyncapi.yaml as JSON")

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawJSON))
	require.NoError(t, err, "decode asyncapi JSON resource")

	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	require.NoError(t, compiler.AddResource("asyncapi.json", doc), "register asyncapi.json resource")
	return compiler
}

func compileAsyncAPISchema(t *testing.T, compiler *jsonschema.Compiler, schemaName string) *jsonschema.Schema {
	t.Helper()
	compiled, err := compiler.Compile("asyncapi.json#/components/schemas/" + schemaName)
	require.NoError(t, err, "compile JSON schema for %s", schemaName)
	return compiled
}

func validateValueAgainstSchema(t *testing.T, schema *jsonschema.Schema, value any) error {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err, "marshal fixture to JSON")
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	require.NoError(t, err, "decode marshaled JSON fixture")
	return schema.Validate(inst)
}

func validateRawYAMLAgainstSchema(t *testing.T, schema *jsonschema.Schema, rawYAML []byte) error {
	t.Helper()
	var parsed any
	require.NoError(t, yaml.Unmarshal(rawYAML, &parsed), "unmarshal raw YAML fixture")
	rawJSON, err := json.Marshal(parsed)
	require.NoError(t, err, "marshal raw YAML fixture to JSON")
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawJSON))
	require.NoError(t, err, "decode raw YAML fixture JSON")
	return schema.Validate(inst)
}

func ptr[T any](v T) *T {
	return &v
}

func newEventIDForTest(t *testing.T, prefix string) string {
	t.Helper()
	id, err := eventid.New(prefix)
	require.NoError(t, err, "generate eventid for prefix %s", prefix)
	return id
}

func validSchemaFixtures(t *testing.T) map[string]any {
	t.Helper()

	releaseID := newEventIDForTest(t, release.Prefix)
	artifactID := newEventIDForTest(t, "art")
	buildID := newEventIDForTest(t, build.Prefix)
	brokerID := newEventIDForTest(t, broker.Prefix)
	serviceID := newEventIDForTest(t, "svc")
	requestID := newEventIDForTest(t, "req")
	ctlID := newEventIDForTest(t, controller.Prefix)
	tenantID := newEventIDForTest(t, tenant.Prefix)
	userID := newEventIDForTest(t, "usr")

	// Shared models
	repo := lib.NewReleaseSourceRepository()
	repo.URL = "https://github.com/oneweave/example.git"
	repo.CredentialRef = ptr("secrets/git-creds")

	buildArg := lib.NewReleaseSourceBuildArg()
	buildArg.Name = "GO_VERSION"
	buildArg.Value = ptr("1.26")

	relSource := lib.NewReleaseSource()
	relSource.Repository = repo
	relSource.SourceRevisionRef = ptr("refs/heads/main")
	relSource.SourceRevision = "abc1234"
	relSource.BuildArgs = []lib.ReleaseSourceBuildArg{buildArg}

	imgTarget := lib.NewImageTarget()
	imgTarget.Name = "example-image"
	imgTarget.BaseURL = "gcr.io/"
	imgTarget.Namespace = "oneweave/"
	imgTarget.Tags = []string{"v1.0.0"}
	imgTarget.CredentialRef = ptr("secrets/oci-creds")

	pushTarget := lib.ReleaseImagePushTarget{ImageTarget: imgTarget}
	pullTarget := lib.ReleaseImagePullTarget{ImageTarget: imgTarget}

	relTarget := lib.NewReleaseTarget()
	relTarget.PublicVersion = "1.0.0"
	relTarget.ImagePushTarget = pushTarget

	// Plugin manifest models
	restEndpoint := lib.NewPluginManifestRestEndpoint()
	restEndpoint.Path = "/v1/items"
	restEndpoint.Methods = []string{"GET", "POST"}
	restEndpoint.AllowAnonymous = ptr(false)

	eventDesc := lib.NewPluginManifestEventDescriptor()
	eventDesc.Name = "artifact.release.published.v1"
	eventDesc.RequiresCapabilities = []string{"events:read"}
	eventDesc.Required = ptr(true)

	dep := lib.NewPluginManifestDependency()
	dep.Name = "artifact-registry"
	dep.Version = "1.0.0"
	dep.CompatibilityRule = ptr("minor")

	dataAccess := lib.NewPluginManifestPermissionDataAccess()
	dataAccess.Owns = []string{"releases"}
	dataAccess.DependsOn = []string{"tenants"}

	envVar := lib.NewPluginManifestEnvironmentVariable()
	envVar.Key = "LOG_LEVEL"
	envVar.Value = ptr("info")
	envVar.Description = ptr("Application log level")

	envSecret := lib.NewPluginManifestEnvironmentVariableFromSecret()
	envSecret.Key = "DB_PASSWORD"
	envSecret.Secret = "db-password-secret"
	envSecret.Description = ptr("Database password")

	health := lib.NewPluginManifestHealthProbes()
	replicas := lib.NewReplicaConfiguration()
	resources := lib.NewPluginManifestResources()
	observability := lib.NewPluginManifestObservability()
	observability.Logs = "json"
	observability.Metrics = "/metrics"
	observability.Tracing = "otlp"
	observability.CorrelationIdHeader = "X-Correlation-ID"

	compat := lib.NewPluginManifestCompatibility()
	restEndpoints := lib.NewPluginManifestRESTEndpoints()
	restEndpoints.Public = []lib.PluginManifestRestEndpoint{restEndpoint}
	rest := lib.NewPluginManifestREST()
	rest.Spec = ptr("./openapi.yaml")
	rest.Endpoints = restEndpoints
	eventDecls := lib.NewPluginManifestEventDeclarations()
	eventDecls.Publishes = []lib.PluginManifestEventDescriptor{eventDesc}
	events := lib.NewPluginManifestEvents()
	events.Spec = ptr("./asyncapi.yaml")
	events.Events = eventDecls
	interfaces := lib.NewPluginManifestInterfaces()
	interfaces.REST = rest
	interfaces.Events = events
	deps := lib.NewPluginManifestDependencies()
	deps.Services = []lib.PluginManifestDependency{dep}
	perms := lib.NewPluginManifestPermissions()
	perms.DataAccess = dataAccess
	cfg := lib.NewPluginManifestConfiguration()
	cfg.Health = health
	cfg.Replicas = replicas
	cfg.Resources = resources
	cfg.EnvironmentVariables = []lib.PluginManifestEnvironmentVariable{envVar}
	cfg.EnvironmentVariablesFromSecrets = []lib.PluginManifestEnvironmentVariableFromSecret{envSecret}

	metadata := lib.NewPluginManifestMetadata()
	metadata.Namespace = "core"
	metadata.Name = "example-plugin"
	metadata.Version = "1.0.0"
	metadata.Description = ptr("Example plugin")
	metadata.Owner = ptr("platform-team")
	metadata.Documentation = "https://docs.oneweave.io/services/example-plugin"
	metadata.Annotations = map[string]string{"tier": "core"}

	provenance := lib.NewPluginManifestProvenance()
	provenance.Signature = ptr("sig-base64")
	provenance.Digest = ptr("sha256:" + parityTestSHA256)
	provenance.SourceRevision = ptr("abc1234")

	spec := lib.NewPluginManifestSpec()
	spec.Compatibility = compat
	spec.Interfaces = interfaces
	spec.Dependencies = deps
	spec.Permissions = perms
	spec.Configuration = cfg
	spec.ImagePullTarget = pullTarget
	spec.Observability = observability
	spec.Provenance = &provenance

	manifest := lib.NewPluginManifest()
	manifest.Metadata = metadata
	manifest.Spec = spec

	// Release payloads & envelopes
	relBase := release.NewArtifactReleaseBaseData()
	relBase.ReleaseID = releaseID
	relBase.ArtifactID = artifactID

	relReqData := release.NewArtifactReleaseRequestedData()
	relReqData.ArtifactReleaseBaseData = relBase
	relReqData.ReleaseSource = relSource
	relReqData.ReleaseTarget = relTarget

	relValData := release.NewArtifactReleaseValidatedData()
	relValData.ArtifactReleaseBaseData = relBase
	relValData.Manifest = manifest

	relRejData := release.NewArtifactReleaseRejectedData()
	relRejData.ArtifactReleaseBaseData = relBase
	relRejData.Reason = "policy violation"

	relPubData := release.NewArtifactReleasePublishedData()
	relPubData.ArtifactReleaseBaseData = relBase
	relPubData.ReleaseTarget = relTarget
	relPubData.Manifest = manifest

	relDepData := release.NewArtifactReleaseDeprecatedData()
	relDepData.ArtifactReleaseBaseData = relBase
	relDepData.Reason = "superseded by v2"

	relReqEv := release.NewArtifactReleaseRequestedCloudEvent()
	relReqEv.Source = "https://oneweave.io/artifact-registry"
	relReqEv.Subject = releaseID
	relReqEv.Dataschema = "https://oneweave.io/schemas/artifact.release.requested.v1"
	relReqEv.TenantID = tenantID
	relReqEv.Data = relReqData

	relValEv := release.NewArtifactReleaseValidatedCloudEvent()
	relValEv.Source = "https://oneweave.io/artifact-registry"
	relValEv.Subject = releaseID
	relValEv.Dataschema = "https://oneweave.io/schemas/artifact.release.validated.v1"
	relValEv.TenantID = tenantID
	relValEv.Data = relValData

	relRejEv := release.NewArtifactReleaseRejectedCloudEvent()
	relRejEv.Source = "https://oneweave.io/artifact-registry"
	relRejEv.Subject = releaseID
	relRejEv.Dataschema = "https://oneweave.io/schemas/artifact.release.rejected.v1"
	relRejEv.TenantID = tenantID
	relRejEv.Data = relRejData

	relPubEv := release.NewArtifactReleasePublishedCloudEvent()
	relPubEv.Source = "https://oneweave.io/artifact-registry"
	relPubEv.Subject = releaseID
	relPubEv.Dataschema = "https://oneweave.io/schemas/artifact.release.published.v1"
	relPubEv.TenantID = tenantID
	relPubEv.Data = relPubData

	relDepEv := release.NewArtifactReleaseDeprecatedCloudEvent()
	relDepEv.Source = "https://oneweave.io/artifact-registry"
	relDepEv.Subject = releaseID
	relDepEv.Dataschema = "https://oneweave.io/schemas/artifact.release.deprecated.v1"
	relDepEv.TenantID = tenantID
	relDepEv.Data = relDepData

	relRetEv := release.NewArtifactReleaseRetiredCloudEvent()
	relRetEv.Source = "https://oneweave.io/artifact-registry"
	relRetEv.Subject = releaseID
	relRetEv.Dataschema = "https://oneweave.io/schemas/artifact.release.retired.v1"
	relRetEv.TenantID = tenantID
	relRetEv.Data = relBase

	artRegData := release.NewArtifactRegisteredData()
	artRegData.ArtifactID = artifactID
	artRegData.DisplayName = "Demo Plugin"
	artRegData.Description = "Demo artifact description"
	artRegData.ArtifactSource = repo

	artUpdData := release.NewArtifactUpdatedData()
	artUpdData.ArtifactID = artifactID
	artUpdData.DisplayName = "Demo Plugin Updated"
	artUpdData.Description = "Updated artifact description"
	artUpdData.ArtifactSource = repo

	artDelData := release.NewArtifactDeletedData()
	artDelData.TenantID = tenantID
	artDelData.ArtifactID = artifactID
	artDelData.DeletedAt = "2026-12-29T12:00:00Z"

	relCreatedData := release.NewArtifactReleaseCreatedData()
	relCreatedData.ReleaseID = releaseID
	relCreatedData.ArtifactID = artifactID
	relCreatedData.PublicVersion = "1.0.0"
	relCreatedData.BuildID = buildID

	relUpdatedData := release.NewArtifactReleaseUpdatedData()
	relUpdatedData.ReleaseID = releaseID
	relUpdatedData.ArtifactID = artifactID
	relUpdatedData.PublicVersion = "1.0.0"
	relUpdatedData.Status = release.ReleaseStatusRejected
	relUpdatedData.BuildID = buildID
	relUpdatedData.FailureCode = ptr("BUILD_FAILED")
	relUpdatedData.FailureReason = ptr("container build failed")

	artRegEv := release.NewArtifactRegisteredCloudEvent()
	artRegEv.Source = "https://oneweave.io/artifact-registry"
	artRegEv.Subject = artifactID
	artRegEv.Dataschema = "uri://oneweave/schemas/events/artifact.registered.v1"
	artRegEv.TenantID = tenantID
	artRegEv.Actor = "usr_01j9example"
	artRegEv.Data = artRegData

	artUpdEv := release.NewArtifactUpdatedCloudEvent()
	artUpdEv.Source = "https://oneweave.io/artifact-registry"
	artUpdEv.Subject = artifactID
	artUpdEv.Dataschema = "uri://oneweave/schemas/events/artifact.updated.v1"
	artUpdEv.TenantID = tenantID
	artUpdEv.Actor = "usr_01j9example"
	artUpdEv.Data = artUpdData

	artDelEv := release.NewArtifactDeletedCloudEvent()
	artDelEv.Source = "https://oneweave.io/artifact-registry"
	artDelEv.Subject = artifactID
	artDelEv.Dataschema = "uri://oneweave/schemas/events/artifact.deleted.v1"
	artDelEv.TenantID = tenantID
	artDelEv.Actor = "usr_01j9example"
	artDelEv.Data = artDelData

	relCreatedEv := release.NewArtifactReleaseCreatedCloudEvent()
	relCreatedEv.Source = "https://oneweave.io/artifact-registry"
	relCreatedEv.Subject = releaseID
	relCreatedEv.Dataschema = "uri://oneweave/schemas/events/artifact.release.created.v1"
	relCreatedEv.TenantID = tenantID
	relCreatedEv.Actor = "usr_01j9example"
	relCreatedEv.Data = relCreatedData

	relUpdatedEv := release.NewArtifactReleaseUpdatedCloudEvent()
	relUpdatedEv.Source = "https://oneweave.io/artifact-registry"
	relUpdatedEv.Subject = releaseID
	relUpdatedEv.Dataschema = "uri://oneweave/schemas/events/artifact.release.updated.v1"
	relUpdatedEv.TenantID = tenantID
	relUpdatedEv.Actor = "usr_01j9example"
	relUpdatedEv.Data = relUpdatedData

	// Build payloads & envelopes
	sourceInfo := build.BuildSourceInfo{
		Revision:  "deadbeef",
		Commitish: "main",
	}
	buildBase := build.NewArtifactBuildBaseData()
	buildBase.BuildID = buildID
	buildBase.ReleaseID = releaseID
	buildBase.SourceInfo = &sourceInfo

	buildReqData := build.NewArtifactBuildRequestedData()
	buildReqData.BuildID = buildID
	buildReqData.ReleaseID = releaseID
	buildReqData.ArtifactID = artifactID
	buildReqData.ArtifactDisplayName = "Demo Plugin"
	buildReqData.ReleaseSource = relSource
	buildReqData.ReleaseTarget = relTarget

	buildStartedData := build.NewArtifactBuildStartedData()
	buildStartedData.ArtifactBuildBaseData = buildBase

	buildSuccData := build.NewArtifactBuildSucceededData()
	buildSuccData.ArtifactBuildBaseData = buildBase
	buildSuccData.ImagePullTargets = []lib.ReleaseImagePullTarget{pullTarget}
	buildSuccData.Manifest = manifest

	buildFailData := build.NewArtifactBuildFailedData()
	buildFailData.ArtifactBuildBaseData = buildBase
	buildFailData.FailureCode = "BUILD_FAILED"
	buildFailData.FailureMessage = ptr("exit code 1")

	buildReqEv := build.NewArtifactBuildRequestedCloudEvent()
	buildReqEv.Source = "https://oneweave.io/artifact-registry"
	buildReqEv.Subject = releaseID
	buildReqEv.Dataschema = "https://oneweave.io/schemas/artifact.build.requested.v1"
	buildReqEv.TenantID = tenantID
	buildReqEv.Data = buildReqData

	buildStartedEv := build.NewArtifactBuildStartedCloudEvent()
	buildStartedEv.Source = "https://oneweave.io/artifact-builder"
	buildStartedEv.Subject = buildID
	buildStartedEv.Dataschema = "https://oneweave.io/schemas/artifact.build.started.v1"
	buildStartedEv.TenantID = tenantID
	buildStartedEv.Data = buildStartedData

	buildSuccEv := build.NewArtifactBuildSucceededCloudEvent()
	buildSuccEv.Source = "https://oneweave.io/artifact-builder"
	buildSuccEv.Subject = buildID
	buildSuccEv.Dataschema = "https://oneweave.io/schemas/artifact.build.succeeded.v1"
	buildSuccEv.TenantID = tenantID
	buildSuccEv.Data = buildSuccData

	buildFailEv := build.NewArtifactBuildFailedCloudEvent()
	buildFailEv.Source = "https://oneweave.io/artifact-builder"
	buildFailEv.Subject = buildID
	buildFailEv.Dataschema = "https://oneweave.io/schemas/artifact.build.failed.v1"
	buildFailEv.TenantID = tenantID
	buildFailEv.Data = buildFailData

	// Broker payloads & envelopes
	brokerBase := broker.NewBrokerUpdateBaseData()
	brokerBase.ReleaseID = releaseID
	brokerBase.ServiceID = serviceID

	brokerReqData := broker.NewBrokerUpdateRequestedData()
	brokerReqData.ReleaseID = releaseID
	brokerReqData.ServiceID = &serviceID

	brokerSuccData := broker.NewBrokerUpdateSucceededData()
	brokerSuccData.BrokerUpdateBaseData = brokerBase
	brokerSuccData.Manifest = &manifest

	brokerFailData := broker.NewBrokerUpdateFailedData()
	brokerFailData.BrokerUpdateBaseData = brokerBase
	brokerFailData.FailureCode = "DEPLOY_ERR"
	brokerFailData.FailureMessage = ptr("timeout")

	brokerRejData := broker.NewBrokerUpdateRejectedData()
	brokerRejData.RequestID = requestID
	brokerRejData.RejectionReason = ptr("invalid manifest")
	brokerRejData.Details = ptr(map[string]any{"field": "spec"})
	brokerRejData.Payload = brokerBase

	brokerReqEv := broker.NewBrokerUpdateRequestedCloudEvent()
	brokerReqEv.Source = "https://oneweave.io/service-broker"
	brokerReqEv.Subject = brokerID
	brokerReqEv.Dataschema = "https://oneweave.io/schemas/broker.update.requested.v1"
	brokerReqEv.TenantID = tenantID
	brokerReqEv.Data = brokerReqData

	brokerSuccEv := broker.NewBrokerUpdateSucceededCloudEvent()
	brokerSuccEv.Source = "https://oneweave.io/service-broker"
	brokerSuccEv.Subject = brokerID
	brokerSuccEv.Dataschema = "https://oneweave.io/schemas/broker.update.succeeded.v1"
	brokerSuccEv.TenantID = tenantID
	brokerSuccEv.Data = brokerSuccData

	brokerFailEv := broker.NewBrokerUpdateFailedCloudEvent()
	brokerFailEv.Source = "https://oneweave.io/service-broker"
	brokerFailEv.Subject = brokerID
	brokerFailEv.Dataschema = "https://oneweave.io/schemas/broker.update.failed.v1"
	brokerFailEv.TenantID = tenantID
	brokerFailEv.Data = brokerFailData

	brokerRejEv := broker.NewBrokerUpdateRejectedCloudEvent()
	brokerRejEv.Source = "https://oneweave.io/service-broker"
	brokerRejEv.Subject = brokerID
	brokerRejEv.Dataschema = "https://oneweave.io/schemas/broker.update.rejected.v1"
	brokerRejEv.TenantID = tenantID
	brokerRejEv.Data = brokerRejData

	brokerRemBase := broker.NewBrokerRemovalBaseData()
	brokerRemBase.ServiceID = serviceID
	brokerRemBase.ReleaseID = ptr(releaseID)

	brokerRemReqData := broker.NewBrokerRemovalRequestedData()
	brokerRemReqData.BrokerRemovalBaseData = brokerRemBase

	brokerRemSuccData := broker.NewBrokerRemovalSucceededData()
	brokerRemSuccData.BrokerRemovalBaseData = brokerRemBase

	brokerRemFailData := broker.NewBrokerRemovalFailedData()
	brokerRemFailData.BrokerRemovalBaseData = brokerRemBase
	brokerRemFailData.FailureCode = "REMOVAL_ERR"
	brokerRemFailData.FailureMessage = ptr("destroy failed")

	brokerRemRejData := broker.NewBrokerRemovalRejectedData()
	brokerRemRejData.RequestID = requestID
	brokerRemRejData.RejectionReason = ptr("active dependents exist")
	brokerRemRejData.Details = ptr(map[string]any{"dependents": []string{"svc_dep"}})
	brokerRemRejData.Payload = brokerRemBase

	brokerRemReqEv := broker.NewBrokerRemovalRequestedCloudEvent()
	brokerRemReqEv.Source = "https://oneweave.io/service-broker"
	brokerRemReqEv.Subject = serviceID
	brokerRemReqEv.Dataschema = "uri://oneweave/schemas/events/broker.removal.requested.v1"
	brokerRemReqEv.TenantID = tenantID
	brokerRemReqEv.Data = brokerRemReqData

	brokerRemSuccEv := broker.NewBrokerRemovalSucceededCloudEvent()
	brokerRemSuccEv.Source = "https://oneweave.io/service-broker"
	brokerRemSuccEv.Subject = serviceID
	brokerRemSuccEv.Dataschema = "uri://oneweave/schemas/events/broker.removal.succeeded.v1"
	brokerRemSuccEv.TenantID = tenantID
	brokerRemSuccEv.Data = brokerRemSuccData

	brokerRemFailEv := broker.NewBrokerRemovalFailedCloudEvent()
	brokerRemFailEv.Source = "https://oneweave.io/service-broker"
	brokerRemFailEv.Subject = serviceID
	brokerRemFailEv.Dataschema = "uri://oneweave/schemas/events/broker.removal.failed.v1"
	brokerRemFailEv.TenantID = tenantID
	brokerRemFailEv.Data = brokerRemFailData

	brokerRemRejEv := broker.NewBrokerRemovalRejectedCloudEvent()
	brokerRemRejEv.Source = "https://oneweave.io/service-broker"
	brokerRemRejEv.Subject = serviceID
	brokerRemRejEv.Dataschema = "uri://oneweave/schemas/events/broker.removal.rejected.v1"
	brokerRemRejEv.TenantID = tenantID
	brokerRemRejEv.Data = brokerRemRejData

	// Controller payloads & envelopes
	ctlBase := controller.ControllerDeploymentBaseData{}

	ctlReqData := controller.NewControllerDeploymentRequestedData()
	ctlReqData.Manifest = manifest

	ctlStartData := controller.NewControllerDeploymentStartedData()
	ctlStartData.ControllerID = ctlID
	ctlStartData.Manifest = manifest

	ctlSuccData := controller.NewControllerDeploymentSucceededData()
	ctlSuccData.ControllerID = ctlID
	ctlSuccData.Tags = []string{"v1"}
	ctlSuccData.MainUri = "https://example.oneweave.io"
	ctlSuccData.Uris = []string{"https://example.oneweave.io"}
	ctlSuccData.Manifest = manifest

	ctlFailData := controller.NewControllerDeploymentFailedData()
	ctlFailData.ControllerID = ctlID
	ctlFailData.FailureCode = "ROLLOUT_FAILED"
	ctlFailData.FailureMessage = ptr("crash loop")

	ctlRetData := controller.NewControllerDeploymentRetiredData()
	ctlRetData.ControllerID = ctlID
	ctlRetData.ServiceName = "example"
	ctlRetData.Namespace = "core"
	ctlRetData.Version = "1.0.0"
	ctlRetData.MainUri = "https://example.oneweave.io"
	ctlRetData.Uris = []string{"https://example.oneweave.io"}

	ctlRejData := controller.NewControllerDeploymentRejectedData()
	ctlRejData.ControllerID = ctlID

	ctlReqEv := controller.NewControllerDeploymentRequestedCloudEvent()
	ctlReqEv.Source = "https://oneweave.io/service-broker"
	ctlReqEv.Subject = ctlID
	ctlReqEv.Dataschema = "https://oneweave.io/schemas/controller.deployment.requested.v1"
	ctlReqEv.TenantID = tenantID
	ctlReqEv.Data = ctlReqData

	ctlStartEv := controller.NewControllerDeploymentStartedCloudEvent()
	ctlStartEv.Source = "https://oneweave.io/service-controller"
	ctlStartEv.Subject = ctlID
	ctlStartEv.Dataschema = "https://oneweave.io/schemas/controller.deployment.started.v1"
	ctlStartEv.TenantID = tenantID
	ctlStartEv.Data = ctlStartData

	ctlSuccEv := controller.NewControllerDeploymentSucceededCloudEvent()
	ctlSuccEv.Source = "https://oneweave.io/service-controller"
	ctlSuccEv.Subject = ctlID
	ctlSuccEv.Dataschema = "https://oneweave.io/schemas/controller.deployment.succeeded.v1"
	ctlSuccEv.TenantID = tenantID
	ctlSuccEv.Data = ctlSuccData

	ctlFailEv := controller.NewControllerDeploymentFailedCloudEvent()
	ctlFailEv.Source = "https://oneweave.io/service-controller"
	ctlFailEv.Subject = ctlID
	ctlFailEv.Dataschema = "https://oneweave.io/schemas/controller.deployment.failed.v1"
	ctlFailEv.TenantID = tenantID
	ctlFailEv.Data = ctlFailData

	ctlRetEv := controller.NewControllerDeploymentRetiredCloudEvent()
	ctlRetEv.Source = "https://oneweave.io/service-controller"
	ctlRetEv.Subject = ctlID
	ctlRetEv.Dataschema = "https://oneweave.io/schemas/controller.deployment.retired.v1"
	ctlRetEv.TenantID = tenantID
	ctlRetEv.Data = ctlRetData

	ctlRejEv := controller.NewControllerDeploymentRejectedCloudEvent()
	ctlRejEv.Source = "https://oneweave.io/service-controller"
	ctlRejEv.Subject = ctlID
	ctlRejEv.Dataschema = "https://oneweave.io/schemas/controller.deployment.rejected.v1"
	ctlRejEv.TenantID = tenantID
	ctlRejEv.Data = ctlRejData

	ctlRemReqData := controller.NewControllerDeploymentRemovalRequestedData()
	ctlRemReqData.ServiceName = "example"
	ctlRemReqData.Namespace = "core"
	ctlRemReqData.Version = ptr("1.0.0")
	ctlRemReqData.Manifest = &manifest

	ctlRemSuccData := controller.NewControllerDeploymentRemovalSucceededData()
	ctlRemSuccData.ControllerID = ctlID
	ctlRemSuccData.ServiceName = "example"
	ctlRemSuccData.Namespace = "core"
	ctlRemSuccData.Version = ptr("1.0.0")

	ctlRemFailData := controller.NewControllerDeploymentRemovalFailedData()
	ctlRemFailData.ControllerID = ctlID
	ctlRemFailData.FailureCode = "DESTROY_FAILED"
	ctlRemFailData.FailureMessage = ptr("pulumi destroy failed")

	ctlRemRejData := controller.NewControllerDeploymentRemovalRejectedData()
	ctlRemRejData.ControllerID = ctlID
	ctlRemRejData.RejectionReason = ptr("invalid removal request")

	ctlRemReqEv := controller.NewControllerDeploymentRemovalRequestedCloudEvent()
	ctlRemReqEv.Source = "https://oneweave.io/service-broker"
	ctlRemReqEv.Subject = serviceID
	ctlRemReqEv.Dataschema = "uri://oneweave/schemas/events/controller.deployment.removal.requested.v1"
	ctlRemReqEv.TenantID = tenantID
	ctlRemReqEv.Data = ctlRemReqData

	ctlRemSuccEv := controller.NewControllerDeploymentRemovalSucceededCloudEvent()
	ctlRemSuccEv.Source = "https://oneweave.io/service-controller"
	ctlRemSuccEv.Subject = serviceID
	ctlRemSuccEv.Dataschema = "uri://oneweave/schemas/events/controller.deployment.removal.succeeded.v1"
	ctlRemSuccEv.TenantID = tenantID
	ctlRemSuccEv.Data = ctlRemSuccData

	ctlRemFailEv := controller.NewControllerDeploymentRemovalFailedCloudEvent()
	ctlRemFailEv.Source = "https://oneweave.io/service-controller"
	ctlRemFailEv.Subject = serviceID
	ctlRemFailEv.Dataschema = "uri://oneweave/schemas/events/controller.deployment.removal.failed.v1"
	ctlRemFailEv.TenantID = tenantID
	ctlRemFailEv.Data = ctlRemFailData

	ctlRemRejEv := controller.NewControllerDeploymentRemovalRejectedCloudEvent()
	ctlRemRejEv.Source = "https://oneweave.io/service-controller"
	ctlRemRejEv.Subject = serviceID
	ctlRemRejEv.Dataschema = "uri://oneweave/schemas/events/controller.deployment.removal.rejected.v1"
	ctlRemRejEv.TenantID = tenantID
	ctlRemRejEv.Data = ctlRemRejData

	// Tenant payloads & envelopes
	tenantUser := tenant.NewTenantUser()
	tenantUser.UserID = userID
	tenantUser.FirstName = "Ada"
	tenantUser.SecondName = "Lovelace"
	tenantUser.Email = "ada@oneweave.io"

	tenantStatus := tenant.TenantStatusActive

	tenantBase := tenant.NewTenantBaseData()
	tenantBase.TenantID = tenantID
	tenantBase.Name = "Acme Corp"
	tenantBase.Status = tenantStatus

	tenantRegData := tenant.NewTenantRegisteredData()
	tenantRegData.TenantBaseData = tenantBase

	tenantRegEv := tenant.NewTenantRegisteredCloudEvent()
	tenantRegEv.Source = "https://oneweave.io/tenant-management"
	tenantRegEv.Subject = tenantID
	tenantRegEv.Dataschema = "https://oneweave.io/schemas/tenant.registered.v1"
	tenantRegEv.TenantID = tenantID
	tenantRegEv.Data = tenantRegData

	tenantUpdEv := tenant.NewTenantUpdatedCloudEvent()
	tenantUpdEv.Source = "https://oneweave.io/tenant-management"
	tenantUpdEv.Subject = tenantID
	tenantUpdEv.Dataschema = "https://oneweave.io/schemas/tenant.updated.v1"
	tenantUpdEv.TenantID = tenantID
	tenantUpdEv.Data = tenantBase

	// Registry payloads & envelopes
	oldVer := "1.0.0"
	regSvcVersion := registry.NewRegistryServiceVersion()
	regSvcVersion.New = "1.1.0"
	regSvcVersion.Old = &oldVer

	regSvcUpdatedData := registry.NewRegistryServiceUpdatedData()
	regSvcUpdatedData.ServiceID = "auth-service"
	regSvcUpdatedData.ServiceName = "auth-service"
	regSvcUpdatedData.Version = regSvcVersion

	regSvcRetiredData := registry.NewRegistryServiceRetiredData()
	regSvcRetiredData.ServiceID = "auth-service"
	regSvcRetiredData.ServiceName = "auth-service"

	regSvcUpdEv := registry.NewRegistryServiceUpdatedCloudEvent()
	regSvcUpdEv.Source = "https://oneweave.io/service-registry"
	regSvcUpdEv.Subject = "auth-service"
	regSvcUpdEv.Dataschema = "https://oneweave.io/schemas/registry.service.updated.v1"
	regSvcUpdEv.TenantID = tenantID
	regSvcUpdEv.Data = regSvcUpdatedData

	regSvcRetEv := registry.NewRegistryServiceRetiredCloudEvent()
	regSvcRetEv.Source = "https://oneweave.io/service-registry"
	regSvcRetEv.Subject = "auth-service"
	regSvcRetEv.Dataschema = "https://oneweave.io/schemas/registry.service.retired.v1"
	regSvcRetEv.TenantID = tenantID
	regSvcRetEv.Data = regSvcRetiredData

	// Liveness payloads & envelopes
	liveReqData := build.NewLivenessRequestedData()
	livePassData := build.NewLivenessPassedData()
	liveFailData := build.NewLivenessFailedData("dependency unreachable")

	abLiveReq := build.NewArtifactBuilderLivenessRequestedCloudEvent()
	abLiveReq.Source = "https://oneweave.io/monitor"
	abLiveReq.Subject = "artifact-builder"
	abLiveReq.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.requested"
	abLiveReq.TenantID = tenantID

	abLivePass := build.NewArtifactBuilderLivenessPassedCloudEvent()
	abLivePass.Source = "https://oneweave.io/artifact-builder"
	abLivePass.Subject = "artifact-builder"
	abLivePass.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.passed"
	abLivePass.TenantID = tenantID

	abLiveFail := build.NewArtifactBuilderLivenessFailedCloudEvent("disk full")
	abLiveFail.Source = "https://oneweave.io/artifact-builder"
	abLiveFail.Subject = "artifact-builder"
	abLiveFail.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.failed"
	abLiveFail.TenantID = tenantID

	arLiveReq := release.NewArtifactRegistryLivenessRequestedCloudEvent()
	arLiveReq.Source = "https://oneweave.io/monitor"
	arLiveReq.Subject = "artifact-registry"
	arLiveReq.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.requested"
	arLiveReq.TenantID = tenantID

	arLivePass := release.NewArtifactRegistryLivenessPassedCloudEvent()
	arLivePass.Source = "https://oneweave.io/artifact-registry"
	arLivePass.Subject = "artifact-registry"
	arLivePass.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.passed"
	arLivePass.TenantID = tenantID

	arLiveFail := release.NewArtifactRegistryLivenessFailedCloudEvent("storage down")
	arLiveFail.Source = "https://oneweave.io/artifact-registry"
	arLiveFail.Subject = "artifact-registry"
	arLiveFail.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.failed"
	arLiveFail.TenantID = tenantID

	sbLiveReq := broker.NewServiceBrokerLivenessRequestedCloudEvent()
	sbLiveReq.Source = "https://oneweave.io/monitor"
	sbLiveReq.Subject = "service-broker"
	sbLiveReq.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.requested"
	sbLiveReq.TenantID = tenantID

	sbLivePass := broker.NewServiceBrokerLivenessPassedCloudEvent()
	sbLivePass.Source = "https://oneweave.io/service-broker"
	sbLivePass.Subject = "service-broker"
	sbLivePass.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.passed"
	sbLivePass.TenantID = tenantID

	sbLiveFail := broker.NewServiceBrokerLivenessFailedCloudEvent("timeout")
	sbLiveFail.Source = "https://oneweave.io/service-broker"
	sbLiveFail.Subject = "service-broker"
	sbLiveFail.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.failed"
	sbLiveFail.TenantID = tenantID

	scLiveReq := controller.NewServiceControllerLivenessRequestedCloudEvent()
	scLiveReq.Source = "https://oneweave.io/monitor"
	scLiveReq.Subject = "service-controller"
	scLiveReq.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.requested"
	scLiveReq.TenantID = tenantID

	scLivePass := controller.NewServiceControllerLivenessPassedCloudEvent()
	scLivePass.Source = "https://oneweave.io/service-controller"
	scLivePass.Subject = "service-controller"
	scLivePass.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.passed"
	scLivePass.TenantID = tenantID

	scLiveFail := controller.NewServiceControllerLivenessFailedCloudEvent("unhealthy")
	scLiveFail.Source = "https://oneweave.io/service-controller"
	scLiveFail.Subject = "service-controller"
	scLiveFail.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.failed"
	scLiveFail.TenantID = tenantID

	srLiveReq := registry.NewServiceRegistryLivenessRequestedCloudEvent()
	srLiveReq.Source = "https://oneweave.io/monitor"
	srLiveReq.Subject = "service-registry"
	srLiveReq.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.requested"
	srLiveReq.TenantID = tenantID

	srLivePass := registry.NewServiceRegistryLivenessPassedCloudEvent()
	srLivePass.Source = "https://oneweave.io/service-registry"
	srLivePass.Subject = "service-registry"
	srLivePass.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.passed"
	srLivePass.TenantID = tenantID

	srLiveFail := registry.NewServiceRegistryLivenessFailedCloudEvent("db unreachable")
	srLiveFail.Source = "https://oneweave.io/service-registry"
	srLiveFail.Subject = "service-registry"
	srLiveFail.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.failed"
	srLiveFail.TenantID = tenantID

	tmLiveReq := tenant.NewTenantManagementLivenessRequestedCloudEvent()
	tmLiveReq.Source = "https://oneweave.io/monitor"
	tmLiveReq.Subject = "tenant-management"
	tmLiveReq.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.requested"
	tmLiveReq.TenantID = tenantID

	tmLivePass := tenant.NewTenantManagementLivenessPassedCloudEvent()
	tmLivePass.Source = "https://oneweave.io/tenant-management"
	tmLivePass.Subject = "tenant-management"
	tmLivePass.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.passed"
	tmLivePass.TenantID = tenantID

	tmLiveFail := tenant.NewTenantManagementLivenessFailedCloudEvent("auth error")
	tmLiveFail.Source = "https://oneweave.io/tenant-management"
	tmLiveFail.Subject = "tenant-management"
	tmLiveFail.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.failed"
	tmLiveFail.TenantID = tenantID

	// VCS payloads & envelopes
	vcsBase := vcs.NewVcsBaseData()
	vcsBase.Repository = repo
	vcsBase.Ref = "refs/tags/v1.0.0"

	vcsTagEv := vcs.NewVcsTagCreatedCloudEvent()
	vcsTagEv.Source = "https://oneweave.io/service-vcs"
	vcsTagEv.Subject = "oneweave/plugin-example"
	vcsTagEv.Dataschema = "https://oneweave.io/schemas/vcs.tag.created.v1"
	vcsTagEv.TenantID = tenantID
	vcsTagEv.Data = vcsBase

	prerelease := false
	vcsRelData := vcs.NewVcsReleasePublishedData()
	vcsRelData.VcsBaseData = vcsBase
	vcsRelData.Prerelease = &prerelease

	vcsRelEv := vcs.NewVcsReleasePublishedCloudEvent()
	vcsRelEv.Source = "https://oneweave.io/service-vcs"
	vcsRelEv.Subject = "oneweave/plugin-example"
	vcsRelEv.Dataschema = "https://oneweave.io/schemas/vcs.release.published.v1"
	vcsRelEv.TenantID = tenantID
	vcsRelEv.Data = vcsRelData

	vcsPushBase := vcs.NewVcsBaseData()
	vcsPushBase.Repository = repo
	vcsPushBase.Ref = "refs/heads/main"

	vcsPushData := vcs.NewVcsBranchPushedData()
	vcsPushData.VcsBaseData = vcsPushBase
	vcsPushData.CommitSha = "abcdef1234567890abcdef1234567890abcdef12"

	vcsPushEv := vcs.NewVcsBranchPushedCloudEvent()
	vcsPushEv.Source = "https://oneweave.io/service-vcs"
	vcsPushEv.Subject = "oneweave/plugin-example"
	vcsPushEv.Dataschema = "https://oneweave.io/schemas/vcs.branch.pushed.v1"
	vcsPushEv.TenantID = tenantID
	vcsPushEv.Data = vcsPushData

	svLiveReq := vcs.NewServiceVcsLivenessRequestedCloudEvent()
	svLiveReq.Source = "https://oneweave.io/monitor"
	svLiveReq.Subject = "service-vcs"
	svLiveReq.Dataschema = "https://oneweave.io/schemas/service.vcs.liveness.requested"
	svLiveReq.TenantID = tenantID

	svLivePass := vcs.NewServiceVcsLivenessPassedCloudEvent()
	svLivePass.Source = "https://oneweave.io/service-vcs"
	svLivePass.Subject = "service-vcs"
	svLivePass.Dataschema = "https://oneweave.io/schemas/service.vcs.liveness.passed"
	svLivePass.TenantID = tenantID

	svLiveFail := vcs.NewServiceVcsLivenessFailedCloudEvent("webhook secret invalid")
	svLiveFail.Source = "https://oneweave.io/service-vcs"
	svLiveFail.Subject = "service-vcs"
	svLiveFail.Dataschema = "https://oneweave.io/schemas/service.vcs.liveness.failed"
	svLiveFail.TenantID = tenantID

	infraUpdateID := "inf_01j9x000000000000000000000"
	infraReason := "secret.created"
	infraStackName := "infra-tnt-01j9x000000000000000000000"
	infraFailMsg := "pulumi lock timeout"
	infraTopicOp := infra.InfraPubSubTopicOperation{
		Name:   "orders-events",
		Action: infra.InfraPubSubTopicActionUpsert,
	}
	infraIamOp := infra.InfraPubSubIamBindingOperation{
		TopicName: "orders-events",
		Role:      infra.InfraPubSubIamRolePublisher,
		Member:    "serviceAccount:orders@example.iam.gserviceaccount.com",
		Action:    infra.InfraPubSubIamActionGrant,
	}
	infraBase := infra.InfraUpdateBaseData{}
	infraReqData := infra.NewInfraUpdateRequestedData()
	infraReqData.UpdateID = &infraUpdateID
	infraReqData.Reason = &infraReason
	infraReqData.PubsubTopics = []infra.InfraPubSubTopicOperation{infraTopicOp}
	infraReqData.PubsubIamBindings = []infra.InfraPubSubIamBindingOperation{infraIamOp}

	infraReqEv := infra.NewInfraUpdateRequestedCloudEvent()
	infraReqEv.Source = "https://oneweave.io/infra-management"
	infraReqEv.Subject = tenantID
	infraReqEv.Dataschema = "https://oneweave.io/schemas/infra.update.requested.v1"
	infraReqEv.TenantID = tenantID
	infraReqEv.Data = infraReqData

	infraStartData := infra.NewInfraUpdateStartedData()
	infraStartData.UpdateID = infraUpdateID
	infraStartData.StackName = infraStackName

	infraStartEv := infra.NewInfraUpdateStartedCloudEvent()
	infraStartEv.Source = "https://oneweave.io/infra-management"
	infraStartEv.Subject = tenantID
	infraStartEv.Dataschema = "https://oneweave.io/schemas/infra.update.started.v1"
	infraStartEv.TenantID = tenantID
	infraStartEv.Data = infraStartData

	infraSuccData := infra.NewInfraUpdateSucceededData()
	infraSuccData.UpdateID = infraUpdateID
	infraSuccData.StackName = infraStackName
	infraSuccData.ManagedTopics = []string{"oneweave-tnt-orders-events"}
	infraSuccData.ManagedSecrets = []string{"t12345678-api-key"}

	infraSuccEv := infra.NewInfraUpdateSucceededCloudEvent()
	infraSuccEv.Source = "https://oneweave.io/infra-management"
	infraSuccEv.Subject = tenantID
	infraSuccEv.Dataschema = "https://oneweave.io/schemas/infra.update.succeeded.v1"
	infraSuccEv.TenantID = tenantID
	infraSuccEv.Data = infraSuccData

	infraFailData := infra.NewInfraUpdateFailedData()
	infraFailData.UpdateID = infraUpdateID
	infraFailData.StackName = &infraStackName
	infraFailData.FailureCode = "RECONCILE_FAILED"
	infraFailData.FailureMessage = &infraFailMsg

	infraFailEv := infra.NewInfraUpdateFailedCloudEvent()
	infraFailEv.Source = "https://oneweave.io/infra-management"
	infraFailEv.Subject = tenantID
	infraFailEv.Dataschema = "https://oneweave.io/schemas/infra.update.failed.v1"
	infraFailEv.TenantID = tenantID
	infraFailEv.Data = infraFailData

	infraRemovalID := "inf_01j9x000000000000000000001"
	infraRemovalReason := "tenant.deleted"
	infraRemovalBase := infra.InfraRemovalBaseData{}
	infraRemovalReqData := infra.NewInfraRemovalRequestedData()
	infraRemovalReqData.RemovalID = &infraRemovalID
	infraRemovalReqData.Reason = &infraRemovalReason

	infraRemovalReqEv := infra.NewInfraRemovalRequestedCloudEvent()
	infraRemovalReqEv.Source = "https://oneweave.io/infra-management"
	infraRemovalReqEv.Subject = tenantID
	infraRemovalReqEv.Dataschema = "https://oneweave.io/schemas/infra.removal.requested.v1"
	infraRemovalReqEv.TenantID = tenantID
	infraRemovalReqEv.Data = infraRemovalReqData

	infraRemovalStartData := infra.NewInfraRemovalStartedData()
	infraRemovalStartData.RemovalID = infraRemovalID
	infraRemovalStartData.StackName = infraStackName

	infraRemovalStartEv := infra.NewInfraRemovalStartedCloudEvent()
	infraRemovalStartEv.Source = "https://oneweave.io/infra-management"
	infraRemovalStartEv.Subject = tenantID
	infraRemovalStartEv.Dataschema = "https://oneweave.io/schemas/infra.removal.started.v1"
	infraRemovalStartEv.TenantID = tenantID
	infraRemovalStartEv.Data = infraRemovalStartData

	infraRemovalSuccData := infra.NewInfraRemovalSucceededData()
	infraRemovalSuccData.RemovalID = infraRemovalID
	infraRemovalSuccData.StackName = infraStackName
	infraRemovalSuccData.RemovedTopics = []string{"oneweave-tnt-orders-events"}
	infraRemovalSuccData.RemovedSecrets = []string{"t12345678-api-key"}

	infraRemovalSuccEv := infra.NewInfraRemovalSucceededCloudEvent()
	infraRemovalSuccEv.Source = "https://oneweave.io/infra-management"
	infraRemovalSuccEv.Subject = tenantID
	infraRemovalSuccEv.Dataschema = "https://oneweave.io/schemas/infra.removal.succeeded.v1"
	infraRemovalSuccEv.TenantID = tenantID
	infraRemovalSuccEv.Data = infraRemovalSuccData

	infraRemovalFailData := infra.NewInfraRemovalFailedData()
	infraRemovalFailData.RemovalID = infraRemovalID
	infraRemovalFailData.StackName = &infraStackName
	infraRemovalFailData.FailureCode = "DESTROY_FAILED"
	infraRemovalFailData.FailureMessage = &infraFailMsg

	infraRemovalFailEv := infra.NewInfraRemovalFailedCloudEvent()
	infraRemovalFailEv.Source = "https://oneweave.io/infra-management"
	infraRemovalFailEv.Subject = tenantID
	infraRemovalFailEv.Dataschema = "https://oneweave.io/schemas/infra.removal.failed.v1"
	infraRemovalFailEv.TenantID = tenantID
	infraRemovalFailEv.Data = infraRemovalFailData

	imLiveReq := infra.NewInfraManagementLivenessRequestedCloudEvent()
	imLiveReq.Source = "https://oneweave.io/monitor"
	imLiveReq.Subject = "infra-management"
	imLiveReq.Dataschema = "https://oneweave.io/schemas/infra.management.liveness.requested"
	imLiveReq.TenantID = tenantID

	imLivePass := infra.NewInfraManagementLivenessPassedCloudEvent()
	imLivePass.Source = "https://oneweave.io/infra-management"
	imLivePass.Subject = "infra-management"
	imLivePass.Dataschema = "https://oneweave.io/schemas/infra.management.liveness.passed"
	imLivePass.TenantID = tenantID

	imLiveFail := infra.NewInfraManagementLivenessFailedCloudEvent("reconciler unavailable")
	imLiveFail.Source = "https://oneweave.io/infra-management"
	imLiveFail.Subject = "infra-management"
	imLiveFail.Dataschema = "https://oneweave.io/schemas/infra.management.liveness.failed"
	imLiveFail.TenantID = tenantID

	return map[string]any{
		// CloudEvent Envelopes - Release
		"ArtifactRegisteredCloudEvent":        artRegEv,
		"ArtifactUpdatedCloudEvent":           artUpdEv,
		"ArtifactDeletedCloudEvent":           artDelEv,
		"ArtifactReleaseCreatedCloudEvent":    relCreatedEv,
		"ArtifactReleaseUpdatedCloudEvent":    relUpdatedEv,
		"ArtifactReleaseRequestedCloudEvent":  relReqEv,
		"ArtifactReleaseValidatedCloudEvent":  relValEv,
		"ArtifactReleaseRejectedCloudEvent":   relRejEv,
		"ArtifactReleasePublishedCloudEvent":  relPubEv,
		"ArtifactReleaseDeprecatedCloudEvent": relDepEv,
		"ArtifactReleaseRetiredCloudEvent":    relRetEv,

		// CloudEvent Envelopes - Build
		"ArtifactBuildRequestedCloudEvent": buildReqEv,
		"ArtifactBuildStartedCloudEvent":   buildStartedEv,
		"ArtifactBuildSucceededCloudEvent": buildSuccEv,
		"ArtifactBuildFailedCloudEvent":    buildFailEv,

		// CloudEvent Envelopes - Broker
		"BrokerUpdateRequestedCloudEvent":  brokerReqEv,
		"BrokerUpdateSucceededCloudEvent":  brokerSuccEv,
		"BrokerUpdateFailedCloudEvent":     brokerFailEv,
		"BrokerUpdateRejectedCloudEvent":   brokerRejEv,
		"BrokerRemovalRequestedCloudEvent": brokerRemReqEv,
		"BrokerRemovalSucceededCloudEvent": brokerRemSuccEv,
		"BrokerRemovalFailedCloudEvent":    brokerRemFailEv,
		"BrokerRemovalRejectedCloudEvent":  brokerRemRejEv,

		// CloudEvent Envelopes - Controller
		"ControllerDeploymentRequestedCloudEvent":        ctlReqEv,
		"ControllerDeploymentStartedCloudEvent":          ctlStartEv,
		"ControllerDeploymentSucceededCloudEvent":        ctlSuccEv,
		"ControllerDeploymentFailedCloudEvent":           ctlFailEv,
		"ControllerDeploymentRetiredCloudEvent":          ctlRetEv,
		"ControllerDeploymentRejectedCloudEvent":         ctlRejEv,
		"ControllerDeploymentRemovalRequestedCloudEvent": ctlRemReqEv,
		"ControllerDeploymentRemovalSucceededCloudEvent": ctlRemSuccEv,
		"ControllerDeploymentRemovalFailedCloudEvent":    ctlRemFailEv,
		"ControllerDeploymentRemovalRejectedCloudEvent":  ctlRemRejEv,

		// CloudEvent Envelopes - Tenant
		"TenantRegisteredCloudEvent": tenantRegEv,
		"TenantUpdatedCloudEvent":    tenantUpdEv,

		// CloudEvent Envelopes - Registry
		"RegistryServiceUpdatedCloudEvent": regSvcUpdEv,
		"RegistryServiceRetiredCloudEvent": regSvcRetEv,

		// CloudEvent Envelopes - VCS
		"VcsTagCreatedCloudEvent":       vcsTagEv,
		"VcsReleasePublishedCloudEvent": vcsRelEv,
		"VcsBranchPushedCloudEvent":     vcsPushEv,

		// CloudEvent Envelopes - Infra
		"InfraUpdateRequestedCloudEvent":  infraReqEv,
		"InfraUpdateStartedCloudEvent":    infraStartEv,
		"InfraUpdateSucceededCloudEvent":  infraSuccEv,
		"InfraUpdateFailedCloudEvent":     infraFailEv,
		"InfraRemovalRequestedCloudEvent": infraRemovalReqEv,
		"InfraRemovalStartedCloudEvent":   infraRemovalStartEv,
		"InfraRemovalSucceededCloudEvent": infraRemovalSuccEv,
		"InfraRemovalFailedCloudEvent":    infraRemovalFailEv,

		// CloudEvent Envelopes - Liveness
		"ArtifactBuilderLivenessRequestedCloudEvent":   abLiveReq,
		"ArtifactBuilderLivenessPassedCloudEvent":      abLivePass,
		"ArtifactBuilderLivenessFailedCloudEvent":      abLiveFail,
		"ArtifactRegistryLivenessRequestedCloudEvent":  arLiveReq,
		"ArtifactRegistryLivenessPassedCloudEvent":     arLivePass,
		"ArtifactRegistryLivenessFailedCloudEvent":     arLiveFail,
		"InfraManagementLivenessRequestedCloudEvent":   imLiveReq,
		"InfraManagementLivenessPassedCloudEvent":      imLivePass,
		"InfraManagementLivenessFailedCloudEvent":      imLiveFail,
		"ServiceBrokerLivenessRequestedCloudEvent":     sbLiveReq,
		"ServiceBrokerLivenessPassedCloudEvent":        sbLivePass,
		"ServiceBrokerLivenessFailedCloudEvent":        sbLiveFail,
		"ServiceControllerLivenessRequestedCloudEvent": scLiveReq,
		"ServiceControllerLivenessPassedCloudEvent":    scLivePass,
		"ServiceControllerLivenessFailedCloudEvent":    scLiveFail,
		"ServiceRegistryLivenessRequestedCloudEvent":   srLiveReq,
		"ServiceRegistryLivenessPassedCloudEvent":      srLivePass,
		"ServiceRegistryLivenessFailedCloudEvent":      srLiveFail,
		"TenantManagementLivenessRequestedCloudEvent":  tmLiveReq,
		"TenantManagementLivenessPassedCloudEvent":     tmLivePass,
		"TenantManagementLivenessFailedCloudEvent":     tmLiveFail,
		"ServiceVcsLivenessRequestedCloudEvent":        svLiveReq,
		"ServiceVcsLivenessPassedCloudEvent":           svLivePass,
		"ServiceVcsLivenessFailedCloudEvent":           svLiveFail,

		// Data Payloads - Release
		"ArtifactRegisteredData":        artRegData,
		"ArtifactUpdatedData":           artUpdData,
		"ArtifactDeletedData":           artDelData,
		"ArtifactReleaseCreatedData":    relCreatedData,
		"ArtifactReleaseUpdatedData":    relUpdatedData,
		"ArtifactReleaseBaseData":       relBase,
		"ArtifactReleaseValidatedData":  relValData,
		"ArtifactReleaseRequestedData":  relReqData,
		"ArtifactReleaseRejectedData":   relRejData,
		"ArtifactReleasePublishedData":  relPubData,
		"ArtifactReleaseDeprecatedData": relDepData,

		// Shared Models
		"ReleaseSource":           relSource,
		"ReleaseSourceRepository": repo,
		"ReleaseSourceBuildArg":   buildArg,
		"ReleaseTarget":           relTarget,
		"ImageTarget":             imgTarget,
		"ReleaseImagePushTarget":  pushTarget,
		"ReleaseImagePullTarget":  pullTarget,

		// Data Payloads - Build
		"ArtifactBuildBaseData":      buildBase,
		"BuildSourceInfo":            sourceInfo,
		"ArtifactBuildRequestedData": buildReqData,
		"ArtifactBuildStartedData":   buildStartedData,
		"ArtifactBuildSucceededData": buildSuccData,
		"ArtifactBuildFailedData":    buildFailData,

		// Data Payloads - Broker
		"BrokerUpdateBaseData":       brokerBase,
		"BrokerUpdateRequestedData":  brokerReqData,
		"BrokerUpdateSucceededData":  brokerSuccData,
		"BrokerUpdateFailedData":     brokerFailData,
		"BrokerUpdateRejectedData":   brokerRejData,
		"BrokerRemovalBaseData":      brokerRemBase,
		"BrokerRemovalRequestedData": brokerRemReqData,
		"BrokerRemovalSucceededData": brokerRemSuccData,
		"BrokerRemovalFailedData":    brokerRemFailData,
		"BrokerRemovalRejectedData":  brokerRemRejData,

		// Data Payloads - Controller
		"ControllerDeploymentBaseData":             ctlBase,
		"ControllerDeploymentRequestedData":        ctlReqData,
		"ControllerDeploymentStartedData":          ctlStartData,
		"ControllerDeploymentSucceededData":        ctlSuccData,
		"ControllerDeploymentFailedData":           ctlFailData,
		"ControllerDeploymentRetiredData":          ctlRetData,
		"ControllerDeploymentRejectedData":         ctlRejData,
		"ControllerDeploymentRemovalRequestedData": ctlRemReqData,
		"ControllerDeploymentRemovalSucceededData": ctlRemSuccData,
		"ControllerDeploymentRemovalFailedData":    ctlRemFailData,
		"ControllerDeploymentRemovalRejectedData":  ctlRemRejData,

		// Plugin Manifest
		"PluginManifest":                              manifest,
		"PluginManifestMetadata":                      metadata,
		"PluginManifestSpec":                          spec,
		"PluginManifestCompatibility":                 compat,
		"PluginManifestInterfaces":                    interfaces,
		"PluginManifestREST":                          rest,
		"PluginManifestRESTEndpoints":                 restEndpoints,
		"PluginManifestRestEndpoint":                  restEndpoint,
		"PluginManifestEvents":                        events,
		"PluginManifestEventDeclarations":             eventDecls,
		"PluginManifestEventDescriptor":               eventDesc,
		"PluginManifestDependencies":                  deps,
		"PluginManifestDependency":                    dep,
		"PluginManifestPermissions":                   perms,
		"PluginManifestPermissionDataAccess":          dataAccess,
		"PluginManifestConfiguration":                 cfg,
		"PluginManifestHealthProbes":                  health,
		"ReplicaConfiguration":                        replicas,
		"PluginManifestResources":                     resources,
		"PluginManifestEnvironmentVariable":           envVar,
		"PluginManifestEnvironmentVariableFromSecret": envSecret,
		"PluginManifestObservability":                 observability,
		"PluginManifestProvenance":                    provenance,

		// Data Payloads - Tenant
		"TenantUser":           tenantUser,
		"TenantStatus":         tenantStatus,
		"TenantBaseData":       tenantBase,
		"TenantRegisteredData": tenantRegData,

		// Data Payloads - Registry
		"RegistryServiceVersion":     regSvcVersion,
		"RegistryServiceUpdatedData": regSvcUpdatedData,
		"RegistryServiceRetiredData": regSvcRetiredData,

		// Data Payloads - VCS
		"VcsBaseData":             vcsBase,
		"VcsReleasePublishedData": vcsRelData,
		"VcsBranchPushedData":     vcsPushData,

		// Data Payloads - Infra
		"InfraPubSubTopicOperation":      infraTopicOp,
		"InfraPubSubIamBindingOperation": infraIamOp,
		"InfraUpdateBaseData":            infraBase,
		"InfraUpdateRequestedData":       infraReqData,
		"InfraUpdateStartedData":         infraStartData,
		"InfraUpdateSucceededData":       infraSuccData,
		"InfraUpdateFailedData":          infraFailData,
		"InfraRemovalBaseData":           infraRemovalBase,
		"InfraRemovalRequestedData":      infraRemovalReqData,
		"InfraRemovalStartedData":        infraRemovalStartData,
		"InfraRemovalSucceededData":      infraRemovalSuccData,
		"InfraRemovalFailedData":         infraRemovalFailData,

		// Data Payloads - Liveness
		"LivenessRequestedData": liveReqData,
		"LivenessPassedData":    livePassData,
		"LivenessFailedData":    liveFailData,
	}
}

func TestAsyncAPIJSONSchemaFixtures(t *testing.T) {
	doc := loadAsyncAPIDoc(t)
	compiler := newAsyncAPISchemaCompiler(t)
	fixtures := validSchemaFixtures(t)

	t.Run("schema/EventID", func(t *testing.T) {
		schema := compileAsyncAPISchema(t, compiler, "EventID")
		validID := newEventIDForTest(t, lib.Prefix)
		a.NoError(t, validateValueAgainstSchema(t, schema, validID), "valid EventID should pass compiled schema")
		a.Error(t, validateValueAgainstSchema(t, schema, "not-an-event-id"), "invalid EventID should fail compiled schema")
	})

	t.Run("schema/ReleaseStatus", func(t *testing.T) {
		schema := compileAsyncAPISchema(t, compiler, "ReleaseStatus")
		for _, status := range []release.ReleaseStatus{
			release.ReleaseStatusDraft,
			release.ReleaseStatusValidated,
			release.ReleaseStatusPublished,
			release.ReleaseStatusRejected,
			release.ReleaseStatusDeprecated,
			release.ReleaseStatusRetired,
		} {
			a.NoError(t, validateValueAgainstSchema(t, schema, status), "valid ReleaseStatus %q should pass compiled schema", status)
		}
		a.Error(t, validateValueAgainstSchema(t, schema, "unknown"), "invalid ReleaseStatus should fail compiled schema")
	})

	for schemaName := range doc.Schemas {
		if schemaName == "EventID" || schemaName == "ReleaseStatus" ||
			schemaName == "InfraPubSubTopicAction" || schemaName == "InfraPubSubIamRole" || schemaName == "InfraPubSubIamAction" {
			continue
		}
		t.Run("schema/"+schemaName, func(t *testing.T) {
			fixture, ok := fixtures[schemaName]
			require.True(t, ok, "missing valid Go struct fixture for schema %s", schemaName)

			require.NoError(t, lib.ValidateStruct(fixture), "fixture for %s must pass Go struct validation", schemaName)

			compiled := compileAsyncAPISchema(t, compiler, schemaName)
			a.NoError(t, validateValueAgainstSchema(t, compiled, fixture), "marshaled fixture for %s must satisfy compiled JSON Schema", schemaName)
		})
	}

	for schemaName := range fixtures {
		_, ok := doc.Schemas[schemaName]
		a.True(t, ok, "fixture for %s has no matching schema in asyncapi.yaml", schemaName)
	}
}

func TestAsyncAPIJSONSchema_RejectsInvalidPayloads(t *testing.T) {
	compiler := newAsyncAPISchemaCompiler(t)
	fixtures := validSchemaFixtures(t)

	t.Run("missing required field omitted in JSON", func(t *testing.T) {
		img := fixtures["ImageTarget"].(lib.ImageTarget)
		img.Kind = nil // json:"kind,omitempty" is required in asyncapi.yaml
		schema := compileAsyncAPISchema(t, compiler, "ImageTarget")
		a.Error(t, validateValueAgainstSchema(t, schema, img))
	})

	t.Run("missing required field on CloudEvent envelope", func(t *testing.T) {
		ev := fixtures["ArtifactReleaseRetiredCloudEvent"].(release.ArtifactReleaseRetiredCloudEvent)
		raw, err := json.Marshal(ev)
		require.NoError(t, err)

		var payload map[string]any
		require.NoError(t, json.Unmarshal(raw, &payload))
		delete(payload, "dataschema")

		schema := compileAsyncAPISchema(t, compiler, "ArtifactReleaseRetiredCloudEvent")
		a.Error(t, validateValueAgainstSchema(t, schema, payload))
	})

	t.Run("missing required field on domain payload", func(t *testing.T) {
		base := fixtures["ArtifactReleaseBaseData"].(release.ArtifactReleaseBaseData)
		raw, err := json.Marshal(base)
		require.NoError(t, err)

		var payload map[string]any
		require.NoError(t, json.Unmarshal(raw, &payload))
		delete(payload, "releaseId")

		schema := compileAsyncAPISchema(t, compiler, "ArtifactReleaseBaseData")
		a.Error(t, validateValueAgainstSchema(t, schema, payload))
	})

	t.Run("invalid enum value on TenantStatus", func(t *testing.T) {
		invalid := tenant.TenantStatus{Value: "deleted"}
		schema := compileAsyncAPISchema(t, compiler, "TenantStatus")
		a.Error(t, validateValueAgainstSchema(t, schema, invalid))
	})

	t.Run("invalid enum value on CloudEvent type", func(t *testing.T) {
		ev := fixtures["ArtifactReleaseRequestedCloudEvent"].(release.ArtifactReleaseRequestedCloudEvent)
		ev.Type = "artifact.release.wrong.v1"
		schema := compileAsyncAPISchema(t, compiler, "ArtifactReleaseRequestedCloudEvent")
		a.Error(t, validateValueAgainstSchema(t, schema, ev))
	})

	t.Run("invalid pattern on EventID field", func(t *testing.T) {
		base := fixtures["ArtifactReleaseBaseData"].(release.ArtifactReleaseBaseData)
		base.ReleaseID = "INVALID_ID"
		schema := compileAsyncAPISchema(t, compiler, "ArtifactReleaseBaseData")
		a.Error(t, validateValueAgainstSchema(t, schema, base))
	})

	t.Run("invalid EventID pattern on BrokerUpdateBaseData", func(t *testing.T) {
		base := fixtures["BrokerUpdateBaseData"].(broker.BrokerUpdateBaseData)
		base.ReleaseID = "not-an-eventid"
		schema := compileAsyncAPISchema(t, compiler, "BrokerUpdateBaseData")
		a.Error(t, validateValueAgainstSchema(t, schema, base))
	})

	t.Run("invalid trailing slash pattern on ImageTarget.BaseURL", func(t *testing.T) {
		img := fixtures["ImageTarget"].(lib.ImageTarget)
		img.BaseURL = "gcr.io"
		schema := compileAsyncAPISchema(t, compiler, "ImageTarget")
		a.Error(t, validateValueAgainstSchema(t, schema, img))
	})

	t.Run("invalid leading slash pattern on PluginManifestRestEndpoint.Path", func(t *testing.T) {
		ep := fixtures["PluginManifestRestEndpoint"].(lib.PluginManifestRestEndpoint)
		ep.Path = "v1/items"
		schema := compileAsyncAPISchema(t, compiler, "PluginManifestRestEndpoint")
		a.Error(t, validateValueAgainstSchema(t, schema, ep))
	})

	t.Run("invalid http pattern on ControllerDeploymentSucceededData.MainUri", func(t *testing.T) {
		data := fixtures["ControllerDeploymentSucceededData"].(controller.ControllerDeploymentSucceededData)
		data.MainUri = "ftp://example.oneweave.io"
		schema := compileAsyncAPISchema(t, compiler, "ControllerDeploymentSucceededData")
		a.Error(t, validateValueAgainstSchema(t, schema, data))
	})

	t.Run("invalid http pattern on ControllerDeploymentRetiredData.MainUri", func(t *testing.T) {
		data := fixtures["ControllerDeploymentRetiredData"].(controller.ControllerDeploymentRetiredData)
		data.MainUri = "ftp://example.oneweave.io"
		schema := compileAsyncAPISchema(t, compiler, "ControllerDeploymentRetiredData")
		a.Error(t, validateValueAgainstSchema(t, schema, data))
	})

	t.Run("invalid email format on TenantUser", func(t *testing.T) {
		user := fixtures["TenantUser"].(tenant.TenantUser)
		user.Email = "not-an-email"
		schema := compileAsyncAPISchema(t, compiler, "TenantUser")
		a.Error(t, validateValueAgainstSchema(t, schema, user))
	})

	t.Run("invalid date-time format on CloudEvent time", func(t *testing.T) {
		ev := fixtures["ArtifactReleaseRetiredCloudEvent"].(release.ArtifactReleaseRetiredCloudEvent)
		ev.Time = "not-a-timestamp"
		schema := compileAsyncAPISchema(t, compiler, "ArtifactReleaseRetiredCloudEvent")
		a.Error(t, validateValueAgainstSchema(t, schema, ev))
	})

	t.Run("invalid uri format on CloudEvent dataschema", func(t *testing.T) {
		ev := fixtures["ArtifactReleaseRetiredCloudEvent"].(release.ArtifactReleaseRetiredCloudEvent)
		ev.Dataschema = "://bad uri"
		schema := compileAsyncAPISchema(t, compiler, "ArtifactReleaseRetiredCloudEvent")
		a.Error(t, validateValueAgainstSchema(t, schema, ev))
	})

	t.Run("minItems violation on ImageTarget.Tags", func(t *testing.T) {
		img := fixtures["ImageTarget"].(lib.ImageTarget)
		img.Tags = []string{}
		schema := compileAsyncAPISchema(t, compiler, "ImageTarget")
		a.Error(t, validateValueAgainstSchema(t, schema, img))
	})

	t.Run("minimum violation on ReplicaConfiguration", func(t *testing.T) {
		rc := lib.ReplicaConfiguration{MinReplicas: -1, MaxReplicas: 0}
		schema := compileAsyncAPISchema(t, compiler, "ReplicaConfiguration")
		a.Error(t, validateValueAgainstSchema(t, schema, rc))
	})

	t.Run("minLength violation on PluginManifestRestEndpoint.Methods item", func(t *testing.T) {
		ep := fixtures["PluginManifestRestEndpoint"].(lib.PluginManifestRestEndpoint)
		ep.Methods = []string{""}
		schema := compileAsyncAPISchema(t, compiler, "PluginManifestRestEndpoint")
		a.Error(t, validateValueAgainstSchema(t, schema, ep))
	})

	t.Run("optional rest.spec and events.spec allow nil and reject empty string", func(t *testing.T) {
		rest := fixtures["PluginManifestREST"].(lib.PluginManifestREST)
		restSchema := compileAsyncAPISchema(t, compiler, "PluginManifestREST")
		rest.Spec = nil
		a.NoError(t, validateValueAgainstSchema(t, restSchema, rest))
		a.NoError(t, lib.ValidateStruct(&rest))
		rest.Spec = ptr("")
		a.Error(t, validateValueAgainstSchema(t, restSchema, rest))
		a.Error(t, lib.ValidateStruct(&rest))

		events := fixtures["PluginManifestEvents"].(lib.PluginManifestEvents)
		eventsSchema := compileAsyncAPISchema(t, compiler, "PluginManifestEvents")
		events.Spec = nil
		a.NoError(t, validateValueAgainstSchema(t, eventsSchema, events))
		a.NoError(t, lib.ValidateStruct(&events))
		events.Spec = ptr("")
		a.Error(t, validateValueAgainstSchema(t, eventsSchema, events))
		a.Error(t, lib.ValidateStruct(&events))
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

func compileVendoredSpecSchema(t *testing.T, schemaFile string, fragment string) *jsonschema.Schema {
	t.Helper()
	path := filepath.Join("..", "schemas", "spec", schemaFile)
	raw, err := os.ReadFile(path)
	require.NoError(t, err, "read vendored spec schema %s", schemaFile)

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	require.NoError(t, err, "decode vendored spec schema %s", schemaFile)

	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	resourceURI := "https://oneweave.io/schemas/" + schemaFile
	require.NoError(t, compiler.AddResource(resourceURI, doc), "register vendored spec schema %s", schemaFile)

	target := resourceURI
	if fragment != "" {
		target += "#" + fragment
	}
	compiled, err := compiler.Compile(target)
	require.NoError(t, err, "compile vendored spec schema %s", target)
	return compiled
}

func TestVendoredSpecSchemas_Metadata(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "schemas", "spec", "spec-version.json"))
	require.NoError(t, err, "read schemas/spec/spec-version.json")

	var meta struct {
		Repository string   `json:"repository"`
		Commit     string   `json:"commit"`
		Schemas    []string `json:"schemas"`
	}
	require.NoError(t, json.Unmarshal(raw, &meta), "unmarshal spec-version.json")

	assert := a.New(t)
	assert.Equal("oneweave/spec", meta.Repository)
	assert.NotEmpty(meta.Commit)

	expectedSchemas := []string{
		"event-catalog.schema.json",
		"event-envelope.schema.json",
		"release-record.schema.json",
		"service-manifest.schema.json",
	}
	assert.ElementsMatch(expectedSchemas, meta.Schemas)

	for _, schemaFile := range meta.Schemas {
		t.Run("compile/"+schemaFile, func(t *testing.T) {
			_ = compileVendoredSpecSchema(t, schemaFile, "")
		})
	}
}

func TestVendoredSpecSchemas_EventEnvelope(t *testing.T) {
	schema := compileVendoredSpecSchema(t, "event-envelope.schema.json", "")
	fixtures := validSchemaFixtures(t)

	checked := 0
	for name, fixture := range fixtures {
		if !strings.HasSuffix(name, "CloudEvent") {
			continue
		}
		t.Run("valid/"+name, func(t *testing.T) {
			a.NoError(t, validateValueAgainstSchema(t, schema, fixture),
				"CloudEvent fixture %s must satisfy vendored event-envelope.schema.json", name)
		})
		checked++
	}
	require.GreaterOrEqual(t, checked, 38, "expected all CloudEvent fixtures to be validated against event-envelope.schema.json")

	t.Run("rejects missing tenantid", func(t *testing.T) {
		ev := fixtures["ArtifactReleaseRetiredCloudEvent"].(release.ArtifactReleaseRetiredCloudEvent)
		ev.TenantID = ""
		a.Error(t, lib.ValidateStruct(&ev), "missing tenantid must fail Go struct validation")

		raw, err := json.Marshal(ev)
		require.NoError(t, err)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(raw, &payload))
		delete(payload, "tenantid")
		a.Error(t, validateValueAgainstSchema(t, schema, payload), "missing tenantid must fail event-envelope.schema.json")
	})

	t.Run("rejects removed partitionkey extension", func(t *testing.T) {
		ev := fixtures["ArtifactReleaseRetiredCloudEvent"].(release.ArtifactReleaseRetiredCloudEvent)
		raw, err := json.Marshal(ev)
		require.NoError(t, err)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(raw, &payload))
		payload["partitionkey"] = "some-key"
		a.Error(t, validateValueAgainstSchema(t, schema, payload), "partitionkey must be rejected by event-envelope.schema.json")
	})
}

func TestVendoredSpecSchemas_ServiceManifest(t *testing.T) {
	schema := compileVendoredSpecSchema(t, "service-manifest.schema.json", "")
	fixtures := validSchemaFixtures(t)

	t.Run("valid internal PluginManifest", func(t *testing.T) {
		manifest := fixtures["PluginManifest"].(lib.PluginManifest)
		a.NoError(t, lib.ValidateStruct(&manifest))
		a.NoError(t, validateValueAgainstSchema(t, schema, manifest))
	})

	t.Run("valid external ExtPluginManifest", func(t *testing.T) {
		ext := lib.NewExtPluginManifest()
		ext.Metadata = fixtures["PluginManifestMetadata"].(lib.PluginManifestMetadata)
		ext.Spec.Interfaces = ptr(fixtures["PluginManifestInterfaces"].(lib.PluginManifestInterfaces))
		ext.Spec.Dependencies = ptr(fixtures["PluginManifestDependencies"].(lib.PluginManifestDependencies))
		ext.Spec.Provenance = ptr(fixtures["PluginManifestProvenance"].(lib.PluginManifestProvenance))
		a.NoError(t, lib.ValidateStruct(&ext))
		a.NoError(t, validateValueAgainstSchema(t, schema, ext))

		yamlData := []byte(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: core
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
  x-cost-center: platform-core
spec:
  interfaces:
    rest:
      spec: ./openapi.yaml
    events:
      spec: ./asyncapi.yaml
  dependencies:
    services:
      - name: artifact-registry
        version: 1.2.0
        required: true
        compatibilityRule: minor
      - name: tenant-management
        version: "1.2"
        required: true
      - name: service-registry
        version: v1
        required: false
  provenance:
    signature: sig-base64
    digest: sha256:` + parityTestSHA256 + `
    sourceRevision: abc1234
x-extension-demo:
  tier: gold
`)
		a.NoError(t, validateRawYAMLAgainstSchema(t, schema, yamlData))
		converted, err := lib.ParseAndConvertManifest(yamlData, fixtures["ReleaseImagePullTarget"].(lib.ReleaseImagePullTarget))
		require.NoError(t, err)
		a.NoError(t, validateValueAgainstSchema(t, schema, converted))
	})

	t.Run("raw YAML examples pass both JSON Schema and ParseAndConvertManifest", func(t *testing.T) {
		pullTarget := fixtures["ReleaseImagePullTarget"].(lib.ReleaseImagePullTarget)
		for _, exampleFile := range []string{"weave-min.yaml", "weave-max.yaml"} {
			t.Run(exampleFile, func(t *testing.T) {
				rawYAML, err := os.ReadFile(filepath.Join("..", "examples", exampleFile))
				require.NoError(t, err)
				a.NoError(t, validateRawYAMLAgainstSchema(t, schema, rawYAML), "%s must satisfy service-manifest.schema.json", exampleFile)
				converted, err := lib.ParseAndConvertManifest(rawYAML, pullTarget)
				require.NoError(t, err, "%s must pass ParseAndConvertManifest", exampleFile)
				a.NoError(t, validateValueAgainstSchema(t, schema, converted), "converted %s must satisfy service-manifest.schema.json", exampleFile)
			})
		}
	})

	t.Run("omitted interfaces and dependencies pass JSON Schema and infer empty arrays", func(t *testing.T) {
		pullTarget := fixtures["ReleaseImagePullTarget"].(lib.ReleaseImagePullTarget)
		positiveCases := []struct {
			name string
			spec string
		}{
			{
				name: "empty spec",
				spec: "spec: {}",
			},
			{
				name: "empty interfaces and omitted dependencies",
				spec: "spec:\n  interfaces: {}",
			},
			{
				name: "only rest interface",
				spec: "spec:\n  interfaces:\n    rest:\n      spec: ./openapi.yaml",
			},
			{
				name: "only events interface",
				spec: "spec:\n  interfaces:\n    events:\n      spec: ./asyncapi.yaml",
			},
			{
				name: "empty dependencies and omitted interfaces",
				spec: "spec:\n  dependencies: {}",
			},
		}

		for _, tc := range positiveCases {
			t.Run(tc.name, func(t *testing.T) {
				raw := []byte(fmt.Sprintf(`
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: core
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
%s
`, tc.spec))
				a.NoError(t, validateRawYAMLAgainstSchema(t, schema, raw), "%s must satisfy service-manifest.schema.json", tc.name)
				converted, err := lib.ParseAndConvertManifest(raw, pullTarget)
				require.NoError(t, err, "%s must pass ParseAndConvertManifest", tc.name)
				a.NotNil(t, converted.Spec.Interfaces.REST.Endpoints.Public)
				a.Empty(t, converted.Spec.Interfaces.REST.Endpoints.Public)
				a.NotNil(t, converted.Spec.Interfaces.REST.Endpoints.Internal)
				a.Empty(t, converted.Spec.Interfaces.REST.Endpoints.Internal)
				a.NotNil(t, converted.Spec.Interfaces.Events.Events.Publishes)
				a.Empty(t, converted.Spec.Interfaces.Events.Events.Publishes)
				a.NotNil(t, converted.Spec.Interfaces.Events.Events.Consumes)
				a.Empty(t, converted.Spec.Interfaces.Events.Events.Consumes)
				a.NotNil(t, converted.Spec.Dependencies.Services)
				a.Empty(t, converted.Spec.Dependencies.Services)
				a.NoError(t, validateValueAgainstSchema(t, schema, converted), "converted %s must satisfy service-manifest.schema.json", tc.name)
			})
		}
	})

	t.Run("raw YAML negative fixtures fail both JSON Schema and ParseAndConvertManifest", func(t *testing.T) {
		pullTarget := fixtures["ReleaseImagePullTarget"].(lib.ReleaseImagePullTarget)
		negativeCases := []struct {
			name string
			yaml string
		}{
			{
				name: "kind Manifest with spec.imagePullTarget",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: core
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  imagePullTarget:
    name: example-service
    kind: oci-registry
    protocol: oci
    baseUrl: registry.oneweave.internal/
    namespace: core/
    tags:
      - 1.0.0
  interfaces:
    rest: {}
    events: {}
  dependencies:
    services: []
`,
			},
			{
				name: "missing metadata.owner",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: core
  name: example-service
  version: 1.0.0
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest: {}
    events: {}
  dependencies:
    services: []
`,
			},
			{
				name: "missing metadata.documentation",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: core
  name: example-service
  version: 1.0.0
  owner: platform-team
spec:
  interfaces:
    rest: {}
    events: {}
  dependencies:
    services: []
`,
			},
			{
				name: "removed spec.interfaces.soap",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: core
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest: {}
    events: {}
    soap:
      wsdlRef: ./service.wsdl
  dependencies:
    services: []
`,
			},
			{
				name: "unknown non-x field",
				yaml: `
apiVersion: oneweave/v1alpha
kind: Manifest
metadata:
  namespace: core
  name: example-service
  version: 1.0.0
  owner: platform-team
  documentation: https://docs.oneweave.io/services/example-service
spec:
  interfaces:
    rest: {}
    events: {}
  dependencies:
    services: []
  unexpectedField: true
`,
			},
		}

		for _, tc := range negativeCases {
			t.Run(tc.name, func(t *testing.T) {
				raw := []byte(tc.yaml)
				a.Error(t, validateRawYAMLAgainstSchema(t, schema, raw), "%s must fail service-manifest.schema.json", tc.name)
				_, err := lib.ParseAndConvertManifest(raw, pullTarget)
				a.Error(t, err, "%s must fail ParseAndConvertManifest", tc.name)
			})
		}
	})

	t.Run("rejects dependency missing version", func(t *testing.T) {
		manifest := fixtures["PluginManifest"].(lib.PluginManifest)
		manifest.Spec.Dependencies.Services = []lib.PluginManifestDependency{
			{Name: "artifact-registry", Required: ptr(true)},
		}
		a.Error(t, lib.ValidateStruct(&manifest))
		a.Error(t, validateValueAgainstSchema(t, schema, manifest))
	})

	t.Run("rejects invalid compatibilityRule", func(t *testing.T) {
		manifest := fixtures["PluginManifest"].(lib.PluginManifest)
		manifest.Spec.Dependencies.Services = []lib.PluginManifestDependency{
			{
				Name:              "artifact-registry",
				Version:           "1.0.0",
				Required:          ptr(true),
				CompatibilityRule: ptr("patch"),
			},
		}
		a.Error(t, lib.ValidateStruct(&manifest))
		a.Error(t, validateValueAgainstSchema(t, schema, manifest))
	})

	t.Run("rejects invalid kind ServiceManifest", func(t *testing.T) {
		manifest := fixtures["PluginManifest"].(lib.PluginManifest)
		manifest.Kind = "ServiceManifest"
		a.Error(t, lib.ValidateStruct(&manifest))
		a.Error(t, validateValueAgainstSchema(t, schema, manifest))
	})
}

func TestVendoredSpecSchemas_ReleaseRecord(t *testing.T) {
	sourceSchema := compileVendoredSpecSchema(t, "release-record.schema.json", "/$defs/ReleaseSource")
	targetSchema := compileVendoredSpecSchema(t, "release-record.schema.json", "/$defs/ReleaseTarget")
	fixtures := validSchemaFixtures(t)

	t.Run("valid ReleaseSource without BuildArgs", func(t *testing.T) {
		// Note: ReleaseSource.BuildArgs is currently retained on lib.ReleaseSource because
		// artifact-builder in oneweave/core consumes it; it is omitted in JSON when empty.
		src := fixtures["ReleaseSource"].(lib.ReleaseSource)
		src.BuildArgs = nil
		a.NoError(t, lib.ValidateStruct(&src))
		a.NoError(t, validateValueAgainstSchema(t, sourceSchema, src))
	})

	t.Run("valid ReleaseTarget with linux/amd64 platform", func(t *testing.T) {
		target := fixtures["ReleaseTarget"].(lib.ReleaseTarget)
		a.Equal(t, "linux/amd64", target.Platform)
		a.NoError(t, lib.ValidateStruct(&target))
		a.NoError(t, validateValueAgainstSchema(t, targetSchema, target))
	})

	t.Run("rejects non-linux/amd64 ReleaseTarget platform", func(t *testing.T) {
		target := fixtures["ReleaseTarget"].(lib.ReleaseTarget)
		target.Platform = "linux/arm64"
		a.Error(t, lib.ValidateStruct(&target))
		a.Error(t, validateValueAgainstSchema(t, targetSchema, target))

		target.Platform = "darwin/arm64"
		a.Error(t, lib.ValidateStruct(&target))
		a.Error(t, validateValueAgainstSchema(t, targetSchema, target))
	})

	t.Run("rejects empty ReleaseTarget platform", func(t *testing.T) {
		target := fixtures["ReleaseTarget"].(lib.ReleaseTarget)
		target.Platform = ""
		a.Error(t, lib.ValidateStruct(&target))
		a.Error(t, validateValueAgainstSchema(t, targetSchema, target))
	})
}

func TestVendoredSpecSchemas_EventCatalog(t *testing.T) {
	catalogSchema := compileVendoredSpecSchema(t, "event-catalog.schema.json", "")

	rawYAML, err := os.ReadFile(filepath.Join("..", "asyncapi.yaml"))
	require.NoError(t, err, "read asyncapi.yaml")

	var root map[string]any
	require.NoError(t, yaml.Unmarshal(rawYAML, &root), "unmarshal asyncapi.yaml")

	rawChannels, ok := root["channels"].(map[string]any)
	require.True(t, ok, "asyncapi.yaml must define top-level channels")

	components, ok := root["components"].(map[string]any)
	require.True(t, ok)
	rawMessages, ok := components["messages"].(map[string]any)
	require.True(t, ok)

	assert := a.New(t)
	assert.Len(rawChannels, len(rawMessages), "every component message must have a corresponding channel")

	referencedMessages := map[string]bool{}
	var catalogChannels []map[string]any

	for channelKey, rawCh := range rawChannels {
		ch, ok := rawCh.(map[string]any)
		require.True(t, ok, "channel %s must be a map", channelKey)

		address := asString(ch["address"])
		require.NotEmpty(t, address, "channel %s must define address", channelKey)

		profile := asString(ch["x-event-profile"])
		assert.Contains([]string{"restricted", "unrestricted"}, profile,
			"channel %s must declare x-event-profile as restricted or unrestricted", channelKey)

		chMsgs, ok := ch["messages"].(map[string]any)
		require.True(t, ok, "channel %s must define messages map", channelKey)
		require.NotEmpty(t, chMsgs, "channel %s must reference at least one message", channelKey)

		var firstMsgName string
		for msgKey, rawRef := range chMsgs {
			refMap, ok := rawRef.(map[string]any)
			require.True(t, ok, "channel %s message %s must be a $ref object", channelKey, msgKey)
			ref := asString(refMap["$ref"])
			msgName := strings.TrimPrefix(ref, "#/components/messages/")
			require.NotEqual(t, ref, msgName, "channel %s message %s must reference #/components/messages/...", channelKey, msgKey)
			_, exists := rawMessages[msgName]
			assert.True(exists, "channel %s references unknown message %s", channelKey, msgName)
			referencedMessages[msgName] = true
			if firstMsgName == "" {
				firstMsgName = msgName
			}
		}

		version := "v1"
		if strings.Contains(address, ".liveness.") {
			version = "unversioned"
		}
		summary := asString(ch["summary"])
		if summary == "" {
			summary = asString(ch["description"])
		}
		if summary == "" {
			summary = "Channel for " + address
		}

		catalogChannels = append(catalogChannels, map[string]any{
			"name":         address,
			"version":      version,
			"eventProfile": profile,
			"messageName":  firstMsgName,
			"publisher":    "platform",
			"subscribers":  []any{},
			"summary":      summary,
		})
	}

	for msgName := range rawMessages {
		assert.True(referencedMessages[msgName], "component message %s is not referenced by any channel", msgName)
	}

	catalogDoc := map[string]any{
		"catalogVersion": "2.3.0",
		"sourceContract": "github.com/oneweave/event-api/v2/asyncapi.yaml",
		"channels":       catalogChannels,
	}
	assert.NoError(validateValueAgainstSchema(t, catalogSchema, catalogDoc),
		"asyncapi.yaml channels must satisfy vendored event-catalog.schema.json")

	t.Run("rejects invalid eventProfile", func(t *testing.T) {
		badCatalog := map[string]any{
			"catalogVersion": "2.3.0",
			"channels": []map[string]any{
				{
					"name":         "tenant.registered.v1",
					"version":      "v1",
					"eventProfile": "public",
					"publisher":    "tenant-management",
					"subscribers":  []any{},
					"summary":      "Invalid profile test",
				},
			},
		}
		a.Error(t, validateValueAgainstSchema(t, catalogSchema, badCatalog))
	})
}
