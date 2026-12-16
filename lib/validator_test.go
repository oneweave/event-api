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
		event.SetExtension(TenantIdExtensionKey, "tnt_test")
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

	t.Run("rejects each missing required CloudEvent envelope attribute", func(t *testing.T) {
		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}

		cases := []struct {
			name   string
			mutate func(*cloudevents.Event)
		}{
			{
				name: "missing specversion",
				mutate: func(e *cloudevents.Event) {
					e.SetSpecVersion("")
				},
			},
			{
				name: "missing id",
				mutate: func(e *cloudevents.Event) {
					e.SetID("")
				},
			},
			{
				name: "missing source",
				mutate: func(e *cloudevents.Event) {
					e.SetSource("")
				},
			},
			{
				name: "missing subject",
				mutate: func(e *cloudevents.Event) {
					e.SetSubject("")
				},
			},
			{
				name: "missing time",
				mutate: func(e *cloudevents.Event) {
					e.SetTime(time.Time{})
				},
			},
			{
				name: "missing datacontenttype",
				mutate: func(e *cloudevents.Event) {
					e.SetDataContentType("")
				},
			},
			{
				name: "missing dataschema",
				mutate: func(e *cloudevents.Event) {
					e.SetDataSchema("")
				},
			},
			{
				name: "missing tenantid",
				mutate: func(e *cloudevents.Event) {
					e.SetExtension(TenantIdExtensionKey, nil)
				},
			},
			{
				name: "non-string tenantid",
				mutate: func(e *cloudevents.Event) {
					e.SetExtension(TenantIdExtensionKey, 12345)
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				event := newValidEvent(payload)
				tc.mutate(&event)
				_, err := ParseAndValidate[TestStruct](event)
				a.Error(t, err)
			})
		}
	})

	t.Run("warning mode allows missing dataschema but still rejects invalid dataschema and other missing fields", func(t *testing.T) {
		t.Setenv(WarnMissingDataschemaEnvVar, "true")

		payload := TestStruct{
			ID:    validID,
			Email: "hello@oneweave.io",
		}

		missingSchemaEvent := newValidEvent(payload)
		missingSchemaEvent.SetDataSchema("")
		decoded, err := ParseAndValidate[TestStruct](missingSchemaEvent)
		require.NoError(t, err)
		a.Equal(t, validID, decoded.ID)

		invalidSchemaEvent := newValidEvent(payload)
		invalidSchemaEvent.SetDataSchema("not a valid uri")
		_, err = ParseAndValidate[TestStruct](invalidSchemaEvent)
		a.Error(t, err)

		missingSubjectEvent := newValidEvent(payload)
		missingSubjectEvent.SetDataSchema("")
		missingSubjectEvent.SetSubject("")
		_, err = ParseAndValidate[TestStruct](missingSubjectEvent)
		a.Error(t, err)
	})
}

func TestPluginManifestValidation_EmptyArrays(t *testing.T) {
	// Create a default valid manifest
	manifest := NewPluginManifest()
	manifest.Metadata.Namespace = "test-ns"
	manifest.Metadata.Name = "test-svc"
	manifest.Metadata.Version = "1.0.0"
	manifest.Metadata.Owner = strPtr("platform-team")
	manifest.Metadata.Documentation = "https://docs.oneweave.io/services/test-svc"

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
		manifest.Metadata.Owner = strPtr("platform-team")
		manifest.Metadata.Documentation = "https://docs.oneweave.io/services/canary"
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
		event.SetExtension(TenantIdExtensionKey, "tnt_test")
		require.NoError(t, event.SetData(cloudevents.ApplicationJSON, manifest))

		_, err = ParseAndValidate[PluginManifest](event)
		assert.Error(err)
		assert.Contains(err.Error(), "dns1123label")
	})
}

func newTestCloudEvent(t *testing.T, payload any) cloudevents.Event {
	t.Helper()
	validID, err := eventid.New("evt")
	require.NoError(t, err)

	event := cloudevents.NewEvent()
	event.SetID(validID)
	event.SetSource("test-source")
	event.SetSubject("org/service/item-1")
	event.SetType("test.event.v1")
	event.SetTime(time.Now().UTC())
	event.SetDataSchema("https://oneweave.io/schemas/test.event.v1")
	event.SetExtension(TenantIdExtensionKey, "tnt_test")
	require.NoError(t, event.SetData(cloudevents.ApplicationJSON, payload))
	return event
}

