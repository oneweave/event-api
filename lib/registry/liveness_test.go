package registry_test

import (
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/registry"
	"github.com/stretchr/testify/assert"
)

func TestServiceRegistryLivenessEvents(t *testing.T) {
	a := assert.New(t)

	t.Run("requested", func(t *testing.T) {
		ev := registry.NewServiceRegistryLivenessRequestedCloudEvent()
		ev.Source = "https://oneweave.io/monitor"
		ev.Subject = "service-registry"
		ev.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.requested"
		a.Equal(registry.ServiceRegistryLivenessRequestedType, ev.Type)
		a.NoError(lib.ValidateStruct(&ev))

		ev.Type = "service.registry.liveness.unknown"
		a.Error(lib.ValidateStruct(&ev))
	})

	t.Run("passed", func(t *testing.T) {
		ev := registry.NewServiceRegistryLivenessPassedCloudEvent()
		ev.Source = "https://oneweave.io/service-registry"
		ev.Subject = "service-registry"
		ev.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.passed"
		a.Equal(registry.ServiceRegistryLivenessPassedType, ev.Type)
		a.Equal("healthy", ev.Data.Status)
		a.NoError(lib.ValidateStruct(&ev))

		ev.Data.Status = "degraded"
		a.Error(lib.ValidateStruct(&ev))
	})

	t.Run("failed", func(t *testing.T) {
		ev := registry.NewServiceRegistryLivenessFailedCloudEvent("db unreachable")
		ev.Source = "https://oneweave.io/service-registry"
		ev.Subject = "service-registry"
		ev.Dataschema = "https://oneweave.io/schemas/service.registry.liveness.failed"
		a.Equal(registry.ServiceRegistryLivenessFailedType, ev.Type)
		a.Equal("unhealthy", ev.Data.Status)
		a.Equal("db unreachable", ev.Data.Error)
		a.NoError(lib.ValidateStruct(&ev))

		ev.Data.Error = ""
		a.Error(lib.ValidateStruct(&ev))

		ev.Data.Error = "db unreachable"
		ev.Data.Status = "healthy"
		a.Error(lib.ValidateStruct(&ev))
	})
}
