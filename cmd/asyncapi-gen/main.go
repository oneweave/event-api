package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"go.yaml.in/yaml/v3"
)

const moduleImportPath = "github.com/oneweave/event-api/v2/lib"

// orderedMap preserves YAML key declaration order while allowing O(1) lookup.
type orderedMap[V any] struct {
	Keys   []string
	Values map[string]V
}

func newOrderedMap[V any]() *orderedMap[V] {
	return &orderedMap[V]{Values: map[string]V{}}
}

func (m *orderedMap[V]) Set(k string, v V) {
	if _, exists := m.Values[k]; !exists {
		m.Keys = append(m.Keys, k)
	}
	m.Values[k] = v
}

type asyncAPIDoc struct {
	Packages map[string]packageConfig
	Messages *orderedMap[*messageSpec]
	Schemas  *orderedMap[*schemaSpec]
}

type packageConfig struct {
	Prefix string
}

type messageSpec struct {
	Name       string
	Title      string
	PayloadRef string
}

type constructorParam struct {
	Name  string
	Type  string
	Field string
}

type schemaSpec struct {
	Name        string
	Description string
	Ref         string
	Type        string
	Format      string
	Pattern     string
	Enum        []string
	Default     any
	HasDefault  bool
	MinItems    *int
	MinLength   *int
	Minimum     *int
	Nullable    bool
	Required    map[string]bool
	Properties  *orderedMap[*schemaSpec]
	Items       *schemaSpec
	Additional  *schemaSpec
	AnyAddl     bool

	// x-go-* extensions
	GoPackage             string
	GoFile                string
	GoName                string
	GoType                string
	GoPointer             *bool
	GoOmitEmpty           *bool
	GoEmbed               []string
	GoBSONInline          bool
	GoValidate            string
	GoValidateOverride    *string
	GoDefault             any
	HasGoDefault          bool
	GoInitEmpty           *bool
	GoConstructor         string
	GoSkipConstructor     bool
	GoConstructorParams   []constructorParam
	GoPassParamToDataCtor bool
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// expandMapping returns ordered key/value pairs from a YAML mapping node,
// expanding YAML merge keys (<<) while allowing explicit keys to override merged ones.
func expandMapping(n *yaml.Node) *orderedMap[*yaml.Node] {
	n = resolveAlias(n)
	out := newOrderedMap[*yaml.Node]()
	if n == nil || n.Kind != yaml.MappingNode {
		return out
	}

	// First process merge keys so explicit keys always win.
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		v := resolveAlias(n.Content[i+1])
		if k.Tag == "!!merge" {
			switch v.Kind {
			case yaml.MappingNode:
				merged := expandMapping(v)
				for _, mk := range merged.Keys {
					out.Set(mk, merged.Values[mk])
				}
			case yaml.SequenceNode:
				for _, elem := range v.Content {
					merged := expandMapping(elem)
					for _, mk := range merged.Keys {
						out.Set(mk, merged.Values[mk])
					}
				}
			}
		}
	}

	// Then process explicit keys.
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		if k.Tag == "!!merge" {
			continue
		}
		out.Set(k.Value, resolveAlias(n.Content[i+1]))
	}
	return out
}

func nodeString(n *yaml.Node) string {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

func nodeBool(n *yaml.Node) (bool, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return false, false
	}
	var b bool
	if err := n.Decode(&b); err != nil {
		return false, false
	}
	return b, true
}

func nodeInt(n *yaml.Node) (int, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return 0, false
	}
	var v int
	if err := n.Decode(&v); err != nil {
		return 0, false
	}
	return v, true
}

func nodeStringSlice(n *yaml.Node) []string {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]string, 0, len(n.Content))
	for _, item := range n.Content {
		out = append(out, nodeString(item))
	}
	return out
}

func nodeAny(n *yaml.Node) (any, bool) {
	n = resolveAlias(n)
	if n == nil {
		return nil, false
	}
	var v any
	if err := n.Decode(&v); err != nil {
		return nil, false
	}
	return v, true
}

