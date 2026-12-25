package vcs_test

import (
	"testing"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/vcs"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVcsEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

	repo := lib.NewReleaseSourceRepository()
	repo.URL = "https://github.com/oneweave/plugin-example.git"

	tagBase := vcs.NewVcsBaseData()
	tagBase.Repository = repo
	tagBase.Ref = "refs/tags/v1.0.0"
	tagBase.CommitSha = "abcdef1234567890abcdef1234567890abcdef12"

	branchBase := vcs.NewVcsBaseData()
	branchBase.Repository = repo
	branchBase.Ref = "refs/heads/main"
	branchBase.CommitSha = "abcdef1234567890abcdef1234567890abcdef12"

	prerelease := true
	releaseData := vcs.NewVcsReleasePublishedData()
	releaseData.VcsBaseData = tagBase
	releaseData.Prerelease = &prerelease

	t.Run("tag created", func(t *testing.T) {
		ev := vcs.NewVcsTagCreatedCloudEvent()
		ev.Source = "https://oneweave.io/service-vcs"
		ev.Subject = "oneweave/plugin-example"
		ev.Dataschema = "https://oneweave.io/schemas/vcs.tag.created.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = tagBase
		assert.Equal(vcs.VcsTagCreatedV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("release published with and without prerelease", func(t *testing.T) {
		ev := vcs.NewVcsReleasePublishedCloudEvent()
		ev.Source = "https://oneweave.io/service-vcs"
		ev.Subject = "oneweave/plugin-example"
		ev.Dataschema = "https://oneweave.io/schemas/vcs.release.published.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = releaseData
		assert.Equal(vcs.VcsReleasePublishedV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.Prerelease = nil
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("branch pushed", func(t *testing.T) {
		ev := vcs.NewVcsBranchPushedCloudEvent()
		ev.Source = "https://oneweave.io/service-vcs"
		ev.Subject = "oneweave/plugin-example"
		ev.Dataschema = "https://oneweave.io/schemas/vcs.branch.pushed.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = branchBase
		assert.Equal(vcs.VcsBranchPushedV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("liveness events", func(t *testing.T) {
		reqEv := vcs.NewServiceVcsLivenessRequestedCloudEvent()
		reqEv.Source = "https://oneweave.io/monitor"
		reqEv.Subject = "service-vcs"
		reqEv.Dataschema = "https://oneweave.io/schemas/service.vcs.liveness.requested"
		reqEv.TenantID = "tnt_01g8z000000000000000000001"
		assert.Equal(vcs.ServiceVcsLivenessRequestedType, reqEv.Type)
		assert.NoError(lib.ValidateStruct(&reqEv))

		passEv := vcs.NewServiceVcsLivenessPassedCloudEvent()
		passEv.Source = "https://oneweave.io/service-vcs"
		passEv.Subject = "service-vcs"
		passEv.Dataschema = "https://oneweave.io/schemas/service.vcs.liveness.passed"
		passEv.TenantID = "tnt_01g8z000000000000000000001"
		assert.Equal(vcs.ServiceVcsLivenessPassedType, passEv.Type)
		assert.NoError(lib.ValidateStruct(&passEv))

		failEv := vcs.NewServiceVcsLivenessFailedCloudEvent("webhook secret invalid")
		failEv.Source = "https://oneweave.io/service-vcs"
		failEv.Subject = "service-vcs"
		failEv.Dataschema = "https://oneweave.io/schemas/service.vcs.liveness.failed"
		failEv.TenantID = "tnt_01g8z000000000000000000001"
		assert.Equal(vcs.ServiceVcsLivenessFailedType, failEv.Type)
		assert.NoError(lib.ValidateStruct(&failEv))
	})

	t.Run("canonical dataschema registry", func(t *testing.T) {
		for _, eventType := range []string{
			vcs.VcsTagCreatedV1Type,
			vcs.VcsReleasePublishedV1Type,
			vcs.VcsBranchPushedV1Type,
			vcs.ServiceVcsLivenessRequestedType,
			vcs.ServiceVcsLivenessPassedType,
			vcs.ServiceVcsLivenessFailedType,
		} {
			uri, ok := lib.DefaultDataSchema(eventType)
			assert.True(ok, "expected DefaultDataSchema for %s", eventType)
			assert.Equal(lib.DefaultDataSchemaPrefix+eventType, uri)
		}
	})

	t.Run("ParseAndValidate valid and invalid payloads", func(t *testing.T) {
		evtID, err := eventid.New("evt")
		require.NoError(t, err)

		makeCE := func(eventType string, data any) cloudevents.Event {
			ce := cloudevents.NewEvent()
			ce.SetID(evtID)
			ce.SetSource("https://oneweave.io/service-vcs")
			ce.SetSubject("oneweave/plugin-example")
			ce.SetTime(time.Now().UTC())
			ce.SetType(eventType)
			ce.SetDataSchema(lib.DefaultDataSchemaPrefix + eventType)
			ce.SetExtension("tenantid", "tnt_01g8z000000000000000000001")
			ce.SetExtension("correlationid", evtID)
			ce.SetExtension("causationid", evtID)
			require.NoError(t, ce.SetData(cloudevents.ApplicationJSON, data))
			return ce
		}

		gotTag, err := lib.ParseAndValidate[vcs.VcsBaseData](
			makeCE(vcs.VcsTagCreatedV1Type, tagBase),
		)
		require.NoError(t, err)
		assert.Equal(tagBase, gotTag)

		gotRel, err := lib.ParseAndValidate[vcs.VcsReleasePublishedData](
			makeCE(vcs.VcsReleasePublishedV1Type, releaseData),
		)
		require.NoError(t, err)
		assert.Equal(releaseData, gotRel)

		gotBranch, err := lib.ParseAndValidate[vcs.VcsBaseData](
			makeCE(vcs.VcsBranchPushedV1Type, branchBase),
		)
		require.NoError(t, err)
		assert.Equal(branchBase, gotBranch)

		invalidCases := []struct {
			name   string
			mutate func(*vcs.VcsBaseData)
		}{
			{
				name:   "missing ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "" },
			},
			{
				name:   "missing commitSha",
				mutate: func(d *vcs.VcsBaseData) { d.CommitSha = "" },
			},
			{
				name:   "leading dash ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "--upload-pack=evil" },
			},
			{
				name:   "whitespace in commitSha",
				mutate: func(d *vcs.VcsBaseData) { d.CommitSha = "abc def" },
			},
			{
				name:   "unsafe file repository URL",
				mutate: func(d *vcs.VcsBaseData) { d.Repository.URL = "file:///etc/passwd" },
			},
		}

		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				bad := tagBase
				tc.mutate(&bad)
				_, err := lib.ParseAndValidate[vcs.VcsBaseData](
					makeCE(vcs.VcsTagCreatedV1Type, bad),
				)
				assert.Error(err)
			})
		}
	})
}
