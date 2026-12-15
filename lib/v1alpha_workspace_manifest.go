package lib

const (
	workspaceManifestKind = "Workspace"
)

type WorkspaceService struct {
	Name             string  `json:"name" bson:"name" validate:"required,dns1123label"`
	Path             string  `json:"path" bson:"path" validate:"required"`
	ManifestFilePath *string `json:"manifestFilePath,omitempty" bson:"manifest_file_path,omitempty" validate:"omitempty"`
}

func NewWorkspaceService() WorkspaceService {
	manifestFilePath := "weave.yaml"
	return WorkspaceService{
		Path:             ".",
		ManifestFilePath: &manifestFilePath,
	}
}

type WorkspaceManifestSpec struct {
	Services []WorkspaceService `json:"services" bson:"services" validate:"required,dive"`
}

type WorkspaceManifestMetadata struct {
	Namespace     string            `json:"namespace" bson:"namespace" validate:"required,dns1123label"`
	Name          string            `json:"name" bson:"name" validate:"required,dns1123label"`
	Version       string            `json:"version" bson:"version" validate:"required,semver"`
	Description   *string           `json:"description,omitempty" bson:"description,omitempty"`
	Owner         *string           `json:"owner,omitempty" bson:"owner,omitempty"`
	Documentation *string           `json:"documentation,omitempty" bson:"documentation,omitempty" validate:"omitnil,http_url"`
	Annotations   map[string]string `json:"annotations" bson:"annotations" validate:"notnil,dive"`
}

func NewWorkspaceManifestMetadata() WorkspaceManifestMetadata {
	return WorkspaceManifestMetadata{
		Annotations: map[string]string{},
	}
}

type WorkspaceManifest struct {
	APIVersion string                    `json:"apiVersion" bson:"api_version" validate:"required,eq=oneweave/v1alpha"`
	Kind       string                    `json:"kind" bson:"kind" validate:"required,eq=Workspace"`
	Metadata   WorkspaceManifestMetadata `json:"metadata" bson:"metadata" validate:"required"`
	Spec       WorkspaceManifestSpec     `json:"spec" bson:"spec" validate:"required"`
}

func NewWorkspaceManifest() WorkspaceManifest {
	return WorkspaceManifest{
		APIVersion: v1alphaPluginManifestAPIVersion,
		Kind:       workspaceManifestKind,
		Metadata:   NewWorkspaceManifestMetadata(),
		Spec:       NewWorkspaceManifestSpec(),
	}
}

func NewWorkspaceManifestSpec() WorkspaceManifestSpec {
	return WorkspaceManifestSpec{
		Services: []WorkspaceService{},
	}
}
