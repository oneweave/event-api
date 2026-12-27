package release_test

import (
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/release"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validManifest() lib.PluginManifest {
	owner := "platform-team"
	m := lib.NewPluginManifest()
	m.Metadata.Namespace = "core"
	m.Metadata.Name = "example"
	m.Metadata.Version = "1.0.0"
	m.Metadata.Owner = &owner
	m.Metadata.Documentation = "https://docs.oneweave.io/services/example"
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

func TestReleaseEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

	releaseID, err := eventid.New(release.Prefix)
	require.NoError(t, err)
	artifactID, err := eventid.New("art")
	require.NoError(t, err)

	t.Run("ArtifactReleaseBaseData requires ReleaseID and ArtifactID", func(t *testing.T) {
		base := release.NewArtifactReleaseBaseData()
		assert.Error(lib.ValidateStruct(&base))

		base.ReleaseID = releaseID
		base.ArtifactID = artifactID
		assert.NoError(lib.ValidateStruct(&base))

		base.ArtifactID = "invalid"
		assert.Error(lib.ValidateStruct(&base))
	})

	t.Run("ArtifactReleaseRequestedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseRequestedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.requested.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.ReleaseSource = validReleaseSource()
		ev.Data.ReleaseTarget = validReleaseTarget()

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseValidatedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseValidatedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.validated.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.Manifest = validManifest()

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseRejectedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseRejectedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.rejected.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.Reason = "policy violation"

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleasePublishedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleasePublishedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.published.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.ReleaseTarget = validReleaseTarget()
		ev.Data.Manifest = validManifest()

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseDeprecatedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseDeprecatedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.deprecated.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.Reason = "superseded by v2"

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseRetiredCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactReleaseRetiredCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.release.retired.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactRegisteredCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactRegisteredCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = artifactID
		ev.Dataschema = "uri://oneweave/schemas/events/artifact.registered.v1"
		ev.TenantID = "tnt_test"
		ev.Actor = "usr_test"
		ev.Data.ArtifactID = artifactID
		ev.Data.DisplayName = "Demo Service"
		ev.Data.Description = "Demo service description"
		ev.Data.ArtifactSource.URL = "https://github.com/oneweave/example.git"

		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.Description = ""
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactUpdatedCloudEvent", func(t *testing.T) {
		ev := release.NewArtifactUpdatedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = artifactID
		ev.Dataschema = "uri://oneweave/schemas/events/artifact.updated.v1"
		ev.TenantID = "tnt_test"
		ev.Actor = "usr_test"
		ev.Data.ArtifactID = artifactID
		ev.Data.DisplayName = "Demo Service Updated"
		ev.Data.Description = "Updated description"
		ev.Data.ArtifactSource.URL = "https://github.com/oneweave/example.git"

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseCreatedCloudEvent", func(t *testing.T) {
		buildID, err := eventid.New("bld")
		require.NoError(t, err)

		ev := release.NewArtifactReleaseCreatedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "uri://oneweave/schemas/events/artifact.release.created.v1"
		ev.TenantID = "tnt_test"
		ev.Actor = "usr_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.PublicVersion = "1.0.0"
		ev.Data.BuildID = buildID

		assert.Equal("draft", ev.Data.Status)
		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.Status = "published"
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactReleaseUpdatedCloudEvent", func(t *testing.T) {
		buildID, err := eventid.New("bld")
		require.NoError(t, err)
		code := "BUILD_FAILED"
		reason := "compilation error"

		ev := release.NewArtifactReleaseUpdatedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "uri://oneweave/schemas/events/artifact.release.updated.v1"
		ev.TenantID = "tnt_test"
		ev.Actor = "usr_test"
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.PublicVersion = "1.0.0"
		ev.Data.Status = release.ReleaseStatusRejected
		ev.Data.BuildID = buildID
		ev.Data.FailureCode = &code
		ev.Data.FailureReason = &reason

		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.Status = release.ReleaseStatus("invalid")
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ArtifactRegistry liveness events", func(t *testing.T) {
		req := release.NewArtifactRegistryLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "artifact-registry"
		req.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.requested"
		req.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&req))

		passed := release.NewArtifactRegistryLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/artifact-registry"
		passed.Subject = "artifact-registry"
		passed.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.passed"
		passed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&passed))

		failed := release.NewArtifactRegistryLivenessFailedCloudEvent("storage down")
		failed.Source = "https://oneweave.io/artifact-registry"
		failed.Subject = "artifact-registry"
		failed.Dataschema = "https://oneweave.io/schemas/artifact.registry.liveness.failed"
		failed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&failed))
	})

	t.Run("ArtifactReleasePublishedCloudEvent with baseManifest and manifestOverlays", func(t *testing.T) {
		baseYAML := "apiVersion: oneweave.io/v1alpha1\nkind: Service\n"
		makeEv := func() release.ArtifactReleasePublishedCloudEvent {
			ev := release.NewArtifactReleasePublishedCloudEvent()
			ev.Source = "https://oneweave.io/artifact-registry"
			ev.Subject = releaseID
			ev.Dataschema = "https://oneweave.io/schemas/artifact.release.published.v1"
			ev.TenantID = "tnt_test"
			ev.Data.ReleaseID = releaseID
			ev.Data.ArtifactID = artifactID
			ev.Data.ReleaseTarget = validReleaseTarget()
			ev.Data.Manifest = validManifest()
			ev.Data.BaseManifest = &baseYAML
			ev.Data.ManifestOverlays = map[string]string{
				"weave.prod.yaml": "metadata:\n  name: demo-prod\n",
			}
			return ev
		}

		valid := makeEv()
		assert.NoError(lib.ValidateStruct(&valid))

		badKey := makeEv()
		badKey.Data.ManifestOverlays = map[string]string{"/abs/weave.prod.yaml": "metadata:\n  name: bad\n"}
		assert.Error(lib.ValidateStruct(&badKey))
	})
}
