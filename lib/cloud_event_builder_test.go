package lib

import (
	"testing"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCloudEventFromEnvelope_Success(t *testing.T) {
	assert := a.New(t)

	validID, err := eventid.New("evt")
	assert.NoError(err)

	correlationID, err := eventid.New("evt")
	assert.NoError(err)

	dataSchema := "https://example.com/schemas/test"
	envelope := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              validID,
		Source:          "https://example.com/events",
		Subject:         "test-subject",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: cloudevents.ApplicationJSON,
		Dataschema:      dataSchema,
		CorrelationID:   correlationID,
		CausationID:     validID,
		TenantID:        "tnt_test",
	}

	payload := map[string]string{"message": "hello"}

	event, err := NewCloudEventFromEnvelope(&envelope, "test.event.v1", envelope.Source, dataSchema, payload)
	assert.NoError(err)
	assert.NotNil(event)
	assert.Equal("test.event.v1", event.Type())
	assert.Equal("https://example.com/events", event.Source())
	assert.Equal("test-subject", event.Subject())
	assert.Equal(cloudevents.ApplicationJSON, event.DataContentType())
	assert.Equal(correlationID, event.Extensions()[CorrelationIdExtensionKey])
	assert.Equal(validID, event.Extensions()[CausationIdExtensionKey])
	assert.Equal("tnt_test", event.Extensions()[TenantIdExtensionKey])

	var actualPayload map[string]string
	assert.NoError(event.DataAs(&actualPayload))
	assert.Equal(payload, actualPayload)
}

func TestNewCloudEventFromEnvelope_InvalidTime(t *testing.T) {
	assert := a.New(t)

	validID, err := eventid.New("evt")
	assert.NoError(err)

	dataSchema := "https://example.com/schemas/test"
	envelope := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              validID,
		Source:          "https://example.com/events",
		Subject:         "test-subject",
		Time:            "not-a-valid-time",
		DataContentType: cloudevents.ApplicationJSON,
		Dataschema:      dataSchema,
		CorrelationID:   validID,
		CausationID:     validID,
		TenantID:        "tnt_test",
	}

	_, err = NewCloudEventFromEnvelope(&envelope, "test.event.v1", envelope.Source, dataSchema, map[string]string{"message": "bad"})
	assert.Error(err)
}

func TestCloudEventBuilder_Build_UsesEnvelopeSourceWhenUnset(t *testing.T) {
	assert := a.New(t)

	validID, err := eventid.New("evt")
	assert.NoError(err)

	dataSchema := "https://example.com/schemas/test"
	envelope := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              validID,
		Source:          "https://example.com/default-source",
		Subject:         "builder-subject",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: cloudevents.ApplicationJSON,
		Dataschema:      dataSchema,
		CorrelationID:   validID,
		CausationID:     validID,
		TenantID:        "tnt_test",
	}

	builder := NewCloudEventBuilder(&envelope).
		WithEventType("builder.event.v1").
		WithPayload(map[string]string{"status": "ok"})

	event, err := builder.Build()
	require.NoError(t, err)
	require.NotNil(t, event)
	assert.Equal("https://example.com/default-source", event.Source())
	assert.Equal(dataSchema, event.DataSchema())
}

func TestCloudEventBuilder_WithEventSource_OverridesSource(t *testing.T) {
	assert := a.New(t)

	validID, err := eventid.New("evt")
	assert.NoError(err)

	dataSchema := "https://example.com/schemas/test"
	envelope := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              validID,
		Source:          "https://example.com/default-source",
		Subject:         "builder-subject",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: cloudevents.ApplicationJSON,
		Dataschema:      dataSchema,
		CorrelationID:   validID,
		CausationID:     validID,
		TenantID:        "tnt_test",
	}

	builder := NewCloudEventBuilder(&envelope).
		WithEventSource("https://example.com/override-source").
		WithEventType("builder.event.v1").
		WithPayload(map[string]string{"status": "ok"})

	event, err := builder.Build()
	require.NoError(t, err)
	require.NotNil(t, event)
	assert.Equal("https://example.com/override-source", event.Source())
	assert.Equal("https://example.com/default-source", envelope.Source, "must not mutate caller envelope source")
}

