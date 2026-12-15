# Upgrade Guide: Schema-First Generated Models & Hardened Runtime

This guide explains the two-layer architecture introduced in `event-api` and how the six `oneweave/core` control-plane services (`artifact-builder`, `artifact-registry`, `service-broker`, `service-controller`, `service-registry`, `tenant-management`) adopt it.

## 1. Architecture Overview

`event-api` is separated into two distinct layers:

1. **Handwritten runtime & helper layer**
   - `lib/envelope.go` — `Envelope`, `NewEnvelope`, `NewEnvelopeFromCloudEvent`, `NewEnvelopeFromEnvelope`, `CloneEnvelope`, `CloneSiblingEnvelope`.
   - `lib/cloud_event_builder.go` — `CloudEventBuilder` and `NewCloudEventFromEnvelope` with nil safety and immutable envelope handling.
   - `lib/validator.go` — `ValidateStruct`, `ParseAndValidate`, and custom validators (`eventid`, `notnil`, `dns1123label`, `safe_relpath`, `safe_gitref`, `safe_repo_url`).
   - `lib/dataschema.go` — canonical `DefaultDataSchema` registry.
   - `lib/models_helpers.go` — `EventFailure`, `ArtifactSource`, `NewReleaseSourceImagePullTargetFromPushTarget`, and legacy-compatible BSON unmarshaling for `ReleaseImagePushTarget`/`ReleaseImagePullTarget`.
   - `lib/v1alphamanifest_helpers.go`, `lib/v1alpha_ext_manifest.go`, `lib/v1alpha_manifest_converter.go`, `lib/v1alpha_workspace_manifest.go` — external/workspace manifest models and YAML-to-internal conversion.
   - `lib/tenant/tenant_helpers.go` — `TenantStatusActive`, `TenantStatusRetired`, and `(TenantStatus).String()`.

2. **Generated model layer** (regenerated via `go generate ./...` from `asyncapi.yaml`)
   - `lib/models_gen.go` — shared schemas (`ReleaseSource`, `ReleaseSourceRepository`, `ReleaseSourceBuildArg`, `ReleaseTarget`, `ImageTarget`, `ReleaseImagePushTarget`, `ReleaseImagePullTarget`, `Liveness*Data`).
   - `lib/v1alphamanifest_gen.go` — internal `PluginManifest*` schemas and default constructors.
   - `lib/{broker,build,controller,registry,release,tenant}/models_gen.go` — all domain event type constants, payload structs, CloudEvent wrappers, and `New*()` constructors.

## 2. Evolving Event Schemas

1. Edit `asyncapi.yaml` (using `x-go-*` extensions where Go-specific package placement, embedding, custom validators, or defaults are needed).
2. Run `go generate ./...` to regenerate all `*_gen.go` files deterministically.
3. Run `go test -race -count=1 ./...` to verify unit tests, executable `Example*` tests, and `TestAsyncAPISchemaParity`.
4. CI enforces:
   - Spectral linting via `.spectral.yaml`.
   - Backward-compatibility diffing via `cmd/asyncapi-diff`.
   - Zero drift via `go generate ./...` + `git diff --exit-code`.

## 3. Core Services Migration Checklist

The generated structs preserve full Go API compatibility (package paths, struct/field names, `json` tags, snake_case `bson` tags, and `New*()` constructors) for all six `oneweave/core` services:

| Service | Event Packages Used | Notes |
| --- | --- | --- |
| `artifact-builder` | `lib`, `lib/build` | Uses `ArtifactBuildSucceededData.ImagePullTargets` and `NewReleaseSourceImagePullTargetFromPushTarget` (single-tag pull targets preserving `CredentialRef`). |
| `artifact-registry` | `lib`, `lib/build`, `lib/release` | Uses flattened BSON tags on `ReleaseImagePushTarget`/`ReleaseImagePullTarget` (with legacy read compatibility) and `CloneEnvelope`/`CloneSiblingEnvelope`. |
| `service-broker` | `lib`, `lib/broker`, `lib/controller` | Uses `lib.NewEnvelopeFromCloudEvent` safely without panicking on omitted `correlationid`. |
| `service-controller` | `lib`, `lib/controller` | Uses `ControllerUpdate*` generated structs and `CloneEnvelope`/`CloneSiblingEnvelope`. |
| `service-registry` | `lib`, `lib/registry` | Uses `ServiceRegistryLiveness*` generated structs and `CloneEnvelope`/`CloneSiblingEnvelope`. |
| `tenant-management` | `lib`, `lib/tenant` | Uses `TenantRegistered*`/`TenantUpdated*` generated structs and `TenantStatusActive`/`TenantStatusRetired`. |

### Envelope Causation & Cloning Best Practices

- **Incoming event -> outgoing event**: Use `lib.NewEnvelopeFromCloudEvent(event)`. Missing or non-string `correlationid` extensions are safely ignored without panicking, and `CausationID` is set to `event.ID()`.
- **Parent event -> child event**: Use `lib.NewEnvelopeFromEnvelope(parent)`. `CausationID` is set to `parent.ID` (preserving causal chains).
- **Multiple sibling events caused by the same incoming event**: Create one base envelope with `lib.NewEnvelopeFromCloudEvent(event)` and clone per emission with `lib.CloneEnvelope(base)` (or `lib.CloneSiblingEnvelope(base)`), which generates a fresh `ID` and `Time` while preserving both `CorrelationID` and `CausationID`.
