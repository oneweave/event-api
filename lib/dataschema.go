package lib

const (
	// DefaultDataSchemaPrefix is the canonical URI prefix for OneWeave event payload schemas.
	DefaultDataSchemaPrefix = "uri://oneweave/schemas/events/"
)

// canonicalEventDataSchemas maps every canonical CloudEvent type defined in asyncapi.yaml
// to its deterministic dataschema URI (uri://oneweave/schemas/events/<event-type>).
var canonicalEventDataSchemas = map[string]string{
	// Release events
	"artifact.registered.v1":         DefaultDataSchemaPrefix + "artifact.registered.v1",
	"artifact.updated.v1":            DefaultDataSchemaPrefix + "artifact.updated.v1",
	"artifact.deleted.v1":            DefaultDataSchemaPrefix + "artifact.deleted.v1",
	"artifact.release.created.v1":    DefaultDataSchemaPrefix + "artifact.release.created.v1",
	"artifact.release.updated.v1":    DefaultDataSchemaPrefix + "artifact.release.updated.v1",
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
	"broker.update.requested.v1":  DefaultDataSchemaPrefix + "broker.update.requested.v1",
	"broker.update.succeeded.v1":  DefaultDataSchemaPrefix + "broker.update.succeeded.v1",
	"broker.update.failed.v1":     DefaultDataSchemaPrefix + "broker.update.failed.v1",
	"broker.update.rejected.v1":   DefaultDataSchemaPrefix + "broker.update.rejected.v1",
	"broker.removal.requested.v1": DefaultDataSchemaPrefix + "broker.removal.requested.v1",
	"broker.removal.succeeded.v1": DefaultDataSchemaPrefix + "broker.removal.succeeded.v1",
	"broker.removal.failed.v1":    DefaultDataSchemaPrefix + "broker.removal.failed.v1",
	"broker.removal.rejected.v1":  DefaultDataSchemaPrefix + "broker.removal.rejected.v1",

	// Controller events
	"controller.deployment.requested.v1":         DefaultDataSchemaPrefix + "controller.deployment.requested.v1",
	"controller.deployment.started.v1":           DefaultDataSchemaPrefix + "controller.deployment.started.v1",
	"controller.deployment.succeeded.v1":         DefaultDataSchemaPrefix + "controller.deployment.succeeded.v1",
	"controller.deployment.failed.v1":            DefaultDataSchemaPrefix + "controller.deployment.failed.v1",
	"controller.deployment.retired.v1":           DefaultDataSchemaPrefix + "controller.deployment.retired.v1",
	"controller.deployment.rejected.v1":          DefaultDataSchemaPrefix + "controller.deployment.rejected.v1",
	"controller.deployment.removal.requested.v1": DefaultDataSchemaPrefix + "controller.deployment.removal.requested.v1",
	"controller.deployment.removal.succeeded.v1": DefaultDataSchemaPrefix + "controller.deployment.removal.succeeded.v1",
	"controller.deployment.removal.failed.v1":    DefaultDataSchemaPrefix + "controller.deployment.removal.failed.v1",
	"controller.deployment.removal.rejected.v1":  DefaultDataSchemaPrefix + "controller.deployment.removal.rejected.v1",

	// Tenant events
	"tenant.registered.v1": DefaultDataSchemaPrefix + "tenant.registered.v1",
	"tenant.updated.v1":    DefaultDataSchemaPrefix + "tenant.updated.v1",

	// Registry events
	"registry.service.updated.v1": DefaultDataSchemaPrefix + "registry.service.updated.v1",
	"registry.service.retired.v1": DefaultDataSchemaPrefix + "registry.service.retired.v1",

	// VCS events
	"vcs.tag.created.v1":       DefaultDataSchemaPrefix + "vcs.tag.created.v1",
	"vcs.release.published.v1": DefaultDataSchemaPrefix + "vcs.release.published.v1",
	"vcs.branch.pushed.v1":     DefaultDataSchemaPrefix + "vcs.branch.pushed.v1",

	// Infra events
	"infra.update.requested.v1":  DefaultDataSchemaPrefix + "infra.update.requested.v1",
	"infra.update.started.v1":    DefaultDataSchemaPrefix + "infra.update.started.v1",
	"infra.update.succeeded.v1":  DefaultDataSchemaPrefix + "infra.update.succeeded.v1",
	"infra.update.failed.v1":     DefaultDataSchemaPrefix + "infra.update.failed.v1",
	"infra.removal.requested.v1": DefaultDataSchemaPrefix + "infra.removal.requested.v1",
	"infra.removal.started.v1":   DefaultDataSchemaPrefix + "infra.removal.started.v1",
	"infra.removal.succeeded.v1": DefaultDataSchemaPrefix + "infra.removal.succeeded.v1",
	"infra.removal.failed.v1":    DefaultDataSchemaPrefix + "infra.removal.failed.v1",

	// Liveness events
	"artifact.builder.liveness.requested":   DefaultDataSchemaPrefix + "artifact.builder.liveness.requested",
	"artifact.builder.liveness.passed":      DefaultDataSchemaPrefix + "artifact.builder.liveness.passed",
	"artifact.builder.liveness.failed":      DefaultDataSchemaPrefix + "artifact.builder.liveness.failed",
	"artifact.registry.liveness.requested":  DefaultDataSchemaPrefix + "artifact.registry.liveness.requested",
	"artifact.registry.liveness.passed":     DefaultDataSchemaPrefix + "artifact.registry.liveness.passed",
	"artifact.registry.liveness.failed":     DefaultDataSchemaPrefix + "artifact.registry.liveness.failed",
	"infra.management.liveness.requested":   DefaultDataSchemaPrefix + "infra.management.liveness.requested",
	"infra.management.liveness.passed":      DefaultDataSchemaPrefix + "infra.management.liveness.passed",
	"infra.management.liveness.failed":      DefaultDataSchemaPrefix + "infra.management.liveness.failed",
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
	"service.vcs.liveness.requested":        DefaultDataSchemaPrefix + "service.vcs.liveness.requested",
	"service.vcs.liveness.passed":           DefaultDataSchemaPrefix + "service.vcs.liveness.passed",
	"service.vcs.liveness.failed":           DefaultDataSchemaPrefix + "service.vcs.liveness.failed",
}

// DefaultDataSchema returns the canonical dataschema URI for a known OneWeave event type.
func DefaultDataSchema(eventType string) (string, bool) {
	schema, ok := canonicalEventDataSchemas[eventType]
	return schema, ok
}
