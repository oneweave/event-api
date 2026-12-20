package lib

import (
	"fmt"
	"strconv"
	"strings"
)

// ConstraintKind classifies a dependency version specification.
type ConstraintKind string

const (
	ConstraintLatestCompatible ConstraintKind = "latest-compatible"
	ConstraintMajor            ConstraintKind = "major"
	ConstraintMinor            ConstraintKind = "minor"
	ConstraintExact            ConstraintKind = "exact"
)

// Constraint represents a parsed dependency version resolution constraint.
type Constraint struct {
	Raw        string
	Kind       ConstraintKind
	Major      int
	Minor      int
	Patch      int
	Prerelease string
	Exact      SemVer
}

// ParseConstraint parses a dependency version specification into a Constraint.
// Supported forms (matching service-manifest.schema.json):
//   - "latest-compatible"                  -> highest stable release
//   - "1", "v1"                            -> highest stable release in major 1
//   - "1.2", "v1.2"                        -> highest stable release in major 1, minor 2
//   - "1.2.3", "v1.2.3", "1.2.3-rc.1"      -> exact SemVer match
//
// Leading/trailing whitespace, empty strings, and non-normative range tokens
// (such as "latest", "*", "^1", "1.x", "~1.2", "1.2.x") are rejected.
func ParseConstraint(spec string) (Constraint, error) {
	if spec == "" || spec != strings.TrimSpace(spec) {
		return Constraint{}, fmt.Errorf("invalid version constraint %q", spec)
	}

	if spec == "latest-compatible" {
		return Constraint{
			Raw:  spec,
			Kind: ConstraintLatestCompatible,
		}, nil
	}

	if sv, err := ParseSemVer(spec); err == nil {
		return Constraint{
			Raw:        spec,
			Kind:       ConstraintExact,
			Major:      sv.Major,
			Minor:      sv.Minor,
			Patch:      sv.Patch,
			Prerelease: sv.Prerelease,
			Exact:      sv,
		}, nil
	}

	if m := depShortVersionRegex.FindStringSubmatch(spec); m != nil {
		major, err := strconv.Atoi(m[1])
		if err != nil {
			return Constraint{}, fmt.Errorf("invalid major version in constraint %q: %w", spec, err)
		}
		if m[2] != "" {
			minor, err := strconv.Atoi(m[2])
			if err != nil {
				return Constraint{}, fmt.Errorf("invalid minor version in constraint %q: %w", spec, err)
			}
			return Constraint{
				Raw:   spec,
				Kind:  ConstraintMinor,
				Major: major,
				Minor: minor,
			}, nil
		}
		return Constraint{
			Raw:   spec,
			Kind:  ConstraintMajor,
			Major: major,
		}, nil
	}

	return Constraint{}, fmt.Errorf("invalid version constraint %q", spec)
}

// Matches reports whether v satisfies the constraint.
// Range constraints (latest-compatible, major, minor) match stable releases only;
// pre-release versions match only when explicitly requested via ConstraintExact.
func (c Constraint) Matches(v SemVer) bool {
	switch c.Kind {
	case ConstraintLatestCompatible:
		return v.Prerelease == ""
	case ConstraintMajor:
		return v.Prerelease == "" && v.Major == c.Major
	case ConstraintMinor:
		return v.Prerelease == "" && v.Major == c.Major && v.Minor == c.Minor
	case ConstraintExact:
		return v.Major == c.Major && v.Minor == c.Minor && v.Patch == c.Patch && v.Prerelease == c.Prerelease
	default:
		return false
	}
}
