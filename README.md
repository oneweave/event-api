# OneWeave Event API client (`async-client`)

A Go-based event model library for handling OneWeave asynchronous event contracts. 

The API schema definitions are managed in [asyncapi.yaml](asyncapi.yaml), and the Go code implements the model layer matching these schemas and validations.

## Features

- **Contract-Driven**: Schema-driven event payloads mirroring the definitions in the AsyncAPI contract.
- **Prefixed UUIDv7 Event Identifiers**: Uses [event-id](https://github.com/oneweave/event-id) for human-friendly, prefixed UUIDv7 IDs (e.g. `evt_06bgm7733st2576nx5jht4ecjw`).
- **Domain Prefixes**:
  - `evt` for event envelope / system
  - `rel` for releases
  - `bld` for builds
  - `brk` for broker updates
  - `ctl` for controller updates
- **Built-in Validator**: Custom struct validation using the `eventid` tag under the hood, with generic parsing and helper functions out of the box.

## Repository Structure

- `asyncapi.yaml` — Leading source of truth AsyncAPI contract.
- `cmd/asyncapi-gen/` — Deterministic AsyncAPI-to-Go code generator invoked via `go generate ./...`.
- `cmd/asyncapi-diff/` — AsyncAPI backward-compatibility checker run in CI on pull requests.
- `docs/upgrade-guide.md` — Upgrade guide for `oneweave/core` services adopting the generated models and hardened runtime.
- `lib/` — Separated into a **handwritten runtime layer** (`envelope.go`, `cloud_event_builder.go`, `validator.go`, `dataschema.go`, `models_helpers.go`, `v1alpha_manifest_converter.go`) and a **generated model layer** (`models_gen.go`, `v1alphamanifest_gen.go`, and `lib/<domain>/models_gen.go`):
  - `envelope.go` — CloudEvent envelope definition (`Envelope`) and causality/cloning helpers (`NewEnvelopeFromCloudEvent`, `NewEnvelopeFromEnvelope`, `CloneEnvelope`, `CloneSiblingEnvelope`).
  - `validator.go` — Core validation registration and `ParseAndValidate` (validates both envelope and payload).
  - `cloud_event_builder.go` — `CloudEventBuilder` and `NewCloudEventFromEnvelope` with envelope and payload validation.
  - `models_gen.go` & `models_helpers.go` — Generated shared schemas and handwritten pull-target/model helpers.
  - `build/` — Build lifecycle and liveness event payloads and types (`models_gen.go`).
  - `release/` — Release lifecycle and liveness event payloads and types (`models_gen.go`).
  - `broker/` — Broker update and liveness event payloads and types (`models_gen.go`).
  - `controller/` — Controller update and liveness event payloads and types (`models_gen.go`).
  - `registry/` — Service registry liveness event payloads and types (`models_gen.go`).
  - `tenant/` — Tenant lifecycle and liveness event payloads and types (`models_gen.go`, `tenant_helpers.go`).

## Installation

```go
import "github.com/oneweave/event-api/lib"
```

## Usage

### 1. Parsing and Validating an Event
Consumers can deserialize and validate both the CloudEvent envelope and payload struct using `ParseAndValidate`:

```go
package main

import (
	"fmt"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/build"
)

func handleEvent(event cloudevents.Event) {
	// Validates the CloudEvent envelope (including dataschema URI and required attributes),
	// decodes the payload, and validates structural tags.
	data, err := lib.ParseAndValidate[build.ArtifactBuildRequestedData](event)
	if err != nil {
		fmt.Printf("invalid build requested event: %v\n", err)
		return
	}

	fmt.Printf("Valid build ID received: %s (release: %s)\n", data.BuildID, data.ReleaseID)
}
```

### 2. Manual Struct Validation
If you already have a populated struct, you can validate it directly:

```go
package main

import (
	"fmt"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/release"
)

func main() {
	payload := release.ArtifactReleaseBaseData{
		ReleaseID:  "rel_06bgm7733st2576nx5jht4ecjw",
		ArtifactID: "art_invalid_format", // will fail eventid validation
	}

	err := lib.ValidateStruct(payload)
	if err != nil {
		fmt.Printf("Validation failed: %v\n", err)
	}
}
```

## Code Generation

Regenerate all Go model files (`lib/*_gen.go` and `lib/<domain>/*_gen.go`) deterministically from `asyncapi.yaml`:

```bash
go generate ./...
```

CI verifies that `go generate ./...` produces zero uncommitted changes (`git diff --exit-code`).

## Running Tests

Verify models, validation tags, executable examples, generator determinism, and AsyncAPI schema parity:

```bash
go test -race -count=1 ./...
```

Lint the AsyncAPI contract with Spectral:

```bash
npx --yes @stoplight/spectral-cli lint --ruleset .spectral.yaml asyncapi.yaml
```
