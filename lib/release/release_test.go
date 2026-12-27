package release_test

import (
	"encoding/json"
	"fmt"
	"strings"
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
				"weave.staging.yaml":       "metadata:\n  name: demo-staging\n",
				"overlays/weave.prod.yaml": "metadata:\n  name: demo-prod\n",
			}
			return ev
		}

		valid := makeEv()
		assert.NoError(lib.ValidateStruct(&valid))

		// Valid nil/omitted optional fields and JSON omitempty round-trip
		omitted := makeEv()
		omitted.Data.BaseManifest = nil
		omitted.Data.ManifestOverlays = nil
		assert.NoError(lib.ValidateStruct(&omitted))
		rawOmitted, err := json.Marshal(omitted.Data)
		require.NoError(t, err)
		assert.NotContains(string(rawOmitted), "baseManifest")
		assert.NotContains(string(rawOmitted), "manifestOverlays")
		var decodedOmitted release.ArtifactReleasePublishedData
		require.NoError(t, json.Unmarshal(rawOmitted, &decodedOmitted))
		assert.Nil(decodedOmitted.BaseManifest)
		assert.Nil(decodedOmitted.ManifestOverlays)
		assert.NoError(lib.ValidateStruct(&decodedOmitted))

		// BaseManifest empty string rejected
		emptyBase := ""
		badBase := makeEv()
		badBase.Data.BaseManifest = &emptyBase
		assert.Error(lib.ValidateStruct(&badBase))

		// BaseManifest maxLength boundary (1 MiB accepted, 1 MiB + 1 rejected)
		maxBase := strings.Repeat("a", 1048576)
		evMaxBase := makeEv()
		evMaxBase.Data.BaseManifest = &maxBase
		assert.NoError(lib.ValidateStruct(&evMaxBase))

		overMaxBase := strings.Repeat("a", 1048577)
		evOverMaxBase := makeEv()
		evOverMaxBase.Data.BaseManifest = &overMaxBase
		assert.Error(lib.ValidateStruct(&evOverMaxBase))

		// ManifestOverlays max=20 boundary (20 accepted, 21 rejected)
		twentyOverlays := make(map[string]string, 20)
		for i := 0; i < 20; i++ {
			twentyOverlays[fmt.Sprintf("overlays/weave.env%d.yaml", i)] = "metadata:\n  name: demo\n"
		}
		evTwenty := makeEv()
		evTwenty.Data.ManifestOverlays = twentyOverlays
		assert.NoError(lib.ValidateStruct(&evTwenty))

		twentyOneOverlays := make(map[string]string, 21)
		for k, v := range twentyOverlays {
			twentyOneOverlays[k] = v
		}
		twentyOneOverlays["overlays/weave.env20.yaml"] = "metadata:\n  name: demo\n"
		evTwentyOne := makeEv()
		evTwentyOne.Data.ManifestOverlays = twentyOneOverlays
		assert.Error(lib.ValidateStruct(&evTwentyOne))

		// ManifestOverlays value maxLength boundary (64 KiB accepted, 64 KiB + 1 rejected)
		evMaxOverlay := makeEv()
		evMaxOverlay.Data.ManifestOverlays = map[string]string{
			"weave.prod.yaml": strings.Repeat("b", 65536),
		}
		assert.NoError(lib.ValidateStruct(&evMaxOverlay))

		evOverMaxOverlay := makeEv()
		evOverMaxOverlay.Data.ManifestOverlays = map[string]string{
			"weave.prod.yaml": strings.Repeat("b", 65537),
		}
		assert.Error(lib.ValidateStruct(&evOverMaxOverlay))

		// Rejects traversal, absolute, and MongoDB-sensitive ('$' and NUL) keys
		for _, badOverlayKey := range []string{
			"../escape.yaml",
			"/abs/weave.prod.yaml",
			"$overlay.yaml",
			"overlays/$prod.yaml",
			"weave.$prod.yaml",
			"weave.prod\x00.yaml",
		} {
			badKey := makeEv()
			badKey.Data.ManifestOverlays = map[string]string{badOverlayKey: "metadata:\n  name: bad\n"}
			assert.Error(lib.ValidateStruct(&badKey), "expected key %q to fail validation", badOverlayKey)
		}

		// Rejects empty overlay value
		emptyVal := makeEv()
		emptyVal.Data.ManifestOverlays = map[string]string{"weave.prod.yaml": ""}
		assert.Error(lib.ValidateStruct(&emptyVal))
	})
}