func parseSchemaNode(name string, n *yaml.Node) *schemaSpec {
	m := expandMapping(n)
	s := &schemaSpec{
		Name:        name,
		Description: nodeString(m.Values["description"]),
		Ref:         nodeString(m.Values["$ref"]),
		Type:        nodeString(m.Values["type"]),
		Format:      nodeString(m.Values["format"]),
		Pattern:     nodeString(m.Values["pattern"]),
		Enum:        nodeStringSlice(m.Values["enum"]),
		Required:    map[string]bool{},
		Properties:  newOrderedMap[*schemaSpec](),

		GoPackage:     nodeString(m.Values["x-go-package"]),
		GoFile:        nodeString(m.Values["x-go-file"]),
		GoName:        nodeString(m.Values["x-go-name"]),
		GoType:        nodeString(m.Values["x-go-type"]),
		GoEmbed:       nodeStringSlice(m.Values["x-go-embed"]),
		GoValidate:    nodeString(m.Values["x-go-validate"]),
		GoConstructor: nodeString(m.Values["x-go-constructor"]),
	}

	if n, exists := m.Values["x-go-validate-override"]; exists {
		v := nodeString(n)
		s.GoValidateOverride = &v
	}

	if v, ok := nodeBool(m.Values["nullable"]); ok {
		s.Nullable = v
	}
	if v, ok := nodeBool(m.Values["x-go-pointer"]); ok {
		s.GoPointer = &v
	}
	if v, ok := nodeBool(m.Values["x-go-omitempty"]); ok {
		s.GoOmitEmpty = &v
	}
	if v, ok := nodeBool(m.Values["x-go-bson-inline"]); ok {
		s.GoBSONInline = v
	}
	if v, ok := nodeBool(m.Values["x-go-init-empty"]); ok {
		s.GoInitEmpty = &v
	}
	if v, ok := nodeBool(m.Values["x-go-skip-constructor"]); ok {
		s.GoSkipConstructor = v
	}
	if v, ok := nodeBool(m.Values["x-go-pass-param-to-data-ctor"]); ok {
		s.GoPassParamToDataCtor = v
	}
	if v, ok := nodeInt(m.Values["minItems"]); ok {
		s.MinItems = &v
	}
	if v, ok := nodeInt(m.Values["minLength"]); ok {
		s.MinLength = &v
	}
	if v, ok := nodeInt(m.Values["minimum"]); ok {
		s.Minimum = &v
	}
	if defNode, exists := m.Values["default"]; exists {
		if v, ok := nodeAny(defNode); ok {
			s.Default = v
			s.HasDefault = true
		}
	}
	if defNode, exists := m.Values["x-go-default"]; exists {
		if v, ok := nodeAny(defNode); ok {
			s.GoDefault = v
			s.HasGoDefault = true
		}
	}
	for _, r := range nodeStringSlice(m.Values["required"]) {
		s.Required[r] = true
	}
	if propsNode, exists := m.Values["properties"]; exists {
		pm := expandMapping(propsNode)
		for _, pk := range pm.Keys {
			s.Properties.Set(pk, parseSchemaNode(pk, pm.Values[pk]))
		}
	}
	if itemsNode, exists := m.Values["items"]; exists {
		s.Items = parseSchemaNode(name+"Item", itemsNode)
	}
	if addlNode, exists := m.Values["additionalProperties"]; exists {
		addlNode = resolveAlias(addlNode)
		if b, ok := nodeBool(addlNode); ok {
			s.AnyAddl = b
		} else if addlNode.Kind == yaml.MappingNode {
			s.Additional = parseSchemaNode(name+"Value", addlNode)
		}
	}
	if paramsNode, exists := m.Values["x-go-constructor-params"]; exists {
		paramsNode = resolveAlias(paramsNode)
		if paramsNode.Kind == yaml.SequenceNode {
			for _, pn := range paramsNode.Content {
				pm := expandMapping(pn)
				s.GoConstructorParams = append(s.GoConstructorParams, constructorParam{
					Name:  nodeString(pm.Values["name"]),
					Type:  nodeString(pm.Values["type"]),
					Field: nodeString(pm.Values["field"]),
				})
			}
		}
	}

	return s
}

func parseAsyncAPI(raw []byte) (*asyncAPIDoc, error) {
	var rootNode yaml.Node
	if err := yaml.Unmarshal(raw, &rootNode); err != nil {
		return nil, fmt.Errorf("unmarshal yaml: %w", err)
	}
	if rootNode.Kind != yaml.DocumentNode || len(rootNode.Content) == 0 {
		return nil, fmt.Errorf("empty yaml document")
	}

	root := expandMapping(rootNode.Content[0])
	doc := &asyncAPIDoc{
		Packages: map[string]packageConfig{},
		Messages: newOrderedMap[*messageSpec](),
		Schemas:  newOrderedMap[*schemaSpec](),
	}

	if pkgsNode, exists := root.Values["x-go-packages"]; exists {
		pm := expandMapping(pkgsNode)
		for _, pkgName := range pm.Keys {
			cfgMap := expandMapping(pm.Values[pkgName])
			doc.Packages[pkgName] = packageConfig{
				Prefix: nodeString(cfgMap.Values["prefix"]),
			}
		}
	}

	components := expandMapping(root.Values["components"])
	if msgsNode, exists := components.Values["messages"]; exists {
		mm := expandMapping(msgsNode)
		for _, mk := range mm.Keys {
			msgMap := expandMapping(mm.Values[mk])
			payloadMap := expandMapping(msgMap.Values["payload"])
			doc.Messages.Set(mk, &messageSpec{
				Name:       nodeString(msgMap.Values["name"]),
				Title:      nodeString(msgMap.Values["title"]),
				PayloadRef: nodeString(payloadMap.Values["$ref"]),
			})
		}
	}

	if schemasNode, exists := components.Values["schemas"]; exists {
		sm := expandMapping(schemasNode)
		for _, sk := range sm.Keys {
			doc.Schemas.Set(sk, parseSchemaNode(sk, sm.Values[sk]))
		}
	}

	return doc, nil
}

// --- Rendering IR ---

