package schemas

import (
	"encoding/json"
	"testing"
)

func TestEmbeddedSchemasAreValidJSON(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
	}{
		{name: "event-catalog.schema.json", raw: EventCatalogSchemaJSON},
		{name: "event-envelope.schema.json", raw: EventEnvelopeSchemaJSON},
		{name: "release-record.schema.json", raw: ReleaseRecordSchemaJSON},
		{name: "service-manifest.schema.json", raw: ServiceManifestSchemaJSON},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.raw) == 0 {
				t.Fatalf("%s is empty", tc.name)
			}
			var doc map[string]any
			if err := json.Unmarshal(tc.raw, &doc); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.name, err)
			}
			if _, ok := doc["$schema"]; !ok {
				t.Fatalf("%s missing $schema property", tc.name)
			}
		})
	}
}
