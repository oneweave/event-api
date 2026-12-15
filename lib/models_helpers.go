package lib

import "go.mongodb.org/mongo-driver/v2/bson"

// EventFailure carries structured failure details embedded in failed lifecycle events.
type EventFailure struct {
	FailureCode    string  `json:"failureCode" bson:"failure_code" validate:"required"`
	FailureMessage *string `json:"failureMessage,omitempty" bson:"failure_message,omitempty" validate:"omitempty"`
}

func NewEventFailure() EventFailure {
	return EventFailure{}
}

// UnmarshalBSON decodes flattened BSON documents and preserves read compatibility
// with legacy records that stored embedded fields under a nested "imagetarget" key.
func (t *ReleaseImagePushTarget) UnmarshalBSON(data []byte) error {
	return unmarshalImageTargetBSON(data, &t.ImageTarget)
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

// NewReleaseSourceImagePullTargetFromPushTarget expands a push target into one
// single-tag pull target per tag, normalizing trailing slashes and preserving CredentialRef.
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

// ArtifactSource describes a repository and manifest file location for artifact ingestion.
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
