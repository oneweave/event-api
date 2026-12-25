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
			TenantID:        "tnt_test",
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
			name: "fails with empty tenantid",
			mutate: func(e *Envelope) {
				e.TenantID = ""
			},
			expectErr: true,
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
		{
			name: "valid with non-empty actor",
			mutate: func(e *Envelope) {
				e.Actor = "usr_01j9example"
			},
			expectErr: false,
		},
		{
			name: "fails with whitespace-only actor",
			mutate: func(e *Envelope) {
				e.Actor = "   "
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

	t.Run("copies correlationid, tenantid, subject, and sets causationid to parent event ID", func(t *testing.T) {
		assert := a.New(t)
		event := cloudevents.NewEvent()
		event.SetID(parentID)
		event.SetSubject("rel_01j9example")
		event.SetExtension(CorrelationIdExtensionKey, corrID)
		event.SetExtension(TenantIdExtensionKey, "tnt_01j9example")
		event.SetExtension(ActorExtensionKey, "usr_01j9example")

		env := NewEnvelopeFromCloudEvent(event)
		assert.NotEqual(parentID, env.ID)
		assert.Equal(corrID, env.CorrelationID)
		assert.Equal("tnt_01j9example", env.TenantID)
		assert.Equal("usr_01j9example", env.Actor)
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
		TenantID:        "tnt_parent",
		Actor:           "usr_parent",
	}

	child := NewEnvelopeFromEnvelope(parent)
	assert.NotEqual(parent.ID, child.ID)
	assert.Equal(parent.CorrelationID, child.CorrelationID)
	assert.Equal(parent.ID, child.CausationID, "CausationID must be set to parent ID, not parent CausationID")
	assert.Equal(parent.TenantID, child.TenantID)
	assert.Equal(parent.Actor, child.Actor)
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
		TenantID:        "tnt_sibling",
		Actor:           "usr_sibling",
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
	assert.Equal(template.TenantID, siblingA.TenantID)
	assert.Equal(template.TenantID, siblingB.TenantID)
	assert.Equal(template.Actor, siblingA.Actor)
	assert.Equal(template.Actor, siblingB.Actor)
	assert.Equal(template.Dataschema, siblingA.Dataschema)
	assert.Equal(template.Source, siblingA.Source)
	assert.Equal(template.Subject, siblingA.Subject)
}

func TestEnvelopeFromCloudEvent_Actor(t *testing.T) {
	validID, err := eventid.New(Prefix)
	require.NoError(t, err)

	newBaseEvent := func() cloudevents.Event {
		event := cloudevents.NewEvent()
		event.SetID(validID)
		event.SetSource("oneweave://europe-west3.artifact-registry")
		event.SetSubject("rel_01j9example")
		event.SetType("artifact.release.created.v1")
		event.SetTime(time.Now().UTC())
		event.SetDataSchema("uri://oneweave/schemas/events/artifact.release.created.v1")
		event.SetExtension(TenantIdExtensionKey, "tnt_01j9example")
		return event
	}

	t.Run("extracts valid actor extension", func(t *testing.T) {
		event := newBaseEvent()
		event.SetExtension(ActorExtensionKey, "usr_01j9example")

		env, err := envelopeFromCloudEvent(event)
		require.NoError(t, err)
		a.Equal(t, "usr_01j9example", env.Actor)
	})

	t.Run("leaves actor empty when omitted", func(t *testing.T) {
		event := newBaseEvent()

		env, err := envelopeFromCloudEvent(event)
		require.NoError(t, err)
		a.Empty(t, env.Actor)
	})

	t.Run("rejects non-string actor extension", func(t *testing.T) {
		event := newBaseEvent()
		event.SetExtension(ActorExtensionKey, 12345)

		_, err := envelopeFromCloudEvent(event)
		a.Error(t, err)
	})

	t.Run("rejects empty string actor extension", func(t *testing.T) {
		event := newBaseEvent()
		event.SetExtension(ActorExtensionKey, "")

		_, err := envelopeFromCloudEvent(event)
		a.Error(t, err)
	})

	t.Run("rejects whitespace-only actor extension", func(t *testing.T) {
		event := newBaseEvent()
		event.SetExtension(ActorExtensionKey, "   ")

		_, err := envelopeFromCloudEvent(event)
		a.Error(t, err)
	})
}