type fileModel struct {
	Package         string
	ImportLib       bool
	HasPrefix       bool
	Prefix          string
	Constants       []constModel
	IncludeLiveness bool
	EnumTypes       []enumTypeModel
	Structs         []structModel
}

type enumTypeModel struct {
	Name    string
	Comment string
	Values  []constModel
}

type constModel struct {
	Name  string
	Value string
}

type structModel struct {
	Name            string
	Comment         string
	Embeds          []embedModel
	Fields          []fieldModel
	SkipConstructor bool
	CtorName        string
	CtorParams      string
	CtorPreamble    []string
	CtorInits       []ctorInitModel
}

type embedModel struct {
	TypeExpr string
	Tag      string
}

type fieldModel struct {
	Name     string
	TypeExpr string
	Tag      string
}

type ctorInitModel struct {
	Field string
	Expr  string
}

var commonAcronyms = map[string]string{
	"id":   "ID",
	"url":  "URL",
	"uri":  "URI",
	"api":  "API",
	"cpu":  "CPU",
	"rest": "REST",
	"http": "HTTP",
}

func toGoFieldName(propName string) string {
	// Split camelCase / snake_case into words.
	var words []string
	var cur strings.Builder
	runes := []rune(propName)
	for i, r := range runes {
		if r == '_' || r == '-' {
			if cur.Len() > 0 {
				words = append(words, cur.String())
				cur.Reset()
			}
			continue
		}
		if i > 0 && unicode.IsUpper(r) && !unicode.IsUpper(runes[i-1]) {
			if cur.Len() > 0 {
				words = append(words, cur.String())
				cur.Reset()
			}
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		words = append(words, cur.String())
	}

	var out strings.Builder
	for _, w := range words {
		lower := strings.ToLower(w)
		if acr, ok := commonAcronyms[lower]; ok {
			out.WriteString(acr)
		} else {
			r := []rune(lower)
			if len(r) > 0 {
				r[0] = unicode.ToUpper(r[0])
				out.WriteString(string(r))
			}
		}
	}
	return out.String()
}

func toSnakeCase(s string) string {
	var out strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
				out.WriteByte('_')
			}
			out.WriteRune(unicode.ToLower(r))
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func refName(ref string) string {
	return strings.TrimPrefix(ref, "#/components/schemas/")
}

func schemaPackage(s *schemaSpec) string {
	if s.GoPackage != "" {
		return s.GoPackage
	}
	return "lib"
}

func schemaFile(s *schemaSpec) string {
	if s.GoFile != "" {
		return s.GoFile
	}
	return "models"
}

func isCloudEventSchema(s *schemaSpec) bool {
	return strings.HasSuffix(s.Name, "CloudEvent")
}

func isEmptyObjectSchema(s *schemaSpec) bool {
	return s.Type == "object" && len(s.Properties.Keys) == 0 && s.Additional == nil && !s.AnyAddl && s.Ref == ""
}

func isStringEnumSchema(s *schemaSpec) bool {
	return s.Type == "string" && len(s.Enum) > 0 && s.Ref == ""
}

func qualifyType(typeName, targetPkg, currentPkg string) string {
	if targetPkg == currentPkg || targetPkg == "" {
		return typeName
	}
	if targetPkg == "lib" {
		return "lib." + typeName
	}
	return targetPkg + "." + typeName
}

func qualifyCtor(ctorName, targetPkg, currentPkg string) string {
	if targetPkg == currentPkg || targetPkg == "" {
		return ctorName
	}
	if targetPkg == "lib" {
		return "lib." + ctorName
	}
	return targetPkg + "." + ctorName
}

func ctorNameForSchema(s *schemaSpec) string {
	if s.GoConstructor != "" {
		return s.GoConstructor
	}
	return "New" + s.Name
}

var envelopePropertyKeys = []string{
	"id",
	"source",
	"specversion",
	"subject",
	"time",
	"datacontenttype",
	"dataschema",
	"correlationid",
	"causationid",
	"tenantid",
	"actor",
}

// embeddedPropertySet returns the set of JSON property names already provided by embedded structs.
func embeddedPropertySet(s *schemaSpec, doc *asyncAPIDoc) map[string]bool {
	out := map[string]bool{}
	for _, emb := range s.GoEmbed {
		switch emb {
		case "lib.Envelope":
			for _, k := range envelopePropertyKeys {
				out[k] = true
			}
		case "lib.EventFailure":
			out["failureCode"] = true
			out["failureMessage"] = true
		default:
			embName := emb
			if idx := strings.LastIndexByte(emb, '.'); idx >= 0 {
				embName = emb[idx+1:]
			}
			if embSchema, ok := doc.Schemas.Values[embName]; ok {
				for _, pk := range embSchema.Properties.Keys {
					out[pk] = true
				}
				for pk := range embeddedPropertySet(embSchema, doc) {
					out[pk] = true
				}
			}
		}
	}
	return out
}

func goTypeForProperty(prop *schemaSpec, required bool, currentPkg string, doc *asyncAPIDoc) (typeExpr string, isPtr bool, refTarget *schemaSpec, usesLib bool) {
	if prop.GoType != "" {
		base := prop.GoType
		usePtr := !required
		if prop.GoPointer != nil {
			usePtr = *prop.GoPointer
		}
		if usePtr {
			return "*" + base, true, nil, strings.HasPrefix(base, "lib.")
		}
		return base, false, nil, strings.HasPrefix(base, "lib.")
	}

	if prop.Ref != "" {
		rn := refName(prop.Ref)
		if rn == "EventID" {
			usePtr := !required
			if prop.GoPointer != nil {
				usePtr = *prop.GoPointer
			}
			if usePtr {
				return "*string", true, nil, false
			}
			return "string", false, nil, false
		}
		target := doc.Schemas.Values[rn]
		if target != nil {
			targetPkg := schemaPackage(target)
			// In domain packages, liveness data types are aliased locally as Liveness*Data.
			if currentPkg != "lib" && targetPkg == "lib" && strings.HasPrefix(rn, "Liveness") {
				targetPkg = currentPkg
			}
			base := qualifyType(rn, targetPkg, currentPkg)
			if strings.HasPrefix(base, "lib.") {
				usesLib = true
			}
			usePtr := !required
			if prop.GoPointer != nil {
				usePtr = *prop.GoPointer
			}
			if usePtr {
				return "*" + base, true, target, usesLib
			}
			return base, false, target, usesLib
		}
	}

	switch prop.Type {
	case "string":
		usePtr := !required
		if prop.GoPointer != nil {
			usePtr = *prop.GoPointer
		}
		if usePtr {
			return "*string", true, nil, false
		}
		return "string", false, nil, false
	case "boolean":
		usePtr := !required
		if prop.GoPointer != nil {
			usePtr = *prop.GoPointer
		}
		if usePtr {
			return "*bool", true, nil, false
		}
		return "bool", false, nil, false
	case "integer":
		usePtr := !required
		if prop.GoPointer != nil {
			usePtr = *prop.GoPointer
		}
		if usePtr {
			return "*int", true, nil, false
		}
		return "int", false, nil, false
	case "array":
		elemType := "any"
		if prop.Items != nil {
			et, _, _, elemUsesLib := goTypeForProperty(prop.Items, true, currentPkg, doc)
			elemType = et
			if elemUsesLib {
				usesLib = true
			}
		}
		return "[]" + elemType, false, nil, usesLib
	case "object":
		if prop.AnyAddl {
			usePtr := !required
			if prop.GoPointer != nil {
				usePtr = *prop.GoPointer
			}
			if usePtr {
				return "*map[string]any", true, nil, false
			}
			return "map[string]any", false, nil, false
		}
		if prop.Additional != nil {
			valType, _, _, valUsesLib := goTypeForProperty(prop.Additional, true, currentPkg, doc)
			if valUsesLib {
				usesLib = true
			}
			usePtr := !required
			if prop.GoPointer != nil {
				usePtr = *prop.GoPointer
			}
			if usePtr {
				return "*map[string]" + valType, true, nil, usesLib
			}
			return "map[string]" + valType, false, nil, usesLib
		}
		return "map[string]any", false, nil, false
	default:
		return "any", false, nil, false
	}
}

func buildValidateTag(prop *schemaSpec, required bool, isPtr bool, refTarget *schemaSpec) string {
	if prop.GoValidateOverride != nil {
		return *prop.GoValidateOverride
	}

	var tokens []string

	// Empty struct (e.g. LivenessRequestedData) has no required tag because validator WithRequiredStructEnabled rejects empty structs.
	if refTarget != nil && isEmptyObjectSchema(refTarget) {
		return prop.GoValidate
	}

	// Required / omitempty / omitnil
	if required {
		// Integer fields with minimum: 0 cannot use `required` because 0 is valid.
		if prop.Type == "integer" && prop.Minimum != nil {
			switch *prop.Minimum {
			case 0:
				tokens = append(tokens, "gte=0")
			case 1:
				tokens = append(tokens, "gt=0")
			default:
				tokens = append(tokens, fmt.Sprintf("gte=%d", *prop.Minimum))
			}
		} else if prop.Type == "object" && prop.Additional != nil {
			// Map fields use `notnil` so empty maps `{}` are valid.
			tokens = append(tokens, "notnil")
		} else {
			tokens = append(tokens, "required")
		}
	} else {
		// Optional field
		isRefStringEnum := refTarget != nil && isStringEnumSchema(refTarget)
		if prop.GoValidate != "" || prop.Type == "array" || (prop.MinLength != nil && *prop.MinLength > 0) || prop.Ref != "" || prop.Format != "" || len(prop.Enum) > 0 || isRefStringEnum {
			if isPtr && (prop.MinLength != nil || prop.GoValidate != "" || prop.Format != "" || len(prop.Enum) > 0 || isRefStringEnum) {
				tokens = append(tokens, "omitnil")
			} else {
				tokens = append(tokens, "omitempty")
			}
		}
	}

	// EventID
	if prop.Ref == "#/components/schemas/EventID" {
		tokens = append(tokens, "eventid")
	}

	// Enum (inline or referenced top-level string enum)
	enumVals := prop.Enum
	if len(enumVals) == 0 && refTarget != nil && isStringEnumSchema(refTarget) {
		enumVals = refTarget.Enum
	}
	if len(enumVals) == 1 {
		tokens = append(tokens, "eq="+enumVals[0])
	} else if len(enumVals) > 1 {
		tokens = append(tokens, "oneof="+strings.Join(enumVals, " "))
	}

	// Format & Pattern
	switch prop.Format {
	case "date-time":
		tokens = append(tokens, "datetime=2006-01-02T15:04:05Z07:00")
	case "email":
		tokens = append(tokens, "email")
	case "uri":
		if prop.Pattern == "^https?://" {
			tokens = append(tokens, "http_url")
		} else {
			tokens = append(tokens, "uri")
		}
	}

	switch prop.Pattern {
	case "^[a-fA-F0-9]{64}$":
		tokens = append(tokens, "sha256")
	case "/$":
		tokens = append(tokens, "endswith=/")
	case "^/":
		tokens = append(tokens, "startswith=/")
	case "^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$":
		tokens = append(tokens, "dns1123label")
	}

	// minLength on pointer string (e.g. owner, rest.spec, events.spec) so non-nil pointers to empty strings are rejected
	if isPtr && prop.MinLength != nil && *prop.MinLength > 0 && prop.GoValidate == "" {
		tokens = append(tokens, fmt.Sprintf("min=%d", *prop.MinLength))
	}

	// minItems on array
	if prop.MinItems != nil && *prop.MinItems > 0 {
		tokens = append(tokens, fmt.Sprintf("min=%d", *prop.MinItems))
	}

	// Extra custom validators from x-go-validate.
	// Deduplicate within the current validator scope only: `dive` starts a new
	// element-level scope where tokens such as `required` are valid again.
	if prop.GoValidate != "" {
		scopeStart := 0
		for i := len(tokens) - 1; i >= 0; i-- {
			if tokens[i] == "dive" {
				scopeStart = i + 1
				break
			}
		}
		for _, tok := range strings.Split(prop.GoValidate, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			if tok == "dive" {
				tokens = append(tokens, tok)
				scopeStart = len(tokens)
				continue
			}
			if !slices.Contains(tokens[scopeStart:], tok) {
				tokens = append(tokens, tok)
			}
		}
	}

	// Array / map dive
	if prop.Type == "array" {
		if !slices.Contains(tokens, "dive") {
			tokens = append(tokens, "dive")
		}
		if prop.Items != nil {
			diveScope := tokens[slices.Index(tokens, "dive")+1:]
			if prop.Items.Format == "uri" && prop.Items.Pattern == "^https?://" {
				if !slices.Contains(diveScope, "http_url") {
					tokens = append(tokens, "http_url")
				}
			} else if prop.Items.Format == "uri" {
				if !slices.Contains(diveScope, "uri") {
					tokens = append(tokens, "uri")
				}
			} else if prop.Items.MinLength != nil && *prop.Items.MinLength > 0 {
				if !slices.Contains(diveScope, "required") {
					tokens = append(tokens, "required")
				}
			} else if prop.MinItems != nil && *prop.MinItems > 0 && prop.Items.Type == "string" {
				if !slices.Contains(diveScope, "required") {
					tokens = append(tokens, "required")
				}
			}
			diveScope = tokens[slices.Index(tokens, "dive")+1:]
			if len(prop.Items.Enum) == 1 {
				enumTok := "eq=" + prop.Items.Enum[0]
				if !slices.Contains(diveScope, enumTok) {
					tokens = append(tokens, enumTok)
				}
			} else if len(prop.Items.Enum) > 1 {
				enumTok := "oneof=" + strings.Join(prop.Items.Enum, " ")
				if !slices.Contains(diveScope, enumTok) {
					tokens = append(tokens, enumTok)
				}
			}
			if prop.Items.GoValidate != "" {
				for _, tok := range strings.Split(prop.Items.GoValidate, ",") {
					tok = strings.TrimSpace(tok)
					if tok != "" && !slices.Contains(tokens[slices.Index(tokens, "dive")+1:], tok) {
						tokens = append(tokens, tok)
					}
				}
			}
		}
	} else if prop.Type == "object" && prop.Additional != nil {
		if !slices.Contains(tokens, "dive") {
			tokens = append(tokens, "dive")
		}
	}

	return strings.Join(tokens, ",")
}

func formatGoLiteral(v any) string {
	switch x := v.(type) {
	case string:
		return strconv.Quote(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(x)
	case []any:
		elems := make([]string, 0, len(x))
		for _, item := range x {
			elems = append(elems, formatGoLiteral(item))
		}
		return "[]string{" + strings.Join(elems, ", ") + "}"
	default:
		return fmt.Sprintf("%#v", v)
	}
}

func generateFiles(doc *asyncAPIDoc) (map[string][]byte, error) {
	// Map CloudEvent schema name -> message const name (e.g. ArtifactReleaseRequestedCloudEvent -> ArtifactReleaseRequestedV1Type).
	schemaToConst := map[string]string{}
	// Map package -> ordered list of constants.
	pkgConsts := map[string][]constModel{}

	for _, mk := range doc.Messages.Keys {
		msg := doc.Messages.Values[mk]
		sn := refName(msg.PayloadRef)
		s := doc.Schemas.Values[sn]
		if s == nil {
			continue
		}
		pkg := schemaPackage(s)
		constName := msg.Name + "Type"
		schemaToConst[sn] = constName
		pkgConsts[pkg] = append(pkgConsts[pkg], constModel{
			Name:  constName,
			Value: msg.Title,
		})
	}

	// Group schemas by output file path (relative to outDir).
	type fileKey struct {
		pkg  string
		file string
	}
	fileOrder := []fileKey{}
	fileMap := map[fileKey]*fileModel{}
	getFile := func(pkg, file string) *fileModel {
		fk := fileKey{pkg: pkg, file: file}
		fm, ok := fileMap[fk]
		if !ok {
			fm = &fileModel{Package: pkg}
			if pkg != "lib" && file == "models" {
				if cfg, ok := doc.Packages[pkg]; ok && cfg.Prefix != "" {
					fm.HasPrefix = true
					fm.Prefix = cfg.Prefix
				}
				fm.Constants = pkgConsts[pkg]
			}
			fileMap[fk] = fm
			fileOrder = append(fileOrder, fk)
		}
		return fm
	}

	for _, sk := range doc.Schemas.Keys {
		s := doc.Schemas.Values[sk]
		if sk == "EventID" {
			continue
		}

		pkg := schemaPackage(s)
		file := schemaFile(s)
		fm := getFile(pkg, file)

		if isStringEnumSchema(s) {
			em := enumTypeModel{
				Name:    s.Name,
				Comment: s.Description,
			}
			for _, val := range s.Enum {
				em.Values = append(em.Values, constModel{
					Name:  s.Name + toGoFieldName(val),
					Value: val,
				})
			}
			fm.EnumTypes = append(fm.EnumTypes, em)
			continue
		}

		sm := structModel{
			Name:            s.Name,
			Comment:         s.Description,
			SkipConstructor: s.GoSkipConstructor,
			CtorName:        ctorNameForSchema(s),
		}

		// Constructor params
		paramByField := map[string]string{}
		if len(s.GoConstructorParams) > 0 {
			parts := make([]string, 0, len(s.GoConstructorParams))
			for _, p := range s.GoConstructorParams {
				parts = append(parts, fmt.Sprintf("%s %s", p.Name, p.Type))
				if p.Field != "" {
					paramByField[p.Field] = p.Name
				}
			}
			sm.CtorParams = strings.Join(parts, ", ")
		}

		// Determine embeds
		embeds := append([]string(nil), s.GoEmbed...)
		if len(embeds) == 0 && s.Ref != "" {
			// Direct $ref alias schema (e.g. ReleaseImagePushTarget -> ImageTarget, ArtifactBuildStartedData -> ArtifactBuildBaseData)
			rn := refName(s.Ref)
			target := doc.Schemas.Values[rn]
			if target != nil {
				embeds = append(embeds, qualifyType(rn, schemaPackage(target), pkg))
			}
		}
		if len(embeds) == 0 && isCloudEventSchema(s) {
			embeds = append(embeds, "lib.Envelope")
		}

		for _, emb := range embeds {
			if strings.HasPrefix(emb, "lib.") {
				fm.ImportLib = true
			}
			tag := "`json:\",inline\" yaml:\",inline\"`"
			if s.GoBSONInline {
				tag = "`json:\",inline\" yaml:\",inline\" bson:\",inline\"`"
			}
			sm.Embeds = append(sm.Embeds, embedModel{
				TypeExpr: emb,
				Tag:      tag,
			})

			// Initialize embedded struct in constructor
			switch emb {
			case "lib.Envelope":
				sm.CtorInits = append(sm.CtorInits, ctorInitModel{
					Field: "Envelope",
					Expr:  "lib.NewEnvelope()",
				})
			case "lib.EventFailure":
				sm.CtorInits = append(sm.CtorInits, ctorInitModel{
					Field: "EventFailure",
					Expr:  "lib.NewEventFailure()",
				})
			default:
				embPkg := pkg
				embName := emb
				if idx := strings.LastIndexByte(emb, '.'); idx >= 0 {
					embPkg = emb[:idx]
					embName = emb[idx+1:]
				}
				embField := embName
				if embSchema, ok := doc.Schemas.Values[embName]; ok {
					if isEmptyObjectSchema(embSchema) && embSchema.GoSkipConstructor {
						sm.CtorInits = append(sm.CtorInits, ctorInitModel{
							Field: embField,
							Expr:  emb + "{}",
						})
					} else {
						sm.CtorInits = append(sm.CtorInits, ctorInitModel{
							Field: embField,
							Expr:  qualifyCtor(ctorNameForSchema(embSchema), embPkg, pkg) + "()",
						})
					}
				}
			}
		}

		// Properties already covered by embedded structs
		skipProps := embeddedPropertySet(s, doc)
		if isCloudEventSchema(s) {
			for _, k := range envelopePropertyKeys {
				skipProps[k] = true
			}
		}

		for _, pk := range s.Properties.Keys {
			if skipProps[pk] {
				continue
			}
			prop := s.Properties.Values[pk]
			req := s.Required[pk]

			fieldName := prop.GoName
			if fieldName == "" {
				fieldName = toGoFieldName(pk)
			}

			typeExpr, isPtr, refTarget, usesLib := goTypeForProperty(prop, req, pkg, doc)
			if usesLib {
				fm.ImportLib = true
			}
			if pkg != "lib" && refTarget != nil && strings.HasPrefix(refTarget.Name, "Liveness") {
				fm.IncludeLiveness = true
				fm.ImportLib = true
			}

			omitEmpty := !req
			if prop.GoOmitEmpty != nil {
				omitEmpty = *prop.GoOmitEmpty
			}

			jsonTag := pk
			bsonTag := toSnakeCase(pk)
			if omitEmpty {
				jsonTag += ",omitempty"
				bsonTag += ",omitempty"
			}

			valTag := buildValidateTag(prop, req, isPtr, refTarget)

			var tagParts []string
			tagParts = append(tagParts, fmt.Sprintf(`json:%q`, jsonTag))
			tagParts = append(tagParts, fmt.Sprintf(`bson:%q`, bsonTag))
			if valTag != "" {
				tagParts = append(tagParts, fmt.Sprintf(`validate:%q`, valTag))
			}

			sm.Fields = append(sm.Fields, fieldModel{
				Name:     fieldName,
				TypeExpr: typeExpr,
				Tag:      "`" + strings.Join(tagParts, " ") + "`",
			})

			// Constructor initialization for this field
			if paramName, ok := paramByField[fieldName]; ok {
				sm.CtorInits = append(sm.CtorInits, ctorInitModel{
					Field: fieldName,
					Expr:  paramName,
				})
				continue
			}

			if isCloudEventSchema(s) && pk == "type" {
				if constName, ok := schemaToConst[s.Name]; ok {
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  constName,
					})
				} else if len(prop.Enum) == 1 {
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  strconv.Quote(prop.Enum[0]),
					})
				}
				continue
			}

			if isCloudEventSchema(s) && pk == "data" && refTarget != nil {
				targetPkg := schemaPackage(refTarget)
				if pkg != "lib" && targetPkg == "lib" && strings.HasPrefix(refTarget.Name, "Liveness") {
					targetPkg = pkg
				}
				arg := ""
				if s.GoPassParamToDataCtor && len(s.GoConstructorParams) > 0 {
					arg = s.GoConstructorParams[0].Name
				}
				sm.CtorInits = append(sm.CtorInits, ctorInitModel{
					Field: fieldName,
					Expr:  fmt.Sprintf("%s(%s)", qualifyCtor(ctorNameForSchema(refTarget), targetPkg, pkg), arg),
				})
				continue
			}

			// Default values from x-go-default or default
			if prop.HasGoDefault {
				if strExpr, ok := prop.GoDefault.(string); ok && strings.HasPrefix(strExpr, "expr:") {
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  strings.TrimPrefix(strExpr, "expr:"),
					})
				} else if isPtr {
					varName := pk + "Default"
					sm.CtorPreamble = append(sm.CtorPreamble, fmt.Sprintf("%s := %s", varName, formatGoLiteral(prop.GoDefault)))
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  "&" + varName,
					})
				} else {
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  formatGoLiteral(prop.GoDefault),
					})
				}
				continue
			}

			if prop.HasDefault {
				if isPtr {
					varName := pk + "Default"
					sm.CtorPreamble = append(sm.CtorPreamble, fmt.Sprintf("%s := %s", varName, formatGoLiteral(prop.Default)))
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  "&" + varName,
					})
				} else {
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  formatGoLiteral(prop.Default),
					})
				}
				continue
			}

			// Single-value enum default for required string fields (e.g. kind: git, platform: linux/amd64, status: healthy, apiVersion, kind)
			if req && prop.Type == "string" && len(prop.Enum) == 1 {
				if isPtr {
					varName := pk + "Default"
					sm.CtorPreamble = append(sm.CtorPreamble, fmt.Sprintf("%s := %s", varName, strconv.Quote(prop.Enum[0])))
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  "&" + varName,
					})
				} else {
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  strconv.Quote(prop.Enum[0]),
					})
				}
				continue
			}

			// Non-pointer referenced struct initialized via its constructor
			if !isPtr && refTarget != nil && !refTarget.GoSkipConstructor && !isStringEnumSchema(refTarget) {
				targetPkg := schemaPackage(refTarget)
				if pkg != "lib" && targetPkg == "lib" && strings.HasPrefix(refTarget.Name, "Liveness") {
					targetPkg = pkg
				}
				sm.CtorInits = append(sm.CtorInits, ctorInitModel{
					Field: fieldName,
					Expr:  qualifyCtor(ctorNameForSchema(refTarget), targetPkg, pkg) + "()",
				})
				continue
			}

			// Empty slice/map initialization when requested or required
			initEmpty := req && (prop.Type == "array" || (prop.Type == "object" && prop.Additional != nil))
			if prop.GoInitEmpty != nil {
				initEmpty = *prop.GoInitEmpty
			}
			if initEmpty {
				if !isPtr {
					sm.CtorInits = append(sm.CtorInits, ctorInitModel{
						Field: fieldName,
						Expr:  typeExpr + "{}",
					})
				}
			}
		}

		fm.Structs = append(fm.Structs, sm)
	}

	tmpl, err := template.New("gofile").Parse(fileTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse template: %w", err)
	}

	outputs := map[string][]byte{}
	for _, fk := range fileOrder {
		fm := fileMap[fk]
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, fm); err != nil {
			return nil, fmt.Errorf("execute template for %s/%s: %w", fk.pkg, fk.file, err)
		}
		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			return nil, fmt.Errorf("gofmt generated %s/%s: %w\n%s", fk.pkg, fk.file, err, buf.String())
		}
		var relPath string
		if fk.pkg == "lib" {
			relPath = fk.file + "_gen.go"
		} else {
			relPath = filepath.Join(fk.pkg, fk.file+"_gen.go")
		}
		outputs[relPath] = formatted
	}

	return outputs, nil
}

