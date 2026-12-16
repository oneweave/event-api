# AI Agent Instructions for event-api

## Repository overview
- Go-based event model library for OneWeave async event contract handling.
- `asyncapi.yaml` is the leading source of truth for event schemas and validation.
- `lib/*_gen.go` and `lib/<domain>/models_gen.go` are deterministically generated from `asyncapi.yaml` via `go generate ./...`; handwritten runtime helpers live alongside them in `lib/*.go`.
- Models in `lib` are CloudEvent payload types and data schemas for artifact release/build lifecycle events.

## Working shape
- `lib/envelope.go` defines the shared CloudEvent envelope and validation helpers.
- `lib/validator.go` provides `ValidateStruct` and `ParseAndValidate` for all event payloads.
- Domain packages under `lib/{broker,build,controller,registry,release,tenant}` own their event data and CloudEvent wrappers.
- Constructors named `New...` should return fully initialized zero-value-safe structs, including nested defaults.
- Event wrapper structs embed `lib.Envelope` and keep a matching `Type` field with an exact `eq=` validator.

## Manifest Synchronization and Conversion
- **Manifest Dual-Model**: The codebase splits manifest representation into:
  - `ExtPluginManifest` (in [lib/v1alpha_ext_manifest.go](lib/v1alpha_ext_manifest.go)): The external representation of the user-written YAML file (`weave.yaml`), using pointer fields to allow optional configurations.
  - `PluginManifest` (in [lib/v1alphamanifest_gen.go](lib/v1alphamanifest_gen.go), generated from `asyncapi.yaml`, with constants/helpers in [lib/v1alphamanifest_helpers.go](lib/v1alphamanifest_helpers.go)): The internal system representation, using concrete fields, default-populated structures, and strict validation.
- **Fields Alignment Rule**: Every field added or modified in the external manifest (`ExtPluginManifestSpec`) MUST also be updated in the internal manifest (`PluginManifestSpec`) and vice-versa, unless the field is an internal/system-only property (e.g. `ImagePullTarget`) that is strictly populated post-build.
- **Initialization and Conversion**:
  - Always use `NewExtPluginManifest()` to initialize the external model with default structures before unmarshalling JSON/YAML onto it.
  - Conversion from external to internal is handled via JSON round-trip (`ToInternal()`), which automatically dereferences pointers and merges user configuration on top of internal model defaults.
  - Slices/arrays omitted or explicitly `null` in the user's YAML must be normalized to empty slices (e.g. `[]string{}`) instead of `nil` in the internal representation.

## Important files
- `asyncapi.yaml` — AsyncAPI contract definitions for messages, schemas, and `x-go-*` codegen extensions.
- `cmd/asyncapi-gen/main.go` — deterministic AsyncAPI-to-Go code generator invoked via `go generate ./...`.
- `lib/generate.go` — `//go:generate` entrypoint for regenerating all `*_gen.go` files.
- `lib/models_gen.go` & `lib/models_helpers.go` — generated shared release source/target, image target, and liveness models plus handwritten pull-target/model helpers.
- `lib/envelope.go` — shared `Envelope` CloudEvent envelope definition and `CloneEnvelope`/`CloneSiblingEnvelope` helpers.
- `lib/validator.go` — `ValidateStruct` and `ParseAndValidate` helpers.
- `lib/cloud_event_builder.go` — `CloudEventBuilder` and `NewCloudEventFromEnvelope` helpers.
- `lib/dataschema.go` — canonical `DefaultDataSchema` event-type-to-dataschema URI registry.
- `lib/v1alphamanifest_gen.go` & `lib/v1alphamanifest_helpers.go` — generated internal `PluginManifest` schema/defaults and handwritten `PlatformProfile` constants.
- `lib/v1alpha_ext_manifest.go` — external `ExtPluginManifest` schema and `ToInternal()` conversion.
- `lib/v1alpha_manifest_converter.go` — `ParseAndConvertManifest` strict YAML/JSON parser and validator.
- `lib/v1alpha_workspace_manifest.go` — `WorkspaceManifest` schema and defaults.
- `lib/{broker,build,controller,registry,release,tenant}/models_gen.go` — generated domain CloudEvent wrappers, constants, and payload structs (never edit `*_gen.go` manually; edit `asyncapi.yaml` and run `go generate ./...`).
- `docs/upgrade-guide.md` — coordinated upgrade guide for `core` services.
- `LICENSE` — repository license text.

## Language and tooling
- Go 1.26
- Code generation command: `go generate ./...` (MUST be run after any edit to `asyncapi.yaml` to regenerate all `*_gen.go` client/model files; CI fails on drift).
- Use `gofmt -w` on Go files before committing.
- Validation command: `go test -race -count=1 ./...`
- Prefer narrow validation on touched packages first, then run the full test suite when changes span multiple event types.

## Coding conventions
- Maintain `json` tags on every struct field.
- Maintain `bson` tags in snake_case for all struct fields.
- Maintain `validate` tags using `github.com/go-playground/validator/v10`.
- Go validation tags must reflect the API document, including `required`, `pattern`, and `format` checks where specified.
- All optional fields mapped from AsyncAPI to Go structs must use pointer fields.
- Constructor functions must set default struct values according to `asyncapi.yaml` defaults.
- Event structs should embed `lib.Envelope` and still define their own `Type` field for exact equality validation.
- Keep AsyncAPI schema and Go model validation aligned; `asyncapi.yaml` is always the leading source of truth.
- Keep package names and event type constants aligned with schema names, and prefer small, schema-driven edits over broad refactors.

## Suggested behavior for AI coding tasks
- Prefer schema-driven changes: edit `asyncapi.yaml`, then ALWAYS regenerate the Go client/model files by running `go generate ./...` before running tests or committing. Never edit `*_gen.go` files manually.
- Do not add new package directories unless the task specifically requires expansion.
- Preserve existing naming and event semantics for CloudEvent types and payloads.
- Keep changes small and well-scoped in this small repository.
- When changing validation behavior, check both constructors and `ParseAndValidate` callers for consistency.
