package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const baseContract = `
asyncapi: 3.1.0
info:
  title: Test API
  version: 1.0.0
components:
  messages:
    ItemCreatedV1:
      name: ItemCreatedV1
      title: item.created.v1
      contentType: application/cloudevents+json; version=1.0
      payload:
        $ref: "#/components/schemas/ItemCreatedEvent"
  schemas:
    EventID:
      type: string
      pattern: "^[a-z]{1,5}_[0-9a-hjkmnpqrstvwxyz]{26}$"
    ItemCreatedEvent:
      type: object
      required:
        - id
        - status
        - count
      properties:
        id:
          $ref: "#/components/schemas/EventID"
        status:
          type: string
          enum:
            - active
            - retired
        email:
          type: string
          format: email
          nullable: true
        count:
          type: integer
          minimum: 1
        tags:
          type: array
          minItems: 1
          items:
            type: string
            minLength: 1
        details:
          type: object
          additionalProperties: true
`

func TestDiffDocs_NonBreakingChanges(t *testing.T) {
	headContract := `
asyncapi: 3.1.0
info:
  title: Test API
  version: 1.1.0
components:
  messages:
    ItemCreatedV1:
      name: ItemCreatedV1
      title: item.created.v1
      contentType: application/cloudevents+json; version=1.0
      payload:
        $ref: "#/components/schemas/ItemCreatedEvent"
    ItemDeletedV1:
      name: ItemDeletedV1
      title: item.deleted.v1
      contentType: application/cloudevents+json; version=1.0
      payload:
        $ref: "#/components/schemas/ItemCreatedEvent"
  schemas:
    EventID:
      type: string
      pattern: "^[a-z]{1,5}_[0-9a-hjkmnpqrstvwxyz]{26}$"
    ItemCreatedEvent:
      type: object
      required:
        - id
        - status
      properties:
        id:
          $ref: "#/components/schemas/EventID"
        status:
          type: string
          enum:
            - active
            - retired
            - archived
        email:
          type: string
          format: email
          nullable: true
        count:
          type: integer
          minimum: 0
        tags:
          type: array
          items:
            type: string
        details:
          type: object
          additionalProperties: true
        optionalNote:
          type: string
          nullable: true
    NewHelperSchema:
      type: object
      properties:
        label:
          type: string
`
	baseDoc, err := parseDoc([]byte(baseContract))
	require.NoError(t, err)
	headDoc, err := parseDoc([]byte(headContract))
	require.NoError(t, err)

	changes := diffDocs(baseDoc, headDoc)
	assert.Empty(t, changes, "additive and relaxing changes must be non-breaking")
}

func TestDiffDocs_DetectsBreakingChanges(t *testing.T) {
	tests := []struct {
		name           string
		mutate         func(string) string
		expectedSubstr string
	}{
		{
			name: "removed message",
			mutate: func(s string) string {
				return strings.Replace(s, "ItemCreatedV1:", "ItemCreatedV2:", 1)
			},
			expectedSubstr: "components.messages.ItemCreatedV1: message was removed",
		},
		{
			name: "changed message title",
			mutate: func(s string) string {
				return strings.Replace(s, "title: item.created.v1", "title: item.created.v2", 1)
			},
			expectedSubstr: "components.messages.ItemCreatedV1.title: message title changed",
		},
		{
			name: "removed schema",
			mutate: func(s string) string {
				return strings.Replace(s, "ItemCreatedEvent:", "ItemCreatedEventV2:", 1)
			},
			expectedSubstr: "components.schemas.ItemCreatedEvent: schema was removed",
		},
		{
			name: "added required field",
			mutate: func(s string) string {
				return strings.Replace(s, "        - count\n", "        - count\n        - email\n", 1)
			},
			expectedSubstr: `new required property "email" was added`,
		},
		{
			name: "removed property",
			mutate: func(s string) string {
				return strings.Replace(s, "        tags:\n          type: array\n          minItems: 1\n          items:\n            type: string\n            minLength: 1\n", "", 1)
			},
			expectedSubstr: "components.schemas.ItemCreatedEvent.properties.tags: property was removed",
		},
		{
			name: "changed property type",
			mutate: func(s string) string {
				return strings.Replace(s, "          type: integer\n", "          type: string\n", 1)
			},
			expectedSubstr: `type changed from "integer" to "string"`,
		},
		{
			name: "removed enum value",
			mutate: func(s string) string {
				return strings.Replace(s, "            - retired\n", "", 1)
			},
			expectedSubstr: `enum value "retired" was removed`,
		},
		{
			name: "changed pattern",
			mutate: func(s string) string {
				return strings.Replace(s, `pattern: "^[a-z]{1,5}_[0-9a-hjkmnpqrstvwxyz]{26}$"`, `pattern: "^evt_[0-9]{10}$"`, 1)
			},
			expectedSubstr: "pattern changed",
		},
		{
			name: "changed format",
			mutate: func(s string) string {
				return strings.Replace(s, "format: email", "format: uri", 1)
			},
			expectedSubstr: `format changed from "email" to "uri"`,
		},
		{
			name: "removed nullable",
			mutate: func(s string) string {
				return strings.Replace(s, "          nullable: true\n", "", 1)
			},
			expectedSubstr: "nullable changed from true to false",
		},
		{
			name: "increased minimum",
			mutate: func(s string) string {
				return strings.Replace(s, "minimum: 1", "minimum: 2", 1)
			},
			expectedSubstr: "minimum increased from 1 to 2",
		},
		{
			name: "increased minItems",
			mutate: func(s string) string {
				return strings.Replace(s, "minItems: 1", "minItems: 3", 1)
			},
			expectedSubstr: "minItems increased from 1 to 3",
		},
		{
			name: "increased item minLength",
			mutate: func(s string) string {
				return strings.Replace(s, "minLength: 1", "minLength: 5", 1)
			},
			expectedSubstr: "minLength increased from 1 to 5",
		},
		{
			name: "disallowed additionalProperties",
			mutate: func(s string) string {
				return strings.Replace(s, "additionalProperties: true", "additionalProperties: false", 1)
			},
			expectedSubstr: "additionalProperties changed to false",
		},
	}

	baseDoc, err := parseDoc([]byte(baseContract))
	require.NoError(t, err)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			headDoc, err := parseDoc([]byte(tc.mutate(baseContract)))
			require.NoError(t, err)
			changes := diffDocs(baseDoc, headDoc)
			require.NotEmpty(t, changes, "expected breaking change for %s", tc.name)

			var lines []string
			for _, c := range changes {
				lines = append(lines, c.String())
			}
			assert.Contains(t, strings.Join(lines, "\n"), tc.expectedSubstr)
		})
	}
}

func TestRun_AgainstRepoAsyncAPI(t *testing.T) {
	specPath := filepath.Join("..", "..", "asyncapi.yaml")
	var stdout, stderr bytes.Buffer
	code := run([]string{specPath, specPath}, &stdout, &stderr)
	assert.Equal(t, 0, code)
	assert.Contains(t, stdout.String(), "No breaking changes detected")
	assert.Empty(t, stderr.String())
}
