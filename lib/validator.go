package lib

import (
	"fmt"
	"log"
	"reflect"
	"regexp"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/go-playground/validator/v10"
	eventid "github.com/oneweave/event-id"
)

var (
	defaultValidator  = validator.New(validator.WithRequiredStructEnabled())
	dns1123LabelRegex = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

func init() {
	_ = defaultValidator.RegisterValidation("eventid", ValidateEventID)
	_ = defaultValidator.RegisterValidation("notnil", ValidateNotNil)
	_ = defaultValidator.RegisterValidation("dns1123label", ValidateDNS1123Label)
}

// ValidateDNS1123Label validates that a string is a valid RFC 1123 DNS label.
func ValidateDNS1123Label(fl validator.FieldLevel) bool {
	return dns1123LabelRegex.MatchString(fl.Field().String())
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
