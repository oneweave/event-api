package registry

import (
	"testing"

	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oneweave/event-api/lib"
)

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New("reg")
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "/oneweave/service-registry"
	env.Subject = subjectID
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func TestServiceRegistryLivenessEvents(t *testing.T) {
	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "valid liveness requested",
			buildEvt: func(t *testing.T) any {
				evt := NewServiceRegistryLivenessRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				assert.Equal(t, ServiceRegistryLivenessRequestedType, evt.Type)
				return &evt
			},
			expectErr: false,
		},
		{
			name: "liveness requested rejects wrong type",
			buildEvt: func(t *testing.T) any {
				evt := NewServiceRegistryLivenessRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "service.registry.liveness.unknown"
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid liveness passed",
			buildEvt: func(t *testing.T) any {
				evt := NewServiceRegistryLivenessPassedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				assert.Equal(t, ServiceRegistryLivenessPassedType, evt.Type)
				assert.Equal(t, "healthy", evt.Data.Status)
				return &evt
			},
			expectErr: false,
		},
		{
			name: "liveness passed rejects non-healthy status",
			buildEvt: func(t *testing.T) any {
				evt := NewServiceRegistryLivenessPassedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.Status = "unhealthy"
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid liveness failed",
			buildEvt: func(t *testing.T) any {
				evt := NewServiceRegistryLivenessFailedCloudEvent("database timeout")
				evt.Envelope = newValidEnvelope(t)
				assert.Equal(t, ServiceRegistryLivenessFailedType, evt.Type)
				assert.Equal(t, "unhealthy", evt.Data.Status)
				assert.Equal(t, "database timeout", evt.Data.Error)
				return &evt
			},
			expectErr: false,
		},
		{
			name: "liveness failed rejects empty error",
			buildEvt: func(t *testing.T) any {
				evt := NewServiceRegistryLivenessFailedCloudEvent("")
				evt.Envelope = newValidEnvelope(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "liveness failed rejects wrong status",
			buildEvt: func(t *testing.T) any {
				evt := NewServiceRegistryLivenessFailedCloudEvent("database timeout")
				evt.Envelope = newValidEnvelope(t)
				evt.Data.Status = "healthy"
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
