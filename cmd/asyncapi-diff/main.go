package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type asyncAPIDoc struct {
	Components asyncAPIComponents `yaml:"components"`
}

type asyncAPIComponents struct {
	Messages map[string]asyncAPIMessage `yaml:"messages"`
	Schemas  map[string]map[string]any  `yaml:"schemas"`
}

type asyncAPIMessage struct {
	Name        string         `yaml:"name"`
	Title       string         `yaml:"title"`
	ContentType string         `yaml:"contentType"`
	Payload     map[string]any `yaml:"payload"`
}

// BreakingChange represents a backward-incompatible modification in an AsyncAPI contract.
type BreakingChange struct {
	Path   string
	Reason string
}

func (b BreakingChange) String() string {
	return fmt.Sprintf("%s: %s", b.Path, b.Reason)
}

func parseDoc(raw []byte) (*asyncAPIDoc, error) {
	var doc asyncAPIDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse asyncapi yaml: %w", err)
	}
	if doc.Components.Messages == nil {
		doc.Components.Messages = map[string]asyncAPIMessage{}
	}
	if doc.Components.Schemas == nil {
		doc.Components.Schemas = map[string]map[string]any{}
	}
	return &doc, nil
}

// diffDocs compares a base (old) AsyncAPI document against a head (new) document
// and returns all detected breaking changes sorted deterministically.
func diffDocs(base, head *asyncAPIDoc) []BreakingChange {
	var changes []BreakingChange

	// 1. Check components.messages for breaking changes.
	for msgName, baseMsg := range base.Components.Messages {
		path := "components.messages." + msgName
		headMsg, ok := head.Components.Messages[msgName]
		if !ok {
			changes = append(changes, BreakingChange{
				Path:   path,
				Reason: "message was removed",
			})
			continue
		}
		if baseMsg.Title != "" && baseMsg.Title != headMsg.Title {
			changes = append(changes, BreakingChange{
				Path:   path + ".title",
				Reason: fmt.Sprintf("message title changed from %q to %q", baseMsg.Title, headMsg.Title),
			})
		}
		if baseMsg.ContentType != "" && baseMsg.ContentType != headMsg.ContentType {
			changes = append(changes, BreakingChange{
				Path:   path + ".contentType",
				Reason: fmt.Sprintf("contentType changed from %q to %q", baseMsg.ContentType, headMsg.ContentType),
			})
		}
		baseRef := asString(baseMsg.Payload["$ref"])
		headRef := asString(headMsg.Payload["$ref"])
		if baseRef != "" && baseRef != headRef {
			changes = append(changes, BreakingChange{
				Path:   path + ".payload.$ref",
				Reason: fmt.Sprintf("payload $ref changed from %q to %q", baseRef, headRef),
			})
		}
	}

	// 2. Check components.schemas for breaking changes.
	for schemaName, baseSchema := range base.Components.Schemas {
		path := "components.schemas." + schemaName
		headSchema, ok := head.Components.Schemas[schemaName]
		if !ok {
			changes = append(changes, BreakingChange{
				Path:   path,
				Reason: "schema was removed",
			})
			continue
		}
		changes = append(changes, diffSchemas(path, baseSchema, headSchema, base.Components.Schemas, head.Components.Schemas, map[string]bool{})...)
	}

	slices.SortFunc(changes, func(a, b BreakingChange) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Reason, b.Reason)
	})
	return changes
}

