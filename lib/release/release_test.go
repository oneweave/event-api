package release_test

import (
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/release"
	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

func validReleaseSource() lib.ReleaseSource {
	src := lib.NewReleaseSource()
	src.Repository.URL = "https://github.com/oneweave/example.git"
	src.SourceRevision = "abc1234"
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

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(release.Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "https://oneweave.io/artifact-registry"
	env.Subject = subjectID
	env.Dataschema = "https://oneweave.io/schemas/artifact.release.v1"
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func newValidBaseData(t *testing.T) release.ArtifactReleaseBaseData {
	t.Helper()
	releaseID, err := eventid.New(release.Prefix)
	require.NoError(t, err)
	artifactID, err := eventid.New("art")
	require.NoError(t, err)

	data := release.NewArtifactReleaseBaseData()
	data.ReleaseID = releaseID
	data.ArtifactID = artifactID
	return data
}

func TestReleaseEvents_ConstructorsAndValidation(t *testing.T) {
	a := assert.New(t)

	releaseID, err := eventid.New(release.Prefix)
	require.NoError(t, err)
	artifactID, err := eventid.New("art")
	require.NoError(t, err)

	t.Run("ArtifactReleaseBaseData requires ReleaseID and ArtifactID", func(t *testing.T) {
		base := release.NewArtifactReleaseBaseData()
		a.Error(lib.ValidateStruct(&base))

		base.ReleaseID = releaseID
		base.ArtifactID = artifactID
		a.NoError(lib.ValidateStruct(&base))

		base.ArtifactID = "invalid"
		a.Error(lib.ValidateStruct(&base))
	})

	t.Run("ArtifactReleaseRequestedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseRequestedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.requested.v1"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.ReleaseSource = validReleaseSource()
		ev.Data.ReleaseTarget = validReleaseTarget()

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseValidatedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseValidatedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.validated.v1"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.Manifest = validManifest()

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseRejectedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseRejectedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.rejected.v1"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.Reason = "policy violation"

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleasePublishedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleasePublishedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.published.v1"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.ReleaseTarget = validReleaseTarget()
		ev.Data.Manifest = validManifest()

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseDeprecatedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseDeprecatedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.deprecated.v1"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.Reason = "superseded by v2"

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseRetiredCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseRetiredCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.retired.v1"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactRegistry liveness events", func(t *testing.T) {
		req := release.NewArtifactRegistryLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "artifact-registry"
		req.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.requested"
		a.NoError(lib.ValidateStruct(&req))

		passed := release.NewArtifactRegistryLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/artifact-registry"
		passed.Subject = "artifact-registry"
		passed.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.passed"
		a.NoError(lib.ValidateStruct(&passed))

		failed := release.NewArtifactRegistryLivenessFailedCloudEvent("storage down")
		failed.Source = "https://oneweave.io/artifact-registry"
		failed.Subject = "artifact-registry"
		failed.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.failed"
		a.NoError(lib.ValidateStruct(&failed))
	})
}

func TestArtifactReleaseRetiredCloudEvent(t *testing.T) {
	t.Run("retired event fails with missing releaseId or artifactId", func(t *testing.T) {
		evt := release.NewArtifactReleaseRetiredCloudEvent()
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
			name: "rejected event fails without reason",
			buildEvt: func(t *testing.T) any {
				evt := release.NewArtifactReleaseRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "deprecated event fails without reason",
			buildEvt: func(t *testing.T) any {
				evt := release.NewArtifactReleaseDeprecatedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ArtifactReleaseBaseData = newValidBaseData(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "wrong event type rejected",
			buildEvt: func(t *testing.T) any {
				evt := release.NewArtifactReleaseRetiredCloudEvent()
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
	t.Run("liveness passed rejects wrong status", func(t *testing.T) {
		evt := release.NewArtifactRegistryLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, release.ArtifactRegistryLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "unhealthy"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed rejects empty error", func(t *testing.T) {
		evt := release.NewArtifactRegistryLivenessFailedCloudEvent("storage unavailable")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, release.ArtifactRegistryLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
