package lib

const (
	v1alphaPluginManifestAPIVersion = "oneweave/v1alpha"
	pluginManifestKind              = "InternalManifest"
)

type PlatformProfile string

// Note: When adding or changing PlatformProfile constants, ensure you also update
// the enum in asyncapi.yaml and run `go generate ./...`.
const (
	PlatformProfileCoreServiceBroker     PlatformProfile = "ow-core-service-broker"
	PlatformProfileCoreServiceController PlatformProfile = "ow-core-service-controller"
	PlatformProfileTenantUnprivileged    PlatformProfile = "ow-tenant-unprivileged-service"
)

type ServiceProfile string

// Note: When adding or changing ServiceProfile constants, ensure you also update
// the enum in asyncapi.yaml and run `go generate ./...`.
const (
	ServiceProfileDomainService    ServiceProfile = "domain-service"
	ServiceProfileStatelessIngress ServiceProfile = "stateless-ingress"
)