func resolveRef(schema map[string]any, all map[string]map[string]any) (map[string]any, string) {
	seen := map[string]bool{}
	cur := schema
	var lastRef string
	for cur != nil {
		ref := asString(cur["$ref"])
		if ref == "" {
			break
		}
		lastRef = ref
		name := strings.TrimPrefix(ref, "#/components/schemas/")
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
	return cur, lastRef
}

func diffSchemas(
	path string,
	rawBase, rawHead map[string]any,
	baseAll, headAll map[string]map[string]any,
	visited map[string]bool,
) []BreakingChange {
	base, baseRef := resolveRef(rawBase, baseAll)
	head, headRef := resolveRef(rawHead, headAll)
	if base == nil || head == nil {
		return nil
	}

	if baseRef != "" || headRef != "" {
		visitKey := baseRef + "->" + headRef
		if visited[visitKey] {
			return nil
		}
		nextVisited := make(map[string]bool, len(visited)+1)
		for k, v := range visited {
			nextVisited[k] = v
		}
		nextVisited[visitKey] = true
		visited = nextVisited
	}

	var changes []BreakingChange

	// Type change
	baseType := asString(base["type"])
	headType := asString(head["type"])
	if baseType != "" && baseType != headType {
		changes = append(changes, BreakingChange{
			Path:   path + ".type",
			Reason: fmt.Sprintf("type changed from %q to %q", baseType, headType),
		})
	}

	// Nullable tightened (true -> false/omitted)
	baseNullable := asBool(base["nullable"])
	headNullable := asBool(head["nullable"])
	if baseNullable && !headNullable {
		changes = append(changes, BreakingChange{
			Path:   path + ".nullable",
			Reason: "nullable changed from true to false",
		})
	}

	// Enum narrowed or newly restricted
	baseEnum := asStringSlice(base["enum"])
	headEnum := asStringSlice(head["enum"])
	if len(baseEnum) == 0 && len(headEnum) > 0 {
		changes = append(changes, BreakingChange{
			Path:   path + ".enum",
			Reason: fmt.Sprintf("enum restriction added (%v)", headEnum),
		})
	} else if len(baseEnum) > 0 && len(headEnum) > 0 {
		for _, v := range baseEnum {
			if !slices.Contains(headEnum, v) {
				changes = append(changes, BreakingChange{
					Path:   path + ".enum",
					Reason: fmt.Sprintf("enum value %q was removed", v),
				})
			}
		}
	}

	// Pattern added or changed
	basePattern := asString(base["pattern"])
	headPattern := asString(head["pattern"])
	if headPattern != "" && basePattern != headPattern {
		if basePattern == "" {
			changes = append(changes, BreakingChange{
				Path:   path + ".pattern",
				Reason: fmt.Sprintf("pattern restriction %q was added", headPattern),
			})
		} else {
			changes = append(changes, BreakingChange{
				Path:   path + ".pattern",
				Reason: fmt.Sprintf("pattern changed from %q to %q", basePattern, headPattern),
			})
		}
	}

	// Format added or changed
	baseFormat := asString(base["format"])
	headFormat := asString(head["format"])
	if headFormat != "" && baseFormat != headFormat {
		if baseFormat == "" {
			changes = append(changes, BreakingChange{
				Path:   path + ".format",
				Reason: fmt.Sprintf("format restriction %q was added", headFormat),
			})
		} else {
			changes = append(changes, BreakingChange{
				Path:   path + ".format",
				Reason: fmt.Sprintf("format changed from %q to %q", baseFormat, headFormat),
			})
		}
	}

	// Numeric / length / item lower bounds tightened
	for _, boundKey := range []string{"minimum", "minLength", "minItems"} {
		baseVal, baseOK := asFloat(base[boundKey])
		headVal, headOK := asFloat(head[boundKey])
		if headOK && (!baseOK || headVal > baseVal) {
			if !baseOK {
				changes = append(changes, BreakingChange{
					Path:   path + "." + boundKey,
					Reason: fmt.Sprintf("%s restriction %v was added", boundKey, headVal),
				})
			} else {
				changes = append(changes, BreakingChange{
					Path:   path + "." + boundKey,
					Reason: fmt.Sprintf("%s increased from %v to %v", boundKey, baseVal, headVal),
				})
			}
		}
	}

	// additionalProperties tightened (true/unset -> false, or schema restricted)
	baseAP, baseAPExists := base["additionalProperties"]
	headAP, headAPExists := head["additionalProperties"]
	if headAPExists {
		if headAPBool, ok := headAP.(bool); ok && !headAPBool {
			baseAPBool, baseIsBool := baseAP.(bool)
			if !baseAPExists || (baseIsBool && baseAPBool) {
				changes = append(changes, BreakingChange{
					Path:   path + ".additionalProperties",
					Reason: "additionalProperties changed to false",
				})
			}
		} else if headAPMap, ok := headAP.(map[string]any); ok {
			if baseAPMap, ok := baseAP.(map[string]any); ok {
				changes = append(changes, diffSchemas(path+".additionalProperties", baseAPMap, headAPMap, baseAll, headAll, visited)...)
			} else if baseAPBool, ok := baseAP.(bool); ok && baseAPBool {
				changes = append(changes, BreakingChange{
					Path:   path + ".additionalProperties",
					Reason: "additionalProperties narrowed from boolean true to schema",
				})
			}
		}
	}

	// Required fields added
	baseReq := asStringSlice(base["required"])
	headReq := asStringSlice(head["required"])
	for _, reqField := range headReq {
		if !slices.Contains(baseReq, reqField) {
			changes = append(changes, BreakingChange{
				Path:   path + ".required",
				Reason: fmt.Sprintf("new required property %q was added", reqField),
			})
		}
	}

	// Properties removed or modified
	baseProps := asMapOfMaps(base["properties"])
	headProps := asMapOfMaps(head["properties"])
	for propName, baseProp := range baseProps {
		propPath := path + ".properties." + propName
		headProp, ok := headProps[propName]
		if !ok {
			changes = append(changes, BreakingChange{
				Path:   propPath,
				Reason: "property was removed",
			})
			continue
		}
		changes = append(changes, diffSchemas(propPath, baseProp, headProp, baseAll, headAll, visited)...)
	}

	// Array items modified
	baseItems, baseHasItems := base["items"].(map[string]any)
	headItems, headHasItems := head["items"].(map[string]any)
	if baseHasItems && headHasItems {
		changes = append(changes, diffSchemas(path+".items", baseItems, headItems, baseAll, headAll, visited)...)
	}

	return changes
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

func asStringSlice(v any) []string {
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		out = append(out, fmt.Sprint(item))
	}
	return out
}

func asMapOfMaps(v any) map[string]map[string]any {
	raw, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]map[string]any, len(raw))
	for k, val := range raw {
		if m, ok := val.(map[string]any); ok {
			out[k] = m
		}
	}
	return out
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		_, _ = fmt.Fprintln(stderr, "usage: asyncapi-diff <base-asyncapi.yaml> <head-asyncapi.yaml>")
		return 2
	}

	baseRaw, err := os.ReadFile(args[0])
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error reading base file %s: %v\n", args[0], err)
		return 2
	}
	headRaw, err := os.ReadFile(args[1])
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error reading head file %s: %v\n", args[1], err)
		return 2
	}

	baseDoc, err := parseDoc(baseRaw)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error parsing base file %s: %v\n", args[0], err)
		return 2
	}
	headDoc, err := parseDoc(headRaw)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error parsing head file %s: %v\n", args[1], err)
		return 2
	}

	breaking := diffDocs(baseDoc, headDoc)
	if len(breaking) == 0 {
		_, _ = fmt.Fprintln(stdout, "No breaking changes detected in AsyncAPI contract.")
		return 0
	}

	_, _ = fmt.Fprintf(stderr, "Detected %d breaking change(s) in AsyncAPI contract:\n", len(breaking))
	for _, b := range breaking {
		_, _ = fmt.Fprintf(stderr, "  - %s\n", b.String())
	}
	return 1
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
