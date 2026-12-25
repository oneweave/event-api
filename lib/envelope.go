package lib

import (
	"fmt"
	"strings"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	eventid "github.com/oneweave/event-id"
)

const (
	Prefix                    = "evt"
	EnvelopeSpecVersion       = "1.0"
	DataContentTypeJSON       = "application/json"
	CorrelationIdExtensionKey = "correlationid"
	CausationIdExtensionKey   = "causationid"
	TenantIdExtensionKey      = "tenantid"
	ActorExtensionKey         = "actor"
)

type Envelope struct {
	SpecVersion     string `json:"specversion" bson:"spec_version" validate:"required,eq=1.0"`
	ID              string `json:"id" bson:"id" validate:"required,eventid=evt"`
	Source          string `json:"source" bson:"source" validate:"required"`
	Subject         string `json:"subject" bson:"subject" validate:"required"`
	Time            string `json:"time" bson:"time" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
	DataContentType string `json:"datacontenttype" bson:"data_content_type" validate:"required,eq=application/json"`
	Dataschema      string `json:"dataschema" bson:"data_schema" validate:"required,uri"`
	// correlation for cross-service tracing, reuse correlationid from cloudevents extensions
	CorrelationID string `json:"correlationid,omitempty" bson:"correlation_id,omitempty" validate:"omitempty,eventid"`
	// causation for event sourcing and debugging, use event ID as causation ID for traceability
	CausationID string `json:"causationid,omitempty" bson:"causation_id,omitempty" validate:"omitempty,eventid"`
	// tenant identifier required on all platform and service events (enforced via struct-level validation in lib/validator.go)
	TenantID string `json:"tenantid" bson:"tenant_id"`
	// optional actor identifier (e.g., authenticated user or service principal) that initiated the action
	Actor string `json:"actor,omitempty" bson:"actor,omitempty"`
}

func NewEnvelope() Envelope {
	now := time.Now().UTC().Format(time.RFC3339)
	id, _ := eventid.New(Prefix)
	return Envelope{
		ID:              id,
		SpecVersion:     EnvelopeSpecVersion,
		DataContentType: DataContentTypeJSON,
		Time:            now,
	}
}

// NewEnvelopeFromCloudEvent creates a new Envelope
// by copying relevant fields from the provided CloudEvent.
// Use this when you want to create a new event
// based on an existing/incoming CloudEvent
// that is causally related to an existing event
func NewEnvelopeFromCloudEvent(event cloudevents.Event) Envelope {
	extensions := event.Extensions()

	envelope := NewEnvelope()
	if correlationID, ok := extensions[CorrelationIdExtensionKey].(string); ok {
		envelope.CorrelationID = correlationID
	}
	if tenantID, ok := extensions[TenantIdExtensionKey].(string); ok {
		envelope.TenantID = tenantID
	}
	if actor, ok := extensions[ActorExtensionKey].(string); ok {
		envelope.Actor = actor
	}
	envelope.CausationID = event.ID()
	envelope.Subject = event.Subject()
	// we expect type to be set by the sender
	return envelope
}

// NewEnvelopeFromEnvelope creates a new Envelope by copying
// relevant fields from the provided Envelope.
// Use this when you already have an existing Envelope
// and want to create a new event that is causally related to an existing event
func NewEnvelopeFromEnvelope(fromEnvelope Envelope) Envelope {
	envelope := NewEnvelope()
	envelope.CorrelationID = fromEnvelope.CorrelationID
	envelope.CausationID = fromEnvelope.ID
	envelope.TenantID = fromEnvelope.TenantID
	envelope.Actor = fromEnvelope.Actor
	envelope.Dataschema = fromEnvelope.Dataschema
	envelope.Source = fromEnvelope.Source
	envelope.Subject = fromEnvelope.Subject
	// we expect type to be set by the sender
	return envelope
}

// CloneSiblingEnvelope creates a new Envelope by cloning metadata from an
// existing (typically unpublished) template Envelope while generating a fresh
// event ID and timestamp and preserving both CorrelationID and CausationID.
// Use this when emitting one or more sibling events caused by the same
// incoming event.
func CloneSiblingEnvelope(fromEnvelope Envelope) Envelope {
	envelope := NewEnvelope()
	envelope.CorrelationID = fromEnvelope.CorrelationID
	envelope.CausationID = fromEnvelope.CausationID
	envelope.TenantID = fromEnvelope.TenantID
	envelope.Actor = fromEnvelope.Actor
	envelope.Dataschema = fromEnvelope.Dataschema
	envelope.Source = fromEnvelope.Source
	envelope.Subject = fromEnvelope.Subject
	// we expect type to be set by the sender
	return envelope
}

// envelopeFromCloudEvent extracts the CloudEvent envelope attributes into an Envelope struct for validation.
func envelopeFromCloudEvent(event cloudevents.Event) (Envelope, error) {
	envelope := Envelope{
		SpecVersion:     event.SpecVersion(),
		ID:              event.ID(),
		Source:          event.Source(),
		Subject:         event.Subject(),
		DataContentType: event.DataContentType(),
		Dataschema:      event.DataSchema(),
	}
	if !event.Time().IsZero() {
		envelope.Time = event.Time().UTC().Format(time.RFC3339)
	}

	extensions := event.Extensions()
	if rawCorr, exists := extensions[CorrelationIdExtensionKey]; exists && rawCorr != nil {
		corrID, ok := rawCorr.(string)
		if !ok {
			return Envelope{}, fmt.Errorf("invalid %s extension type %T: expected string", CorrelationIdExtensionKey, rawCorr)
		}
		envelope.CorrelationID = corrID
	}
	if rawCaus, exists := extensions[CausationIdExtensionKey]; exists && rawCaus != nil {
		causID, ok := rawCaus.(string)
		if !ok {
			return Envelope{}, fmt.Errorf("invalid %s extension type %T: expected string", CausationIdExtensionKey, rawCaus)
		}
		envelope.CausationID = causID
	}
	if rawTenant, exists := extensions[TenantIdExtensionKey]; exists && rawTenant != nil {
		tenantID, ok := rawTenant.(string)
		if !ok {
			return Envelope{}, fmt.Errorf("invalid %s extension type %T: expected string", TenantIdExtensionKey, rawTenant)
		}
		envelope.TenantID = tenantID
	}
	if rawActor, exists := extensions[ActorExtensionKey]; exists && rawActor != nil {
		actor, ok := rawActor.(string)
		if !ok {
			return Envelope{}, fmt.Errorf("invalid %s extension type %T: expected string", ActorExtensionKey, rawActor)
		}
		if strings.TrimSpace(actor) == "" {
			return Envelope{}, fmt.Errorf("invalid %s extension value: must be a non-empty string", ActorExtensionKey)
		}
		envelope.Actor = actor
	}

	return envelope, nil
}
