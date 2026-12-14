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
	// Deprecated: Use PlatformProfileTenantUnprivileged instead.
	PlatformProfileTenantUnprivilegedLegacy PlatformProfile = "ow-tenant-unpriviledged-service"
)

// NewV1AlphaPluginManifest returns a new PluginManifest initialized with v1alpha defaults.
func NewV1AlphaPluginManifest() PluginManifest {
	return NewPluginManifest()
}
