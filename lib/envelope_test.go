package lib

import (
	"testing"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewEnvelope_Defaults(t *testing.T) {
	assert := a.New(t)

	env := NewEnvelope()
	assert.Equal(EnvelopeSpecVersion, env.SpecVersion)
	assert.Equal(DataContentTypeJSON, env.DataContentType)
	assert.NotEmpty(env.ID)
	_, err := eventid.Decode(env.ID, Prefix)
	assert.NoError(err)

	_, err = time.Parse(time.RFC3339, env.Time)
	assert.NoError(err)
}

func TestEnvelope_Validation(t *testing.T) {
	validID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(Prefix)
	require.NoError(t, err)
	now := time.Now().UTC().Format(time.RFC3339)

	baseValid := func() Envelope {
		return Envelope{
			SpecVersion:     EnvelopeSpecVersion,
			ID:              validID,
			Source:          "https://oneweave.io/artifact-registry",
			Subject:         "org/my-service/release-1",
			Time:            now,
			DataContentType: DataContentTypeJSON,
			Dataschema:      "https://oneweave.io/schemas/artifact.release.requested.v1",
		}
	}

	tests := []struct {
		name      string
		mutate    func(*Envelope)
		expectErr bool
	}{
		{
			name:      "valid with non-eventid subject and omitted correlation/causation",
			mutate:    func(e *Envelope) {},
			expectErr: false,
		},
		{
			name: "valid with correlationid and causationid",
			mutate: func(e *Envelope) {
				e.CorrelationID = corrID
				e.CausationID = causID
			},
			expectErr: false,
		},
		{
			name: "fails with empty dataschema",
			mutate: func(e *Envelope) {
				e.Dataschema = ""
			},
			expectErr: true,
		},
		{
			name: "fails with non-uri dataschema",
			mutate: func(e *Envelope) {
				e.Dataschema = "not a uri"
			},
			expectErr: true,
		},
		{
			name: "fails with empty subject",
			mutate: func(e *Envelope) {
				e.Subject = ""
			},
			expectErr: true,
		},
		{
			name: "fails with invalid correlationid",
			mutate: func(e *Envelope) {
				e.CorrelationID = "not-an-eventid"
			},
			expectErr: true,
		},
		{
			name: "fails with invalid causationid",
			mutate: func(e *Envelope) {
				e.CausationID = "not-an-eventid"
			},
			expectErr: true,
		},
		{
			name: "fails with invalid specversion",
			mutate: func(e *Envelope) {
				e.SpecVersion = "2.0"
			},
			expectErr: true,
		},
		{
			name: "fails with invalid datacontenttype",
			mutate: func(e *Envelope) {
				e.DataContentType = "text/plain"
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := baseValid()
			tt.mutate(&env)
			err := ValidateStruct(&env)
			if tt.expectErr {
				a.Error(t, err)
			} else {
				a.NoError(t, err)
			}
		})
	}
}

func TestNewEnvelopeFromCloudEvent(t *testing.T) {
	parentID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(Prefix)
	require.NoError(t, err)

	t.Run("copies correlationid, subject, and sets causationid to parent event ID", func(t *testing.T) {
		assert := a.New(t)
		event := cloudevents.NewEvent()
		event.SetID(parentID)
		event.SetSubject("rel_01j9example")
		event.SetExtension(CorrelationIdExtensionKey, corrID)

		env := NewEnvelopeFromCloudEvent(event)
		assert.NotEqual(parentID, env.ID)
		assert.Equal(corrID, env.CorrelationID)
		assert.Equal(parentID, env.CausationID)
		assert.Equal("rel_01j9example", env.Subject)
	})

	t.Run("does not panic when correlationid extension is missing", func(t *testing.T) {
		assert := a.New(t)
		event := cloudevents.NewEvent()
		event.SetID(parentID)
		event.SetSubject("org/service/release-1")

		assert.NotPanics(func() {
			env := NewEnvelopeFromCloudEvent(event)
			assert.Empty(env.CorrelationID)
			assert.Equal(parentID, env.CausationID)
			assert.Equal("org/service/release-1", env.Subject)
		})
	})

	t.Run("does not panic when correlationid extension is nil", func(t *testing.T) {
		assert := a.New(t)
		event := cloudevents.NewEvent()
		event.SetID(parentID)
		event.SetSubject("org/service/release-nil")
		event.SetExtension(CorrelationIdExtensionKey, nil)

		assert.NotPanics(func() {
			env := NewEnvelopeFromCloudEvent(event)
			assert.Empty(env.CorrelationID)
			assert.Equal(parentID, env.CausationID)
			assert.Equal("org/service/release-nil", env.Subject)
		})
	})

	t.Run("does not panic when correlationid extension is non-string", func(t *testing.T) {
		assert := a.New(t)
		event := cloudevents.NewEvent()
		event.SetID(parentID)
		event.SetExtension(CorrelationIdExtensionKey, 12345)

		assert.NotPanics(func() {
			env := NewEnvelopeFromCloudEvent(event)
			assert.Empty(env.CorrelationID)
			assert.Equal(parentID, env.CausationID)
		})
	})
}

func TestNewEnvelopeFromEnvelope(t *testing.T) {
	assert := a.New(t)

	parentID, err := eventid.New(Prefix)
	require.NoError(t, err)
	grandparentID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(Prefix)
	require.NoError(t, err)

	parent := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              parentID,
		Source:          "https://oneweave.io/artifact-registry",
		Subject:         "release-subject",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: DataContentTypeJSON,
		Dataschema:      "https://oneweave.io/schemas/test.v1",
		CorrelationID:   corrID,
		CausationID:     grandparentID,
	}

	child := NewEnvelopeFromEnvelope(parent)
	assert.NotEqual(parent.ID, child.ID)
	assert.Equal(parent.CorrelationID, child.CorrelationID)
	assert.Equal(parent.ID, child.CausationID, "CausationID must be set to parent ID, not parent CausationID")
	assert.Equal(parent.Dataschema, child.Dataschema)
	assert.Equal(parent.Source, child.Source)
	assert.Equal(parent.Subject, child.Subject)
}

