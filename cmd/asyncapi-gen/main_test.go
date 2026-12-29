package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToGoFieldName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"releaseId", "ReleaseID"},
		{"baseUrl", "BaseURL"},
		{"apiVersion", "APIVersion"},
		{"pluginApiVersion", "PluginAPIVersion"},
		{"openApiRef", "OpenAPIRef"},
		{"asyncApiRef", "AsyncAPIRef"},
		{"cpu", "CPU"},
		{"rest", "REST"},
		{"controllerId", "ControllerID"},
		{"sourceRevisionRef", "SourceRevisionRef"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, toGoFieldName(tt.in), "input=%q", tt.in)
	}
}

func TestToSnakeCase(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"releaseId", "release_id"},
		{"baseUrl", "base_url"},
		{"openApiRef", "open_api_ref"},
		{"asyncApiRef", "async_api_ref"},
		{"apiVersion", "api_version"},
		{"pluginApiVersion", "plugin_api_version"},
		{"correlationIdHeader", "correlation_id_header"},
		{"environmentVariablesFromSecrets", "environment_variables_from_secrets"},
		{"mainUri", "main_uri"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, toSnakeCase(tt.in), "input=%q", tt.in)
	}
}

func TestBuildValidateTag_PreservesPostDiveRequired(t *testing.T) {
	prop := &schemaSpec{
		Type:       "array",
		GoValidate: "dive,required",
		Items:      &schemaSpec{Type: "string"},
	}
	assert.Equal(t, "required,dive,required", buildValidateTag(prop, true, false, nil))
}

func TestBuildValidateTag_OptionalRefStringEnumUsesOmitnil(t *testing.T) {
	multiEnumTarget := &schemaSpec{
		Name: "ReleaseStatus",
		Type: "string",
		Enum: []string{"pending", "published", "rejected"},
	}
	singleEnumTarget := &schemaSpec{
		Name: "SingleStatus",
		Type: "string",
		Enum: []string{"active"},
	}
	prop := &schemaSpec{
		Ref: "#/components/schemas/ReleaseStatus",
	}

	assert.Equal(t, "omitnil,oneof=pending published rejected", buildValidateTag(prop, false, true, multiEnumTarget))
	assert.Equal(t, "required,oneof=pending published rejected", buildValidateTag(prop, true, false, multiEnumTarget))
	assert.Equal(t, "omitnil,eq=active", buildValidateTag(&schemaSpec{Ref: "#/components/schemas/SingleStatus"}, false, true, singleEnumTarget))
}

func TestGenerateFiles_DeterministicAndUpToDate(t *testing.T) {
	specPath := filepath.Join("..", "..", "asyncapi.yaml")
	raw, err := os.ReadFile(specPath)
	require.NoError(t, err)

	doc1, err := parseAsyncAPI(raw)
	require.NoError(t, err)
	files1, err := generateFiles(doc1)
	require.NoError(t, err)

	doc2, err := parseAsyncAPI(raw)
	require.NoError(t, err)
	files2, err := generateFiles(doc2)
	require.NoError(t, err)

	expectedFiles := []string{
		"models_gen.go",
		"v1alphamanifest_gen.go",
		filepath.Join("broker", "models_gen.go"),
		filepath.Join("build", "models_gen.go"),
		filepath.Join("controller", "models_gen.go"),
		filepath.Join("infra", "models_gen.go"),
		filepath.Join("registry", "models_gen.go"),
		filepath.Join("release", "models_gen.go"),
		filepath.Join("tenant", "models_gen.go"),
		filepath.Join("vcs", "models_gen.go"),
	}

	require.Len(t, files1, len(expectedFiles))
	for _, relPath := range expectedFiles {
		b1, ok1 := files1[relPath]
		require.True(t, ok1, "missing generated file %s", relPath)
		b2, ok2 := files2[relPath]
		require.True(t, ok2, "missing generated file %s in second pass", relPath)
		assert.True(t, bytes.Equal(b1, b2), "non-deterministic output for %s", relPath)

		checkedIn, err := os.ReadFile(filepath.Join("..", "..", "lib", relPath))
		require.NoError(t, err, "read checked-in %s", relPath)
		assert.Equal(t, string(b1), string(checkedIn), "checked-in %s is stale; run `go generate ./...`", relPath)
	}
}
