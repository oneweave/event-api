package lib

import (
	"fmt"
	"log"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode"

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

var (
	defaultValidator  = validator.New(validator.WithRequiredStructEnabled())
	dns1123LabelRegex = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	semverRegex       = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)
	eventNameRegex    = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+\.v[1-9][0-9]*$`)
	depNameRegex      = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)
	cgnatPrefix       = netip.MustParsePrefix("100.64.0.0/10")
	thisNetPrefix     = netip.MustParsePrefix("0.0.0.0/8")

	blockedRepoHostnames = []string{
		"localhost",
		"metadata.google.internal",
		"metadata.goog",
		"instance-data",
	}

	blockedRepoHostSuffixes = []string{
		".internal",
		".local",
		".localdomain",
		".home.arpa",
		".arpa",
		".corp",
		".lan",
		".intranet",
		".private",
	}
)

func init() {
	_ = defaultValidator.RegisterValidation("eventid", ValidateEventID)
	_ = defaultValidator.RegisterValidation("notnil", ValidateNotNil)
	_ = defaultValidator.RegisterValidation("dns1123label", ValidateDNS1123Label)
	_ = defaultValidator.RegisterValidation("semver", ValidateSemVer)
	_ = defaultValidator.RegisterValidation("event_name", ValidateEventName)
	_ = defaultValidator.RegisterValidation("dep_name", ValidateDependencyName)
	_ = defaultValidator.RegisterValidation("dep_version", ValidateDependencyVersion)
	_ = defaultValidator.RegisterValidation("http_method", ValidateHTTPMethod)
	_ = defaultValidator.RegisterValidation("safe_relpath", ValidateSafeRelPath)
	_ = defaultValidator.RegisterValidation("safe_gitref", ValidateSafeGitRef)
	defaultValidator.RegisterStructValidation(validateReleaseSourceRepository, ReleaseSourceRepository{})
	defaultValidator.RegisterStructValidation(validatePluginManifestMetadata, PluginManifestMetadata{})
}

// SemVer represents a parsed Semantic Version 2.0.0 value.
type SemVer struct {
	Raw        string
	Canonical  string
	Major      int
	Minor      int
	Patch      int
	Prerelease string
	Build      string
}

// String returns the canonical SemVer representation (MAJOR.MINOR.PATCH[-PRERELEASE]).
func (s SemVer) String() string {
	if s.Canonical != "" {
		return s.Canonical
	}
	return s.FormatCanonical()
}

// FormatCanonical builds the canonical MAJOR.MINOR.PATCH[-PRERELEASE] string
// without any leading 'v' prefix or '+build' metadata.
func (s SemVer) FormatCanonical() string {
	base := fmt.Sprintf("%d.%d.%d", s.Major, s.Minor, s.Patch)
	if s.Prerelease != "" {
		return base + "-" + s.Prerelease
	}
	return base
}

// ParseSemVer parses and validates a Semantic Versioning 2.0.0 string (with optional leading 'v')
// and populates Canonical as MAJOR.MINOR.PATCH[-PRERELEASE] (stripping leading 'v' and '+build').
func ParseSemVer(raw string) (SemVer, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return SemVer{}, fmt.Errorf("version must not be empty")
	}

	matches := semverRegex.FindStringSubmatch(trimmed)
	if matches == nil {
		return SemVer{}, fmt.Errorf("invalid semantic version %q: expected MAJOR.MINOR.PATCH (e.g. 1.2.3)", raw)
	}

	major, err := strconv.Atoi(matches[1])
	if err != nil {
		return SemVer{}, fmt.Errorf("invalid major version in %q: %w", raw, err)
	}
	minor, err := strconv.Atoi(matches[2])
	if err != nil {
		return SemVer{}, fmt.Errorf("invalid minor version in %q: %w", raw, err)
	}
	patch, err := strconv.Atoi(matches[3])
	if err != nil {
		return SemVer{}, fmt.Errorf("invalid patch version in %q: %w", raw, err)
	}

	prerelease := matches[4]
	if prerelease != "" {
		for _, id := range strings.Split(prerelease, ".") {
			if isAllDigits(id) && len(id) > 1 && id[0] == '0' {
				return SemVer{}, fmt.Errorf("invalid semantic version %q: numeric pre-release identifier %q must not include leading zeroes", raw, id)
			}
		}
	}

	sv := SemVer{
		Raw:        trimmed,
		Major:      major,
		Minor:      minor,
		Patch:      patch,
		Prerelease: prerelease,
		Build:      matches[5],
	}
	sv.Canonical = sv.FormatCanonical()
	return sv, nil
}

// Compare compares s against other according to Semantic Versioning 2.0.0 precedence rules.
// It returns -1 if s < other, 0 if s == other, and +1 if s > other.
// Build metadata is ignored per SemVer 2.0.0 §10-11.
func (s SemVer) Compare(other SemVer) int {
	if s.Major != other.Major {
		return cmpInt(s.Major, other.Major)
	}
	if s.Minor != other.Minor {
		return cmpInt(s.Minor, other.Minor)
	}
	if s.Patch != other.Patch {
		return cmpInt(s.Patch, other.Patch)
	}

	// Stable releases have higher precedence than pre-release versions.
	if s.Prerelease == other.Prerelease {
		return 0
	}
	if s.Prerelease == "" {
		return 1
	}
	if other.Prerelease == "" {
		return -1
	}

	aParts := strings.Split(s.Prerelease, ".")
	bParts := strings.Split(other.Prerelease, ".")
	minLen := len(aParts)
	if len(bParts) < minLen {
		minLen = len(bParts)
	}

	for i := 0; i < minLen; i++ {
		if aParts[i] == bParts[i] {
			continue
		}
		aNum := isAllDigits(aParts[i])
		bNum := isAllDigits(bParts[i])
		switch {
		case aNum && bNum:
			return cmpNumericString(aParts[i], bParts[i])
		case aNum && !bNum:
			// Numeric identifiers always have lower precedence than non-numeric identifiers.
			return -1
		case !aNum && bNum:
			return 1
		default:
			if aParts[i] < bParts[i] {
				return -1
			}
			return 1
		}
	}

	return cmpInt(len(aParts), len(bParts))
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func cmpNumericString(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return cmpInt(len(a), len(b))
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// ValidateSemVer validates that a string is a valid Semantic Version 2.0.0 value
// without leading or trailing whitespace.
func ValidateSemVer(fl validator.FieldLevel) bool {
	raw := fl.Field().String()
	if raw != strings.TrimSpace(raw) {
		return false
	}
	_, err := ParseSemVer(raw)
	return err == nil
}

// ValidateEventName validates that a string follows the OneWeave event naming convention
// (<domain>.<entity>[.<action>...].v<N>).
func ValidateEventName(fl validator.FieldLevel) bool {
	return eventNameRegex.MatchString(fl.Field().String())
}

// ValidateDependencyName validates that a service dependency name is a valid lowercase identifier.
func ValidateDependencyName(fl validator.FieldLevel) bool {
	return depNameRegex.MatchString(fl.Field().String())
}

// ValidateDependencyVersion validates that a dependency version is either "latest-compatible"
// or a valid SemVer without leading or trailing whitespace.
func ValidateDependencyVersion(fl validator.FieldLevel) bool {
	v := fl.Field().String()
	if v == "latest-compatible" {
		return true
	}
	if v != strings.TrimSpace(v) {
		return false
	}
	_, err := ParseSemVer(v)
	return err == nil
}

// ValidateHTTPMethod validates that a string is an uppercase standard HTTP method
// allowed in plugin manifest REST endpoint declarations.
func ValidateHTTPMethod(fl validator.FieldLevel) bool {
	switch fl.Field().String() {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
		return true
	default:
		return false
	}
}

func validatePluginManifestMetadata(sl validator.StructLevel) {
	meta, ok := sl.Current().Interface().(PluginManifestMetadata)
	if !ok {
		return
	}
	if meta.Owner == nil || strings.TrimSpace(*meta.Owner) == "" {
		sl.ReportError(meta.Owner, "Owner", "Owner", "required", "")
	}
	if strings.TrimSpace(meta.Documentation) == "" {
		sl.ReportError(meta.Documentation, "Documentation", "Documentation", "required", "")
	}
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

// ValidateSafeRelPath validates that a path is a safe repository-relative path.
// It rejects empty values, leading/trailing Unicode whitespace, leading dashes,
// NUL bytes, control characters, backslashes, absolute paths, whitespace-only
// segments, and any path containing ".." segments (even with padding whitespace)
// before or after path.Clean.
func ValidateSafeRelPath(fl validator.FieldLevel) bool {
	s := fl.Field().String()
	if s == "" || strings.TrimSpace(s) != s {
		return false
	}
	if strings.HasPrefix(s, "-") {
		return false
	}
	for _, r := range s {
		if r == 0 || r < 0x20 || r == 0x7f || r == '\\' || unicode.IsControl(r) {
			return false
		}
	}
	if filepath.IsAbs(s) || strings.HasPrefix(s, "/") {
		return false
	}
	for _, seg := range strings.Split(s, "/") {
		trimmedSeg := strings.TrimSpace(seg)
		if trimmedSeg == ".." {
			return false
		}
		if seg != "" && trimmedSeg == "" {
			return false
		}
	}
	cleaned := path.Clean(s)
	if cleaned == "" || strings.TrimSpace(cleaned) != cleaned {
		return false
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "-") {
		return false
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if strings.TrimSpace(seg) == ".." {
			return false
		}
	}
	return true
}

// ValidateSafeGitRef validates that a git revision or reference string is safe.
// It rejects empty strings, leading dashes, "..", "@{", control characters,
// whitespace, NUL bytes, and backslashes.
func ValidateSafeGitRef(fl validator.FieldLevel) bool {
	s := fl.Field().String()
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "-") {
		return false
	}
	if strings.Contains(s, "..") || strings.Contains(s, "@{") {
		return false
	}
	for _, r := range s {
		if r == 0 || r < 0x20 || r == 0x7f || r == '\\' || unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func validateReleaseSourceRepository(sl validator.StructLevel) {
	repo, ok := sl.Current().Interface().(ReleaseSourceRepository)
	if !ok {
		return
	}
	if repo.URL == "" {
		// Required field validation already reports empty URL.
		return
	}
	if !isSafeRepoURL(repo.Protocol, repo.URL) {
		sl.ReportError(repo.URL, "URL", "URL", "safe_repo_url", repo.Protocol)
	}
}

func isSafeRepoURL(protocol, rawURL string) bool {
	if rawURL == "" || strings.HasPrefix(rawURL, "-") {
		return false
	}
	for _, r := range rawURL {
		if r == 0 || r < 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}

	switch protocol {
	case "https", "git":
		u, err := url.Parse(rawURL)
		if err != nil {
			return false
		}
		if u.Scheme != protocol || u.Host == "" || u.Hostname() == "" || u.Opaque != "" {
			return false
		}
		if u.User != nil && strings.HasPrefix(u.User.Username(), "-") {
			return false
		}
		return isSafeRepoHost(u.Hostname())
	case "ssh":
		if strings.Contains(rawURL, "://") {
			u, err := url.Parse(rawURL)
			if err != nil {
				return false
			}
			if u.Scheme != "ssh" || u.Host == "" || u.Hostname() == "" || u.Opaque != "" {
				return false
			}
			if u.User != nil && strings.HasPrefix(u.User.Username(), "-") {
				return false
			}
			return isSafeRepoHost(u.Hostname())
		}
		return isSafeSCPStyleSSHURL(rawURL)
	default:
		// Unknown protocol is rejected by the oneof tag.
		return true
	}
}

func isSafeSCPStyleSSHURL(rawURL string) bool {
	if strings.Contains(rawURL, "::") {
		return false
	}
	atIdx := strings.IndexByte(rawURL, '@')
	if atIdx <= 0 {
		return false
	}
	user := rawURL[:atIdx]
	if strings.HasPrefix(user, "-") || strings.ContainsAny(user, ":/@") {
		return false
	}
	afterAt := rawURL[atIdx+1:]
	var host, repoPath string
	if strings.HasPrefix(afterAt, "[") {
		endBracket := strings.Index(afterAt, "]:")
		if endBracket <= 1 {
			return false
		}
		host = afterAt[1:endBracket]
		repoPath = afterAt[endBracket+2:]
	} else {
		colonIdx := strings.IndexByte(afterAt, ':')
		if colonIdx <= 0 {
			return false
		}
		host = afterAt[:colonIdx]
		repoPath = afterAt[colonIdx+1:]
		if strings.ContainsAny(host, "/@:") {
			return false
		}
	}
	if repoPath == "" {
		return false
	}
	return isSafeRepoHost(host)
}

func isSafeRepoHost(host string) bool {
	if host == "" || strings.HasPrefix(host, "-") {
		return false
	}
	for _, r := range host {
		if r == 0 || r < 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}

	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" {
			return false
		}
		addr = addr.Unmap()
		if addr.IsLoopback() ||
			addr.IsPrivate() ||
			addr.IsLinkLocalUnicast() ||
			addr.IsLinkLocalMulticast() ||
			addr.IsMulticast() ||
			addr.IsUnspecified() {
			return false
		}
		if addr.Is4() && (cgnatPrefix.Contains(addr) || thisNetPrefix.Contains(addr)) {
			return false
		}
		return true
	}

	if strings.Contains(host, "..") {
		return false
	}

	normalized := strings.ToLower(strings.TrimRight(host, "."))
	if normalized == "" || len(normalized) > 253 {
		return false
	}

	labels := strings.Split(normalized, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !dns1123LabelRegex.MatchString(label) {
			return false
		}
	}

	// Reject non-standard numeric/hex/octal IPv4 notations (e.g. 127.1, 0177.0.0.1, 2130706433, 0x7f000001).
	if isNumericOrHexLabel(labels[len(labels)-1]) {
		return false
	}

	for _, blocked := range blockedRepoHostnames {
		if normalized == blocked || strings.HasSuffix(normalized, "."+blocked) {
			return false
		}
	}

	for _, suffix := range blockedRepoHostSuffixes {
		if strings.HasSuffix(normalized, suffix) {
			return false
		}
	}

	return true
}

func isNumericOrHexLabel(label string) bool {
	if label == "" {
		return false
	}
	if strings.HasPrefix(label, "0x") && len(label) > 2 {
		for _, r := range label[2:] {
			if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
				return false
			}
		}
		return true
	}
	for _, r := range label {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ValidateStruct validates any struct using the default validator instance.
func ValidateStruct(s any) error {
	return defaultValidator.Struct(s)
}

// ParseAndValidateEnvelope decodes a cloudevents.Event into the target payload type
// after validating the CloudEvent and its Envelope, without running struct validation
// on the decoded payload. Callers can subsequently call ValidateStruct(&incomingData)
// to handle payload validation errors (for example, to emit *.rejected.v1 events).
func ParseAndValidateEnvelope[T any](event cloudevents.Event) (T, error) {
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
	return incomingData, nil
}

// ParseAndValidate decodes a cloudevents.Event into the target event type and validates both the envelope and payload.
func ParseAndValidate[T any](event cloudevents.Event) (T, error) {
	incomingData, err := ParseAndValidateEnvelope[T](event)
	if err != nil {
		return incomingData, err
	}
	if err := ValidateStruct(&incomingData); err != nil {
		return incomingData, err
	}
	return incomingData, nil
}
