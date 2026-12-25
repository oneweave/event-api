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

	branchBase := vcs.NewVcsBaseData()
	branchBase.Repository = repo
	branchBase.Ref = "refs/heads/main"

	branchData := vcs.NewVcsBranchPushedData()
	branchData.VcsBaseData = branchBase
	branchData.CommitSha = "abcdef1234567890abcdef1234567890abcdef12"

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
		ev.Data = branchData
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

		gotTag, err := lib.ParseAndValidateTyped[vcs.VcsBaseData](
			makeCE(vcs.VcsTagCreatedV1Type, tagBase),
			vcs.VcsTagCreatedV1Type,
		)
		require.NoError(t, err)
		assert.Equal(tagBase, gotTag)

		gotRel, err := lib.ParseAndValidateTyped[vcs.VcsReleasePublishedData](
			makeCE(vcs.VcsReleasePublishedV1Type, releaseData),
			vcs.VcsReleasePublishedV1Type,
		)
		require.NoError(t, err)
		assert.Equal(releaseData, gotRel)

		gotBranch, err := lib.ParseAndValidateTyped[vcs.VcsBranchPushedData](
			makeCE(vcs.VcsBranchPushedV1Type, branchData),
			vcs.VcsBranchPushedV1Type,
		)
		require.NoError(t, err)
		assert.Equal(branchData, gotBranch)

		// 64-char SHA-256 commitSha is accepted on branch pushed
		sha256Branch := branchData
		sha256Branch.CommitSha = "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"
		_, err = lib.ParseAndValidateTyped[vcs.VcsBranchPushedData](
			makeCE(vcs.VcsBranchPushedV1Type, sha256Branch),
			vcs.VcsBranchPushedV1Type,
		)
		assert.NoError(err)

		// Type confusion rejected by ParseAndValidateTyped
		_, err = lib.ParseAndValidateTyped[vcs.VcsReleasePublishedData](
			makeCE(vcs.VcsTagCreatedV1Type, tagBase),
			vcs.VcsReleasePublishedV1Type,
		)
		assert.Error(err)

		strPtr := func(s string) *string { return &s }

		invalidBaseCases := []struct {
			name   string
			mutate func(*vcs.VcsBaseData)
		}{
			{
				name:   "missing ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "" },
			},
			{
				name:   "leading dash ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "--upload-pack=evil" },
			},
			{
				name:   "refspec colon injection",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "+refs/heads/evil:refs/heads/main" },
			},
			{
				name:   "leading slash ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "/etc/passwd" },
			},
			{
				name:   "tilde revision operator in ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "HEAD~1" },
			},
			{
				name:   "caret revision operator in ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "v1.0^{commit}" },
			},
			{
				name:   "lock suffix in ref",
				mutate: func(d *vcs.VcsBaseData) { d.Ref = "refs/tags/v1.0.0.lock" },
			},
			{
				name:   "unsafe file repository URL",
				mutate: func(d *vcs.VcsBaseData) { d.Repository.URL = "file:///etc/passwd" },
			},
			{
				name:   "https repository URL with inline credentials",
				mutate: func(d *vcs.VcsBaseData) { d.Repository.URL = "https://user:ghp_secret@github.com/oneweave/plugin.git" },
			},
			{
				name:   "NAT64 IPv6 SSRF repository URL",
				mutate: func(d *vcs.VcsBaseData) { d.Repository.URL = "https://[64:ff9b::169.254.169.254]/repo.git" },
			},
			{
				name: "SCP SSH URL with leading dash repoPath",
				mutate: func(d *vcs.VcsBaseData) {
					d.Repository.Protocol = "ssh"
					d.Repository.URL = "git@github.com:--upload-pack=evil"
				},
			},
			{
				name:   "credentialRef path traversal",
				mutate: func(d *vcs.VcsBaseData) { d.Repository.CredentialRef = strPtr("../other-tenant/secret") },
			},
		}

		for _, tc := range invalidBaseCases {
			t.Run(tc.name, func(t *testing.T) {
				bad := tagBase
				tc.mutate(&bad)
				_, err := lib.ParseAndValidateTyped[vcs.VcsBaseData](
					makeCE(vcs.VcsTagCreatedV1Type, bad),
					vcs.VcsTagCreatedV1Type,
				)
				assert.Error(err)
			})
		}

		invalidBranchCases := []struct {
			name   string
			mutate func(*vcs.VcsBranchPushedData)
		}{
			{
				name:   "missing commitSha",
				mutate: func(d *vcs.VcsBranchPushedData) { d.CommitSha = "" },
			},
			{
				name:   "non-hex commitSha",
				mutate: func(d *vcs.VcsBranchPushedData) { d.CommitSha = "HEAD" },
			},
			{
				name:   "short commitSha",
				mutate: func(d *vcs.VcsBranchPushedData) { d.CommitSha = "abcdef1" },
			},
			{
				name:   "all-zero null SHA-1 commitSha",
				mutate: func(d *vcs.VcsBranchPushedData) { d.CommitSha = "0000000000000000000000000000000000000000" },
			},
			{
				name: "all-zero null SHA-256 commitSha",
				mutate: func(d *vcs.VcsBranchPushedData) {
					d.CommitSha = "0000000000000000000000000000000000000000000000000000000000000000"
				},
			},
			{
				name:   "whitespace in commitSha",
				mutate: func(d *vcs.VcsBranchPushedData) { d.CommitSha = "abc def" },
			},
		}

		for _, tc := range invalidBranchCases {
			t.Run(tc.name, func(t *testing.T) {
				bad := branchData
				tc.mutate(&bad)
				_, err := lib.ParseAndValidateTyped[vcs.VcsBranchPushedData](
					makeCE(vcs.VcsBranchPushedV1Type, bad),
					vcs.VcsBranchPushedV1Type,
				)
				assert.Error(err)
			})
		}
	})
}
