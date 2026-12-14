package lib

import (
	"testing"

	a "github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestImageTargetBSON_FlattenedAndLegacyCompatible(t *testing.T) {
	assert := a.New(t)

	credRef := "secret://registry-creds"
	push := NewReleaseSourceImagePushTarget()
	push.Name = "orders-service"
	push.BaseURL = "europe-west3-docker.pkg.dev/"
	push.Namespace = "oneweave/functions/"
	push.Tags = []string{"v1.0.0", "latest"}
	push.CredentialRef = &credRef

	// 1. Verify ReleaseImagePushTarget marshals with flattened top-level BSON keys
	rawPush, err := bson.Marshal(push)
	assert.NoError(err)

	var pushMap bson.M
	assert.NoError(bson.Unmarshal(rawPush, &pushMap))
	assert.NotContains(pushMap, "imagetarget")
	assert.Equal("orders-service", pushMap["name"])
	assert.Equal("europe-west3-docker.pkg.dev/", pushMap["base_url"])
	assert.Equal("oneweave/functions/", pushMap["namespace"])
	assert.Equal(credRef, pushMap["credential_ref"])

	var decodedPush ReleaseImagePushTarget
	assert.NoError(bson.Unmarshal(rawPush, &decodedPush))
	assert.Equal(push, decodedPush)

	// 2. Verify ReleaseImagePullTarget marshals with flattened top-level BSON keys
	pull := NewReleaseSourceImagePullTarget()
	pull.Name = "orders-service"
	pull.BaseURL = "europe-west3-docker.pkg.dev/"
	pull.Namespace = "oneweave/functions/"
	pull.Tags = []string{"v1.0.0"}
	pull.CredentialRef = &credRef

	rawPull, err := bson.Marshal(pull)
	assert.NoError(err)

	var pullMap bson.M
	assert.NoError(bson.Unmarshal(rawPull, &pullMap))
	assert.NotContains(pullMap, "imagetarget")
	assert.Equal("orders-service", pullMap["name"])
	assert.Equal("europe-west3-docker.pkg.dev/", pullMap["base_url"])
	assert.Equal("oneweave/functions/", pullMap["namespace"])
	assert.Equal(credRef, pullMap["credential_ref"])

	var decodedPull ReleaseImagePullTarget
	assert.NoError(bson.Unmarshal(rawPull, &decodedPull))
	assert.Equal(pull, decodedPull)

	// 3. Verify legacy nested "imagetarget" BSON documents decode cleanly
	legacyDoc := bson.M{
		"imagetarget": bson.M{
			"name":           "legacy-service",
			"kind":           "oci-registry",
			"protocol":       "oci",
			"base_url":       "gcr.io/",
			"namespace":      "legacy-ns/",
			"tags":           bson.A{"v0.9.0"},
			"credential_ref": credRef,
		},
	}
	legacyBytes, err := bson.Marshal(legacyDoc)
	assert.NoError(err)

	var legacyPush ReleaseImagePushTarget
	assert.NoError(bson.Unmarshal(legacyBytes, &legacyPush))
	assert.Equal("legacy-service", legacyPush.Name)
	assert.Equal("gcr.io/", legacyPush.BaseURL)
	assert.Equal("legacy-ns/", legacyPush.Namespace)
	assert.Equal([]string{"v0.9.0"}, legacyPush.Tags)
	if assert.NotNil(legacyPush.CredentialRef) {
		assert.Equal(credRef, *legacyPush.CredentialRef)
	}

	var legacyPull ReleaseImagePullTarget
	assert.NoError(bson.Unmarshal(legacyBytes, &legacyPull))
	assert.Equal("legacy-service", legacyPull.Name)
	assert.Equal([]string{"v0.9.0"}, legacyPull.Tags)
	if assert.NotNil(legacyPull.CredentialRef) {
		assert.Equal(credRef, *legacyPull.CredentialRef)
	}
}

func TestNewReleaseSourceImagePullTargetFromPushTarget(t *testing.T) {
	assert := a.New(t)

	credRef := "secret://oci-cred"
	push := NewReleaseSourceImagePushTarget()
	push.Name = "billing-service"
	push.BaseURL = "europe-west3-docker.pkg.dev"
	push.Namespace = "oneweave/functions"
	push.Tags = []string{"v1.2.3", "latest"}
	push.CredentialRef = &credRef

	pullTargets := NewReleaseSourceImagePullTargetFromPushTarget(push)
	assert.Len(pullTargets, 2)

	for i, expectedTag := range []string{"v1.2.3", "latest"} {
		assert.Equal("billing-service", pullTargets[i].Name)
		assert.Equal("europe-west3-docker.pkg.dev/", pullTargets[i].BaseURL)
		assert.Equal("oneweave/functions/", pullTargets[i].Namespace)
		assert.Equal([]string{expectedTag}, pullTargets[i].Tags)
		if assert.NotNil(pullTargets[i].CredentialRef) {
			assert.Equal(credRef, *pullTargets[i].CredentialRef)
		}
		assert.NoError(ValidateStruct(&pullTargets[i]))
	}
}
