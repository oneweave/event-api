package schemas

import _ "embed"

// EventCatalogSchemaJSON is the embedded normative JSON Schema for OneWeave event catalogs.
//
//go:embed spec/event-catalog.schema.json
var EventCatalogSchemaJSON []byte

// EventEnvelopeSchemaJSON is the embedded normative JSON Schema for OneWeave CloudEvent envelopes.
//
//go:embed spec/event-envelope.schema.json
var EventEnvelopeSchemaJSON []byte

// ReleaseRecordSchemaJSON is the embedded normative JSON Schema for OneWeave release records.
//
//go:embed spec/release-record.schema.json
var ReleaseRecordSchemaJSON []byte

// ServiceManifestSchemaJSON is the embedded normative JSON Schema for OneWeave service manifests (weave.yaml).
//
//go:embed spec/service-manifest.schema.json
var ServiceManifestSchemaJSON []byte
