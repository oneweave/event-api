package lib_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/broker"
	"github.com/oneweave/event-api/v2/lib/build"
	"github.com/oneweave/event-api/v2/lib/controller"
	"github.com/oneweave/event-api/v2/lib/registry"
	"github.com/oneweave/event-api/v2/lib/release"
	"github.com/oneweave/event-api/v2/lib/tenant"
	"github.com/oneweave/event-api/v2/lib/vcs"
	a "github.com/stretchr/testify/assert"
)

func TestLivenessConstructors_Defaults(t *testing.T) {
	assert := a.New(t)

	t.Run("lib constructors", func(t *testing.T) {
		req := lib.NewLivenessRequestedData()
		assert.Equal(lib.LivenessRequestedData{}, req)

		passed := lib.NewLivenessPassedData()
		assert.Equal("healthy", passed.Status)

		failed := lib.NewLivenessFailedData("database unreachable")
		assert.Equal("unhealthy", failed.Status)
		assert.Equal("database unreachable", failed.Error)
	})

	t.Run("subpackage forwarding constructors", func(t *testing.T) {
		tests := []struct {
			name      string
			requested lib.LivenessRequestedData
			passed    lib.LivenessPassedData
			failed    lib.LivenessFailedData
		}{
			{
				name:      "broker",
				requested: broker.NewLivenessRequestedData(),
				passed:    broker.NewLivenessPassedData(),
				failed:    broker.NewLivenessFailedData("broker error"),
			},
			{
				name:      "build",
				requested: build.NewLivenessRequestedData(),
				passed:    build.NewLivenessPassedData(),
				failed:    build.NewLivenessFailedData("build error"),
			},
			{
				name:      "controller",
				requested: controller.NewLivenessRequestedData(),
				passed:    controller.NewLivenessPassedData(),
				failed:    controller.NewLivenessFailedData("controller error"),
			},
			{
				name:      "registry",
				requested: registry.NewLivenessRequestedData(),
				passed:    registry.NewLivenessPassedData(),
				failed:    registry.NewLivenessFailedData("registry error"),
			},
			{
				name:      "release",
				requested: release.NewLivenessRequestedData(),
				passed:    release.NewLivenessPassedData(),
				failed:    release.NewLivenessFailedData("release error"),
			},
			{
				name:      "tenant",
				requested: tenant.NewLivenessRequestedData(),
				passed:    tenant.NewLivenessPassedData(),
				failed:    tenant.NewLivenessFailedData("tenant error"),
			},
			{
				name:      "vcs",
				requested: vcs.NewLivenessRequestedData(),
				passed:    vcs.NewLivenessPassedData(),
				failed:    vcs.NewLivenessFailedData("vcs error"),
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				assert.Equal(lib.LivenessRequestedData{}, tt.requested)
				assert.Equal("healthy", tt.passed.Status)
				assert.Equal("unhealthy", tt.failed.Status)
				assert.Equal(tt.name+" error", tt.failed.Error)
			})
		}
	})
}

func TestLivenessPayloads_JSONMarshaling(t *testing.T) {
	assert := a.New(t)

	t.Run("LivenessRequestedData", func(t *testing.T) {
		raw, err := json.Marshal(lib.NewLivenessRequestedData())
		assert.NoError(err)
		assert.JSONEq(`{}`, string(raw))

		var decoded lib.LivenessRequestedData
		assert.NoError(json.Unmarshal(raw, &decoded))
		assert.Equal(lib.NewLivenessRequestedData(), decoded)
	})

	t.Run("LivenessPassedData", func(t *testing.T) {
		raw, err := json.Marshal(lib.NewLivenessPassedData())
		assert.NoError(err)
		assert.JSONEq(`{"status":"healthy"}`, string(raw))

		var decoded lib.LivenessPassedData
		assert.NoError(json.Unmarshal(raw, &decoded))
		assert.Equal(lib.NewLivenessPassedData(), decoded)
	})

	t.Run("LivenessFailedData", func(t *testing.T) {
		input := lib.NewLivenessFailedData("connection refused")
		raw, err := json.Marshal(input)
		assert.NoError(err)
		assert.JSONEq(`{"status":"unhealthy","error":"connection refused"}`, string(raw))

		var decoded lib.LivenessFailedData
		assert.NoError(json.Unmarshal(raw, &decoded))
		assert.Equal(input, decoded)
	})
}

