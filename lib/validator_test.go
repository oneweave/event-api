package lib

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type TestStruct struct {
	ID    string `json:"id" validate:"required,eventid"`
	Email string `json:"email" validate:"required,email"`
}

type PrefixedIDStruct struct {
	ID string `json:"id" validate:"required,eventid=evt"`
}

func TestValidateEventID(t *testing.T) {
	// Generate valid event-ids
	validID, err := eventid.New("evt")
	require.NoError(t, err)
	require.NotEmpty(t, validID)

	buildID, err := eventid.New("bld")
	require.NoError(t, err)
	require.NotEmpty(t, buildID)

	// Valid cases
	t.Run("valid event-id struct validation", func(t *testing.T) {
		assert := a.New(t)
		s := TestStruct{
			ID:    validID,
			Email: "test@example.com",
		}
		err := ValidateStruct(s)
		assert.NoError(err)
	})

	t.Run("bare eventid tag accepts any valid prefix", func(t *testing.T) {
		assert := a.New(t)
		s := TestStruct{
			ID:    buildID,
			Email: "test@example.com",
		}
		assert.NoError(ValidateStruct(s))
	})

	t.Run("prefixed eventid tag enforces matching prefix", func(t *testing.T) {
		assert := a.New(t)
		assert.NoError(ValidateStruct(PrefixedIDStruct{ID: validID}))
		assert.Error(ValidateStruct(PrefixedIDStruct{ID: buildID}))
	})

	// Invalid cases
	t.Run("invalid prefix or format fails validation", func(t *testing.T) {
		assert := a.New(t)
		invalidIDs := []string{
			"invalid-uuid-format",
			"evt_short",
			"evt_069rz3kw7dyyz2gj28t5cy4tqgi", // too long (contains i)
			"evt-069rz3kw7dyyz2gj28t5cy4tqg",  // hyphen separator instead of underscore
		}

		for _, id := range invalidIDs {
			s := TestStruct{
				ID:    id,
				Email: "test@example.com",
			}
			err := ValidateStruct(s)
			assert.Error(err, "should fail validation for ID: %s", id)
		}
	})
}

