package lib

import (
	"encoding/json"
	"fmt"
	"testing"

	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseSourceRepository(t *testing.T) {
	t.Run("defaults and valid struct", func(t *testing.T) {
		assert := a.New(t)

		repo := NewReleaseSourceRepository()
		assert.Equal("git", repo.Kind)
		assert.Equal("https", repo.Protocol)
		assert.Empty(repo.URL)
		assert.Nil(repo.CredentialRef)

		// Default URL is empty so validation should fail until populated
		assert.Error(ValidateStruct(&repo))

		repo.URL = "https://github.com/oneweave/example.git"
		assert.NoError(ValidateStruct(&repo))
	})

	t.Run("invalid fields fail validation", func(t *testing.T) {
		invalidCases := []struct {
			name   string
			mutate func(*ReleaseSourceRepository)
		}{
			{
				name:   "invalid kind",
				mutate: func(r *ReleaseSourceRepository) { r.Kind = "svn" },
			},
			{
				name:   "invalid protocol",
				mutate: func(r *ReleaseSourceRepository) { r.Protocol = "ftp" },
			},
			{
				name:   "empty URL",
				mutate: func(r *ReleaseSourceRepository) { r.URL = "" },
			},
		}

		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				assert := a.New(t)
				repo := NewReleaseSourceRepository()
				repo.URL = "https://github.com/oneweave/example.git"
				tc.mutate(&repo)
				assert.Error(ValidateStruct(&repo))
			})
		}
	})
}

func TestReleaseSourceBuildArg(t *testing.T) {
	t.Run("defaults and valid struct", func(t *testing.T) {
		assert := a.New(t)

		arg := NewReleaseSourceBuildArg()
		assert.Empty(arg.Name)
		assert.Nil(arg.Value)
		assert.Error(ValidateStruct(&arg))

		val := "production"
		arg.Name = "BUILDENV1"
		arg.Value = &val
		assert.NoError(ValidateStruct(&arg))
	})

	t.Run("empty name fails validation while underscores are allowed", func(t *testing.T) {
		assert := a.New(t)

		arg := NewReleaseSourceBuildArg()
		arg.Name = "GO_VERSION"
		assert.NoError(ValidateStruct(&arg))

		arg.Name = "NODE_ENV"
		assert.NoError(ValidateStruct(&arg))

		arg.Name = ""
		assert.Error(ValidateStruct(&arg))
	})
}

func TestEventFailure(t *testing.T) {
	t.Run("defaults and valid struct", func(t *testing.T) {
		assert := a.New(t)

		failure := NewEventFailure()
		assert.Empty(failure.FailureCode)
		assert.Nil(failure.FailureMessage)
		assert.Error(ValidateStruct(&failure))

		msg := "build timed out"
		failure.FailureCode = "BUILD_TIMEOUT"
		failure.FailureMessage = &msg
		assert.NoError(ValidateStruct(&failure))
	})
}