func TestLivenessPayloads_ValidateStruct(t *testing.T) {
	assert := a.New(t)

	tests := []struct {
		name        string
		payload     any
		expectError bool
	}{
		{
			name:        "valid requested payload",
			payload:     lib.NewLivenessRequestedData(),
			expectError: false,
		},
		{
			name:        "valid passed payload from constructor",
			payload:     lib.NewLivenessPassedData(),
			expectError: false,
		},
		{
			name:        "invalid passed payload with empty status",
			payload:     lib.LivenessPassedData{},
			expectError: true,
		},
		{
			name:        "invalid passed payload with wrong status",
			payload:     lib.LivenessPassedData{Status: "unhealthy"},
			expectError: true,
		},
		{
			name:        "valid failed payload from constructor",
			payload:     lib.NewLivenessFailedData("dependency timeout"),
			expectError: false,
		},
		{
			name:        "invalid failed payload with empty error",
			payload:     lib.NewLivenessFailedData(""),
			expectError: true,
		},
		{
			name:        "invalid failed payload with empty status",
			payload:     lib.LivenessFailedData{Error: "dependency timeout"},
			expectError: true,
		},
		{
			name:        "invalid failed payload with wrong status",
			payload:     lib.LivenessFailedData{Status: "healthy", Error: "dependency timeout"},
			expectError: true,
		},
		{
			name:        "invalid failed payload with zero value",
			payload:     lib.LivenessFailedData{},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := lib.ValidateStruct(tt.payload)
			if tt.expectError {
				assert.Error(err)
				return
			}
			assert.NoError(err)
		})
	}
}

func TestLivenessPayloads_TypeAliasIdentity(t *testing.T) {
	assert := a.New(t)

	canonicalReq := reflect.TypeOf(lib.LivenessRequestedData{})
	canonicalPassed := reflect.TypeOf(lib.LivenessPassedData{})
	canonicalFailed := reflect.TypeOf(lib.LivenessFailedData{})

	tests := []struct {
		name      string
		requested reflect.Type
		passed    reflect.Type
		failed    reflect.Type
	}{
		{
			name:      "broker",
			requested: reflect.TypeOf(broker.LivenessRequestedData{}),
			passed:    reflect.TypeOf(broker.LivenessPassedData{}),
			failed:    reflect.TypeOf(broker.LivenessFailedData{}),
		},
		{
			name:      "build",
			requested: reflect.TypeOf(build.LivenessRequestedData{}),
			passed:    reflect.TypeOf(build.LivenessPassedData{}),
			failed:    reflect.TypeOf(build.LivenessFailedData{}),
		},
		{
			name:      "controller",
			requested: reflect.TypeOf(controller.LivenessRequestedData{}),
			passed:    reflect.TypeOf(controller.LivenessPassedData{}),
			failed:    reflect.TypeOf(controller.LivenessFailedData{}),
		},
		{
			name:      "registry",
			requested: reflect.TypeOf(registry.LivenessRequestedData{}),
			passed:    reflect.TypeOf(registry.LivenessPassedData{}),
			failed:    reflect.TypeOf(registry.LivenessFailedData{}),
		},
		{
			name:      "release",
			requested: reflect.TypeOf(release.LivenessRequestedData{}),
			passed:    reflect.TypeOf(release.LivenessPassedData{}),
			failed:    reflect.TypeOf(release.LivenessFailedData{}),
		},
		{
			name:      "tenant",
			requested: reflect.TypeOf(tenant.LivenessRequestedData{}),
			passed:    reflect.TypeOf(tenant.LivenessPassedData{}),
			failed:    reflect.TypeOf(tenant.LivenessFailedData{}),
		},
		{
			name:      "vcs",
			requested: reflect.TypeOf(vcs.LivenessRequestedData{}),
			passed:    reflect.TypeOf(vcs.LivenessPassedData{}),
			failed:    reflect.TypeOf(vcs.LivenessFailedData{}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(canonicalReq, tt.requested)
			assert.Equal(canonicalPassed, tt.passed)
			assert.Equal(canonicalFailed, tt.failed)
		})
	}

	// Verify compile-time interchangeability without type conversion.
	var (
		brokerPassed     broker.LivenessPassedData
		buildPassed      build.LivenessPassedData
		controllerPassed controller.LivenessPassedData
		registryPassed   registry.LivenessPassedData
		releasePassed    release.LivenessPassedData
		tenantPassed     tenant.LivenessPassedData
		vcsPassed        vcs.LivenessPassedData
		libPassed        lib.LivenessPassedData
	)
	brokerPassed = lib.NewLivenessPassedData()
	buildPassed = brokerPassed
	controllerPassed = buildPassed
	registryPassed = controllerPassed
	releasePassed = registryPassed
	tenantPassed = releasePassed
	vcsPassed = tenantPassed
	libPassed = vcsPassed
	assert.Equal("healthy", libPassed.Status)

	var (
		brokerFailed     broker.LivenessFailedData
		buildFailed      build.LivenessFailedData
		controllerFailed controller.LivenessFailedData
		registryFailed   registry.LivenessFailedData
		releaseFailed    release.LivenessFailedData
		tenantFailed     tenant.LivenessFailedData
		vcsFailed        vcs.LivenessFailedData
		libFailed        lib.LivenessFailedData
	)
	brokerFailed = lib.NewLivenessFailedData("boom")
	buildFailed = brokerFailed
	controllerFailed = buildFailed
	registryFailed = controllerFailed
	releaseFailed = registryFailed
	tenantFailed = releaseFailed
	vcsFailed = tenantFailed
	libFailed = vcsFailed
	assert.Equal("unhealthy", libFailed.Status)
	assert.Equal("boom", libFailed.Error)
}