func TestCloudEventBuilder_WithSubject_DoesNotMutateEnvelope(t *testing.T) {
	assert := a.New(t)

	validID, err := eventid.New("evt")
	assert.NoError(err)

	envelope := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              validID,
		Source:          "https://example.com/default-source",
		Subject:         "original-subject",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: cloudevents.ApplicationJSON,
		Dataschema:      "https://example.com/schemas/test",
		TenantID:        "tnt_test",
	}

	event, err := NewCloudEventBuilder(&envelope).
		WithSubject("override-subject").
		WithEventType("builder.event.v1").
		WithPayload(map[string]string{"status": "ok"}).
		Build()

	assert.NoError(err)
	assert.NotNil(event)
	assert.Equal("override-subject", event.Subject())
	assert.Equal("original-subject", envelope.Subject, "must not mutate caller envelope subject")
	_, hasCorr := event.Extensions()[CorrelationIdExtensionKey]
	_, hasCaus := event.Extensions()[CausationIdExtensionKey]
	assert.False(hasCorr, "optional correlationid should not be set when empty")
	assert.False(hasCaus, "optional causationid should not be set when empty")
}

func TestCloudEventBuilder_Build_ValidatesEnvelopeAndPayload(t *testing.T) {
	validID, err := eventid.New("evt")
	a.NoError(t, err)

	baseEnvelope := func() Envelope {
		return Envelope{
			SpecVersion:     EnvelopeSpecVersion,
			ID:              validID,
			Source:          "https://example.com/default-source",
			Subject:         "non-eventid-subject",
			Time:            time.Now().UTC().Format(time.RFC3339),
			DataContentType: cloudevents.ApplicationJSON,
			Dataschema:      "https://example.com/schemas/test",
			TenantID:        "tnt_test",
		}
	}

	t.Run("rejects empty tenantid", func(t *testing.T) {
		env := baseEnvelope()
		env.TenantID = ""
		_, err := NewCloudEventBuilder(&env).
			WithEventType("builder.event.v1").
			WithPayload(ReleaseSourceBuildArg{Name: "GO_VERSION"}).
			Build()
		a.Error(t, err)
	})

	t.Run("rejects empty dataschema", func(t *testing.T) {
		env := baseEnvelope()
		env.Dataschema = ""
		_, err := NewCloudEventBuilder(&env).
			WithEventType("builder.event.v1").
			WithPayload(ReleaseSourceBuildArg{Name: "GO_VERSION"}).
			Build()
		a.Error(t, err)
	})

	t.Run("rejects invalid struct payload", func(t *testing.T) {
		env := baseEnvelope()
		_, err := NewCloudEventBuilder(&env).
			WithEventType("builder.event.v1").
			WithPayload(ReleaseSourceBuildArg{Name: ""}).
			Build()
		a.Error(t, err)
	})

	t.Run("accepts GO_VERSION build argument and non-eventid subject", func(t *testing.T) {
		env := baseEnvelope()
		val := "1.26"
		event, err := NewCloudEventBuilder(&env).
			WithEventType("builder.event.v1").
			WithPayload(ReleaseSourceBuildArg{Name: "GO_VERSION", Value: &val}).
			Build()
		a.NoError(t, err)
		a.NotNil(t, event)
		a.Equal(t, "non-eventid-subject", event.Subject())
	})
}

func TestCloudEventBuilder_WithDataSchema(t *testing.T) {
	assert := a.New(t)
	req := require.New(t)

	validID, err := eventid.New("evt")
	req.NoError(err)

	envelope := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              validID,
		Source:          "https://example.com/default-source",
		Subject:         "builder-subject",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: cloudevents.ApplicationJSON,
		CorrelationID:   validID,
		CausationID:     validID,
		TenantID:        "tnt_test",
	}

	dataSchema := "https://example.com/schemas/builder.v1.json"
	event, err := NewCloudEventBuilder(&envelope).
		WithEventType("builder.event.v1").
		WithDataSchema(dataSchema).
		WithPayload(map[string]string{"status": "ok"}).
		Build()

	req.NoError(err)
	req.NotNil(event)
	assert.Equal(dataSchema, event.DataSchema())
}

