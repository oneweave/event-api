package infra_test

import (
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/infra"
	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testEnvelope(t *testing.T, eventType string) lib.Envelope {
	t.Helper()
	env := lib.NewEnvelope()
	env.Source = "oneweave://europe-west3.infra-management"
	env.Subject = "tnt_01j9x000000000000000000000"
	schema, ok := lib.DefaultDataSchema(eventType)
	require.True(t, ok, "expected canonical dataschema for %s", eventType)
	env.Dataschema = schema
	env.TenantID = "tnt_01j9x000000000000000000000"
	corrID, err := eventid.New("evt")
	require.NoError(t, err)
	env.CorrelationID = corrID
	return env
}

func TestInfraEvents_ConstructorsAndValidation(t *testing.T) {
	updateID, err := eventid.New(infra.Prefix)
	require.NoError(t, err)
	reason := "secret.created"
	stackName := "infra-tnt-01j9x000000000000000000000"
	failureMsg := "pulumi lock timeout"

	t.Run("InfraUpdateRequestedCloudEvent valid with pubsub operations", func(t *testing.T) {
		ev := infra.NewInfraUpdateRequestedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraUpdateRequestedV1Type)
		ev.Data.UpdateID = &updateID
		ev.Data.Reason = &reason
		ev.Data.PubsubTopics = []infra.InfraPubSubTopicOperation{
			{
				Name:   "orders-events",
				Action: infra.InfraPubSubTopicActionUpsert,
			},
		}
		ev.Data.PubsubIamBindings = []infra.InfraPubSubIamBindingOperation{
			{
				TopicName: "orders-events",
				Role:      infra.InfraPubSubIamRolePublisher,
				Member:    "serviceAccount:orders@example.iam.gserviceaccount.com",
				Action:    infra.InfraPubSubIamActionGrant,
			},
		}

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraUpdateRequestedV1Type, ev.Type)
	})

	t.Run("InfraUpdateRequestedCloudEvent requires tenantid on envelope", func(t *testing.T) {
		ev := infra.NewInfraUpdateRequestedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraUpdateRequestedV1Type)
		ev.TenantID = ""

		err := lib.ValidateStruct(&ev)
		require.Error(t, err)
	})

	t.Run("InfraUpdateRequestedCloudEvent rejects invalid pubsub action and role", func(t *testing.T) {
		ev := infra.NewInfraUpdateRequestedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraUpdateRequestedV1Type)
		ev.Data.PubsubTopics = []infra.InfraPubSubTopicOperation{
			{
				Name:   "orders-events",
				Action: infra.InfraPubSubTopicAction("invalid"),
			},
		}
		require.Error(t, lib.ValidateStruct(&ev))

		ev.Data.PubsubTopics = nil
		ev.Data.PubsubIamBindings = []infra.InfraPubSubIamBindingOperation{
			{
				TopicName: "orders-events",
				Role:      infra.InfraPubSubIamRole("admin"),
				Member:    "serviceAccount:orders@example.iam.gserviceaccount.com",
				Action:    infra.InfraPubSubIamActionGrant,
			},
		}
		require.Error(t, lib.ValidateStruct(&ev))
	})

	t.Run("InfraUpdateStartedCloudEvent valid", func(t *testing.T) {
		ev := infra.NewInfraUpdateStartedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraUpdateStartedV1Type)
		ev.Data.UpdateID = updateID
		ev.Data.StackName = stackName

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraUpdateStartedV1Type, ev.Type)
	})

	t.Run("InfraUpdateSucceededCloudEvent valid", func(t *testing.T) {
		ev := infra.NewInfraUpdateSucceededCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraUpdateSucceededV1Type)
		ev.Data.UpdateID = updateID
		ev.Data.StackName = stackName
		ev.Data.ManagedTopics = []string{"oneweave-tnt-orders-events"}
		ev.Data.ManagedSecrets = []string{"t12345678-api-key"}

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraUpdateSucceededV1Type, ev.Type)
	})

	t.Run("InfraUpdateFailedCloudEvent valid", func(t *testing.T) {
		ev := infra.NewInfraUpdateFailedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraUpdateFailedV1Type)
		ev.Data.UpdateID = updateID
		ev.Data.StackName = &stackName
		ev.Data.FailureCode = "RECONCILE_FAILED"
		ev.Data.FailureMessage = &failureMsg

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraUpdateFailedV1Type, ev.Type)
	})

	removalID, err := eventid.New(infra.Prefix)
	require.NoError(t, err)
	removalReason := "tenant.deleted"

	t.Run("InfraRemovalRequestedCloudEvent valid", func(t *testing.T) {
		ev := infra.NewInfraRemovalRequestedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraRemovalRequestedV1Type)
		ev.Data.RemovalID = &removalID
		ev.Data.Reason = &removalReason

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraRemovalRequestedV1Type, ev.Type)
	})

	t.Run("InfraRemovalRequestedCloudEvent requires tenantid on envelope", func(t *testing.T) {
		ev := infra.NewInfraRemovalRequestedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraRemovalRequestedV1Type)
		ev.TenantID = ""

		require.Error(t, lib.ValidateStruct(&ev))
	})

	t.Run("InfraRemovalStartedCloudEvent valid", func(t *testing.T) {
		ev := infra.NewInfraRemovalStartedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraRemovalStartedV1Type)
		ev.Data.RemovalID = removalID
		ev.Data.StackName = stackName

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraRemovalStartedV1Type, ev.Type)
	})

	t.Run("InfraRemovalSucceededCloudEvent valid", func(t *testing.T) {
		ev := infra.NewInfraRemovalSucceededCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraRemovalSucceededV1Type)
		ev.Data.RemovalID = removalID
		ev.Data.StackName = stackName
		ev.Data.RemovedTopics = []string{"oneweave-tnt-orders-events"}
		ev.Data.RemovedSecrets = []string{"t12345678-api-key"}

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraRemovalSucceededV1Type, ev.Type)
	})

	t.Run("InfraRemovalFailedCloudEvent valid", func(t *testing.T) {
		ev := infra.NewInfraRemovalFailedCloudEvent()
		ev.Envelope = testEnvelope(t, infra.InfraRemovalFailedV1Type)
		ev.Data.RemovalID = removalID
		ev.Data.StackName = &stackName
		ev.Data.FailureCode = "DESTROY_FAILED"
		ev.Data.FailureMessage = &failureMsg

		require.NoError(t, lib.ValidateStruct(&ev))
		assert.Equal(t, infra.InfraRemovalFailedV1Type, ev.Type)
	})

	t.Run("InfraManagement liveness events", func(t *testing.T) {
		reqEv := infra.NewInfraManagementLivenessRequestedCloudEvent()
		reqEv.Envelope = testEnvelope(t, infra.InfraManagementLivenessRequestedType)
		require.NoError(t, lib.ValidateStruct(&reqEv))

		passEv := infra.NewInfraManagementLivenessPassedCloudEvent()
		passEv.Envelope = testEnvelope(t, infra.InfraManagementLivenessPassedType)
		require.NoError(t, lib.ValidateStruct(&passEv))

		failEv := infra.NewInfraManagementLivenessFailedCloudEvent("probe failed")
		failEv.Envelope = testEnvelope(t, infra.InfraManagementLivenessFailedType)
		require.NoError(t, lib.ValidateStruct(&failEv))
		assert.Equal(t, "probe failed", failEv.Data.Error)
	})

	t.Run("helper constructors", func(t *testing.T) {
		_ = infra.NewInfraPubSubTopicOperation()
		_ = infra.NewInfraPubSubIamBindingOperation()
		_ = infra.NewLivenessRequestedData()
		_ = infra.NewLivenessPassedData()
		_ = infra.NewLivenessFailedData("err")
	})
}
