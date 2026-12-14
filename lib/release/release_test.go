package release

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
	env.Source = "/oneweave/artifact-registry"
	env.Subject = subjectID
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func newValidBaseData(t *testing.T) ArtifactReleaseBaseData {
	t.Helper()
	releaseID, err := eventid.New(Prefix)
	require.NoError(t, err)
	artifactID, err := eventid.New("art")
	require.NoError(t, err)

	data := NewArtifactReleaseBaseData()
	data.ReleaseID = releaseID
	data.ArtifactID = artifactID
	return data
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

func TestArtifactReleaseRetiredCloudEvent(t *testing.T) {
	t.Run("valid retired event passes validation", func(t *testing.T) {
		evt := NewArtifactReleaseRetiredCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		evt.Data = newValidBaseData(t)

		assert.Equal(t, ArtifactReleaseRetiredV1Type, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("retired event fails with missing releaseId or artifactId", func(t *testing.T) {
		evt := NewArtifactReleaseRetiredCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Error(t, lib.ValidateStruct(&evt))

		base := newValidBaseData(t)
		base.ArtifactID = ""
		evt.Data = base
		assert.Error(t, lib.ValidateStruct(&evt))

		base = newValidBaseData(t)
		base.ReleaseID = "not-an-eventid"
		evt.Data = base
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}

func TestArtifactReleaseEventsValidation(t *testing.T) {
	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "valid requested event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleaseRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				evt.Data.ReleaseSource = newValidReleaseSource()
				evt.Data.ReleaseTarget = newValidReleaseTarget()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "valid validated event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleaseValidatedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "valid rejected event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleaseRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				evt.Data.Reason = "invalid schema"
				return &evt
			},
			expectErr: false,
		},
		{
			name: "rejected event fails without reason",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleaseRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid published event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleasePublishedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				evt.Data.ReleaseTarget = newValidReleaseTarget()
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "valid deprecated event",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleaseDeprecatedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				evt.Data.Reason = "replaced by v2"
				return &evt
			},
			expectErr: false,
		},
		{
			name: "deprecated event fails without reason",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleaseDeprecatedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "wrong event type rejected",
			buildEvt: func(t *testing.T) any {
				evt := NewArtifactReleaseRetiredCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "artifact.release.wrong.v1"
				evt.Data = newValidBaseData(t)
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

func TestArtifactRegistryLivenessEvents(t *testing.T) {
	t.Run("liveness requested valid", func(t *testing.T) {
		evt := NewArtifactRegistryLivenessRequestedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ArtifactRegistryLivenessRequestedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness passed valid and rejects wrong status", func(t *testing.T) {
		evt := NewArtifactRegistryLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ArtifactRegistryLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "unhealthy"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed valid and rejects empty error", func(t *testing.T) {
		evt := NewArtifactRegistryLivenessFailedCloudEvent("storage unavailable")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ArtifactRegistryLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