func TestReleaseSourceRepositoryValidation(t *testing.T) {
	tests := []struct {
		name        string
		protocol    string
		url         string
		expectError bool
	}{
		// Valid URLs
		{name: "valid https URL", protocol: "https", url: "https://github.com/oneweave/example.git", expectError: false},
		{name: "valid https URL with port", protocol: "https", url: "https://git.example.com:8443/oneweave/example.git", expectError: false},
		{name: "valid https URL with public IPv4", protocol: "https", url: "https://93.184.216.34/oneweave/example.git", expectError: false},
		{name: "valid https URL with public IPv6", protocol: "https", url: "https://[2606:2800:220:1:248:1893:25c8:1946]/oneweave/example.git", expectError: false},
		{name: "valid https URL with single trailing dot", protocol: "https", url: "https://github.com./oneweave/example.git", expectError: false},
		{name: "valid https URL with public domain containing internal substring", protocol: "https", url: "https://corp.example.com/oneweave/example.git", expectError: false},
		{name: "valid ssh URL", protocol: "ssh", url: "ssh://git@github.com/oneweave/example.git", expectError: false},
		{name: "valid ssh URL with port", protocol: "ssh", url: "ssh://git@github.com:22/oneweave/example.git", expectError: false},
		{name: "valid SCP-style ssh URL", protocol: "ssh", url: "git@github.com:oneweave/example.git", expectError: false},
		{name: "valid SCP-style ssh URL with bracketed host and port", protocol: "ssh", url: "git@[github.com:22]:org/repo.git", expectError: false},
		{name: "valid SCP-style ssh URL with bracketed host and min port", protocol: "ssh", url: "git@[github.com:1]:org/repo.git", expectError: false},
		{name: "valid SCP-style ssh URL with bracketed host and max port", protocol: "ssh", url: "git@[github.com:65535]:org/repo.git", expectError: false},
		{name: "valid SCP-style ssh URL with bracketed public IPv4", protocol: "ssh", url: "git@[93.184.216.34]:org/repo.git", expectError: false},
		{name: "valid SCP-style ssh URL with bracketed public IPv4 and port", protocol: "ssh", url: "git@[93.184.216.34:2222]:org/repo.git", expectError: false},
		{name: "valid SCP-style ssh URL with public IPv6", protocol: "ssh", url: "git@[2606:2800:220:1:248:1893:25c8:1946]:oneweave/example.git", expectError: false},
		{name: "valid git URL", protocol: "git", url: "git://github.com/oneweave/example.git", expectError: false},

		// Scheme mismatches & disallowed schemes
		{name: "https protocol with file scheme", protocol: "https", url: "file:///tmp/canary-local-repo", expectError: true},
		{name: "https protocol with http scheme", protocol: "https", url: "http://github.com/oneweave/example.git", expectError: true},
		{name: "https protocol with ssh scheme", protocol: "https", url: "ssh://git@github.com/oneweave/example.git", expectError: true},
		{name: "https protocol with git scheme", protocol: "https", url: "git://github.com/oneweave/example.git", expectError: true},
		{name: "https protocol with ext helper", protocol: "https", url: "ext::sh -c id", expectError: true},
		{name: "https protocol with opaque URL", protocol: "https", url: "https:github.com/oneweave/example.git", expectError: true},
		{name: "https protocol with empty host", protocol: "https", url: "https:///oneweave/example.git", expectError: true},
		{name: "ssh protocol with file scheme", protocol: "ssh", url: "file:///tmp/canary-local-repo", expectError: true},
		{name: "ssh protocol with https scheme", protocol: "ssh", url: "https://github.com/oneweave/example.git", expectError: true},
		{name: "ssh protocol with ext helper", protocol: "ssh", url: "ext::sh -c id", expectError: true},
		{name: "ssh protocol with leading dash", protocol: "ssh", url: "-git@github.com:oneweave/example.git", expectError: true},
		{name: "ssh protocol with leading dash in userinfo", protocol: "ssh", url: "ssh://-oProxyCommand=id@github.com/org/repo.git", expectError: true},
		{name: "ssh protocol with whitespace", protocol: "ssh", url: "git@github.com:oneweave/example repo.git", expectError: true},
		{name: "ssh SCP-style missing path", protocol: "ssh", url: "git@github.com:", expectError: true},
		{name: "ssh SCP-style missing user", protocol: "ssh", url: "@github.com:oneweave/example.git", expectError: true},
		{name: "ssh SCP-style missing host", protocol: "ssh", url: "git@:oneweave/example.git", expectError: true},
		{name: "git protocol with https scheme", protocol: "git", url: "https://github.com/oneweave/example.git", expectError: true},
		{name: "git protocol with file scheme", protocol: "git", url: "file:///tmp/repo", expectError: true},
		{name: "git protocol with empty host", protocol: "git", url: "git:///org/repo.git", expectError: true},

		// Localhost, loopback, link-local, private, and unspecified IP blocking
		{name: "localhost hostname", protocol: "https", url: "https://localhost/org/repo.git", expectError: true},
		{name: "localhost with trailing dot", protocol: "https", url: "https://localhost./org/repo.git", expectError: true},
		{name: "subdomain of localhost", protocol: "https", url: "https://git.localhost/org/repo.git", expectError: true},
		{name: "IPv4 loopback", protocol: "https", url: "https://127.0.0.1/org/repo.git", expectError: true},
		{name: "IPv4 loopback range", protocol: "https", url: "https://127.10.20.30/org/repo.git", expectError: true},
		{name: "IPv6 loopback", protocol: "https", url: "https://[::1]/org/repo.git", expectError: true},
		{name: "IPv4-mapped IPv6 loopback", protocol: "https", url: "https://[::ffff:127.0.0.1]/org/repo.git", expectError: true},
		{name: "cloud metadata link-local IP", protocol: "https", url: "https://169.254.169.254/latest/meta-data/", expectError: true},
		{name: "IPv4-mapped IPv6 cloud metadata", protocol: "https", url: "https://[::ffff:169.254.169.254]/latest/meta-data/", expectError: true},
		{name: "IPv6 link-local", protocol: "https", url: "https://[fe80::1]/org/repo.git", expectError: true},
		{name: "RFC1918 10.0.0.0/8", protocol: "https", url: "https://10.0.0.1/org/repo.git", expectError: true},
		{name: "RFC1918 172.16.0.0/12", protocol: "https", url: "https://172.16.0.1/org/repo.git", expectError: true},
		{name: "RFC1918 192.168.0.0/16", protocol: "https", url: "https://192.168.1.1/org/repo.git", expectError: true},
		{name: "IPv6 ULA private", protocol: "https", url: "https://[fc00::1]/org/repo.git", expectError: true},
		{name: "unspecified IPv4", protocol: "https", url: "https://0.0.0.0/org/repo.git", expectError: true},
		{name: "unspecified IPv6", protocol: "https", url: "https://[::]/org/repo.git", expectError: true},
		{name: "CGNAT IPv4", protocol: "https", url: "https://100.64.0.1/org/repo.git", expectError: true},
		{name: "decimal IPv4 bypass", protocol: "https", url: "https://2130706433/org/repo.git", expectError: true},
		{name: "octal IPv4 bypass", protocol: "https", url: "https://0177.0.0.1/org/repo.git", expectError: true},
		{name: "hex IPv4 bypass", protocol: "https", url: "https://0x7f000001/org/repo.git", expectError: true},
		{name: "short IPv4 bypass", protocol: "https", url: "https://127.1/org/repo.git", expectError: true},
		{name: "SCP-style SSH with loopback", protocol: "ssh", url: "git@127.0.0.1:org/repo.git", expectError: true},
		{name: "SCP-style SSH with localhost", protocol: "ssh", url: "git@localhost:org/repo.git", expectError: true},
		{name: "SCP-style SSH with IPv6 loopback", protocol: "ssh", url: "git@[::1]:org/repo.git", expectError: true},
		{name: "git protocol with private IP", protocol: "git", url: "git://10.1.2.3/org/repo.git", expectError: true},

		// Cloud metadata hostnames across protocols, case, and trailing dots
		{name: "GCP metadata.google.internal https", protocol: "https", url: "https://metadata.google.internal/computeMetadata/v1/", expectError: true},
		{name: "GCP metadata.google.internal git", protocol: "git", url: "git://metadata.google.internal/repo.git", expectError: true},
		{name: "GCP metadata.google.internal ssh URL", protocol: "ssh", url: "ssh://git@metadata.google.internal/repo.git", expectError: true},
		{name: "GCP metadata.google.internal SCP-style ssh", protocol: "ssh", url: "git@metadata.google.internal:org/repo.git", expectError: true},
		{name: "GCP metadata.google.internal subdomain", protocol: "https", url: "https://v1.metadata.google.internal/repo.git", expectError: true},
		{name: "GCP metadata.google.internal uppercase and trailing dot", protocol: "https", url: "https://METADATA.GOOGLE.INTERNAL./computeMetadata/v1/", expectError: true},
		{name: "GCP metadata.google.internal multiple trailing dots", protocol: "https", url: "https://metadata.google.internal../computeMetadata/v1/", expectError: true},
		{name: "GCP metadata.goog https", protocol: "https", url: "https://metadata.goog/computeMetadata/v1/", expectError: true},
		{name: "GCP metadata.goog subdomain", protocol: "https", url: "https://sub.metadata.goog/repo.git", expectError: true},
		{name: "GCP metadata.goog uppercase and trailing dot", protocol: "git", url: "git://METADATA.GOOG./repo.git", expectError: true},
		{name: "GCP metadata.goog SCP-style ssh", protocol: "ssh", url: "git@metadata.goog:org/repo.git", expectError: true},
		{name: "AWS instance-data single label", protocol: "https", url: "https://instance-data/latest/meta-data/", expectError: true},
		{name: "AWS instance-data subdomain", protocol: "https", url: "https://sub.instance-data/latest/meta-data/", expectError: true},
		{name: "AWS instance-data.ec2.internal", protocol: "https", url: "https://instance-data.ec2.internal/latest/meta-data/", expectError: true},

		// Single-label hostnames across protocols
		{name: "single-label metadata https", protocol: "https", url: "https://metadata/computeMetadata/v1/", expectError: true},
		{name: "single-label metadata trailing dot", protocol: "https", url: "https://metadata./computeMetadata/v1/", expectError: true},
		{name: "single-label redis git", protocol: "git", url: "git://redis/repo.git", expectError: true},
		{name: "single-label artifact-registry ssh URL", protocol: "ssh", url: "ssh://git@artifact-registry/repo.git", expectError: true},
		{name: "single-label artifact-registry SCP-style ssh", protocol: "ssh", url: "git@artifact-registry:org/repo.git", expectError: true},

		// Reserved private and internal DNS suffixes across protocols
		{name: "internal suffix https", protocol: "https", url: "https://svc.internal/repo.git", expectError: true},
		{name: "internal suffix uppercase trailing dot", protocol: "https", url: "https://SVC.INTERNAL./repo.git", expectError: true},
		{name: "local suffix https", protocol: "https", url: "https://internal-svc.local/repo.git", expectError: true},
		{name: "local suffix git", protocol: "git", url: "git://internal-svc.local/repo.git", expectError: true},
		{name: "local suffix ssh URL", protocol: "ssh", url: "ssh://git@internal-svc.local/repo.git", expectError: true},
		{name: "local suffix SCP-style ssh", protocol: "ssh", url: "git@internal-svc.local:org/repo.git", expectError: true},
		{name: "cluster.local suffix https", protocol: "https", url: "https://artifact-registry.default.svc.cluster.local/repo.git", expectError: true},
		{name: "localdomain suffix https", protocol: "https", url: "https://host.localdomain/repo.git", expectError: true},
		{name: "localhost suffix uppercase trailing dot", protocol: "https", url: "https://GIT.LOCALHOST./repo.git", expectError: true},
		{name: "home.arpa suffix https", protocol: "https", url: "https://router.home.arpa/repo.git", expectError: true},
		{name: "arpa suffix https", protocol: "https", url: "https://1.0.0.127.in-addr.arpa/repo.git", expectError: true},
		{name: "corp suffix https", protocol: "https", url: "https://git.corp/repo.git", expectError: true},
		{name: "lan suffix https", protocol: "https", url: "https://nas.lan/repo.git", expectError: true},
		{name: "intranet suffix https", protocol: "https", url: "https://git.intranet/repo.git", expectError: true},
		{name: "private suffix https", protocol: "https", url: "https://repo.private/repo.git", expectError: true},

		// Malformed DNS labels and invalid characters
		{name: "empty label double dot", protocol: "https", url: "https://a..example.com/repo.git", expectError: true},
		{name: "multiple trailing dots", protocol: "https", url: "https://github.com../oneweave/example.git", expectError: true},
		{name: "leading dot hostname", protocol: "https", url: "https://.github.com/oneweave/example.git", expectError: true},
		{name: "underscore in hostname", protocol: "https", url: "https://bad_host.example.com/repo.git", expectError: true},
		{name: "label ending with hyphen", protocol: "https", url: "https://bad-.example.com/repo.git", expectError: true},
		{name: "SCP-style ssh with invalid hostname char", protocol: "ssh", url: "git@bad_host.example.com:org/repo.git", expectError: true},

		// Bracketed SCP-style SSH blocked hosts and ports
		{name: "SCP-style SSH with bracketed IPv4 loopback", protocol: "ssh", url: "git@[127.0.0.1]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed IPv4 loopback and port", protocol: "ssh", url: "git@[127.0.0.1:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed cloud metadata IP and port", protocol: "ssh", url: "git@[169.254.169.254:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed localhost and port", protocol: "ssh", url: "git@[localhost:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed trailing-dot localhost and port", protocol: "ssh", url: "git@[localhost.:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed RFC1918 IP and port", protocol: "ssh", url: "git@[10.0.0.1:2222]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed unspecified IPv4 and port", protocol: "ssh", url: "git@[0.0.0.0:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed decimal IPv4 and port", protocol: "ssh", url: "git@[2130706433:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed hex IPv4 and port", protocol: "ssh", url: "git@[0x7f000001:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bracketed GCP metadata host and port", protocol: "ssh", url: "git@[metadata.google.internal:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with full-form IPv6 loopback", protocol: "ssh", url: "git@[0:0:0:0:0:0:0:1]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with full-form IPv4-mapped IPv6 loopback", protocol: "ssh", url: "git@[0:0:0:0:0:ffff:127.0.0.1]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with full-form IPv6 link-local", protocol: "ssh", url: "git@[fe80:0:0:0:0:0:0:1]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with full-form IPv6 link-local and zone ID", protocol: "ssh", url: "git@[fe80:0:0:0:0:0:0:1%eth0]:org/repo.git", expectError: true},

		// Malformed bracketed SCP-style SSH authorities and ports
		{name: "SCP-style SSH with empty port", protocol: "ssh", url: "git@[github.com:]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with zero port", protocol: "ssh", url: "git@[github.com:0]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with leading-zero port", protocol: "ssh", url: "git@[github.com:022]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with signed port", protocol: "ssh", url: "git@[github.com:+22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with out-of-range port", protocol: "ssh", url: "git@[github.com:99999]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with port 65536", protocol: "ssh", url: "git@[github.com:65536]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with non-numeric port", protocol: "ssh", url: "git@[github.com:ssh]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with empty bracketed host", protocol: "ssh", url: "git@[:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with bare bracketed hostname", protocol: "ssh", url: "git@[github.com]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with extra opening bracket", protocol: "ssh", url: "git@[[github.com]:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with extra closing bracket", protocol: "ssh", url: "git@[github.com:22]]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with at-sign in bracketed host", protocol: "ssh", url: "git@[user@github.com:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with slash in bracketed host", protocol: "ssh", url: "git@[github.com/path:22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with unparseable colons in bracketed host", protocol: "ssh", url: "git@[a:b:c]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with whitespace in bracketed host", protocol: "ssh", url: "git@[github.com :22]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with stray closing bracket in host", protocol: "ssh", url: "git@github.com]:org/repo.git", expectError: true},
		{name: "SCP-style SSH with stray opening bracket in host", protocol: "ssh", url: "git@foo[bar.com:org/repo.git", expectError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert := a.New(t)
			repo := ReleaseSourceRepository{
				Kind:     "git",
				Protocol: tc.protocol,
				URL:      tc.url,
			}

			structErr := ValidateStruct(&repo)
			_, parseErr := ParseAndValidate[ReleaseSourceRepository](newTestCloudEvent(t, repo))

			if tc.expectError {
				assert.Error(structErr, "ValidateStruct should reject %q (%s)", tc.url, tc.protocol)
				assert.Error(parseErr, "ParseAndValidate should reject %q (%s)", tc.url, tc.protocol)
			} else {
				assert.NoError(structErr, "ValidateStruct should accept %q (%s)", tc.url, tc.protocol)
				assert.NoError(parseErr, "ParseAndValidate should accept %q (%s)", tc.url, tc.protocol)
			}
		})
	}
}

