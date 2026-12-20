package lib

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateManifestContractRefs(t *testing.T) {
	t.Run("skips omitted and nil refs", func(t *testing.T) {
		root := t.TempDir()
		resolved, err := ValidateManifestContractRefs(root, NewPluginManifestInterfaces())
		require.NoError(t, err)
		assert.Empty(t, resolved.OpenAPIPath)
		assert.Empty(t, resolved.AsyncAPIPath)
	})

	t.Run("resolves existing relative contract files", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, "openapi.yaml"), []byte("openapi: 3.1.0\n"), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "contracts"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, "contracts", "asyncapi.yaml"), []byte("asyncapi: 3.0.0\n"), 0o600))

		interfaces := NewPluginManifestInterfaces()
		interfaces.REST.OpenAPIRef = strPtr("./openapi.yaml")
		interfaces.Events.AsyncAPIRef = strPtr("contracts/asyncapi.yaml")

		resolved, err := ValidateManifestContractRefs(root, interfaces)
		require.NoError(t, err)
		assert.NotEmpty(t, resolved.OpenAPIPath)
		assert.NotEmpty(t, resolved.AsyncAPIPath)
	})

	t.Run("returns empty ResolvedContractRefs early on failure", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, "openapi.yaml"), []byte("openapi: 3.1.0\n"), 0o600))

		interfaces := NewPluginManifestInterfaces()
		interfaces.REST.OpenAPIRef = strPtr("./openapi.yaml")
		interfaces.Events.AsyncAPIRef = strPtr("./missing.yaml")

		resolved, err := ValidateManifestContractRefs(root, interfaces)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrInvalidContractRef))
		assert.True(t, errors.Is(err, os.ErrNotExist))
		assert.Equal(t, ResolvedContractRefs{}, resolved)
	})

	t.Run("resolves symlink to regular file inside service root", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "real-openapi.yaml")
		require.NoError(t, os.WriteFile(target, []byte("openapi: 3.1.0\n"), 0o600))
		require.NoError(t, os.Symlink(target, filepath.Join(root, "openapi.yaml")))

		interfaces := NewPluginManifestInterfaces()
		interfaces.REST.OpenAPIRef = strPtr("openapi.yaml")

		resolved, err := ValidateManifestContractRefs(root, interfaces)
		require.NoError(t, err)
		assert.NotEmpty(t, resolved.OpenAPIPath)
	})

	t.Run("rejects empty, unsafe, missing, directory, and symlink escape refs", func(t *testing.T) {
		outside := t.TempDir()
		outsideFile := filepath.Join(outside, "secret.yaml")
		require.NoError(t, os.WriteFile(outsideFile, []byte("secret: true\n"), 0o600))

		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "subdir"), 0o750))
		require.NoError(t, os.Symlink(outsideFile, filepath.Join(root, "escape.yaml")))

		cases := []struct {
			name       string
			ref        string
			wantSubstr string
		}{
			{name: "empty string", ref: "", wantSubstr: "must be non-empty when set"},
			{name: "whitespace only", ref: "   ", wantSubstr: "must be non-empty when set"},
			{name: "path traversal", ref: "../secret.yaml", wantSubstr: "not a safe relative path"},
			{name: "nested path traversal", ref: "subdir/../../secret.yaml", wantSubstr: "not a safe relative path"},
			{name: "absolute path", ref: "/etc/passwd", wantSubstr: "not a safe relative path"},
			{name: "backslash path", ref: `contracts\openapi.yaml`, wantSubstr: "not a safe relative path"},
			{name: "missing file", ref: "./missing.yaml", wantSubstr: "does not exist"},
			{name: "directory target", ref: "subdir", wantSubstr: "must reference a file, not a directory"},
			{name: "dot directory", ref: ".", wantSubstr: "must reference a file, not a directory"},
			{name: "symlink escape", ref: "escape.yaml", wantSubstr: "escapes service root"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := ValidateContractRef(root, "spec.interfaces.rest.openApiRef", strPtr(tc.ref))
				require.Error(t, err)
				assert.True(t, errors.Is(err, ErrInvalidContractRef))
				assert.Contains(t, err.Error(), tc.wantSubstr)
			})
		}
	})
}

func TestContractRefs_StructValidationSafeRelPath(t *testing.T) {
	t.Run("accepts nil and safe relative paths", func(t *testing.T) {
		rest := NewPluginManifestREST()
		assert.NoError(t, ValidateStruct(&rest))
		rest.OpenAPIRef = strPtr("./openapi.yaml")
		assert.NoError(t, ValidateStruct(&rest))

		events := NewPluginManifestEvents()
		assert.NoError(t, ValidateStruct(&events))
		events.AsyncAPIRef = strPtr("contracts/asyncapi.yaml")
		assert.NoError(t, ValidateStruct(&events))
	})

	t.Run("rejects unsafe paths via safe_relpath tag", func(t *testing.T) {
		for _, bad := range []string{"../openapi.yaml", "/etc/passwd", `docs\openapi.yaml`, " ./openapi.yaml"} {
			rest := NewPluginManifestREST()
			rest.OpenAPIRef = strPtr(bad)
			err := ValidateStruct(&rest)
			require.Error(t, err, "expected OpenAPIRef=%q to fail validation", bad)
			assert.Contains(t, err.Error(), "safe_relpath")

			events := NewPluginManifestEvents()
			events.AsyncAPIRef = strPtr(bad)
			err = ValidateStruct(&events)
			require.Error(t, err, "expected AsyncAPIRef=%q to fail validation", bad)
			assert.Contains(t, err.Error(), "safe_relpath")
		}
	})
}
