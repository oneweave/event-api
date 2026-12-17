package lib

const (
	// DefaultDataSchemaPrefix is the canonical URI prefix for OneWeave event payload schemas.
	DefaultDataSchemaPrefix = "uri://oneweave/schemas/events/"
)

// canonicalEventDataSchemas maps every canonical CloudEvent type defined in asyncapi.yaml
// to its deterministic dataschema URI (uri://oneweave/schemas/events/<event-type>).
var canonicalEventDataSchemas = map[string]string{
	// Release events
	"artifact.release.requested.v1":  DefaultDataSchemaPrefix + "artifact.release.requested.v1",
	"artifact.release.validated.v1":  DefaultDataSchemaPrefix + "artifact.release.validated.v1",
	"artifact.release.rejected.v1":   DefaultDataSchemaPrefix + "artifact.release.rejected.v1",
	"artifact.release.published.v1":  DefaultDataSchemaPrefix + "artifact.release.published.v1",
	"artifact.release.deprecated.v1": DefaultDataSchemaPrefix + "artifact.release.deprecated.v1",
	"artifact.release.retired.v1":    DefaultDataSchemaPrefix + "artifact.release.retired.v1",

	// Build events
	"artifact.build.requested.v1": DefaultDataSchemaPrefix + "artifact.build.requested.v1",
	"artifact.build.started.v1":   DefaultDataSchemaPrefix + "artifact.build.started.v1",
	"artifact.build.succeeded.v1": DefaultDataSchemaPrefix + "artifact.build.succeeded.v1",
	"artifact.build.failed.v1":    DefaultDataSchemaPrefix + "artifact.build.failed.v1",

	// Broker events
	"broker.update.requested.v1": DefaultDataSchemaPrefix + "broker.update.requested.v1",
	"broker.update.succeeded.v1": DefaultDataSchemaPrefix + "broker.update.succeeded.v1",
	"broker.update.failed.v1":    DefaultDataSchemaPrefix + "broker.update.failed.v1",
	"broker.update.rejected.v1":  DefaultDataSchemaPrefix + "broker.update.rejected.v1",

	// Controller events
	"controller.update.requested.v1": DefaultDataSchemaPrefix + "controller.update.requested.v1",
	"controller.update.succeeded.v1": DefaultDataSchemaPrefix + "controller.update.succeeded.v1",
	"controller.update.failed.v1":    DefaultDataSchemaPrefix + "controller.update.failed.v1",
	"controller.update.rejected.v1":  DefaultDataSchemaPrefix + "controller.update.rejected.v1",

	// Tenant events
	"tenant.registered.v1": DefaultDataSchemaPrefix + "tenant.registered.v1",
	"tenant.updated.v1":    DefaultDataSchemaPrefix + "tenant.updated.v1",

	// Registry events
	"registry.service.available.v1":   DefaultDataSchemaPrefix + "registry.service.available.v1",
	"registry.service.updated.v1":     DefaultDataSchemaPrefix + "registry.service.updated.v1",
	"registry.service.unavailable.v1": DefaultDataSchemaPrefix + "registry.service.unavailable.v1",

	// Liveness events
	"artifact.builder.liveness.requested":   DefaultDataSchemaPrefix + "artifact.builder.liveness.requested",
	"artifact.builder.liveness.passed":      DefaultDataSchemaPrefix + "artifact.builder.liveness.passed",
	"artifact.builder.liveness.failed":      DefaultDataSchemaPrefix + "artifact.builder.liveness.failed",
	"artifact.registry.liveness.requested":  DefaultDataSchemaPrefix + "artifact.registry.liveness.requested",
	"artifact.registry.liveness.passed":     DefaultDataSchemaPrefix + "artifact.registry.liveness.passed",
	"artifact.registry.liveness.failed":     DefaultDataSchemaPrefix + "artifact.registry.liveness.failed",
	"service.broker.liveness.requested":     DefaultDataSchemaPrefix + "service.broker.liveness.requested",
	"service.broker.liveness.passed":        DefaultDataSchemaPrefix + "service.broker.liveness.passed",
	"service.broker.liveness.failed":        DefaultDataSchemaPrefix + "service.broker.liveness.failed",
	"service.controller.liveness.requested": DefaultDataSchemaPrefix + "service.controller.liveness.requested",
	"service.controller.liveness.passed":    DefaultDataSchemaPrefix + "service.controller.liveness.passed",
	"service.controller.liveness.failed":    DefaultDataSchemaPrefix + "service.controller.liveness.failed",
	"service.registry.liveness.requested":   DefaultDataSchemaPrefix + "service.registry.liveness.requested",
	"service.registry.liveness.passed":      DefaultDataSchemaPrefix + "service.registry.liveness.passed",
	"service.registry.liveness.failed":      DefaultDataSchemaPrefix + "service.registry.liveness.failed",
	"tenant.management.liveness.requested":  DefaultDataSchemaPrefix + "tenant.management.liveness.requested",
	"tenant.management.liveness.passed":     DefaultDataSchemaPrefix + "tenant.management.liveness.passed",
	"tenant.management.liveness.failed":     DefaultDataSchemaPrefix + "tenant.management.liveness.failed",
}

// DefaultDataSchema returns the canonical dataschema URI for a known OneWeave event type.
func DefaultDataSchema(eventType string) (string, bool) {
	schema, ok := canonicalEventDataSchemas[eventType]
	return schema, ok
}
