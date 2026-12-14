package lib

import "go.mongodb.org/mongo-driver/v2/bson"

// ReleaseSourceRepository matches the repository shape in ReleaseSource.
type ReleaseSourceRepository struct {
	Kind          string  `json:"kind" bson:"kind" validate:"required,oneof=git"`
	Protocol      string  `json:"protocol" bson:"protocol" validate:"required,oneof=https ssh git"`
	URL           string  `json:"url" bson:"url" validate:"required"`
	CredentialRef *string `json:"credentialRef,omitempty" bson:"credential_ref,omitempty"`
}

func NewReleaseSourceRepository() ReleaseSourceRepository {
	return ReleaseSourceRepository{
		Kind:     "git",
		Protocol: "https",
	}
}

// ReleaseSourceBuildArg matches one build argument item in ReleaseSource.
type ReleaseSourceBuildArg struct {
	Name  string  `json:"name" bson:"name" validate:"required"`
	Value *string `json:"value,omitempty" bson:"value,omitempty"`
}

func NewReleaseSourceBuildArg() ReleaseSourceBuildArg {
	return ReleaseSourceBuildArg{}
}

type EventFailure struct {
	FailureCode    string  `json:"failureCode" bson:"failure_code" validate:"required"`
	FailureMessage *string `json:"failureMessage,omitempty" bson:"failure_message,omitempty" validate:"omitempty"`
}

func NewEventFailure() EventFailure {
	return EventFailure{}
}

type ImageTarget struct {
	Name          string   `json:"name" bson:"name" validate:"required"`
	Kind          *string  `json:"kind,omitempty" bson:"kind,omitempty" validate:"required,oneof=oci-registry"`
	Protocol      *string  `json:"protocol,omitempty" bson:"protocol,omitempty" validate:"required,oneof=oci https"`
	BaseURL       string   `json:"baseUrl" bson:"base_url" validate:"required,endswith=/"`
	Namespace     string   `json:"namespace" bson:"namespace" validate:"required,endswith=/"`
	Tags          []string `json:"tags" bson:"tags" validate:"required,min=1,dive,required"`
	CredentialRef *string  `json:"credentialRef,omitempty" bson:"credential_ref,omitempty"`
}

// ReleaseImagePushTarget matches the push target section in ReleaseSource.
type ReleaseImagePushTarget struct {
	ImageTarget `json:",inline" yaml:",inline" bson:",inline"`
}

// UnmarshalBSON decodes flattened BSON documents and preserves read compatibility
// with legacy records that stored embedded fields under a nested "imagetarget" key.
func (t *ReleaseImagePushTarget) UnmarshalBSON(data []byte) error {
	return unmarshalImageTargetBSON(data, &t.ImageTarget)
}

// ReleaseImagePullTarget matches the pull target section in ReleaseSource.
type ReleaseImagePullTarget struct {
	ImageTarget `json:",inline" yaml:",inline" bson:",inline"`
}

// UnmarshalBSON decodes flattened BSON documents and preserves read compatibility
// with legacy records that stored embedded fields under a nested "imagetarget" key.
func (t *ReleaseImagePullTarget) UnmarshalBSON(data []byte) error {
	return unmarshalImageTargetBSON(data, &t.ImageTarget)
}

type legacyImageTargetBSON struct {
	ImageTarget *ImageTarget `bson:"imagetarget"`
}

func unmarshalImageTargetBSON(data []byte, target *ImageTarget) error {
	var flat ImageTarget
	if err := bson.Unmarshal(data, &flat); err != nil {
		return err
	}
	if flat.Name == "" && flat.BaseURL == "" && flat.Namespace == "" && len(flat.Tags) == 0 && flat.Kind == nil && flat.Protocol == nil && flat.CredentialRef == nil {
		var legacy legacyImageTargetBSON
		if err := bson.Unmarshal(data, &legacy); err == nil && legacy.ImageTarget != nil {
			*target = *legacy.ImageTarget
			return nil
		}
	}
	*target = flat
	return nil
}

func NewImageTarget() ImageTarget {
	kind := "oci-registry"
	protocol := "oci"
	imageTarget := ImageTarget{
		Kind:     &kind,
		Protocol: &protocol,
		Tags:     []string{"latest"},
	}
	return imageTarget
}

func NewReleaseSourceImagePushTarget() ReleaseImagePushTarget {
	imageTarget := NewImageTarget()
	return ReleaseImagePushTarget{ImageTarget: imageTarget}
}