func TestImageTargetAndPushPullConstructors(t *testing.T) {
	t.Run("NewImageTarget defaults and validation", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		target := NewImageTarget()
		req.NotNil(target.Kind)
		req.NotNil(target.Protocol)
		assert.Equal("oci-registry", *target.Kind)
		assert.Equal("oci", *target.Protocol)
		assert.Equal([]string{"latest"}, target.Tags)
		assert.Error(ValidateStruct(&target), "missing Name, BaseURL, and Namespace should fail validation")

		target.Name = "example-service"
		target.BaseURL = "ghcr.io/"
		target.Namespace = "oneweave/"
		assert.NoError(ValidateStruct(&target))
	})

	t.Run("invalid ImageTarget fields fail validation", func(t *testing.T) {
		makeValidTarget := func() ImageTarget {
			target := NewImageTarget()
			target.Name = "example-service"
			target.BaseURL = "ghcr.io/"
			target.Namespace = "oneweave/"
			return target
		}

		badKind := "docker"
		badProtocol := "ftp"
		invalidCases := []struct {
			name   string
			mutate func(*ImageTarget)
		}{
			{
				name:   "missing name",
				mutate: func(it *ImageTarget) { it.Name = "" },
			},
			{
				name:   "nil kind",
				mutate: func(it *ImageTarget) { it.Kind = nil },
			},
			{
				name:   "invalid kind",
				mutate: func(it *ImageTarget) { it.Kind = &badKind },
			},
			{
				name:   "invalid protocol",
				mutate: func(it *ImageTarget) { it.Protocol = &badProtocol },
			},
			{
				name:   "baseURL missing trailing slash",
				mutate: func(it *ImageTarget) { it.BaseURL = "ghcr.io" },
			},
			{
				name:   "namespace missing trailing slash",
				mutate: func(it *ImageTarget) { it.Namespace = "oneweave" },
			},
			{
				name:   "empty tags slice",
				mutate: func(it *ImageTarget) { it.Tags = []string{} },
			},
			{
				name:   "empty tag element",
				mutate: func(it *ImageTarget) { it.Tags = []string{""} },
			},
		}

		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				assert := a.New(t)
				target := makeValidTarget()
				tc.mutate(&target)
				assert.Error(ValidateStruct(&target))
			})
		}
	})

	t.Run("NewReleaseSourceImagePushTarget and NewReleaseSourceImagePullTarget", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		pushTarget := NewReleaseSourceImagePushTarget()
		req.NotNil(pushTarget.Kind)
		req.NotNil(pushTarget.Protocol)
		assert.Equal("oci-registry", *pushTarget.Kind)
		assert.Equal("oci", *pushTarget.Protocol)
		assert.Equal([]string{"latest"}, pushTarget.Tags)

		pullTarget := NewReleaseSourceImagePullTarget()
		req.NotNil(pullTarget.Kind)
		req.NotNil(pullTarget.Protocol)
		assert.Equal("oci-registry", *pullTarget.Kind)
		assert.Equal("oci", *pullTarget.Protocol)
		assert.Equal([]string{"latest"}, pullTarget.Tags)
	})

	t.Run("NewReleaseSourceImagePullTargetFromPushTarget normalizes trailing slashes", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		pushTarget := NewReleaseSourceImagePushTarget()
		pushTarget.Name = "example-service"
		pushTarget.BaseURL = "ghcr.io"
		pushTarget.Namespace = "oneweave"
		pushTarget.Tags = []string{"v1.0.0", "latest"}

		pullTargets := NewReleaseSourceImagePullTargetFromPushTarget(pushTarget)
		req.Len(pullTargets, 2)

		for i, pt := range pullTargets {
			assert.Equal("example-service", pt.Name)
			assert.Equal("ghcr.io/", pt.BaseURL)
			assert.Equal("oneweave/", pt.Namespace)
			assert.Equal([]string{pushTarget.Tags[i]}, pt.Tags)
			assert.NoError(ValidateStruct(&pt))
		}
	})
}

func TestReleaseSource(t *testing.T) {
	t.Run("defaults and valid struct", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		src := NewReleaseSource()
		assert.Equal("git", src.Repository.Kind)
		assert.Equal("https", src.Repository.Protocol)
		req.NotNil(src.ManifestFilePath)
		assert.Equal("weave.yaml", *src.ManifestFilePath)
		req.NotNil(src.DockerContextPath)
		assert.Equal(".", *src.DockerContextPath)
		req.NotNil(src.DockerfilePath)
		assert.Equal("Dockerfile", *src.DockerfilePath)

		assert.Error(ValidateStruct(&src), "missing Repository.URL and SourceRevision should fail validation")

		src.Repository.URL = "https://github.com/oneweave/example.git"
		src.SourceRevision = "main"
		assert.NoError(ValidateStruct(&src))
	})

	t.Run("invalid nested build arg fails validation", func(t *testing.T) {
		assert := a.New(t)

		src := NewReleaseSource()
		src.Repository.URL = "https://github.com/oneweave/example.git"
		src.SourceRevision = "main"
		src.BuildArgs = []ReleaseSourceBuildArg{
			{Name: ""},
		}
		assert.Error(ValidateStruct(&src))
	})

	t.Run("manifestOverlayPaths validation", func(t *testing.T) {
		assert := a.New(t)

		makeSrc := func(paths []string) ReleaseSource {
			src := NewReleaseSource()
			src.Repository.URL = "https://github.com/oneweave/example.git"
			src.SourceRevision = "main"
			src.ManifestOverlayPaths = paths
			return src
		}

		// Valid relative overlay paths with dots in filenames
		assert.NoError(ValidateStruct(makeSrc([]string{"weave.staging.yaml", "overlays/weave.prod.yaml"})))

		// Exactly 20 unique overlay paths are accepted
		exactTwenty := make([]string, 20)
		for i := range exactTwenty {
			exactTwenty[i] = fmt.Sprintf("overlays/weave.env%d.yaml", i)
		}
		assert.NoError(ValidateStruct(makeSrc(exactTwenty)))

		// Rejects 21 unique overlay paths
		tooMany := append(append([]string(nil), exactTwenty...), "overlays/weave.env20.yaml")
		assert.Error(ValidateStruct(makeSrc(tooMany)))

		// Rejects duplicate overlay paths
		assert.Error(ValidateStruct(makeSrc([]string{"weave.staging.yaml", "weave.staging.yaml"})))

		// Rejects path traversal, absolute paths, and empty entries
		assert.Error(ValidateStruct(makeSrc([]string{"../weave.prod.yaml"})))
		assert.Error(ValidateStruct(makeSrc([]string{"/etc/weave.prod.yaml"})))
		assert.Error(ValidateStruct(makeSrc([]string{""})))

		// Rejects MongoDB-sensitive characters ('$' and NUL)
		assert.Error(ValidateStruct(makeSrc([]string{"$overlay.yaml"})))
		assert.Error(ValidateStruct(makeSrc([]string{"overlays/$prod.yaml"})))
		assert.Error(ValidateStruct(makeSrc([]string{"weave.$prod.yaml"})))
		assert.Error(ValidateStruct(makeSrc([]string{"weave.prod\x00.yaml"})))

		// JSON omitempty round-trip when ManifestOverlayPaths is unset
		unset := makeSrc(nil)
		assert.NoError(ValidateStruct(&unset))
		raw, err := json.Marshal(unset)
		require.NoError(t, err)
		assert.NotContains(string(raw), "manifestOverlayPaths")
		var decoded ReleaseSource
		require.NoError(t, json.Unmarshal(raw, &decoded))
		assert.Nil(decoded.ManifestOverlayPaths)
		assert.NoError(ValidateStruct(&decoded))
	})
}

