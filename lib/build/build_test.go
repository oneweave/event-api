package build_test

import (
	"encoding/json"
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/build"
	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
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

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(build.Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "https://oneweave.io/artifact-builder"
	env.Subject = subjectID
	env.Dataschema = "https://oneweave.io/schemas/artifact.build.v1"
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func TestBuildEvents_ConstructorsAndValidation(t *testing.T) {
	a := assert.New(t)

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

		a.NoError(lib.ValidateStruct(&ev))

		raw, err := json.Marshal(ev.Data)
		require.NoError(t, err)
		a.Contains(string(raw), `"sourceRevisionRef":"refs/heads/main"`)

		var decoded build.ArtifactBuildRequestedData
		require.NoError(t, json.Unmarshal(raw, &decoded))
		require.NotNil(t, decoded.ReleaseSource.SourceRevisionRef)
		a.Equal("refs/heads/main", *decoded.ReleaseSource.SourceRevisionRef)
		a.Equal("GO_VERSION", decoded.ReleaseSource.BuildArgs[0].Name)
		a.NoError(lib.ValidateStruct(&decoded))

		// Missing required ReleaseID must fail
		decoded.ReleaseID = ""
		a.Error(lib.ValidateStruct(&decoded))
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

		a.NoError(lib.ValidateStruct(&ev))

		// Invalid nested SourceInfo fails validation
		ev.Data.SourceInfo.Revision = ""
		a.Error(lib.ValidateStruct(&ev))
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

		a.NoError(lib.ValidateStruct(&ev))

		// Missing ImagePullTargets (nil) fails validation
		ev.Data.ImagePullTargets = nil
		a.Error(lib.ValidateStruct(&ev))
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

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactBuilder liveness events", func(t *testing.T) {
		req := build.NewArtifactBuilderLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "artifact-builder"
		req.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.requested"
		a.NoError(lib.ValidateStruct(&req))

		passed := build.NewArtifactBuilderLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/artifact-builder"
		passed.Subject = "artifact-builder"
		passed.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.passed"
		a.NoError(lib.ValidateStruct(&passed))

		failed := build.NewArtifactBuilderLivenessFailedCloudEvent("disk full")
		failed.Source = "https://oneweave.io/artifact-builder"
		failed.Subject = "artifact-builder"
		failed.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.failed"
		a.NoError(lib.ValidateStruct(&failed))
	})
}

func TestArtifactBuildValidation(t *testing.T) {
	buildID, err := eventid.New(build.Prefix)
	require.NoError(t, err)
	releaseID, err := eventid.New("rel")
	require.NoError(t, err)

	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "build requested fails without sourceRevision",
			buildEvt: func(t *testing.T) any {
				evt := build.NewArtifactBuildRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BuildID = buildID
				evt.Data.ReleaseID = releaseID
				evt.Data.ReleaseSource = validReleaseSource()
				evt.Data.ReleaseSource.SourceRevision = ""
				evt.Data.ReleaseTarget = validReleaseTarget()
				return &evt
			},
			expectErr: true,
		},
		{
			name: "build started fails with invalid buildId",
			buildEvt: func(t *testing.T) any {
				evt := build.NewArtifactBuildStartedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BuildID = "not-an-event-id"
				evt.Data.ReleaseID = releaseID
				return &evt
			},
			expectErr: true,
		},
		{
			name: "build failed fails without failureCode",
			buildEvt: func(t *testing.T) any {
				evt := build.NewArtifactBuildFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BuildID = buildID
				evt.Data.ReleaseID = releaseID
				return &evt
			},
			expectErr: true,
		},
		{
			name: "wrong event type rejected",
			buildEvt: func(t *testing.T) any {
				evt := build.NewArtifactBuildFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "artifact.build.wrong.v1"
				evt.Data.BuildID = buildID
				evt.Data.ReleaseID = releaseID
				evt.Data.FailureCode = "ERR"
				return &evt
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := lib.ValidateStruct(tt.buildEvt(t))
			if tt.expectErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestArtifactBuilderLivenessEvents(t *testing.T) {
	t.Run("liveness passed rejects wrong status", func(t *testing.T) {
		evt := build.NewArtifactBuilderLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, build.ArtifactBuilderLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "degraded"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed rejects missing error", func(t *testing.T) {
		evt := build.NewArtifactBuilderLivenessFailedCloudEvent("docker daemon down")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, build.ArtifactBuilderLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
