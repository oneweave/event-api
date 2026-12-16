package controller_test

import (
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/controller"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

func TestControllerEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

	ctlID, err := eventid.New(controller.Prefix)
	require.NoError(t, err)

	t.Run("ControllerUpdateRequestedCloudEvent", func(t *testing.T) {
		ev := controller.NewControllerUpdateRequestedCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.requested.v1"
		ev.TenantID = "tnt_test"
		ev.Data.Manifest = validManifest()

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ControllerUpdateSucceededCloudEvent initializes nested Data defaults", func(t *testing.T) {
		ev := controller.NewControllerUpdateSucceededCloudEvent()
		assert.Equal("oneweave/v1alpha", ev.Data.Manifest.APIVersion, "Data.Manifest must be initialized via NewPluginManifest")
		assert.NotNil(ev.Data.Tags)
		assert.NotNil(ev.Data.Uris)

		ev.Source = "https://oneweave.io/service-controller"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.succeeded.v1"
		ev.TenantID = "tnt_test"
		ev.Data.Tags = []string{"v1"}
		ev.Data.MainUri = "https://example.oneweave.io"
		ev.Data.Uris = []string{"https://example.oneweave.io"}
		ev.Data.Manifest = validManifest()

		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.MainUri = "ftp://invalid-scheme.example.com"
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ControllerUpdateFailedCloudEvent", func(t *testing.T) {
		ev := controller.NewControllerUpdateFailedCloudEvent()
		ev.Source = "https://oneweave.io/service-controller"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.failed.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ControllerUpdateID = ctlID
		ev.Data.FailureCode = "ROLLOUT_FAILED"

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ControllerUpdateRejectedCloudEvent initializes Data via helper", func(t *testing.T) {
		ev := controller.NewControllerUpdateRejectedCloudEvent()
		ev.Source = "https://oneweave.io/service-controller"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.rejected.v1"
		ev.TenantID = "tnt_test"
		ev.Data.ControllerUpdateID = ctlID

		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.ControllerUpdateID = "invalid"
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ServiceController liveness events", func(t *testing.T) {
		req := controller.NewServiceControllerLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "service-controller"
		req.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.requested"
		req.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&req))

		passed := controller.NewServiceControllerLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/service-controller"
		passed.Subject = "service-controller"
		passed.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.passed"
		passed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&passed))

		failed := controller.NewServiceControllerLivenessFailedCloudEvent("unhealthy")
		failed.Source = "https://oneweave.io/service-controller"
		failed.Subject = "service-controller"
		failed.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.failed"
		failed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&failed))
	})
}