func TestCloneSiblingEnvelope(t *testing.T) {
	assert := a.New(t)

	incomingID, err := eventid.New(Prefix)
	require.NoError(t, err)
	templateID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(Prefix)
	require.NoError(t, err)

	template := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              templateID,
		Source:          "oneweave://europe-west3.artifact-registry",
		Subject:         "rel_123",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: DataContentTypeJSON,
		Dataschema:      "uri://oneweave/schemas/events/artifact.release.validated.v1",
		CorrelationID:   corrID,
		CausationID:     incomingID,
	}

	siblingA := CloneSiblingEnvelope(template)
	siblingB := CloneSiblingEnvelope(template)

	assert.NotEqual(template.ID, siblingA.ID)
	assert.NotEqual(template.ID, siblingB.ID)
	assert.NotEqual(siblingA.ID, siblingB.ID)
	assert.Equal(corrID, siblingA.CorrelationID)
	assert.Equal(corrID, siblingB.CorrelationID)
	assert.Equal(incomingID, siblingA.CausationID, "sibling must preserve original CausationID")
	assert.Equal(incomingID, siblingB.CausationID, "sibling must preserve original CausationID")
	assert.Equal(template.Dataschema, siblingA.Dataschema)
	assert.Equal(template.Source, siblingA.Source)
	assert.Equal(template.Subject, siblingA.Subject)
}

func TestCloneEnvelope(t *testing.T) {
	assert := a.New(t)

	incomingID, err := eventid.New(Prefix)
	require.NoError(t, err)
	templateID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(Prefix)
	require.NoError(t, err)

	template := Envelope{
		SpecVersion:     EnvelopeSpecVersion,
		ID:              templateID,
		Source:          "oneweave://europe-west3.artifact-registry",
		Subject:         "rel_123",
		Time:            time.Now().UTC().Format(time.RFC3339),
		DataContentType: DataContentTypeJSON,
		Dataschema:      "uri://oneweave/schemas/events/artifact.release.validated.v1",
		CorrelationID:   corrID,
		CausationID:     incomingID,
	}

	cloned := CloneEnvelope(template)
	assert.NotEqual(template.ID, cloned.ID)
	assert.Equal(corrID, cloned.CorrelationID)
	assert.Equal(incomingID, cloned.CausationID)
	assert.Equal(template.Dataschema, cloned.Dataschema)
	assert.Equal(template.Source, cloned.Source)
	assert.Equal(template.Subject, cloned.Subject)
}
