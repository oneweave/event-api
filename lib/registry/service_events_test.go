package registry_test

import (
	"testing"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/registry"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistryServiceEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

	validData := registry.RegistryServiceEventData{
		ServiceID:   "auth-service",
		ServiceName: "auth-service",
		State:       "active",
	}

	t.Run("available", func(t *testing.T) {
		ev := registry.NewRegistryServiceAvailableCloudEvent()
		ev.Source = "oneweave://europe-west3.service-registry"
		ev.Subject = "auth-service"
		ev.Dataschema = "uri://oneweave/schemas/events/registry.service.available.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = validData
		assert.Equal(registry.RegistryServiceAvailableV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("updated", func(t *testing.T) {
		ev := registry.NewRegistryServiceUpdatedCloudEvent()
		ev.Source = "oneweave://europe-west3.service-registry"
		ev.Subject = "auth-service"
		ev.Dataschema = "uri://oneweave/schemas/events/registry.service.updated.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = validData
		assert.Equal(registry.RegistryServiceUpdatedV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("unavailable", func(t *testing.T) {
		ev := registry.NewRegistryServiceUnavailableCloudEvent()
		ev.Source = "oneweave://europe-west3.service-registry"
		ev.Subject = "auth-service"
		ev.Dataschema = "uri://oneweave/schemas/events/registry.service.unavailable.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = registry.RegistryServiceEventData{
			ServiceID:   "auth-service",
			ServiceName: "auth-service",
			State:       "inactive",
		}
		assert.Equal(registry.RegistryServiceUnavailableV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ParseAndValidate rejects missing required fields", func(t *testing.T) {
		evtID, err := eventid.New("evt")
		require.NoError(t, err)

		makeCE := func(data any) cloudevents.Event {
			ce := cloudevents.NewEvent()
			ce.SetID(evtID)
			ce.SetSource("oneweave://europe-west3.service-registry")
			ce.SetSubject("auth-service")
			ce.SetTime(time.Now().UTC())
			ce.SetType(registry.RegistryServiceAvailableV1Type)
			ce.SetDataSchema("uri://oneweave/schemas/events/registry.service.available.v1")
			ce.SetExtension("tenantid", "tnt_01g8z000000000000000000001")
			ce.SetExtension("correlationid", evtID)
			ce.SetExtension("causationid", evtID)
			require.NoError(t, ce.SetData(cloudevents.ApplicationJSON, data))
			return ce
		}

		got, err := lib.ParseAndValidate[registry.RegistryServiceEventData](makeCE(validData))
		require.NoError(t, err)
		assert.Equal(validData, got)

		_, err = lib.ParseAndValidate[registry.RegistryServiceEventData](makeCE(registry.RegistryServiceEventData{
			ServiceName: "auth-service",
			State:       "active",
		}))
		assert.Error(err, "missing serviceId should fail validation")

		_, err = lib.ParseAndValidate[registry.RegistryServiceEventData](makeCE(registry.RegistryServiceEventData{
			ServiceID: "auth-service",
			State:     "active",
		}))
		assert.Error(err, "missing serviceName should fail validation")

		_, err = lib.ParseAndValidate[registry.RegistryServiceEventData](makeCE(registry.RegistryServiceEventData{
			ServiceID:   "auth-service",
			ServiceName: "auth-service",
		}))
		assert.Error(err, "missing state should fail validation")
	})
}
