package lib

import (
	"testing"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewEnvelope(t *testing.T) {
	assert := a.New(t)
	req := require.New(t)

	env := NewEnvelope()

	assert.Equal(EnvelopeSpecVersion, env.SpecVersion)
	assert.Equal(DataContentTypeJSON, env.DataContentType)
	assert.NotEmpty(env.ID)

	_, err := eventid.Decode(env.ID, Prefix)
	assert.NoError(err, "envelope ID should have valid evt prefix")

	_, err = time.Parse(time.RFC3339, env.Time)
	req.NoError(err, "envelope Time should be valid RFC3339")
}

func TestNewEnvelopeFromCloudEvent(t *testing.T) {
	t.Run("copies correlation ID and sets causation ID to incoming event ID", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		incomingID, err := eventid.New(Prefix)
		req.NoError(err)
		correlationID, err := eventid.New("cor")
		req.NoError(err)

		event := cloudevents.NewEvent()
		event.SetID(incomingID)
		event.SetSource("https://example.com/source")
		event.SetType("test.event.v1")
		event.SetExtension(CorrelationIdExtensionKey, correlationID)

		env := NewEnvelopeFromCloudEvent(event)

		assert.NotEmpty(env.ID)
		assert.NotEqual(incomingID, env.ID)
		assert.Equal(correlationID, env.CorrelationID)
		assert.Equal(incomingID, env.CausationID)
		assert.Equal(EnvelopeSpecVersion, env.SpecVersion)
		assert.Equal(DataContentTypeJSON, env.DataContentType)
	})

	t.Run("missing correlation ID extension does not panic and leaves CorrelationID empty", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		incomingID, err := eventid.New(Prefix)
		req.NoError(err)
		subjectID, err := eventid.New("sub")
		req.NoError(err)

		event := cloudevents.NewEvent()
		event.SetID(incomingID)
		event.SetSource("https://example.com/source")
		event.SetType("test.event.v1")

		var env Envelope
		req.NotPanics(func() {
			env = NewEnvelopeFromCloudEvent(event)
		})

		assert.Empty(env.CorrelationID)
		assert.Equal(incomingID, env.CausationID)

		env.Source = "https://example.com/source"
		env.Subject = subjectID
		assert.Error(ValidateStruct(&env), "envelope missing CorrelationID should fail validation")
	})

	t.Run("non-string correlation ID extension does not panic and leaves CorrelationID empty", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		incomingID, err := eventid.New(Prefix)
		req.NoError(err)

		event := cloudevents.NewEvent()
		event.SetID(incomingID)
		event.SetSource("https://example.com/source")
		event.SetType("test.event.v1")
		event.SetExtension(CorrelationIdExtensionKey, int32(42))

		var env Envelope
		req.NotPanics(func() {
			env = NewEnvelopeFromCloudEvent(event)
		})

		assert.Empty(env.CorrelationID)
		assert.Equal(incomingID, env.CausationID)
	})
}

func TestNewEnvelopeFromEnvelope(t *testing.T) {
	assert := a.New(t)
	req := require.New(t)

	parentID, err := eventid.New(Prefix)
	req.NoError(err)
	rootCausationID, err := eventid.New(Prefix)
	req.NoError(err)
	correlationID, err := eventid.New("cor")
	req.NoError(err)
	subjectID, err := eventid.New("sub")
	req.NoError(err)

	parent := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              parentID,
		Source:          "https://example.com/parent-source",
		Subject:         subjectID,
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: DataContentTypeJSON,
		Dataschema:      "https://example.com/schemas/v1",
		CorrelationID:   correlationID,
		CausationID:     rootCausationID,
	}

	child := NewEnvelopeFromEnvelope(parent)

	assert.NotEmpty(child.ID)
	assert.NotEqual(parent.ID, child.ID)
	assert.Equal(parent.ID, child.CausationID, "child CausationID must reference parent ID")
	assert.NotEqual(rootCausationID, child.CausationID)
	assert.Equal(parent.CorrelationID, child.CorrelationID)
	assert.Equal(parent.Dataschema, child.Dataschema)
	assert.Equal(parent.Source, child.Source)
	assert.Equal(parent.Subject, child.Subject)
	assert.NoError(ValidateStruct(&child))
}

func TestEnvelopeValidation(t *testing.T) {
	makeValidEnvelope := func(t *testing.T) Envelope {
		t.Helper()
		req := require.New(t)

		evtID, err := eventid.New(Prefix)
		req.NoError(err)
		subjectID, err := eventid.New("sub")
		req.NoError(err)
		correlationID, err := eventid.New("cor")
		req.NoError(err)
		causationID, err := eventid.New(Prefix)
		req.NoError(err)

		return Envelope{
			SpecVersion:     EnvelopeSpecVersion,
			ID:              evtID,
			Source:          "https://example.com/events",
			Subject:         subjectID,
			Time:            time.Now().UTC().Format(time.RFC3339),
			DataContentType: DataContentTypeJSON,
			Dataschema:      "https://example.com/schemas/event.json",
			CorrelationID:   correlationID,
			CausationID:     causationID,
		}
	}

	t.Run("valid envelope passes validation", func(t *testing.T) {
		assert := a.New(t)
		env := makeValidEnvelope(t)
		assert.NoError(ValidateStruct(&env))
	})

	t.Run("non-evt prefix on ID fails validation", func(t *testing.T) {
		assert := a.New(t)
		req := require.New(t)

		env := makeValidEnvelope(t)
		wrongPrefixID, err := eventid.New("bld")
		req.NoError(err)
		env.ID = wrongPrefixID

		assert.Error(ValidateStruct(&env))
	})

	invalidCases := []struct {
		name   string
		mutate func(env *Envelope)
	}{
		{
			name:   "wrong specversion",
			mutate: func(env *Envelope) { env.SpecVersion = "0.3" },
		},
		{
			name:   "missing source",
			mutate: func(env *Envelope) { env.Source = "" },
		},
		{
			name:   "invalid subject",
			mutate: func(env *Envelope) { env.Subject = "not-an-event-id" },
		},
		{
			name:   "invalid time format",
			mutate: func(env *Envelope) { env.Time = "2026-12-14" },
		},
		{
			name:   "wrong datacontenttype",
			mutate: func(env *Envelope) { env.DataContentType = "text/plain" },
		},
		{
			name:   "invalid dataschema URI",
			mutate: func(env *Envelope) { env.Dataschema = "not a valid uri" },
		},
		{
			name:   "missing correlation ID",
			mutate: func(env *Envelope) { env.CorrelationID = "" },
		},
		{
			name:   "missing causation ID",
			mutate: func(env *Envelope) { env.CausationID = "" },
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			assert := a.New(t)
			env := makeValidEnvelope(t)
			tc.mutate(&env)
			assert.Error(ValidateStruct(&env))
		})
	}
}
