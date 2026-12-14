package broker_test

import (
	"encoding/json"
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/broker"
	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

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
	subjectID, err := eventid.New(broker.Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "https://oneweave.io/service-broker"
	env.Subject = subjectID
	env.Dataschema = "https://oneweave.io/schemas/broker.update.v1"
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func newValidBaseData(t *testing.T) broker.BrokerUpdateBaseData {
	t.Helper()
	brokerID, err := eventid.New(broker.Prefix)
	require.NoError(t, err)
	serviceID, err := eventid.New("svc")
	require.NoError(t, err)

	data := broker.NewBrokerUpdateBaseData()
	data.BrokerID = brokerID
	data.ServiceID = serviceID
	data.ServiceVersionHash = validSHA256
	return data
}

func TestBrokerEvents_ConstructorsAndValidation(t *testing.T) {
	a := assert.New(t)

	brokerID, err := eventid.New(broker.Prefix)
	require.NoError(t, err)
	serviceID, err := eventid.New("svc")
	require.NoError(t, err)
	requestID, err := eventid.New("req")
	require.NoError(t, err)

	t.Run("BrokerUpdateRequestedCloudEvent valid and invalid", func(t *testing.T) {
		ev := broker.NewBrokerUpdateRequestedCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = brokerID
		ev.Dataschema = "https://oneweave.io/schemas/broker.update.requested.v1"
		ev.Data.BrokerID = brokerID
		ev.Data.ServiceID = serviceID
		ev.Data.ServiceVersionHash = validSHA256
		ev.Data.Manifest = validManifest()

		a.NoError(lib.ValidateStruct(&ev))

		ev.Data.ServiceVersionHash = "not-a-sha256"
		a.Error(lib.ValidateStruct(&ev))
	})

	t.Run("BrokerUpdateSucceededCloudEvent valid", func(t *testing.T) {
		ev := broker.NewBrokerUpdateSucceededCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = brokerID
		ev.Dataschema = "https://oneweave.io/schemas/broker.update.succeeded.v1"
		ev.Data.BrokerID = brokerID
		ev.Data.ServiceID = serviceID
		ev.Data.ServiceVersionHash = validSHA256

		// Optional manifest defaults to nil and passes validation.
		a.NoError(lib.ValidateStruct(&ev))

		m := validManifest()
		ev.Data.Manifest = &m
		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("BrokerUpdateFailedCloudEvent valid and missing failureCode", func(t *testing.T) {
		ev := broker.NewBrokerUpdateFailedCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = brokerID
		ev.Dataschema = "https://oneweave.io/schemas/broker.update.failed.v1"
		ev.Data.BrokerID = brokerID
		ev.Data.ServiceID = serviceID
		ev.Data.ServiceVersionHash = validSHA256
		ev.Data.FailureCode = "DEPLOY_ERR"

		a.NoError(lib.ValidateStruct(&ev))

		ev.Data.FailureCode = ""
		a.Error(lib.ValidateStruct(&ev))
	})

	t.Run("BrokerUpdateRejectedCloudEvent valid JSON roundtrip", func(t *testing.T) {
		ev := broker.NewBrokerUpdateRejectedCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = brokerID
		ev.Dataschema = "https://oneweave.io/schemas/broker.update.rejected.v1"
		ev.Data.RequestID = requestID
		reason := "invalid manifest"
		ev.Data.RejectionReason = &reason
		ev.Data.Payload.BrokerID = brokerID
		ev.Data.Payload.ServiceID = serviceID
		ev.Data.Payload.ServiceVersionHash = validSHA256

		a.NoError(lib.ValidateStruct(&ev))

		raw, err := json.Marshal(ev)
		require.NoError(t, err)
		var decoded broker.BrokerUpdateRejectedCloudEvent
		require.NoError(t, json.Unmarshal(raw, &decoded))
		a.NoError(lib.ValidateStruct(&decoded))
	})

	t.Run("ServiceBroker liveness events", func(t *testing.T) {
		req := broker.NewServiceBrokerLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "service-broker"
		req.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.requested"
		a.NoError(lib.ValidateStruct(&req))

		passed := broker.NewServiceBrokerLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/service-broker"
		passed.Subject = "service-broker"
		passed.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.passed"
		a.NoError(lib.ValidateStruct(&passed))

		failed := broker.NewServiceBrokerLivenessFailedCloudEvent("timeout")
		failed.Source = "https://oneweave.io/service-broker"
		failed.Subject = "service-broker"
		failed.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.failed"
		a.NoError(lib.ValidateStruct(&failed))
	})
}

func TestBrokerUpdateSucceededCloudEvent(t *testing.T) {
	t.Run("constructor leaves optional Manifest nil", func(t *testing.T) {
		evt := broker.NewBrokerUpdateSucceededCloudEvent()
		assert.Equal(t, broker.BrokerUpdateSucceededV1Type, evt.Type)
		assert.Nil(t, evt.Data.Manifest)
	})

	t.Run("invalid with incomplete non-nil Manifest", func(t *testing.T) {
		evt := broker.NewBrokerUpdateSucceededCloudEvent()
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
			name: "requested event fails with invalid brokerId",
			buildEvt: func(t *testing.T) any {
				evt := broker.NewBrokerUpdateRequestedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.BrokerUpdateBaseData = newValidBaseData(t)
				evt.Data.BrokerID = "bad-id"
				evt.Data.Manifest = validManifest()
				return &evt
			},
			expectErr: true,
		},
		{
			name: "rejected event fails with invalid requestId",
			buildEvt: func(t *testing.T) any {
				evt := broker.NewBrokerUpdateRejectedCloudEvent()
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
				evt := broker.NewBrokerUpdateSucceededCloudEvent()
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
	t.Run("liveness passed rejects wrong status", func(t *testing.T) {
		evt := broker.NewServiceBrokerLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, broker.ServiceBrokerLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "unhealthy"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed rejects empty error", func(t *testing.T) {
		evt := broker.NewServiceBrokerLivenessFailedCloudEvent("broker unavailable")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, broker.ServiceBrokerLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
