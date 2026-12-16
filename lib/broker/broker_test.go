package broker_test

import (
	"encoding/json"
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/broker"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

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

func TestBrokerEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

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
		ev.TenantID = "tnt_test"
		ev.Data.BrokerID = brokerID
		ev.Data.ServiceID = serviceID
		ev.Data.ServiceVersionHash = validSHA256
		ev.Data.Manifest = validManifest()

		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.ServiceVersionHash = "not-a-sha256"
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("BrokerUpdateSucceededCloudEvent valid", func(t *testing.T) {
		ev := broker.NewBrokerUpdateSucceededCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = brokerID
		ev.Dataschema = "https://oneweave.io/schemas/broker.update.succeeded.v1"
		ev.TenantID = "tnt_test"
		ev.Data.BrokerID = brokerID
		ev.Data.ServiceID = serviceID
		ev.Data.ServiceVersionHash = validSHA256

		// Optional manifest defaults to nil and passes validation.
		assert.NoError(lib.ValidateStruct(&ev))

		m := validManifest()
		ev.Data.Manifest = &m
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("BrokerUpdateFailedCloudEvent valid and missing failureCode", func(t *testing.T) {
		ev := broker.NewBrokerUpdateFailedCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = brokerID
		ev.Dataschema = "https://oneweave.io/schemas/broker.update.failed.v1"
		ev.TenantID = "tnt_test"
		ev.Data.BrokerID = brokerID
		ev.Data.ServiceID = serviceID
		ev.Data.ServiceVersionHash = validSHA256
		ev.Data.FailureCode = "DEPLOY_ERR"

		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.FailureCode = ""
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("BrokerUpdateRejectedCloudEvent valid JSON roundtrip", func(t *testing.T) {
		ev := broker.NewBrokerUpdateRejectedCloudEvent()
		ev.Source = "https://oneweave.io/service-broker"
		ev.Subject = brokerID
		ev.Dataschema = "https://oneweave.io/schemas/broker.update.rejected.v1"
		ev.TenantID = "tnt_test"
		ev.Data.RequestID = requestID
		reason := "invalid manifest"
		ev.Data.RejectionReason = &reason
		ev.Data.Payload.BrokerID = brokerID
		ev.Data.Payload.ServiceID = serviceID
		ev.Data.Payload.ServiceVersionHash = validSHA256

		assert.NoError(lib.ValidateStruct(&ev))

		raw, err := json.Marshal(ev)
		require.NoError(t, err)
		var decoded broker.BrokerUpdateRejectedCloudEvent
		require.NoError(t, json.Unmarshal(raw, &decoded))
		assert.NoError(lib.ValidateStruct(&decoded))
	})

	t.Run("ServiceBroker liveness events", func(t *testing.T) {
		req := broker.NewServiceBrokerLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "service-broker"
		req.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.requested"
		req.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&req))

		passed := broker.NewServiceBrokerLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/service-broker"
		passed.Subject = "service-broker"
		passed.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.passed"
		passed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&passed))

		failed := broker.NewServiceBrokerLivenessFailedCloudEvent("timeout")
		failed.Source = "https://oneweave.io/service-broker"
		failed.Subject = "service-broker"
		failed.Dataschema = "https://oneweave.io/schemas/service.broker.liveness.failed"
		failed.TenantID = "tnt_test"
		assert.NoError(lib.ValidateStruct(&failed))
	})
}
