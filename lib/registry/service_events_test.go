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

	oldVersion := "1.0.0"
	updatedData := registry.RegistryServiceUpdatedData{
		ServiceID:   "auth-service",
		ServiceName: "auth-service",
		Version: registry.RegistryServiceVersion{
			New: "1.1.0",
			Old: &oldVersion,
		},
	}

	retiredData := registry.RegistryServiceRetiredData{
		ServiceID:   "auth-service",
		ServiceName: "auth-service",
	}

	t.Run("updated with old and new version", func(t *testing.T) {
		ev := registry.NewRegistryServiceUpdatedCloudEvent()
		ev.Source = "oneweave://europe-west3.service-registry"
		ev.Subject = "auth-service"
		ev.Dataschema = "uri://oneweave/schemas/events/registry.service.updated.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = updatedData
		assert.Equal(registry.RegistryServiceUpdatedV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("updated without old version", func(t *testing.T) {
		ev := registry.NewRegistryServiceUpdatedCloudEvent()
		ev.Source = "oneweave://europe-west3.service-registry"
		ev.Subject = "auth-service"
		ev.Dataschema = "uri://oneweave/schemas/events/registry.service.updated.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = registry.RegistryServiceUpdatedData{
			ServiceID:   "auth-service",
			ServiceName: "auth-service",
			Version: registry.RegistryServiceVersion{
				New: "1.0.0",
			},
		}
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("retired", func(t *testing.T) {
		ev := registry.NewRegistryServiceRetiredCloudEvent()
		ev.Source = "oneweave://europe-west3.service-registry"
		ev.Subject = "auth-service"
		ev.Dataschema = "uri://oneweave/schemas/events/registry.service.retired.v1"
		ev.TenantID = "tnt_01g8z000000000000000000001"
		ev.Data = retiredData
		assert.Equal(registry.RegistryServiceRetiredV1Type, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("ParseAndValidate updated and retired payloads", func(t *testing.T) {
		evtID, err := eventid.New("evt")
		require.NoError(t, err)

		makeCE := func(eventType string, data any) cloudevents.Event {
			ce := cloudevents.NewEvent()
			ce.SetID(evtID)
			ce.SetSource("oneweave://europe-west3.service-registry")
			ce.SetSubject("auth-service")
			ce.SetTime(time.Now().UTC())
			ce.SetType(eventType)
			ce.SetDataSchema("uri://oneweave/schemas/events/" + eventType)
			ce.SetExtension("tenantid", "tnt_01g8z000000000000000000001")
			ce.SetExtension("correlationid", evtID)
			ce.SetExtension("causationid", evtID)
			require.NoError(t, ce.SetData(cloudevents.ApplicationJSON, data))
			return ce
		}

		gotUpdated, err := lib.ParseAndValidate[registry.RegistryServiceUpdatedData](
			makeCE(registry.RegistryServiceUpdatedV1Type, updatedData),
		)
		require.NoError(t, err)
		assert.Equal(updatedData, gotUpdated)

		gotRetired, err := lib.ParseAndValidate[registry.RegistryServiceRetiredData](
			makeCE(registry.RegistryServiceRetiredV1Type, retiredData),
		)
		require.NoError(t, err)
		assert.Equal(retiredData, gotRetired)

		// Missing required fields & invalid semver
		_, err = lib.ParseAndValidate[registry.RegistryServiceUpdatedData](
			makeCE(registry.RegistryServiceUpdatedV1Type, registry.RegistryServiceUpdatedData{
				ServiceName: "auth-service",
				Version:     registry.RegistryServiceVersion{New: "1.1.0"},
			}),
		)
		assert.Error(err, "missing serviceId should fail validation")

		_, err = lib.ParseAndValidate[registry.RegistryServiceUpdatedData](
			makeCE(registry.RegistryServiceUpdatedV1Type, registry.RegistryServiceUpdatedData{
				ServiceID: "auth-service",
				Version:   registry.RegistryServiceVersion{New: "1.1.0"},
			}),
		)
		assert.Error(err, "missing serviceName should fail validation")

		_, err = lib.ParseAndValidate[registry.RegistryServiceUpdatedData](
			makeCE(registry.RegistryServiceUpdatedV1Type, registry.RegistryServiceUpdatedData{
				ServiceID:   "auth-service",
				ServiceName: "auth-service",
				Version:     registry.RegistryServiceVersion{New: "not-a-semver"},
			}),
		)
		assert.Error(err, "invalid new semver should fail validation")

		badOld := "not-a-semver"
		_, err = lib.ParseAndValidate[registry.RegistryServiceUpdatedData](
			makeCE(registry.RegistryServiceUpdatedV1Type, registry.RegistryServiceUpdatedData{
				ServiceID:   "auth-service",
				ServiceName: "auth-service",
				Version:     registry.RegistryServiceVersion{New: "1.1.0", Old: &badOld},
			}),
		)
		assert.Error(err, "invalid old semver should fail validation")

		_, err = lib.ParseAndValidate[registry.RegistryServiceRetiredData](
			makeCE(registry.RegistryServiceRetiredV1Type, registry.RegistryServiceRetiredData{
				ServiceName: "auth-service",
			}),
		)
		assert.Error(err, "retired missing serviceId should fail validation")

		_, err = lib.ParseAndValidate[registry.RegistryServiceRetiredData](
			makeCE(registry.RegistryServiceRetiredV1Type, registry.RegistryServiceRetiredData{
				ServiceID: "auth-service",
			}),
		)
		assert.Error(err, "retired missing serviceName should fail validation")
	})
}