func NewReleaseSourceImagePullTarget() ReleaseImagePullTarget {
	imageTarget := NewImageTarget()
	return ReleaseImagePullTarget{ImageTarget: imageTarget}
}

func NewReleaseSourceImagePullTargetFromPushTarget(pushTarget ReleaseImagePushTarget) []ReleaseImagePullTarget {
	pullTargets := make([]ReleaseImagePullTarget, len(pushTarget.Tags))
	for i, tag := range pushTarget.Tags {
		pullTargets[i] = ReleaseImagePullTarget{
			ImageTarget: ImageTarget{
				Name:          pushTarget.Name,
				Kind:          pushTarget.Kind,
				Protocol:      pushTarget.Protocol,
				BaseURL:       withTrailingSlash(pushTarget.BaseURL),
				Namespace:     withTrailingSlash(pushTarget.Namespace),
				Tags:          []string{tag},
				CredentialRef: pushTarget.CredentialRef,
			},
		}
	}
	return pullTargets
}

type ArtifactSource struct {
	Repository ReleaseSourceRepository `json:"repository" bson:"repository" validate:"required"`
	// only one of workspaceManifestFilePath or manifestFilePath should be set, if both are set, workspaceManifestFilePath will be used
	WorkspaceManifestFilePath *string `json:"workspaceManifestFilePath,omitempty" bson:"workspace_manifest_file_path,omitempty" validate:"omitnil,safe_relpath"`
	WorkspaceItemName         *string `json:"workspaceItemName,omitempty" bson:"workspace_item_name,omitempty" validate:"omitempty"`
	ManifestFilePath          *string `json:"manifestFilePath,omitempty" bson:"manifest_file_path,omitempty" validate:"omitnil,safe_relpath"`
}

func NewArtifactSource() ArtifactSource {
	manifestFilePath := "weave.yaml"
	workspaceManifestFilePath := "weave-workspace.yaml"
	return ArtifactSource{
		Repository:                NewReleaseSourceRepository(),
		ManifestFilePath:          &manifestFilePath,
		WorkspaceManifestFilePath: &workspaceManifestFilePath,
	}
}

// ReleaseSource matches the releaseSource payload shape from artifact.release.requested.v1.
type ReleaseSource struct {
	Repository        ReleaseSourceRepository `json:"repository" bson:"repository" validate:"required"`
	SourceRevisionRef *string                 `json:"sourceRevisionRef,omitempty" bson:"source_revision_ref,omitempty" validate:"omitempty,safe_gitref"`
	SourceRevision    string                  `json:"sourceRevision" bson:"source_revision" validate:"required,safe_gitref"`
	ManifestFilePath  *string                 `json:"manifestFilePath,omitempty" bson:"manifest_file_path,omitempty" validate:"omitnil,safe_relpath"`
	DockerContextPath *string                 `json:"dockerContextPath,omitempty" bson:"docker_context_path,omitempty" validate:"omitnil,safe_relpath"`
	DockerfilePath    *string                 `json:"dockerfilePath,omitempty" bson:"dockerfile_path,omitempty" validate:"omitnil,safe_relpath"`
	BuildArgs         []ReleaseSourceBuildArg `json:"buildArgs,omitempty" bson:"build_args,omitempty" validate:"omitempty,dive"`
}

func NewReleaseSource() ReleaseSource {
	dockerContextPath := "."
	dockerfilePath := "Dockerfile"
	manifestFilePath := "weave.yaml"
	return ReleaseSource{
		Repository:        NewReleaseSourceRepository(),
		ManifestFilePath:  &manifestFilePath,
		DockerContextPath: &dockerContextPath,
		DockerfilePath:    &dockerfilePath,
	}
}

// ReleaseTarget matches the releaseTarget payload shape from artifact.release.requested.v1.
type ReleaseTarget struct {
	PublicVersion   string                 `json:"publicVersion" bson:"public_version" validate:"required"`
	Platform        string                 `json:"platform" bson:"platform" validate:"required,oneof=linux/amd64"`
	ImagePushTarget ReleaseImagePushTarget `json:"imagePushTarget" bson:"image_push_target" validate:"required"`
}

func NewReleaseTarget() ReleaseTarget {
	platform := "linux/amd64"
	return ReleaseTarget{
		Platform:        platform,
		ImagePushTarget: NewReleaseSourceImagePushTarget(),
	}
}
