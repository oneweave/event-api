package lib

import (
	"fmt"
	"log"
	"reflect"
	"time"

	cloudevents "github.com/cloudevents/sdk-go/v2"
)

func NewCloudEventFromEnvelope(envelope *Envelope, eventType, eventSource, dataschema string, payload interface{}) (*cloudevents.Event, error) {
	if envelope == nil {
		return nil, fmt.Errorf("envelope is required to build a cloud event")
	}

	env := *envelope
	if eventSource != "" {
		env.Source = eventSource
	}
	if dataschema != "" {
		env.Dataschema = dataschema
	}
	if env.Dataschema == "" {
		if fallback, ok := DefaultDataSchema(eventType); ok {
			env.Dataschema = fallback
		}
	}

	if err := ValidateStruct(&env); err != nil {
		log.Printf("failed to validate envelope type=%s id=%s: %v", eventType, env.ID, err)
		return nil, fmt.Errorf("validate %s envelope: %w", eventType, err)
	}

	if payload != nil {
		v := reflect.ValueOf(payload)
		if v.Kind() == reflect.Pointer {
			v = v.Elem()
		}
		if v.IsValid() && v.Kind() == reflect.Struct {
			if err := ValidateStruct(payload); err != nil {
				log.Printf("failed to validate payload type=%s id=%s: %v", eventType, env.ID, err)
				return nil, fmt.Errorf("validate %s payload: %w", eventType, err)
			}
		}
	}

	event := cloudevents.NewEvent()
	event.SetID(env.ID)
	event.SetSource(env.Source)
	event.SetSpecVersion(env.SpecVersion)
	event.SetType(eventType)
	event.SetSubject(env.Subject)
	if env.Time != "" {
		eventTime, err := time.Parse(time.RFC3339, env.Time)
		if err != nil {
			log.Printf("failed to parse event time type=%s id=%s time=%s: %v", eventType, env.ID, env.Time, err)
			return nil, fmt.Errorf("parse %s event time: %w", eventType, err)
		}
		event.SetTime(eventTime.UTC())
	}
	event.SetDataContentType(env.DataContentType)
	if env.Dataschema != "" {
		event.SetDataSchema(env.Dataschema)
	}
	if env.CorrelationID != "" {
		event.SetExtension(CorrelationIdExtensionKey, env.CorrelationID)
	}
	if env.CausationID != "" {
		event.SetExtension(CausationIdExtensionKey, env.CausationID)
	}
	if env.TenantID != "" {
		event.SetExtension(TenantIdExtensionKey, env.TenantID)
	}
	if env.Actor != "" {
		event.SetExtension(ActorExtensionKey, env.Actor)
	}
	if err := event.SetData(env.DataContentType, payload); err != nil {
		log.Printf("failed to set event data type=%s id=%s: %v", eventType, env.ID, err)
		return nil, fmt.Errorf("set %s data: %w", eventType, err)
	}
	if err := event.Validate(); err != nil {
		log.Printf("failed to validate event type=%s id=%s: %v", eventType, env.ID, err)
		return nil, fmt.Errorf("validate %s event: %w", eventType, err)
	}
	return &event, nil
}

type CloudEventBuilder struct {
	dataschema   string
	envelope     *Envelope
	eventSource  string
	eventSubject string
	eventType    string
	tenantID     string
	actor        string
	data         interface{}
}

func NewCloudEventBuilder(envelope *Envelope) CloudEventBuilder {
	return CloudEventBuilder{
		envelope: envelope,
	}
}

func (b CloudEventBuilder) WithPayload(data interface{}) CloudEventBuilder {
	b.data = data
	return b
}

func (b CloudEventBuilder) WithEventType(eventType string) CloudEventBuilder {
	b.eventType = eventType
	return b
}

func (b CloudEventBuilder) WithDataSchema(dataschema string) CloudEventBuilder {
	b.dataschema = dataschema
	return b
}

func (b CloudEventBuilder) WithEventSource(eventSource string) CloudEventBuilder {
	b.eventSource = eventSource
	return b
}

func (b CloudEventBuilder) WithSubject(subject string) CloudEventBuilder {
	b.eventSubject = subject
	return b
}

func (b CloudEventBuilder) WithTenantID(tenantID string) CloudEventBuilder {
	b.tenantID = tenantID
	return b
}

func (b CloudEventBuilder) WithActor(actor string) CloudEventBuilder {
	b.actor = actor
	return b
}

func (b CloudEventBuilder) Build() (*cloudevents.Event, error) {
	if b.envelope == nil {
		return nil, fmt.Errorf("envelope is required to build a cloud event")
	}
	if b.eventType == "" {
		return nil, fmt.Errorf("event type is required to build a cloud event")
	}
	if b.data == nil {
		return nil, fmt.Errorf("event data is required to build a cloud event")
	}
	env := *b.envelope
	if b.eventSource != "" {
		env.Source = b.eventSource
	}
	if env.Source == "" {
		return nil, fmt.Errorf("event source is required to build a cloud event")
	}
	if b.eventSubject != "" {
		env.Subject = b.eventSubject
	}
	if b.dataschema != "" {
		env.Dataschema = b.dataschema
	}
	if b.tenantID != "" {
		env.TenantID = b.tenantID
	}
	if b.actor != "" {
		env.Actor = b.actor
	}

	return NewCloudEventFromEnvelope(&env, b.eventType, env.Source, env.Dataschema, b.data)
}
