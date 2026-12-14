package controller_test

import (
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/controller"
	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validManifest() lib.PluginManifest {
	m := lib.NewPluginManifest()
	m.Metadata.Namespace = "core"
	m.Metadata.Name = "example"
	m.Metadata.Version = "1.0.0"
	m.Spec.ImagePullTarget.Name = "example-image"
	m.Spec.ImagePullTarget.BaseURL = "gcr.io/"
	m.Spec.ImagePullTarget.Namespace = "oneweave/"
	m.Spec.ImagePullTarget.Tags = []string{"v1.0.0"}
	m.Spec.Observability.CorrelationIdHeader = "X-Correlation-ID"
	return m
}

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(controller.Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "https://oneweave.io/service-controller"
	env.Subject = subjectID
	env.Dataschema = "https://oneweave.io/schemas/controller.update.v1"
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func TestControllerEvents_ConstructorsAndValidation(t *testing.T) {
	a := assert.New(t)

	ctlID, err := eventid.New(controller.Prefix)
	require.NoError(t, err)

	t.Run("ControllerUpdateRequestedCloudEvent", func(t *testing.T) {
		ev := controller.NewControllerUpdateRequestedCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.requested.v1"
		ev.Data.Manifest = validManifest()

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ControllerUpdateSucceededCloudEvent initializes nested Data defaults", func(t *testing.T) {
		ev := controller.NewControllerUpdateSucceededCloudEvent()
		a.Equal("oneweave/v1alpha", ev.Data.Manifest.APIVersion, "Data.Manifest must be initialized via NewPluginManifest")
		a.NotNil(ev.Data.Tags)
		a.NotNil(ev.Data.Uris)

		ev.Source = "https://oneweave.io/service-controller"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.succeeded.v1"
		ev.Data.Tags = []string{"v1"}
		ev.Data.MainUri = "https://example.oneweave.io"
		ev.Data.Uris = []string{"https://example.oneweave.io"}
		ev.Data.Manifest = validManifest()

		a.NoError(lib.ValidateStruct(&ev))

		ev.Data.MainUri = "ftp://invalid-scheme.example.com"
		a.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ControllerUpdateFailedCloudEvent", func(t *testing.T) {
		ev := controller.NewControllerUpdateFailedCloudEvent()
		ev.Source = "https://oneweave.io/service-controller"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.failed.v1"
		ev.Data.ControllerUpdateID = ctlID
		ev.Data.FailureCode = "ROLLOUT_FAILED"

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ControllerUpdateRejectedCloudEvent initializes Data via helper", func(t *testing.T) {
		ev := controller.NewControllerUpdateRejectedCloudEvent()
		ev.Source = "https://oneweave.io/service-controller"
		ev.Subject = ctlID
		ev.Dataschema = "https://oneweave.io/schemas/controller.update.rejected.v1"
		ev.Data.ControllerUpdateID = ctlID

		a.NoError(lib.ValidateStruct(&ev))

		ev.Data.ControllerUpdateID = "invalid"
		a.Error(lib.ValidateStruct(&ev))
	})

	t.Run("ServiceController liveness events", func(t *testing.T) {
		req := controller.NewServiceControllerLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "service-controller"
		req.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.requested"
		a.NoError(lib.ValidateStruct(&req))

		passed := controller.NewServiceControllerLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/service-controller"
		passed.Subject = "service-controller"
		passed.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.passed"
		a.NoError(lib.ValidateStruct(&passed))

		failed := controller.NewServiceControllerLivenessFailedCloudEvent("unhealthy")
		failed.Source = "https://oneweave.io/service-controller"
		failed.Subject = "service-controller"
		failed.Dataschema = "https://oneweave.io/schemas/service.controller.liveness.failed"
		a.NoError(lib.ValidateStruct(&failed))
	})
}

func TestControllerUpdateSucceededURLValidation(t *testing.T) {
	tests := []struct {
		name      string
		mainURI   string
		uris      []string
		expectErr bool
	}{
		{
			name:      "valid https mainUri and http/https uris",
			mainURI:   "https://example.com",
			uris:      []string{"https://example.com/v1", "http://internal.example.com:8080"},
			expectErr: false,
		},
		{
			name:      "valid http mainUri",
			mainURI:   "http://localhost:8080/health",
			uris:      []string{"http://localhost:8080"},
			expectErr: false,
		},
		{
			name:      "rejects httpfoo scheme on mainUri",
			mainURI:   "httpfoo://example.com",
			uris:      []string{"https://example.com"},
			expectErr: true,
		},
		{
			name:      "rejects httpfoo scheme on uris element",
			mainURI:   "https://example.com",
			uris:      []string{"https://example.com", "httpfoo://example.com"},
			expectErr: true,
		},
		{
			name:      "rejects ftp scheme on mainUri",
			mainURI:   "ftp://example.com",
			uris:      []string{"https://example.com"},
			expectErr: true,
		},
		{
			name:      "rejects non-url string",
			mainURI:   "not-a-url",
			uris:      []string{"https://example.com"},
			expectErr: true,
		},
		{
			name:      "rejects empty mainUri",
			mainURI:   "",
			uris:      []string{"https://example.com"},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evt := controller.NewControllerUpdateSucceededCloudEvent()
			evt.Envelope = newValidEnvelope(t)
			evt.Data.Tags = []string{"v1"}
			evt.Data.MainUri = tt.mainURI
			evt.Data.Uris = tt.uris
			evt.Data.Manifest = validManifest()

			err := lib.ValidateStruct(&evt)
			if tt.expectErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestControllerUpdateEventsValidation(t *testing.T) {
	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "failed event rejects invalid controllerUpdateId",
			buildEvt: func(t *testing.T) any {
				evt := controller.NewControllerUpdateFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ControllerUpdateID = "invalid"
				evt.Data.FailureCode = "ROLLOUT_FAILED"
				return &evt
			},
			expectErr: true,
		},
		{
			name: "rejected event fails without controllerUpdateId",
			buildEvt: func(t *testing.T) any {
				evt := controller.NewControllerUpdateRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "wrong event type rejected",
			buildEvt: func(t *testing.T) any {
				evt := controller.NewControllerUpdateRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "controller.update.wrong.v1"
				ctlID, err := eventid.New(controller.Prefix)
				require.NoError(t, err)
				evt.Data.ControllerUpdateID = ctlID
				return &evt
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := lib.ValidateStruct(tt.buildEvt(t))
			if tt.expectErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestServiceControllerLivenessEvents(t *testing.T) {
	t.Run("liveness passed rejects wrong status", func(t *testing.T) {
		evt := controller.NewServiceControllerLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, controller.ServiceControllerLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "down"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed rejects empty error", func(t *testing.T) {
		evt := controller.NewServiceControllerLivenessFailedCloudEvent("cluster unreachable")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, controller.ServiceControllerLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
