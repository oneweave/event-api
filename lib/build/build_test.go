package build

import (
	"testing"

	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oneweave/event-api/lib"
)

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "/oneweave/artifact-builder"
	env.Subject = subjectID
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func newValidReleaseSource() lib.ReleaseSource {
	src := lib.NewReleaseSource()
	src.Repository.URL = "https://github.com/oneweave/sample.git"
	src.SourceRevision = "0123456789abcdef0123456789abcdef01234567"
	return src
}

func newValidReleaseTarget() lib.ReleaseTarget {
	target := lib.NewReleaseTarget()
	target.PublicVersion = "1.0.0"
	target.ImagePushTarget.Name = "sample"
	target.ImagePushTarget.BaseURL = "registry.example.com/"
	target.ImagePushTarget.Namespace = "oneweave/"
	target.ImagePushTarget.Tags = []string{"1.0.0"}
	return target
}

func newValidManifest() lib.PluginManifest {
	m := lib.NewPluginManifest()
	m.Metadata.Namespace = "core"
	m.Metadata.Name = "sample"
	m.Metadata.Version = "1.0.0"
	m.Spec.ImagePullTarget.Name = "sample"
	m.Spec.ImagePullTarget.BaseURL = "registry.example.com/"
	m.Spec.ImagePullTarget.Namespace = "oneweave/"
	m.Spec.ImagePullTarget.Tags = []string{"1.0.0"}
	m.Spec.Observability.Logs = "json"
	return m
}

func TestArtifactBuildValidation(t *testing.T) {
	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "valid build requested event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ReleaseSource = newValidReleaseSource()
				evt.Data.ReleaseTarget = newValidReleaseTarget()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "build requested fails without sourceRevision",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ReleaseSource = newValidReleaseSource()
				evt.Data.ReleaseSource.SourceRevision = ""
				evt.Data.ReleaseTarget = newValidReleaseTarget()
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid build started event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildStartedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				buildID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.BuildID = buildID
				evt.Data.ReleaseSource = newValidReleaseSource()
				evt.Data.ReleaseTarget = newValidReleaseTarget()
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "build started fails with invalid buildId",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildStartedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BuildID = "not-an-event-id"
				evt.Data.ReleaseSource = newValidReleaseSource()
				evt.Data.ReleaseTarget = newValidReleaseTarget()
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid build succeeded event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildSucceededCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				buildID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.BuildID = buildID
				evt.Data.ReleaseSource = newValidReleaseSource()
				evt.Data.ReleaseTarget = newValidReleaseTarget()
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "valid build failed event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				buildID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.BuildID = buildID
				evt.Data.FailureCode = "DOCKER_BUILD_FAILED"
				return &evt
			},
			expectErr: false,
		},
		{
			name: "build failed fails without failureCode",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				buildID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.BuildID = buildID
				return &evt
			},
			expectErr: true,
		},
		{
			name: "wrong event type rejected",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactBuildFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "artifact.build.wrong.v1"
				buildID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.BuildID = buildID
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
	t.Run("liveness requested valid", func(t *testing.T) {
		evt := NewArtifactBuilderLivenessRequestedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ArtifactBuilderLivenessRequestedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness passed valid and rejects wrong status", func(t *testing.T) {
		evt := NewArtifactBuilderLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ArtifactBuilderLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "degraded"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed valid and rejects missing error", func(t *testing.T) {
		evt := NewArtifactBuilderLivenessFailedCloudEvent("docker daemon down")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ArtifactBuilderLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