func TestIsSafeRepoHostRejectsNonIPColonsAndBrackets(t *testing.T) {
	assert := a.New(t)
	for _, host := range []string{
		"127.0.0.1:22",
		"github.com:22",
		"localhost:22",
		"[github.com]",
		"[2606:2800:220:1:248:1893:25c8:1946]",
		"github.com]",
		"a:b:c",
	} {
		assert.False(isSafeRepoHost(host), "isSafeRepoHost should reject %q", host)
	}
}

func TestReleaseSourceValidation(t *testing.T) {
	baseValid := func() ReleaseSource {
		src := NewReleaseSource()
		src.Repository.URL = "https://github.com/oneweave/example.git"
		src.SourceRevision = "main"
		return src
	}

	tests := []struct {
		name        string
		mutate      func(*ReleaseSource)
		expectError bool
	}{
		// Valid cases
		{name: "default valid ReleaseSource", mutate: func(s *ReleaseSource) {}, expectError: false},
		{name: "valid nested relative paths", mutate: func(s *ReleaseSource) {
			s.ManifestFilePath = strPtr("sub/dir/weave.yaml")
			s.DockerContextPath = strPtr("sub/dir")
			s.DockerfilePath = strPtr("sub/dir/Dockerfile")
		}, expectError: false},
		{name: "valid dot relative paths", mutate: func(s *ReleaseSource) {
			s.ManifestFilePath = strPtr("weave.yaml")
			s.DockerContextPath = strPtr(".")
			s.DockerfilePath = strPtr("Dockerfile")
		}, expectError: false},
		{name: "valid nil optional paths and ref", mutate: func(s *ReleaseSource) {
			s.SourceRevisionRef = nil
			s.ManifestFilePath = nil
			s.DockerContextPath = nil
			s.DockerfilePath = nil
		}, expectError: false},
		{name: "valid commit SHA and refs/heads/main", mutate: func(s *ReleaseSource) {
			s.SourceRevision = "0123456789abcdef0123456789abcdef01234567"
			s.SourceRevisionRef = strPtr("refs/heads/main")
		}, expectError: false},

		{name: "valid path with internal space", mutate: func(s *ReleaseSource) {
			s.ManifestFilePath = strPtr("my dir/weave.yaml")
			s.DockerContextPath = strPtr("my dir")
			s.DockerfilePath = strPtr("my dir/Dockerfile")
		}, expectError: false},

		// Invalid relative paths
		{name: "empty non-nil manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("") }, expectError: true},
		{name: "whitespace-only manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("   ") }, expectError: true},
		{name: "leading whitespace absolute manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr(" /tmp/canary.yaml") }, expectError: true},
		{name: "leading tab absolute manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("\t/etc/hosts") }, expectError: true},
		{name: "leading whitespace relative manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr(" weave.yaml") }, expectError: true},
		{name: "trailing whitespace relative manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("weave.yaml ") }, expectError: true},
		{name: "unicode NBSP leading whitespace manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("\u00a0weave.yaml") }, expectError: true},
		{name: "leading whitespace dotdot dockerfilePath", mutate: func(s *ReleaseSource) { s.DockerfilePath = strPtr(" ..") }, expectError: true},
		{name: "trailing whitespace dotdot dockerfilePath", mutate: func(s *ReleaseSource) { s.DockerfilePath = strPtr(".. ") }, expectError: true},
		{name: "leading whitespace traversal manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr(" ../canary.yaml") }, expectError: true},
		{name: "segment padded dotdot manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("sub/ ..") }, expectError: true},
		{name: "segment trailing-padded dotdot manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("sub/.. /weave.yaml") }, expectError: true},
		{name: "whitespace-only segment manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("sub/ /weave.yaml") }, expectError: true},
		{name: "leading double-dash dockerContextPath", mutate: func(s *ReleaseSource) { s.DockerContextPath = strPtr("--canary-flag") }, expectError: true},
		{name: "leading single-dash dockerContextPath", mutate: func(s *ReleaseSource) { s.DockerContextPath = strPtr("-f") }, expectError: true},
		{name: "dot-slash leading-dash dockerContextPath", mutate: func(s *ReleaseSource) { s.DockerContextPath = strPtr("./--canary-flag") }, expectError: true},
		{name: "dot-slash single-dash dockerContextPath", mutate: func(s *ReleaseSource) { s.DockerContextPath = strPtr("./-f") }, expectError: true},
		{name: "dot-slash space leading-dash dockerContextPath", mutate: func(s *ReleaseSource) { s.DockerContextPath = strPtr("./ -f") }, expectError: true},
		{name: "leading-dash manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("--canary-flag") }, expectError: true},
		{name: "leading-dash dockerfilePath", mutate: func(s *ReleaseSource) { s.DockerfilePath = strPtr("-f") }, expectError: true},
		{name: "traversal manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("../../canary.yaml") }, expectError: true},
		{name: "embedded traversal manifestFilePath", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr("sub/../weave.yaml") }, expectError: true},
		{name: "absolute dockerContextPath", mutate: func(s *ReleaseSource) { s.DockerContextPath = strPtr("/tmp/canary-ctx") }, expectError: true},
		{name: "backslash dockerfilePath", mutate: func(s *ReleaseSource) { s.DockerfilePath = strPtr(`sub\Dockerfile`) }, expectError: true},
		{name: "NUL byte in dockerfilePath", mutate: func(s *ReleaseSource) { s.DockerfilePath = strPtr("Dockerfile\x00.txt") }, expectError: true},
		{name: "traversal dockerfilePath", mutate: func(s *ReleaseSource) { s.DockerfilePath = strPtr("../../Dockerfile") }, expectError: true},

		// Invalid git refs
		{name: "leading-dash sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "-main" }, expectError: true},
		{name: "option-injection sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "--upload-pack=canary" }, expectError: true},
		{name: "dotdot in sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "../../canary-ref" }, expectError: true},
		{name: "range dotdot in sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "main..develop" }, expectError: true},
		{name: "reflog syntax in sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "HEAD@{1}" }, expectError: true},
		{name: "whitespace in sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "main branch" }, expectError: true},
		{name: "control char in sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "main\n" }, expectError: true},
		{name: "NUL byte in sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = "main\x00" }, expectError: true},
		{name: "backslash in sourceRevision", mutate: func(s *ReleaseSource) { s.SourceRevision = `refs\heads\main` }, expectError: true},
		{name: "leading-dash sourceRevisionRef", mutate: func(s *ReleaseSource) { s.SourceRevisionRef = strPtr("--upload-pack=canary") }, expectError: true},
		{name: "dotdot in sourceRevisionRef", mutate: func(s *ReleaseSource) { s.SourceRevisionRef = strPtr("refs/heads/../../main") }, expectError: true},
		{name: "reflog syntax in sourceRevisionRef", mutate: func(s *ReleaseSource) { s.SourceRevisionRef = strPtr("refs/heads/main@{0}") }, expectError: true},
		{name: "whitespace in sourceRevisionRef", mutate: func(s *ReleaseSource) { s.SourceRevisionRef = strPtr("refs/heads/my branch") }, expectError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert := a.New(t)
			src := baseValid()
			tc.mutate(&src)

			structErr := ValidateStruct(&src)
			_, parseErr := ParseAndValidate[ReleaseSource](newTestCloudEvent(t, src))

			if tc.expectError {
				assert.Error(structErr)
				assert.Error(parseErr)
			} else {
				assert.NoError(structErr)
				assert.NoError(parseErr)
			}
		})
	}
}

func TestArtifactSourceValidation(t *testing.T) {
	baseValid := func() ArtifactSource {
		src := NewArtifactSource()
		src.Repository.URL = "https://github.com/oneweave/example.git"
		return src
	}

	tests := []struct {
		name        string
		mutate      func(*ArtifactSource)
		expectError bool
	}{
		{name: "default valid ArtifactSource", mutate: func(s *ArtifactSource) {}, expectError: false},
		{name: "valid nested relative paths", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr("workspaces/weave-workspace.yaml")
			s.ManifestFilePath = strPtr("services/api/weave.yaml")
		}, expectError: false},
		{name: "valid nil optional paths", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = nil
			s.ManifestFilePath = nil
		}, expectError: false},
		{name: "file:// URL rejected", mutate: func(s *ArtifactSource) {
			s.Repository.URL = "file:///tmp/canary-local-repo"
		}, expectError: true},
		{name: "loopback URL rejected", mutate: func(s *ArtifactSource) {
			s.Repository.URL = "https://127.0.0.1/org/repo.git"
		}, expectError: true},
		{name: "traversal workspaceManifestFilePath", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr("../../canary-workspace.yaml")
		}, expectError: true},
		{name: "absolute manifestFilePath", mutate: func(s *ArtifactSource) {
			s.ManifestFilePath = strPtr("/tmp/canary-manifest.yaml")
		}, expectError: true},
		{name: "whitespace-only workspaceManifestFilePath", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr("   ")
		}, expectError: true},
		{name: "empty non-nil manifestFilePath", mutate: func(s *ArtifactSource) {
			s.ManifestFilePath = strPtr("")
		}, expectError: true},
		{name: "backslash in workspaceManifestFilePath", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr(`dir\weave-workspace.yaml`)
		}, expectError: true},
		{name: "NUL byte in manifestFilePath", mutate: func(s *ArtifactSource) {
			s.ManifestFilePath = strPtr("weave\x00.yaml")
		}, expectError: true},
		{name: "leading whitespace absolute workspaceManifestFilePath", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr(" /tmp/canary-workspace.yaml")
		}, expectError: true},
		{name: "leading whitespace absolute manifestFilePath", mutate: func(s *ArtifactSource) {
			s.ManifestFilePath = strPtr(" /tmp/canary.yaml")
		}, expectError: true},
		{name: "leading tab absolute workspaceManifestFilePath", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr("\t/etc/hosts")
		}, expectError: true},
		{name: "leading whitespace dotdot manifestFilePath", mutate: func(s *ArtifactSource) {
			s.ManifestFilePath = strPtr(" ..")
		}, expectError: true},
		{name: "trailing whitespace dotdot workspaceManifestFilePath", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr(".. ")
		}, expectError: true},
		{name: "segment padded dotdot manifestFilePath", mutate: func(s *ArtifactSource) {
			s.ManifestFilePath = strPtr("sub/ ..")
		}, expectError: true},
		{name: "leading double-dash workspaceManifestFilePath", mutate: func(s *ArtifactSource) {
			s.WorkspaceManifestFilePath = strPtr("--canary-flag")
		}, expectError: true},
		{name: "leading single-dash manifestFilePath", mutate: func(s *ArtifactSource) {
			s.ManifestFilePath = strPtr("-f")
		}, expectError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert := a.New(t)
			src := baseValid()
			tc.mutate(&src)

			structErr := ValidateStruct(&src)
			_, parseErr := ParseAndValidate[ArtifactSource](newTestCloudEvent(t, src))

			if tc.expectError {
				assert.Error(structErr)
				assert.Error(parseErr)
			} else {
				assert.NoError(structErr)
				assert.NoError(parseErr)
			}
		})
	}
}

func TestSafeRelPathBypassRegression(t *testing.T) {
	t.Run("rejects combined and individual ReleaseSource bypass payloads", func(t *testing.T) {
		assert := a.New(t)

		bypassSrc := NewReleaseSource()
		bypassSrc.Repository.URL = "https://github.com/oneweave/example.git"
		bypassSrc.SourceRevision = "main"
		bypassSrc.ManifestFilePath = strPtr(" /tmp/canary.yaml")
		bypassSrc.DockerfilePath = strPtr(" ..")
		bypassSrc.DockerContextPath = strPtr("--canary-flag")

		_, err := ParseAndValidate[ReleaseSource](newTestCloudEvent(t, bypassSrc))
		assert.Error(err)
		assert.Contains(err.Error(), "safe_relpath")

		individualCases := []struct {
			name   string
			mutate func(*ReleaseSource)
		}{
			{name: "manifestFilePath leading space absolute", mutate: func(s *ReleaseSource) { s.ManifestFilePath = strPtr(" /tmp/canary.yaml") }},
			{name: "dockerfilePath leading space dotdot", mutate: func(s *ReleaseSource) { s.DockerfilePath = strPtr(" ..") }},
			{name: "dockerContextPath leading dash", mutate: func(s *ReleaseSource) { s.DockerContextPath = strPtr("--canary-flag") }},
		}
		for _, tc := range individualCases {
			t.Run(tc.name, func(t *testing.T) {
				assert := a.New(t)
				src := NewReleaseSource()
				src.Repository.URL = "https://github.com/oneweave/example.git"
				src.SourceRevision = "main"
				tc.mutate(&src)

				_, parseErr := ParseAndValidate[ReleaseSource](newTestCloudEvent(t, src))
				assert.Error(parseErr)
				assert.Contains(parseErr.Error(), "safe_relpath")
			})
		}
	})

	t.Run("rejects ArtifactSource bypass payloads", func(t *testing.T) {
		assert := a.New(t)

		src := NewArtifactSource()
		src.Repository.URL = "https://github.com/oneweave/example.git"
		src.WorkspaceManifestFilePath = strPtr(" /tmp/canary-workspace.yaml")
		src.ManifestFilePath = strPtr(" ..")

		_, err := ParseAndValidate[ArtifactSource](newTestCloudEvent(t, src))
		assert.Error(err)
		assert.Contains(err.Error(), "safe_relpath")
	})
}

func TestParseSemVer(t *testing.T) {
	valid := []struct {
		input      string
		canonical  string
		major      int
		minor      int
		patch      int
		prerelease string
		build      string
	}{
		{"1.2.3", "1.2.3", 1, 2, 3, "", ""},
		{"v1.2.3", "1.2.3", 1, 2, 3, "", ""},
		{"1.2.3+build.1", "1.2.3", 1, 2, 3, "", "build.1"},
		{"v1.2.3+build.9", "1.2.3", 1, 2, 3, "", "build.9"},
		{"0.0.1", "0.0.1", 0, 0, 1, "", ""},
		{"2.10.4-rc.1+build.42", "2.10.4-rc.1", 2, 10, 4, "rc.1", "build.42"},
		{"v1.2.3-rc.1+sha.abc", "1.2.3-rc.1", 1, 2, 3, "rc.1", "sha.abc"},
		{"  1.2.4  ", "1.2.4", 1, 2, 4, "", ""},
	}

	for _, tc := range valid {
		sv, err := ParseSemVer(tc.input)
		require.NoError(t, err, "ParseSemVer(%q)", tc.input)
		a.Equal(t, tc.major, sv.Major)
		a.Equal(t, tc.minor, sv.Minor)
		a.Equal(t, tc.patch, sv.Patch)
		a.Equal(t, tc.prerelease, sv.Prerelease)
		a.Equal(t, tc.build, sv.Build)
		a.Equal(t, tc.canonical, sv.Canonical)
		a.Equal(t, tc.canonical, sv.String())
	}

	invalid := []string{
		"",
		"   ",
		"latest",
		"1.2",
		"v1",
		"1.2.3.4",
		"01.2.3",
		"1.02.3",
		"1.2.03",
		"1.2.3-01",
		"1.2.3-rc.01",
		"abc.def.ghi",
		"99999999999999999999999.0.0",
		"0.99999999999999999999999.0",
		"0.0.99999999999999999999999",
	}

	for _, input := range invalid {
		_, err := ParseSemVer(input)
		a.Error(t, err, "expected ParseSemVer(%q) to fail", input)
	}
}

func TestSemVerCompare(t *testing.T) {
	ordered := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
		"1.2.3-rc.1",
		"1.2.3-rc.2",
		"1.2.3-rc.10",
		"1.2.3",
		"1.2.4-rc.1",
		"1.2.4",
		"1.3.0-alpha.1",
		"1.3.0",
		"2.0.0",
	}

	parsed := make([]SemVer, len(ordered))
	for i, s := range ordered {
		sv, err := ParseSemVer(s)
		require.NoError(t, err)
		parsed[i] = sv
	}

	for i := 0; i < len(parsed); i++ {
		a.Equal(t, 0, parsed[i].Compare(parsed[i]))
		for j := i + 1; j < len(parsed); j++ {
			a.Less(t, parsed[i].Compare(parsed[j]), 0, "expected %s < %s", parsed[i], parsed[j])
			a.Greater(t, parsed[j].Compare(parsed[i]), 0, "expected %s > %s", parsed[j], parsed[i])
		}
	}

	svA, _ := ParseSemVer("v1.2.3+build.1")
	svB, _ := ParseSemVer("1.2.3+build.2")
	svC, _ := ParseSemVer("1.2.3")
	a.Equal(t, 0, svA.Compare(svB))
	a.Equal(t, 0, svB.Compare(svC))
	a.Equal(t, 0, svA.Compare(svC))
}

func TestParseAndValidateEnvelope(t *testing.T) {
	validID, err := eventid.New("evt")
	require.NoError(t, err)

	t.Run("returns decoded payload even when payload fails ValidateStruct", func(t *testing.T) {
		invalidPayload := TestStruct{
			ID:    "not-an-event-id",
			Email: "not-an-email",
		}
		event := newTestCloudEvent(t, invalidPayload)

		decoded, err := ParseAndValidateEnvelope[TestStruct](event)
		require.NoError(t, err)
		a.Equal(t, "not-an-event-id", decoded.ID)
		a.Equal(t, "not-an-email", decoded.Email)

		// Subsequent payload validation catches the invalid payload.
		a.Error(t, ValidateStruct(&decoded))

		// Existing ParseAndValidate still rejects it.
		_, err = ParseAndValidate[TestStruct](event)
		a.Error(t, err)
	})

	t.Run("rejects invalid CloudEvent envelope", func(t *testing.T) {
		event := newTestCloudEvent(t, TestStruct{ID: validID, Email: "ok@oneweave.io"})
		event.SetID("invalid-id")

		_, err := ParseAndValidateEnvelope[TestStruct](event)
		a.Error(t, err)
	})

	t.Run("rejects missing dataschema", func(t *testing.T) {
		event := newTestCloudEvent(t, TestStruct{ID: validID, Email: "ok@oneweave.io"})
		event.SetDataSchema("")

		_, err := ParseAndValidateEnvelope[TestStruct](event)
		a.Error(t, err)
	})

	t.Run("rejects malformed JSON payload", func(t *testing.T) {
		event := newTestCloudEvent(t, "not-a-struct")

		_, err := ParseAndValidateEnvelope[TestStruct](event)
		a.Error(t, err)
	})
}

func newValidPluginManifest() PluginManifest {
	m := NewPluginManifest()
	m.Metadata.Namespace = "oneweave"
	m.Metadata.Name = "payments-service"
	m.Metadata.Version = "1.2.3"
	m.Metadata.Owner = strPtr("platform-team")
	m.Metadata.Documentation = "https://docs.oneweave.io/services/payments"
	m.Spec.ImagePullTarget.Name = "payments-service"
	m.Spec.ImagePullTarget.BaseURL = "europe-west3-docker.pkg.dev/"
	m.Spec.ImagePullTarget.Namespace = "oneweave/services/"
	m.Spec.ImagePullTarget.Tags = []string{"1.2.3"}
	return m
}

func TestPluginManifestValidation_GovernanceTags(t *testing.T) {
	t.Run("accepts minimal valid manifest with omitted interfaces and dependencies", func(t *testing.T) {
		m := newValidPluginManifest()
		m.Spec.Interfaces = PluginManifestInterfaces{}
		m.Spec.Dependencies = PluginManifestDependencies{}
		a.NoError(t, ValidateStruct(&m))
	})

	t.Run("accepts manifest with empty interfaces and dependencies slices", func(t *testing.T) {
		m := newValidPluginManifest()
		m.Spec.Interfaces.REST.Public = []PluginManifestRestEndpoint{}
		m.Spec.Interfaces.REST.Internal = []PluginManifestRestEndpoint{}
		m.Spec.Interfaces.Events.Publishes = []PluginManifestEventDescriptor{}
		m.Spec.Interfaces.Events.Consumes = []PluginManifestEventDescriptor{}
		m.Spec.Dependencies.Services = []PluginManifestDependency{}
		a.NoError(t, ValidateStruct(&m))
	})

	t.Run("accepts valid declared REST, events, and dependencies", func(t *testing.T) {
		m := newValidPluginManifest()
		m.Spec.Interfaces.REST.Public = []PluginManifestRestEndpoint{
			{Path: "/v1/payments", Methods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}},
		}
		m.Spec.Interfaces.Events.Publishes = []PluginManifestEventDescriptor{
			{Name: "payments.charge.completed.v1"},
		}
		m.Spec.Interfaces.Events.Consumes = []PluginManifestEventDescriptor{
			{Name: "orders.created.v2"},
		}
		m.Spec.Dependencies.Services = []PluginManifestDependency{
			{Name: "auth-service", Version: "latest-compatible", Required: boolPtr(true)},
			{Name: "ledger.v1", Version: "2.0.1-rc.1", Required: boolPtr(false)},
			{Name: "audit-log", Version: "1.0.0", Required: boolPtr(false), CompatibilityRule: strPtr("minor")},
		}
		a.NoError(t, ValidateStruct(&m))
	})

	t.Run("accepts leading v prefix in metadata.version and dependency version", func(t *testing.T) {
		m := newValidPluginManifest()
		m.Metadata.Version = "v1.2.3"
		m.Spec.Dependencies.Services = []PluginManifestDependency{
			{Name: "ledger.v1", Version: "v2.0.1-rc.1", Required: boolPtr(false)},
		}
		a.NoError(t, ValidateStruct(&m))
	})

	invalidCases := []struct {
		name      string
		mutate    func(*PluginManifest)
		wantToken string
	}{
		{
			name:      "invalid semver version",
			mutate:    func(m *PluginManifest) { m.Metadata.Version = "v1" },
			wantToken: "semver",
		},
		{
			name:      "semver with leading whitespace",
			mutate:    func(m *PluginManifest) { m.Metadata.Version = " 1.2.3" },
			wantToken: "semver",
		},
		{
			name:      "semver with trailing whitespace",
			mutate:    func(m *PluginManifest) { m.Metadata.Version = "1.2.3 " },
			wantToken: "semver",
		},
		{
			name:      "semver integer overflow",
			mutate:    func(m *PluginManifest) { m.Metadata.Version = "99999999999999999999999.0.0" },
			wantToken: "semver",
		},
		{
			name:      "missing owner (nil)",
			mutate:    func(m *PluginManifest) { m.Metadata.Owner = nil },
			wantToken: "Owner",
		},
		{
			name:      "empty owner",
			mutate:    func(m *PluginManifest) { m.Metadata.Owner = strPtr("") },
			wantToken: "Owner",
		},
		{
			name:      "missing documentation",
			mutate:    func(m *PluginManifest) { m.Metadata.Documentation = "" },
			wantToken: "Documentation",
		},
		{
			name:      "non-http documentation URL",
			mutate:    func(m *PluginManifest) { m.Metadata.Documentation = "ftp://docs.oneweave.io/payments" },
			wantToken: "http_url",
		},
		{
			name:      "invalid documentation URL",
			mutate:    func(m *PluginManifest) { m.Metadata.Documentation = "not-a-url" },
			wantToken: "http_url",
		},
		{
			name: "invalid REST HTTP method",
			mutate: func(m *PluginManifest) {
				m.Spec.Interfaces.REST.Public = []PluginManifestRestEndpoint{
					{Path: "/v1/payments", Methods: []string{"TRACE"}},
				}
			},
			wantToken: "http_method",
		},
		{
			name: "lowercase REST HTTP method",
			mutate: func(m *PluginManifest) {
				m.Spec.Interfaces.REST.Internal = []PluginManifestRestEndpoint{
					{Path: "/internal/health", Methods: []string{"get"}},
				}
			},
			wantToken: "http_method",
		},
		{
			name: "invalid published event name",
			mutate: func(m *PluginManifest) {
				m.Spec.Interfaces.Events.Publishes = []PluginManifestEventDescriptor{
					{Name: "payments.v1"},
				}
			},
			wantToken: "event_name",
		},
		{
			name: "invalid consumed event version v0",
			mutate: func(m *PluginManifest) {
				m.Spec.Interfaces.Events.Consumes = []PluginManifestEventDescriptor{
					{Name: "payments.charge.completed.v0"},
				}
			},
			wantToken: "event_name",
		},
		{
			name: "invalid dependency name with uppercase",
			mutate: func(m *PluginManifest) {
				m.Spec.Dependencies.Services = []PluginManifestDependency{
					{Name: "AuthService", Version: "1.0.0", Required: boolPtr(true)},
				}
			},
			wantToken: "dep_name",
		},
		{
			name: "invalid dependency version",
			mutate: func(m *PluginManifest) {
				m.Spec.Dependencies.Services = []PluginManifestDependency{
					{Name: "auth-service", Version: "latest", Required: boolPtr(true)},
				}
			},
			wantToken: "dep_version",
		},
		{
			name: "empty dependency version",
			mutate: func(m *PluginManifest) {
				m.Spec.Dependencies.Services = []PluginManifestDependency{
					{Name: "auth-service", Version: "", Required: boolPtr(true)},
				}
			},
			wantToken: "required",
		},
		{
			name: "dependency version with whitespace",
			mutate: func(m *PluginManifest) {
				m.Spec.Dependencies.Services = []PluginManifestDependency{
					{Name: "auth-service", Version: " 1.0.0 ", Required: boolPtr(true)},
				}
			},
			wantToken: "dep_version",
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			m := newValidPluginManifest()
			tc.mutate(&m)
			err := ValidateStruct(&m)
			require.Error(t, err)
			a.Contains(t, err.Error(), tc.wantToken)
		})
	}
}