func TestCloudEventBuilder_Build_MissingRequiredFields(t *testing.T) {
	validID, err := eventid.New("evt")
	require.NoError(t, err)

	baseEnvelope := func() *Envelope {
		return &Envelope{
			SpecVersion:     EnvelopeSpecVersion,
			ID:              validID,
			Source:          "https://example.com/default-source",
			Subject:         "builder-subject",
			Time:            time.Now().UTC().Format(time.RFC3339),
			DataContentType: cloudevents.ApplicationJSON,
			CorrelationID:   validID,
			CausationID:     validID,
			TenantID:        "tnt_test",
		}
	}

	t.Run("nil envelope", func(t *testing.T) {
		assert := a.New(t)
		_, err := NewCloudEventBuilder(nil).
			WithEventType("builder.event.v1").
			WithEventSource("https://example.com/source").
			WithPayload(map[string]string{"status": "ok"}).
			Build()
		assert.Error(err)
	})

	t.Run("missing event type", func(t *testing.T) {
		assert := a.New(t)
		_, err := NewCloudEventBuilder(baseEnvelope()).
			WithPayload(map[string]string{"status": "ok"}).
			Build()
		assert.Error(err)
	})

	t.Run("missing payload", func(t *testing.T) {
		assert := a.New(t)
		_, err := NewCloudEventBuilder(baseEnvelope()).
			WithEventType("builder.event.v1").
			Build()
		assert.Error(err)
	})

	t.Run("missing event source on both builder and envelope", func(t *testing.T) {
		assert := a.New(t)
		env := baseEnvelope()
		env.Source = ""

		_, err := NewCloudEventBuilder(env).
			WithEventType("builder.event.v1").
			WithPayload(map[string]string{"status": "ok"}).
			Build()
		assert.Error(err)
	})
}

func TestCloudEventBuilder_DataSchemaResolutionPrecedence(t *testing.T) {
	validID, err := eventid.New("evt")
	require.NoError(t, err)

	baseEnvelope := func() Envelope {
		return Envelope{
			SpecVersion:     EnvelopeSpecVersion,
			ID:              validID,
			Source:          "oneweave://europe-west3.artifact-registry",
			Subject:         "rel_01g8z000000000000000000001",
			Time:            time.Now().UTC().Format(time.RFC3339),
			DataContentType: cloudevents.ApplicationJSON,
			TenantID:        "tnt_test",
		}
	}

	t.Run("falls back to canonical event-type schema registry when dataschema omitted", func(t *testing.T) {
		assert := a.New(t)
		env := baseEnvelope()

		event, err := NewCloudEventBuilder(&env).
			WithEventType("artifact.release.requested.v1").
			WithPayload(map[string]string{"status": "ok"}).
			Build()

		require.NoError(t, err)
		require.NotNil(t, event)
		assert.Equal("uri://oneweave/schemas/events/artifact.release.requested.v1", event.DataSchema())
		assert.Empty(env.Dataschema, "must not mutate caller envelope dataschema")
	})

	t.Run("prefers envelope dataschema over canonical fallback", func(t *testing.T) {
		assert := a.New(t)
		env := baseEnvelope()
		env.Dataschema = "uri://oneweave/schemas/custom/from-envelope"

		event, err := NewCloudEventBuilder(&env).
			WithEventType("artifact.release.requested.v1").
			WithPayload(map[string]string{"status": "ok"}).
			Build()

		require.NoError(t, err)
		require.NotNil(t, event)
		assert.Equal("uri://oneweave/schemas/custom/from-envelope", event.DataSchema())
	})

	t.Run("prefers explicit builder dataschema over envelope and canonical fallback", func(t *testing.T) {
		assert := a.New(t)
		env := baseEnvelope()
		env.Dataschema = "uri://oneweave/schemas/custom/from-envelope"

		event, err := NewCloudEventBuilder(&env).
			WithEventType("artifact.release.requested.v1").
			WithDataSchema("uri://oneweave/schemas/custom/explicit").
			WithPayload(map[string]string{"status": "ok"}).
			Build()

		require.NoError(t, err)
		require.NotNil(t, event)
		assert.Equal("uri://oneweave/schemas/custom/explicit", event.DataSchema())
	})

	t.Run("rejects unknown event type when dataschema is omitted", func(t *testing.T) {
		env := baseEnvelope()

		_, err := NewCloudEventBuilder(&env).
			WithEventType("unknown.custom.event.v1").
			WithPayload(map[string]string{"status": "ok"}).
			Build()

		a.Error(t, err)
	})
}

