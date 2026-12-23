package lib_test

import (
	"fmt"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/build"
	"github.com/oneweave/event-api/v2/lib/release"
)

func ExampleParseAndValidate() {
	// Construct a valid ArtifactBuildRequested CloudEvent matching README Example 1.
	env := lib.NewEnvelope()
	env.Source = "oneweave://europe-west3.artifact-registry"
	env.Subject = "rel_06bgm7733st2576nx5jht4ecjw"
	env.TenantID = "tnt_06bgm7733st2576nx5jht4ecjw"

	payload := build.NewArtifactBuildRequestedData()
	payload.BuildID = "bld_06bgm7733st2576nx5jht4ecjw"
	payload.ReleaseID = "rel_06bgm7733st2576nx5jht4ecjw"
	payload.ArtifactID = "art_06bgm7733st2576nx5jht4ecjw"
	payload.ArtifactDisplayName = "Example Plugin"
	payload.ReleaseSource.Repository.URL = "https://github.com/oneweave/example.git"
	payload.ReleaseSource.SourceRevision = "main"
	payload.ReleaseTarget.PublicVersion = "1.0.0"
	payload.ReleaseTarget.ImagePushTarget.Name = "example-service"
	payload.ReleaseTarget.ImagePushTarget.BaseURL = "ghcr.io/"
	payload.ReleaseTarget.ImagePushTarget.Namespace = "oneweave/"

	ce, err := lib.NewCloudEventBuilder(&env).
		WithEventType(build.ArtifactBuildRequestedV1Type).
		WithPayload(payload).
		Build()
	if err != nil {
		fmt.Printf("failed to build event: %v\n", err)
		return
	}

	handleEvent := func(event cloudevents.Event) {
		data, err := lib.ParseAndValidate[build.ArtifactBuildRequestedData](event)
		if err != nil {
			fmt.Printf("invalid build requested event: %v\n", err)
			return
		}
		fmt.Printf("Valid build ID received: %s (release: %s)\n", data.BuildID, data.ReleaseID)
	}

	handleEvent(*ce)
	// Output:
	// Valid build ID received: bld_06bgm7733st2576nx5jht4ecjw (release: rel_06bgm7733st2576nx5jht4ecjw)
}

func ExampleValidateStruct() {
	// Validate an ArtifactReleaseBaseData struct matching README Example 2.
	payload := release.ArtifactReleaseBaseData{
		ReleaseID:  "rel_06bgm7733st2576nx5jht4ecjw",
		ArtifactID: "art_invalid_format", // will fail eventid validation
	}

	err := lib.ValidateStruct(payload)
	if err != nil {
		fmt.Println("Validation failed")
	}
	// Output:
	// Validation failed
}
