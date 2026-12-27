package build_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/build"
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

func TestBuildEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

	buildID, err := eventid.New(build.Prefix)
	require.NoError(t, err)
	releaseID, err := eventid.New("rel")
	require.NoError(t, err)
	artifactID, err := eventid.New("art")
	require.NoError(t, err)

	t.Run("ArtifactBuildRequestedCloudEvent with GO_VERSION and sourceRevisionRef", func(t *testing.T) {
		ev := build.NewArtifactBuildRequestedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-registry"
		ev.Subject = releaseID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.build.requested.v1"
		ev.TenantID = "tnt_test"
		ev.Data.BuildID = buildID
		ev.Data.ReleaseID = releaseID
		ev.Data.ArtifactID = artifactID
		ev.Data.ArtifactDisplayName = "Demo Plugin"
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
		assert.Equal(artifactID, decoded.ArtifactID)
		assert.Equal("Demo Plugin", decoded.ArtifactDisplayName)
		assert.NoError(lib.ValidateStruct(&decoded))

		// Missing required ArtifactID must fail
		decoded.ArtifactID = ""
		assert.Error(lib.ValidateStruct(&decoded))
		decoded.ArtifactID = artifactID

		// Missing or oversized required ArtifactDisplayName must fail
		decoded.ArtifactDisplayName = ""
		assert.Error(lib.ValidateStruct(&decoded))
		decoded.ArtifactDisplayName = strings.Repeat("a", 129)
		assert.Error(lib.ValidateStruct(&decoded))
		decoded.ArtifactDisplayName = "Demo Plugin"

		// Missing required ReleaseID must fail
		decoded.ReleaseID = ""
		assert.Error(lib.ValidateStruct(&decoded))
	})

	t.Run("ArtifactBuildStartedCloudEvent matches ArtifactBuildBaseData", func(t *testing.T) {
		ev := build.NewArtifactBuildStartedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-builder"
		ev.Subject = buildID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.build.started.v1"
		ev.TenantID = "tnt_test"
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
		ev.TenantID = "tnt_test"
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

	t.Run("ArtifactBuildSucceededCloudEvent with baseManifest and manifestOverlays", func(t *testing.T) {
		baseYAML := "apiVersion: oneweave.io/v1alpha1\nkind: Service\n"
		makeEv := func() build.ArtifactBuildSucceededCloudEvent {
			ev := build.NewArtifactBuildSucceededCloudEvent()
			ev.Source = "https://oneweave.io/artifact-builder"
			ev.Subject = buildID
			ev.Dataschema = "https://oneweave.io/schemas/artifact.build.succeeded.v1"
			ev.TenantID = "tnt_test"
			ev.Data.BuildID = buildID
			ev.Data.ReleaseID = releaseID
			pullTarget := lib.NewReleaseSourceImagePullTarget()
			pullTarget.Name = "example-image"
			pullTarget.BaseURL = "gcr.io/"
			pullTarget.Namespace = "oneweave/"
			pullTarget.Tags = []string{"v1.0.0"}
			ev.Data.ImagePullTargets = []lib.ReleaseImagePullTarget{pullTarget}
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
		var decodedOmitted build.ArtifactBuildSucceededData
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
			"weave.staging.yaml": strings.Repeat("b", 65536),
		}
		assert.NoError(lib.ValidateStruct(&evMaxOverlay))

		evOverMaxOverlay := makeEv()
		evOverMaxOverlay.Data.ManifestOverlays = map[string]string{
			"weave.staging.yaml": strings.Repeat("b", 65537),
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
		emptyVal.Data.ManifestOverlays = map[string]string{"weave.staging.yaml": ""}
		assert.Error(lib.ValidateStruct(&emptyVal))
	})

	t.Run("ArtifactBuildFailedCloudEvent", func(t *testing.T) {
		ev := build.NewArtifactBuildFailedCloudEvent()
		ev.Source = "https://oneweave.io/artifact-builder"
		ev.Subject = buildID
		ev.Dataschema = "https://oneweave.io/schemas/artifact.build.failed.v1"
		ev.TenantID = "tnt_test"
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
		req.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&req))

		passed := build.NewArtifactBuilderLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/artifact-builder"
		passed.Subject = "artifact-builder"
		passed.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.passed"
		passed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&passed))

		failed := build.NewArtifactBuilderLivenessFailedCloudEvent("disk full")
		failed.Source = "https://oneweave.io/artifact-builder"
		failed.Subject = "artifact-builder"
		failed.Dataschema = "https://oneweave.io/schemas/artifact.builder.liveness.failed"
		failed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&failed))
	})
}

