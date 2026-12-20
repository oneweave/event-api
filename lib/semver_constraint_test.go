package lib

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseConstraintAndValidateDependencyVersionParity(t *testing.T) {
	mustParse := func(raw string) SemVer {
		t.Helper()
		sv, err := ParseSemVer(raw)
		require.NoError(t, err)
		return sv
	}

	v010 := mustParse("0.1.0")
	v100rc1 := mustParse("1.0.0-rc.1")
	v100 := mustParse("1.0.0")
	v120 := mustParse("1.2.0")
	v123 := mustParse("1.2.3")
	v130 := mustParse("1.3.0")
	v200 := mustParse("2.0.0")

	type depVersionCheck struct {
		Version string `validate:"dep_version"`
	}

	t.Run("latest-compatible", func(t *testing.T) {
		c, err := ParseConstraint("latest-compatible")
		require.NoError(t, err)
		assert.NoError(t, ValidateStruct(depVersionCheck{Version: "latest-compatible"}))
		assert.Equal(t, ConstraintLatestCompatible, c.Kind)
		assert.True(t, c.Matches(v010))
		assert.True(t, c.Matches(v123))
		assert.True(t, c.Matches(v200))
		assert.False(t, c.Matches(v100rc1), "range constraint must exclude pre-releases")
	})

	t.Run("major constraint", func(t *testing.T) {
		for _, spec := range []string{"1", "v1"} {
			c, err := ParseConstraint(spec)
			require.NoError(t, err, "spec=%q", spec)
			assert.NoError(t, ValidateStruct(depVersionCheck{Version: spec}), "spec=%q", spec)
			assert.Equal(t, ConstraintMajor, c.Kind)
			assert.Equal(t, 1, c.Major)
			assert.False(t, c.Matches(v010))
			assert.False(t, c.Matches(v100rc1))
			assert.True(t, c.Matches(v100))
			assert.True(t, c.Matches(v123))
			assert.True(t, c.Matches(v130))
			assert.False(t, c.Matches(v200))
		}
	})

	t.Run("minor constraint", func(t *testing.T) {
		for _, spec := range []string{"1.2", "v1.2"} {
			c, err := ParseConstraint(spec)
			require.NoError(t, err, "spec=%q", spec)
			assert.NoError(t, ValidateStruct(depVersionCheck{Version: spec}), "spec=%q", spec)
			assert.Equal(t, ConstraintMinor, c.Kind)
			assert.Equal(t, 1, c.Major)
			assert.Equal(t, 2, c.Minor)
			assert.False(t, c.Matches(v100))
			assert.True(t, c.Matches(v120))
			assert.True(t, c.Matches(v123))
			assert.False(t, c.Matches(v130))
			assert.False(t, c.Matches(v200))
		}
	})

	t.Run("exact stable constraint", func(t *testing.T) {
		for _, spec := range []string{"1.2.3", "v1.2.3", "1.2.3+build.9"} {
			c, err := ParseConstraint(spec)
			require.NoError(t, err, "spec=%q", spec)
			assert.NoError(t, ValidateStruct(depVersionCheck{Version: spec}), "spec=%q", spec)
			assert.Equal(t, ConstraintExact, c.Kind)
			assert.True(t, c.Matches(v123))
			assert.False(t, c.Matches(v120))
			assert.False(t, c.Matches(v100rc1))
		}
	})

	t.Run("exact prerelease constraint", func(t *testing.T) {
		c, err := ParseConstraint("1.0.0-rc.1")
		require.NoError(t, err)
		assert.NoError(t, ValidateStruct(depVersionCheck{Version: "1.0.0-rc.1"}))
		assert.Equal(t, ConstraintExact, c.Kind)
		assert.True(t, c.Matches(v100rc1))
		assert.False(t, c.Matches(v100))
	})

	t.Run("invalid constraints rejected identically by ParseConstraint and ValidateDependencyVersion", func(t *testing.T) {
		invalidSpecs := []string{
			"",
			" ",
			" 1.0.0",
			"1.0.0 ",
			"latest",
			"*",
			"^1",
			"^1.2.3",
			"1.x",
			"1.X",
			"1.*",
			"~1.2",
			"~1.2.3",
			"1.2.x",
			"1.2.X",
			"1.2.*",
			">=1.0.0",
			"1.2.3.4",
			"01.2",
			"v",
			"abc",
		}
		for _, spec := range invalidSpecs {
			_, err := ParseConstraint(spec)
			assert.Error(t, err, "ParseConstraint should reject %q", spec)
			assert.Error(t, ValidateStruct(depVersionCheck{Version: spec}), "ValidateDependencyVersion should reject %q", spec)
		}
	})
}
