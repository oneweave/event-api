package lib

// EventFailure carries structured failure details embedded in failed lifecycle events.
type EventFailure struct {
	FailureCode    string  `json:"failureCode" bson:"failure_code" validate:"required"`
	FailureMessage *string `json:"failureMessage,omitempty" bson:"failure_message,omitempty" validate:"omitempty"`
}

func NewEventFailure() EventFailure {
	return EventFailure{}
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
