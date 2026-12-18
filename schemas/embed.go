package schemas

import _ "embed"

// ServiceManifestSchemaJSON is the embedded normative JSON Schema for OneWeave service manifests (weave.yaml).
//
//go:embed spec/service-manifest.schema.json
var ServiceManifestSchemaJSON []byte
