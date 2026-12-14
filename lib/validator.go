package lib

import (
	"fmt"
	"log"
	"os"
	"reflect"
	"strings"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/go-playground/validator/v10"
	eventid "github.com/oneweave/event-id"
)

// WarnMissingDataschemaEnvVar enables a temporary rolling-deploy warning mode
// when set to "true" or "1": incoming CloudEvents missing dataschema log a
// warning instead of failing envelope validation. All other required envelope
// attributes and non-empty invalid dataschema values remain strictly validated.
const WarnMissingDataschemaEnvVar = "ONEWEAVE_WARN_MISSING_DATASCHEMA"

func isMissingDataschemaWarningMode() bool {
	v := strings.TrimSpace(os.Getenv(WarnMissingDataschemaEnvVar))
	return strings.EqualFold(v, "true") || v == "1"
}

var defaultValidator = validator.New(validator.WithRequiredStructEnabled())

func init() {
	_ = defaultValidator.RegisterValidation("eventid", ValidateEventID)
	_ = defaultValidator.RegisterValidation("notnil", ValidateNotNil)
}

// ValidateEventID validates that a string is a valid event-id.
func ValidateEventID(fl validator.FieldLevel) bool {
	_, err := eventid.Decode(fl.Field().String(), fl.Param())
	return err == nil
}

// ValidateNotNil validates that a field is not nil (allows empty maps, slices, etc.).
func ValidateNotNil(fl validator.FieldLevel) bool {
	field := fl.Field()
	switch field.Kind() {
	case reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.Interface, reflect.Pointer:
		return !field.IsNil()
	default:
		return !field.IsZero()
	}
}

// ValidateStruct validates any struct using the default validator instance.
func ValidateStruct(s any) error {
	return defaultValidator.Struct(s)
}

// ParseAndValidate decodes a cloudevents.Event into the target event type and validates both the envelope and payload.
func ParseAndValidate[T any](event cloudevents.Event) (T, error) {
	var incomingData T
	if err := event.Validate(); err != nil {
		log.Printf("failed to validate cloud event source=%s id=%s: %v", event.Source(), event.ID(), err)
		return incomingData, fmt.Errorf("validate %s event: %w", event.Type(), err)
	}
	envelope, err := envelopeFromCloudEvent(event)
	if err != nil {
		log.Printf("failed to extract envelope source=%s id=%s: %v", event.Source(), event.ID(), err)
		return incomingData, fmt.Errorf("extract %s envelope: %w", event.Type(), err)
	}
	if envelope.Dataschema == "" && isMissingDataschemaWarningMode() {
		log.Printf("WARNING: incoming event missing dataschema (warning mode enabled) type=%s source=%s id=%s", event.Type(), event.Source(), event.ID())
		if fallback, ok := DefaultDataSchema(event.Type()); ok {
			envelope.Dataschema = fallback
		} else {
			envelope.Dataschema = DefaultDataSchemaPrefix + "unknown"
		}
	}
	if err := ValidateStruct(&envelope); err != nil {
		log.Printf("failed to validate envelope source=%s id=%s: %v", event.Source(), event.ID(), err)
		return incomingData, fmt.Errorf("validate %s envelope: %w", event.Type(), err)
	}
	err = event.DataAs(&incomingData)
	if err != nil {
		log.Printf("failed to decode event source=%s id=%s: %v", event.Source(), event.ID(), err)
		return incomingData, fmt.Errorf("decode %s payload: %w", event.Type(), err)
	}
	if err := ValidateStruct(&incomingData); err != nil {
		return incomingData, err
	}
	return incomingData, nil
}