func TestNewCloudEventFromEnvelope_ActorExtension(t *testing.T) {
	validID, err := eventid.New("evt")
	require.NoError(t, err)

	baseEnvelope := func() Envelope {
		return Envelope{
			SpecVersion:     EnvelopeSpecVersion,
			ID:              validID,
			Source:          "https://example.com/events",
			Subject:         "test-subject",
			Time:            time.Now().UTC().Format(time.RFC3339),
			DataContentType: cloudevents.ApplicationJSON,
			Dataschema:      "https://example.com/schemas/test",
			TenantID:        "tnt_test",
		}
	}

	t.Run("emits actor extension when non-empty", func(t *testing.T) {
		env := baseEnvelope()
		env.Actor = "usr_01j9example"

		event, err := NewCloudEventFromEnvelope(&env, "test.event.v1", env.Source, env.Dataschema, map[string]string{"status": "ok"})
		require.NoError(t, err)
		require.NotNil(t, event)
		a.Equal(t, "usr_01j9example", event.Extensions()[ActorExtensionKey])
	})

	t.Run("omits actor extension when empty", func(t *testing.T) {
		env := baseEnvelope()

		event, err := NewCloudEventFromEnvelope(&env, "test.event.v1", env.Source, env.Dataschema, map[string]string{"status": "ok"})
		require.NoError(t, err)
		require.NotNil(t, event)
		_, hasActor := event.Extensions()[ActorExtensionKey]
		a.False(t, hasActor, "optional actor extension should not be set when empty")
	})

	t.Run("rejects whitespace-only actor", func(t *testing.T) {
		env := baseEnvelope()
		env.Actor = "   "

		_, err := NewCloudEventFromEnvelope(&env, "test.event.v1", env.Source, env.Dataschema, map[string]string{"status": "ok"})
		a.Error(t, err)
	})
}

func TestCloudEventBuilder_WithActor_DoesNotMutateEnvelope(t *testing.T) {
	validID, err := eventid.New("evt")
	require.NoError(t, err)

	baseEnvelope := func(actor string) Envelope {
		return Envelope{
			SpecVersion:     EnvelopeSpecVersion,
			ID:              validID,
			Source:          "https://example.com/default-source",
			Subject:         "builder-subject",
			Time:            time.Now().UTC().Format(time.RFC3339),
			DataContentType: cloudevents.ApplicationJSON,
			Dataschema:      "https://example.com/schemas/test",
			TenantID:        "tnt_test",
			Actor:           actor,
		}
	}

	t.Run("sets actor when envelope actor is empty without mutating source envelope", func(t *testing.T) {
		env := baseEnvelope("")

		event, err := NewCloudEventBuilder(&env).
			WithActor("usr_builder").
			WithEventType("builder.event.v1").
			WithPayload(map[string]string{"status": "ok"}).
			Build()

		require.NoError(t, err)
		require.NotNil(t, event)
		a.Equal(t, "usr_builder", event.Extensions()[ActorExtensionKey])
		a.Empty(t, env.Actor, "must not mutate caller envelope actor")
	})

	t.Run("overrides existing envelope actor without mutating source envelope", func(t *testing.T) {
		env := baseEnvelope("usr_original")

		event, err := NewCloudEventBuilder(&env).
			WithActor("usr_override").
			WithEventType("builder.event.v1").
			WithPayload(map[string]string{"status": "ok"}).
			Build()

		require.NoError(t, err)
		require.NotNil(t, event)
		a.Equal(t, "usr_override", event.Extensions()[ActorExtensionKey])
		a.Equal(t, "usr_original", env.Actor, "must not mutate caller envelope actor")
	})

	t.Run("rejects whitespace-only actor override", func(t *testing.T) {
		env := baseEnvelope("usr_original")

		_, err := NewCloudEventBuilder(&env).
			WithActor("   ").
			WithEventType("builder.event.v1").
			WithPayload(map[string]string{"status": "ok"}).
			Build()

		a.Error(t, err)
		a.Equal(t, "usr_original", env.Actor, "must not mutate caller envelope actor")
	})
}
