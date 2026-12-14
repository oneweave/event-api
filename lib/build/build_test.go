package build_test

import (
	"encoding/json"
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/build"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validReleaseSource() lib.ReleaseSource {
	val := "1.26"
	ref := "refs/heads/main"
	src := lib.NewReleaseSource()
	src.Repository.URL = "https://github.com/oneweave/example.git"
	src.SourceRevisionRef = &ref
	src.SourceRevision = "abc1234"
	src.BuildArgs = []lib.ReleaseSourceBuildArg{
		{Name: "GO_VERSION", Value: &val},
	}
	return src
}

func validReleaseTarget() lib.ReleaseTarget {
	tgt := lib.NewReleaseTarget()
	tgt.PublicVersion = "1.0.0"
	tgt.ImagePushTarget.Name = "example-image"
	tgt.ImagePushTarget.BaseURL = "gcr.io/"
	tgt.ImagePushTarget.Namespace = "oneweave/"
	tgt.ImagePushTarget.Tags = []string{"v1.0.0"}
	return tgt
}

func validManifest() lib.PluginManifest {
	m := lib.NewPluginManifest()
	m.Metadata.Namespace = "core"
	m.Metadata.Name = "example"
	m.Metadata.Version = "1.0.0"
	m.Spec.ImagePullTarget.Name = "example-image"
	m.Spec.ImagePullTarget.BaseURL = "gcr.io/"
	m.Spec.ImagePullTarget.Namespace = "oneweave/"
	m.Spec.ImagePullTarget.Tags = []string{"v1.0.0"}
	m.Spec.Observability.CorrelationIdHeader = "X-Correlation-ID"
	return m
}

func TestBuildEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

	buildID, err := eventid.New(build.Prefix)
	require.NoError(t, err)
	releaseID, err := eventid.New("rel")
	require.NoError(t, err)

	t.Run("ArtifactBuildRequestedCloudEvent with GO_VERSION and sourceRevisionRef", func(t *testing.T) {
		ev := build.NewArtifactBuildRequestedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.build.requested.v1"
		ev.Data.BuildID = buildID
		ev.Data.ReleaseID = releaseID
		ev.Data.ReleaseSource = validReleaseSource()
		ev.Data.ReleaseTarget = validReleaseTarget()

		assert.NoError(lib.ValidateStruct(&ev))

		raw, err := json.Marshal(ev.Data)
		require.NoError(t, err)
		assert.Contains(string(raw), `"sourceRevisionRef":"refs/heads/main"`)

		var decoded build.ArtifactBuildRequestedData
		require.NoError(t, json.Unmarshal(raw, &decoded))
		require.NotNil(t, decoded.ReleaseSource.SourceRevisionRef)
		assert.Equal("refs/heads/main", *decoded.ReleaseSource.SourceRevisionRef)
		assert.Equal("GO_VERSION", decoded.ReleaseSource.BuildArgs[0].Name)
		assert.NoError(lib.ValidateStruct(&decoded))

		// Missing required ReleaseID must fail
		decoded.ReleaseID = ""
		assert.Error(lib.ValidateStruct(&decoded))
	})

	t.Run("ArtifactBuildStartedCloudEvent matches ArtifactBuildBaseData", func(t *testing.T) {
		ev := build.NewArtifactBuildStartedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-builder"
		ev.Subject = buildID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.build.started.v1"
		ev.Data.BuildID = buildID
		ev.Data.ReleaseID = releaseID
		ev.Data.SourceInfo = &build.BuildSourceInfo{
			Revision:  "deadbeef",
			Commitish: "main",
		}

		assert.NoError(lib.ValidateStruct(&ev))

		// Invalid nested SourceInfo fails validation
		ev.Data.SourceInfo.Revision = ""
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactBuildSucceededCloudEvent with ImagePullTargets", func(t *testing.T) {
		ev := build.NewArtifactBuildSucceededCloudEvent()
		ev.Source = "https://oneweave.io/artifact-builder"
		ev.Subject = buildID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.build.succeeded.v1"
		ev.Data.BuildID = buildID
		ev.Data.ReleaseID = releaseID
		pullTarget := lib.NewReleaseSourceImagePullTarget()
		pullTarget.Name = "example-image"
		pullTarget.BaseURL = "gcr.io/"
		pullTarget.Namespace = "oneweave/"
		pullTarget.Tags = []string{"v1.0.0"}
		ev.Data.ImagePullTargets = []lib.ReleaseImagePullTarget{pullTarget}
		ev.Data.Manifest = validManifest()

		assert.NoError(lib.ValidateStruct(&ev))

		// Missing ImagePullTargets (nil) fails validation
		ev.Data.ImagePullTargets = nil
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactBuildFailedCloudEvent", func(t *testing.T) {
		ev := build.NewArtifactBuildFailedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-builder"
		ev.Subject = buildID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.build.failed.v1"
		ev.Data.BuildID = buildID
		ev.Data.ReleaseID = releaseID
		ev.Data.FailureCode = "DOCKER_BUILD_FAILED"
		msg := "exit code 1"
		ev.Data.FailureMessage = &msg

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactBuilder liveness events", func(t *testing.T) {
		req := build.NewArtifactBuilderLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "artifact-builder"
		req.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.requested"
		assert.NoError(lib.ValidateStruct(&req))

		passed := build.NewArtifactBuilderLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/artifact-builder"
		passed.Subject = "artifact-builder"
		passed.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.passed"
		assert.NoError(lib.ValidateStruct(&passed))

		failed := build.NewArtifactBuilderLivenessFailedCloudEvent("disk full")
		failed.Source = "https://oneweave.io/artifact-builder"
		failed.Subject = "artifact-builder"
		failed.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.failed"
		assert.NoError(lib.ValidateStruct(&failed))
	})
}