const fileTemplate = `// Code generated by cmd/asyncapi-gen from asyncapi.yaml. DO NOT EDIT.

package {{ .Package }}
{{- if .ImportLib }}

import (
	"` + moduleImportPath + `"
)
{{- end }}
{{- if or .HasPrefix .Constants }}

const (
{{- if .HasPrefix }}
	Prefix = {{ printf "%q" .Prefix }}
{{- end }}
{{- if and .HasPrefix .Constants }}
{{ end }}
{{- range .Constants }}
	{{ .Name }} = {{ printf "%q" .Value }}
{{- end }}
)
{{- end }}
{{- if .IncludeLiveness }}

// LivenessRequestedData is the payload for liveness request events.
type LivenessRequestedData = lib.LivenessRequestedData

// NewLivenessRequestedData returns a new LivenessRequestedData.
func NewLivenessRequestedData() LivenessRequestedData {
	return lib.NewLivenessRequestedData()
}

// LivenessPassedData is the payload for successful liveness check events.
type LivenessPassedData = lib.LivenessPassedData

// NewLivenessPassedData returns a new LivenessPassedData.
func NewLivenessPassedData() LivenessPassedData {
	return lib.NewLivenessPassedData()
}

// LivenessFailedData is the payload for failed liveness check events.
type LivenessFailedData = lib.LivenessFailedData

// NewLivenessFailedData returns a new LivenessFailedData.
func NewLivenessFailedData(errStr string) LivenessFailedData {
	return lib.NewLivenessFailedData(errStr)
}
{{- end }}
{{- range $enum := .EnumTypes }}
{{ if $enum.Comment }}
// {{ $enum.Name }} {{ $enum.Comment }}
{{- end }}
type {{ $enum.Name }} string

const (
{{- range $enum.Values }}
	{{ .Name }} {{ $enum.Name }} = {{ printf "%q" .Value }}
{{- end }}
)
{{- end }}
{{- range .Structs }}
{{ if .Comment }}
// {{ .Name }} {{ .Comment }}
{{- end }}
type {{ .Name }} struct {
{{- range .Embeds }}
	{{ .TypeExpr }} {{ .Tag }}
{{- end }}
{{- range .Fields }}
	{{ .Name }} {{ .TypeExpr }} {{ .Tag }}
{{- end }}
}
{{- if not .SkipConstructor }}

func {{ .CtorName }}({{ .CtorParams }}) {{ .Name }} {
{{- range .CtorPreamble }}
	{{ . }}
{{- end }}
	return {{ .Name }}{
{{- range .CtorInits }}
		{{ .Field }}: {{ .Expr }},
{{- end }}
	}
}
{{- end }}
{{- end }}
`

func run(specPath, outDir string) error {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return fmt.Errorf("read spec %s: %w", specPath, err)
	}
	doc, err := parseAsyncAPI(raw)
	if err != nil {
		return fmt.Errorf("parse spec %s: %w", specPath, err)
	}
	files, err := generateFiles(doc)
	if err != nil {
		return fmt.Errorf("generate files: %w", err)
	}

	// Write files in deterministic sorted order.
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	for _, relPath := range paths {
		fullPath := filepath.Join(outDir, relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", filepath.Dir(fullPath), err)
		}
		if err := os.WriteFile(fullPath, files[relPath], 0o644); err != nil {
			return fmt.Errorf("write %s: %w", fullPath, err)
		}
	}
	return nil
}

func main() {
	specPath := flag.String("spec", "asyncapi.yaml", "path to asyncapi.yaml")
	outDir := flag.String("out", "lib", "output directory for generated Go packages")
	flag.Parse()

	if err := run(*specPath, *outDir); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "asyncapi-gen: %v\n", err)
		os.Exit(1)
	}
}
