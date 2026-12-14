package broker

import (
	"testing"

	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oneweave/event-api/lib"
)

const testSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "/oneweave/service-broker"
	env.Subject = subjectID
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func newValidBaseData(t *testing.T) BrokerUpdateBaseData {
	t.Helper()
	brokerID, err := eventid.New(Prefix)
	require.NoError(t, err)
	serviceID, err := eventid.New("svc")
	require.NoError(t, err)

	data := NewBrokerUpdateBaseData()
	data.BrokerID = brokerID
	data.ServiceID = serviceID
	data.ServiceVersionHash = testSHA256
	return data
}

func newValidManifest() lib.PluginManifest {
	m := lib.NewPluginManifest()
	m.Metadata.Namespace = "core"
	m.Metadata.Name = "broker-test"
	m.Metadata.Version = "1.0.0"
	m.Spec.ImagePullTarget.Name = "broker-test"
	m.Spec.ImagePullTarget.BaseURL = "registry.example.com/"
	m.Spec.ImagePullTarget.Namespace = "oneweave/"
	m.Spec.ImagePullTarget.Tags = []string{"1.0.0"}
	m.Spec.Observability.Logs = "json"
	return m
}

func TestBrokerUpdateSucceededCloudEvent(t *testing.T) {
	t.Run("constructor leaves optional Manifest nil", func(t *testing.T) {
		evt := NewBrokerUpdateSucceededCloudEvent()
		assert.Equal(t, BrokerUpdateSucceededV1Type, evt.Type)
		assert.Nil(t, evt.Data.Manifest)
	})

	t.Run("valid without Manifest", func(t *testing.T) {
		evt := NewBrokerUpdateSucceededCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		evt.Data.BrokerUpdateBaseData = newValidBaseData(t)

		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("valid with valid Manifest", func(t *testing.T) {
		evt := NewBrokerUpdateSucceededCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
		m := newValidManifest()
		evt.Data.Manifest = &m

		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("invalid with incomplete non-nil Manifest", func(t *testing.T) {
		evt := NewBrokerUpdateSucceededCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
		invalidManifest := lib.NewPluginManifest()
		evt.Data.Manifest = &invalidManifest

		assert.Error(t, lib.ValidateStruct(&evt))
	})
}

func TestBrokerUpdateValidation(t *testing.T) {
	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "valid requested event",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: false,
		},
		{
			name: "requested event fails with invalid sha256",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
				evt.Data.ServiceVersionHash = "not-a-sha256"
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: true,
		},
		{
			name: "requested event fails with invalid brokerId",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
				evt.Data.BrokerID = "bad-id"
				evt.Data.Manifest = newValidManifest()
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid failed event",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
				evt.Data.FailureCode = "ERR_SYNC"
				return &evt
			},
			expectErr: false,
		},
		{
			name: "failed event fails without failureCode",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateFailedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "valid rejected event",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				reqID, err := eventid.New("req")
				require.NoError(t, err)
				evt.Data.RequestID = reqID
				evt.Data.Payload = newValidBaseData(t)
				return &evt
			},
			expectErr: false,
		},
		{
			name: "rejected event fails with invalid requestId",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateRejectedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.RequestID = "invalid"
				evt.Data.Payload = newValidBaseData(t)
				return &evt
			},
			expectErr: true,
		},
		{
			name: "wrong event type rejected",
			buildEvt: func(t *testing.T) any {
				evt := NewBrokerUpdateSucceededCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "broker.update.wrong.v1"
				evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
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

func TestServiceBrokerLivenessEvents(t *testing.T) {
	t.Run("liveness requested valid", func(t *testing.T) {
		evt := NewServiceBrokerLivenessRequestedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ServiceBrokerLivenessRequestedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness passed valid and rejects wrong status", func(t *testing.T) {
		evt := NewServiceBrokerLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ServiceBrokerLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "unhealthy"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed valid and rejects empty error", func(t *testing.T) {
		evt := NewServiceBrokerLivenessFailedCloudEvent("broker unavailable")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, ServiceBrokerLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
