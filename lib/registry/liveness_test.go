package registry_test

import (
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/registry"
	a "github.com/stretchr/testify/assert"
)

func TestServiceRegistryLivenessEvents(t *testing.T) {
	assert := a.New(t)

	t.Run("requested", func(t *testing.T) {
		ev := registry.NewServiceRegistryLivenessRequestedCloudEvent()
		ev.Source = "https://oneweave.io/monitor"
		ev.Subject = "service-registry"
		ev.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.requested"
		ev.TenantID = "tnt_test"
		assert.Equal(registry.ServiceRegistryLivenessRequestedType, ev.Type)
		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("passed", func(t *testing.T) {
		ev := registry.NewServiceRegistryLivenessPassedCloudEvent()
		ev.Source = "https://oneweave.io/service-registry"
		ev.Subject = "service-registry"
		ev.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.passed"
		ev.TenantID = "tnt_test"
		assert.Equal("healthy", ev.Data.Status)
		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.Status = "degraded"
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("failed", func(t *testing.T) {
		ev := registry.NewServiceRegistryLivenessFailedCloudEvent("db unreachable")
		ev.Source = "https://oneweave.io/service-registry"
		ev.Subject = "service-registry"
		ev.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.failed"
		ev.TenantID = "tnt_test"
		assert.Equal("unhealthy", ev.Data.Status)
		assert.Equal("db unreachable", ev.Data.Error)
		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.Error = ""
		assert.Error(lib.ValidateStruct(&ev))
	})
}
