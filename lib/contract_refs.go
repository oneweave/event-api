package lib

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrInvalidContractRef is wrapped by contract-reference validation errors
// (such as empty refs, unsafe relative paths, missing files, directories, or symlink escapes).
var ErrInvalidContractRef = errors.New("invalid contract reference")

// ResolvedContractRefs holds the validated, root-confined filesystem paths
// for optional manifest contract references. Empty strings indicate omitted
// or null references.
type ResolvedContractRefs struct {
	OpenAPIPath  string
	AsyncAPIPath string
}

// ValidateContractRef validates and resolves an optional contract reference path
// (such as spec.interfaces.rest.spec or spec.interfaces.events.spec) relative to serviceRoot.
// When ref is nil (omitted or explicit null), it skips resolution and returns ("", nil).
// Otherwise it rejects empty/whitespace-only values, unsafe relative paths,
// missing files, directories, and symlink escapes outside serviceRoot.
func ValidateContractRef(serviceRoot, fieldName string, ref *string) (string, error) {
	if ref == nil {
		return "", nil
	}

	raw := *ref
	if strings.TrimSpace(raw) == "" {
		return "", fmt.Errorf("%s must be non-empty when set: %w", fieldName, ErrInvalidContractRef)
	}
	if !IsSafeRelPath(raw) {
		return "", fmt.Errorf("%s %q is not a safe relative path: %w", fieldName, raw, ErrInvalidContractRef)
	}

	absRoot, err := filepath.Abs(serviceRoot)
	if err != nil {
		return "", fmt.Errorf("resolve service root %q for %s: %w: %w", serviceRoot, fieldName, ErrInvalidContractRef, err)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", fmt.Errorf("resolve service root symlinks %q for %s: %w: %w", serviceRoot, fieldName, ErrInvalidContractRef, err)
	}
	rootInfo, err := os.Stat(realRoot)
	if err != nil {
		return "", fmt.Errorf("stat service root %q for %s: %w: %w", serviceRoot, fieldName, ErrInvalidContractRef, err)
	}
	if !rootInfo.IsDir() {
		return "", fmt.Errorf("service root %q is not a directory for %s: %w", serviceRoot, fieldName, ErrInvalidContractRef)
	}

	candidate := filepath.Join(realRoot, filepath.FromSlash(raw))
	realTarget, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%s %q does not exist: %w: %w", fieldName, raw, ErrInvalidContractRef, err)
		}
		return "", fmt.Errorf("%s %q could not be resolved: %w: %w", fieldName, raw, ErrInvalidContractRef, err)
	}

	rel, err := filepath.Rel(realRoot, realTarget)
	if err != nil {
		return "", fmt.Errorf("%s %q escapes service root: %w: %w", fieldName, raw, ErrInvalidContractRef, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s %q escapes service root: %w", fieldName, raw, ErrInvalidContractRef)
	}

	targetInfo, err := os.Stat(realTarget)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%s %q does not exist: %w: %w", fieldName, raw, ErrInvalidContractRef, err)
		}
		return "", fmt.Errorf("%s %q could not be statted: %w: %w", fieldName, raw, ErrInvalidContractRef, err)
	}
	if targetInfo.IsDir() {
		return "", fmt.Errorf("%s %q must reference a file, not a directory: %w", fieldName, raw, ErrInvalidContractRef)
	}
	if !targetInfo.Mode().IsRegular() {
		return "", fmt.Errorf("%s %q must reference a regular file or symlink to a regular file: %w", fieldName, raw, ErrInvalidContractRef)
	}

	return realTarget, nil
}

// ValidateManifestContractRefs validates spec.interfaces.rest.spec and spec.interfaces.events.spec on
// PluginManifestInterfaces relative to serviceRoot. Omitted or null pointer
// fields are skipped without error. Returns a zero ResolvedContractRefs on failure.
func ValidateManifestContractRefs(serviceRoot string, interfaces PluginManifestInterfaces) (ResolvedContractRefs, error) {
	openAPIPath, err := ValidateContractRef(serviceRoot, "spec.interfaces.rest.spec", interfaces.REST.Spec)
	if err != nil {
		return ResolvedContractRefs{}, err
	}

	asyncAPIPath, err := ValidateContractRef(serviceRoot, "spec.interfaces.events.spec", interfaces.Events.Spec)
	if err != nil {
		return ResolvedContractRefs{}, err
	}

	return ResolvedContractRefs{
		OpenAPIPath:  openAPIPath,
		AsyncAPIPath: asyncAPIPath,
	}, nil
}
