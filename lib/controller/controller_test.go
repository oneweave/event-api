package controller

import (
	"testing"

	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oneweave/event-api/lib"
)

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "/oneweave/service-controller"
	env.Subject = subjectID
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func newValidManifest() lib.PluginManifest {
	m := lib.NewPluginManifest()
	m.Metadata.Namespace = "core"
	m.Metadata.Name = "controller-test"
	m.Metadata.Version = "1.0.0"
	m.Spec.ImagePullTarget.Name = "controller-test"
	m.Spec.ImagePullTarget.BaseURL = "registry.example.com/"
	m.Spec.ImagePullTarget.Namespace = "oneweave/"
	m.Spec.ImagePullTarget.Tags = []string{"1.0.0"}
	m.Spec.Observability.Logs = "json"
	return m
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
			evt := NewControllerUpdateSucceededCloudEvent()
			evt.Envelope = newValidEnvelope(t)
			evt.Data.Tags = []string{"v1"}
			evt.Data.MainUri = tt.mainURI
			evt.Data.Uris = tt.uris
			evt.Data.Manifest = newValidManifest()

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
			name: "valid requested event",
			buildEvt: func(t *testing.T) any {
				evt := NewControllerUpdateRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "valid failed event",
			buildEvt: func(t *testing.T) any {
				evt := NewControllerUpdateFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				ctlID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.ControllerUpdateID = ctlID
				evt.Data.FailureCode = "ROLLOUT_FAILED"
				return &evt
			},
			expectErr: false,
		},
		{
			name: "failed event rejects invalid controllerUpdateId",
			buildEvt: func(t *testing.T) any {
				evt := NewControllerUpdateFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.ControllerUpdateID = "invalid"
				evt.Data.FailureCode = "ROLLOUT_FAILED"
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid rejected event",
			buildEvt: func(t *testing.T) any {
				evt := NewControllerUpdateRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				ctlID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.ControllerUpdateID = ctlID
				return &evt
			},
			expectErr: false,
		},
		{
			name: "rejected event fails without controllerUpdateId",
			buildEvt: func(t *testing.T) any {
				evt := NewControllerUpdateRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "wrong event type rejected",
			buildEvt: func(t *testing.T) any {
				evt := NewControllerUpdateRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "controller.update.wrong.v1"
				ctlID, err := eventid.New(Prefix)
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
	t.Run("liveness requested valid", func(t *testing.T) {
		evt := NewServiceControllerLivenessRequestedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ServiceControllerLivenessRequestedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness passed valid and rejects wrong status", func(t *testing.T) {
		evt := NewServiceControllerLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ServiceControllerLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "down"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed valid and rejects empty error", func(t *testing.T) {
		evt := NewServiceControllerLivenessFailedCloudEvent("cluster unreachable")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ServiceControllerLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