func TestReleaseTarget(t *testing.T) {
	t.Run("defaults and valid struct", func(t *testing.T) {
		assert := a.New(t)

		target := NewReleaseTarget()
		assert.Equal("linux/amd64", target.Platform)
		assert.Equal([]string{"latest"}, target.ImagePushTarget.Tags)
		assert.Error(ValidateStruct(&target), "missing PublicVersion and ImagePushTarget fields should fail validation")

		target.PublicVersion = "1.0.0"
		target.ImagePushTarget.Name = "example-service"
		target.ImagePushTarget.BaseURL = "ghcr.io/"
		target.ImagePushTarget.Namespace = "oneweave/"
		assert.NoError(ValidateStruct(&target))
	})

	t.Run("invalid or empty platform fails validation", func(t *testing.T) {
		assert := a.New(t)

		target := NewReleaseTarget()
		target.PublicVersion = "1.0.0"
		target.Platform = "darwin/arm64"
		target.ImagePushTarget.Name = "example-service"
		target.ImagePushTarget.BaseURL = "ghcr.io/"
		target.ImagePushTarget.Namespace = "oneweave/"
		assert.Error(ValidateStruct(&target))

		target.Platform = "linux/arm64"
		assert.Error(ValidateStruct(&target))

		target.Platform = ""
		assert.Error(ValidateStruct(&target))
	})
}

func TestNewReleaseSourceImagePullTargetFromPushTarget(t *testing.T) {
	assert := a.New(t)

	credRef := "secret://oci-cred"
	push := NewReleaseSourceImagePushTarget()
	push.Name = "billing-service"
	push.BaseURL = "europe-west3-docker.pkg.dev"
	push.Namespace = "oneweave/functions"
	push.Tags = []string{"v1.2.3", "latest"}
	push.CredentialRef = &credRef

	pullTargets := NewReleaseSourceImagePullTargetFromPushTarget(push)
	assert.Len(pullTargets, 2)

	for i, expectedTag := range []string{"v1.2.3", "latest"} {
		assert.Equal("billing-service", pullTargets[i].Name)
		assert.Equal("europe-west3-docker.pkg.dev/", pullTargets[i].BaseURL)
		assert.Equal("oneweave/functions/", pullTargets[i].Namespace)
		assert.Equal([]string{expectedTag}, pullTargets[i].Tags)
		if assert.NotNil(pullTargets[i].CredentialRef) {
			assert.Equal(credRef, *pullTargets[i].CredentialRef)
		}
		assert.NoError(ValidateStruct(&pullTargets[i]))
	}
}