func TestParseAndValidate(t *testing.T) {
	validID, err := eventid.New("evt")
	require.NoError(t, err)

	validCorrelationID, err := eventid.New("cor")
	require.NoError(t, err)

	validCausationID, err := eventid.New("evt")
	require.NoError(t, err)

	newValidEvent := func(payload any) cloudevents.Event {
		event := cloudevents.NewEvent()
		event.SetID(validID)
		event.SetSource("test-source")
		event.SetSubject("org/service/item-1")
		event.SetType("test.event.v1")
		event.SetTime(time.Now().UTC())
		event.SetDataSchema("https://oneweave.io/schemas/test.event.v1")
		require.NoError(t, event.SetData(cloudevents.ApplicationJSON, payload))
		return event
	}

	t.Run("successful parse and validate with non-eventid subject", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)

		s, err := ParseAndValidate[TestStruct](event)
		req.NoError(err)
		assert.Equal(validID, s.ID)
		assert.Equal("hello@oneweave.io", s.Email)
	})

	t.Run("successful parse and validate with valid extensions", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetExtension(CorrelationIdExtensionKey, validCorrelationID)
		event.SetExtension(CausationIdExtensionKey, validCausationID)

		s, err := ParseAndValidate[TestStruct](event)
		req.NoError(err)
		assert.Equal(validID, s.ID)
	})

	t.Run("rejects empty dataschema", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetDataSchema("")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("rejects invalid envelope attributes", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetID("invalid-event-id")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("rejects invalid correlationid extension", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetExtension(CorrelationIdExtensionKey, "not-an-eventid")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("accepts GO_VERSION build argument and preserves sourceRevisionRef", func(t *testing.T) {
		assert := a.New(t)
		val := "1.26"
		ref := "refs/heads/main"
		src := NewReleaseSource()
		src.Repository.URL = "https://github.com/oneweave/example.git"
		src.SourceRevisionRef = &ref
		src.SourceRevision = "abc1234"
		src.BuildArgs = []ReleaseSourceBuildArg{
			{Name: "GO_VERSION", Value: &val},
		}
		event := newValidEvent(src)

		decoded, err := ParseAndValidate[ReleaseSource](event)
		assert.NoError(err)
		require.NotNil(t, decoded.SourceRevisionRef)
		assert.Equal("refs/heads/main", *decoded.SourceRevisionRef)
		assert.Len(decoded.BuildArgs, 1)
		assert.Equal("GO_VERSION", decoded.BuildArgs[0].Name)
	})

	t.Run("unmarshal failure", func(t *testing.T) {
		assert := a.New(t)
		event := newValidEvent("just a string")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("validation failure", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    "invalid_id",
			Email: "not-an-email",
		}
		event := newValidEvent(payload)

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("invalid envelope fails validation", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := cloudevents.NewEvent()
		event.SetID(validID)
		// missing source and type
		require.NoError(t, event.SetData(cloudevents.ApplicationJSON, payload))

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("unsupported specversion fails validation", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetSpecVersion("0.3")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("invalid event ID fails validation", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetID("not-a-valid-event-id")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("wrong prefix on event ID fails validation", func(t *testing.T) {
		assert := a.New(t)
		wrongPrefixID, err := eventid.New("bld")
		require.NoError(t, err)

		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetID(wrongPrefixID)

		_, err = ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("malformed correlationid extension fails validation", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetExtension(CorrelationIdExtensionKey, "not-an-event-id")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("non-string correlationid extension fails validation", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetExtension(CorrelationIdExtensionKey, int32(123))

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("malformed causationid extension fails validation", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetExtension(CausationIdExtensionKey, "not-an-event-id")

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})

	t.Run("non-string causationid extension fails validation", func(t *testing.T) {
		assert := a.New(t)
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}
		event := newValidEvent(payload)
		event.SetExtension(CausationIdExtensionKey, int32(456))

		_, err := ParseAndValidate[TestStruct](event)
		assert.Error(err)
	})
}

func TestPluginManifestValidation_EmptyArrays(t *testing.T) {
	// Create a default valid manifest
	manifest := NewPluginManifest()
	manifest.Metadata.Namespace = "test-ns"
	manifest.Metadata.Name = "test-svc"
	manifest.Metadata.Version = "1.0.0"

	manifest.Spec.ImagePullTarget.Name = "test-image"
	manifest.Spec.ImagePullTarget.BaseURL = "gcr.io/"
	manifest.Spec.ImagePullTarget.Namespace = "my-project/"
	manifest.Spec.ImagePullTarget.Tags = []string{"latest"}

	manifest.Spec.Interfaces.REST.Public = []PluginManifestRestEndpoint{}
	manifest.Spec.Interfaces.REST.Internal = []PluginManifestRestEndpoint{}
	manifest.Spec.Interfaces.Events.Publishes = []PluginManifestEventDescriptor{}
	manifest.Spec.Interfaces.Events.Consumes = []PluginManifestEventDescriptor{}
	manifest.Spec.Dependencies.Services = []PluginManifestDependency{}

	manifest.Spec.Observability.CorrelationIdHeader = "X-Correlation-ID"

	t.Run("validates correctly as Go struct directly", func(t *testing.T) {
		assert := a.New(t)
		err := ValidateStruct(&manifest)
		assert.NoError(err)
	})

	t.Run("validates correctly after JSON roundtrip with empty arrays", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		data, err := json.Marshal(manifest)
		req.NoError(err)

		var deserialized PluginManifest
		err = json.Unmarshal(data, &deserialized)
		req.NoError(err)

		err = ValidateStruct(&deserialized)
		assert.NoError(err)
	})
}

type DNS1123LabelStruct struct {
	Label string `json:"label" validate:"required,dns1123label"`
}

func TestValidateDNS1123Label(t *testing.T) {
	t.Run("accepts valid RFC 1123 DNS labels", func(t *testing.T) {
		assert := a.New(t)
		validLabels := []string{
			"a",
			"1",
			"ab",
			"a1",
			"example",
			"tenant-a",
			"example-service",
			"svc-123-prod",
			strings.Repeat("a", 63),
		}
		for _, label := range validLabels {
			err := ValidateStruct(DNS1123LabelStruct{Label: label})
			assert.NoError(err, "expected valid DNS label: %q", label)
		}
	})

	t.Run("rejects invalid RFC 1123 DNS labels", func(t *testing.T) {
		assert := a.New(t)
		invalidLabels := []string{
			"",
			"-leading-hyphen",
			"trailing-hyphen-",
			"Uppercase",
			"myService",
			"with.dot",
			"with_underscore",
			"with space",
			"../traversal",
			"a/b",
			"projects/other-project/locations/us-central1/services/canary-core-svc",
			strings.Repeat("a", 64),
		}
		for _, label := range invalidLabels {
			err := ValidateStruct(DNS1123LabelStruct{Label: label})
			assert.Error(err, "expected invalid DNS label to fail: %q", label)
		}
	})

	t.Run("ParseAndValidate rejects injected GCP resource path in PluginManifest", func(t *testing.T) {
		assert := a.New(t)
		validID, err := eventid.New("evt")
		require.NoError(t, err)

		manifest := NewPluginManifest()
		manifest.Metadata.Namespace = "tenant-a"
		manifest.Metadata.Name = "projects/other-project/locations/us-central1/services/canary-core-svc"
		manifest.Metadata.Version = "1.0.0"
		manifest.Spec.ImagePullTarget.Name = "test-image"
		manifest.Spec.ImagePullTarget.BaseURL = "gcr.io/"
		manifest.Spec.ImagePullTarget.Namespace = "my-project/"
		manifest.Spec.ImagePullTarget.Tags = []string{"latest"}

		event := cloudevents.NewEvent()
		event.SetID(validID)
		event.SetSource("test-source")
		event.SetSubject("tenant-a/service")
		event.SetType("test.manifest.v1")
		event.SetTime(time.Now().UTC())
		event.SetDataSchema("https://oneweave.io/schemas/test.manifest.v1")
		require.NoError(t, event.SetData(cloudevents.ApplicationJSON, manifest))

		_, err = ParseAndValidate[PluginManifest](event)
		assert.Error(err)
		assert.Contains(err.Error(), "dns1123label")
	})
}