func TestArtifactBuildRequested_SourceContractValidation(t *testing.T) {
	evtID, err := eventid.New("evt")
	require.NoError(t, err)
	buildID, err := eventid.New(build.Prefix)
	require.NoError(t, err)
	releaseID, err := eventid.New("rel")
	require.NoError(t, err)
	artifactID, err := eventid.New("art")
	require.NoError(t, err)

	makeEvent := func(t *testing.T, data build.ArtifactBuildRequestedData) cloudevents.Event {
		t.Helper()
		ev := cloudevents.NewEvent()
		ev.SetID(evtID)
		ev.SetSource("https://oneweave.io/artifact-registry")
		ev.SetSubject(releaseID)
		ev.SetType(build.ArtifactBuildRequestedV1Type)
		ev.SetTime(time.Now().UTC())
		ev.SetDataSchema("https://oneweave.io/schemas/artifact.build.requested.v1")
		ev.SetExtension(lib.TenantIdExtensionKey, "tnt_test")
		require.NoError(t, ev.SetData(cloudevents.ApplicationJSON, data))
		return ev
	}

	makeBaseData := func() build.ArtifactBuildRequestedData {
		d := build.NewArtifactBuildRequestedData()
		d.BuildID = buildID
		d.ReleaseID = releaseID
		d.ArtifactID = artifactID
		d.ArtifactDisplayName = "Demo Plugin"
		d.ReleaseSource = validReleaseSource()
		d.ReleaseTarget = validReleaseTarget()
		return d
	}

	t.Run("accepts valid baseline", func(t *testing.T) {
		assert := a.New(t)
		ev := makeEvent(t, makeBaseData())
		decoded, err := lib.ParseAndValidate[build.ArtifactBuildRequestedData](ev)
		assert.NoError(err)
		assert.Equal("https://github.com/oneweave/example.git", decoded.ReleaseSource.Repository.URL)
	})

	t.Run("rejects file:// URL, path traversal, and leading-dash ref in ReleaseSource", func(t *testing.T) {
		assert := a.New(t)
		d := makeBaseData()
		ref := "--upload-pack=canary"
		manifest := "../../canary.yaml"
		dockerCtx := "/tmp/canary-ctx"
		dockerfile := "../../Dockerfile"
		d.ReleaseSource.Repository.Protocol = "https"
		d.ReleaseSource.Repository.URL = "file:///tmp/canary-local-repo"
		d.ReleaseSource.SourceRevision = "../../canary-ref"
		d.ReleaseSource.SourceRevisionRef = &ref
		d.ReleaseSource.ManifestFilePath = &manifest
		d.ReleaseSource.DockerContextPath = &dockerCtx
		d.ReleaseSource.DockerfilePath = &dockerfile

		_, err := lib.ParseAndValidate[build.ArtifactBuildRequestedData](makeEvent(t, d))
		assert.Error(err)
	})

	t.Run("rejects http:// loopback URL with protocol=https", func(t *testing.T) {
		assert := a.New(t)
		d := makeBaseData()
		d.ReleaseSource.Repository.Protocol = "https"
		d.ReleaseSource.Repository.URL = "http://127.0.0.1/canary-internal-repo"

		_, err := lib.ParseAndValidate[build.ArtifactBuildRequestedData](makeEvent(t, d))
		assert.Error(err)
	})
}
