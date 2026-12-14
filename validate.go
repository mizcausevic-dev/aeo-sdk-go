package aeo

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ValidationIssue is one rule a document breaks. Path uses the JSON member
// names, for example "claims[2].valid_from" or "authority.primary_sources".
type ValidationIssue struct {
	Path    string
	Message string
}

// String formats the issue as "path: message".
func (i ValidationIssue) String() string {
	return i.Path + ": " + i.Message
}

// ValidationError is returned by Validate when a document breaks one or more
// rules of the AEO Protocol schema. Issues are sorted by path.
type ValidationError struct {
	Issues []ValidationIssue
}

// Error implements the error interface.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Issues))
	for i, iss := range e.Issues {
		parts[i] = iss.String()
	}
	noun := "issues"
	if len(e.Issues) == 1 {
		noun = "issue"
	}
	return fmt.Sprintf("aeo: invalid document (%d %s): %s", len(e.Issues), noun, strings.Join(parts, "; "))
}

// claimIDPattern is the pattern aeo.schema.json sets for claims[*].id.
var claimIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*[a-z0-9]$`)

// Validate checks the document against the rules of aeo.schema.json and the
// claim-ID uniqueness rule of SPEC.md section 4.4. It returns nil when the
// document conforms, or a *ValidationError listing every issue found.
//
// For documents produced by ParseDocument, Validate also reports facts only
// visible in the raw JSON: members that were null where the schema forbids
// null, claims missing "predicate" or "value", and a freshness_window_days of
// 0. Null members are reported as they were in the parsed input, even if the
// field is set afterwards.
//
// Validate checks the presence and shape of audit fields. It does not verify
// signatures or contact audit endpoints.
func (d *Document) Validate() error {
	return d.validate(false)
}

// ValidateHTTPS additionally requires credential-free HTTPS URLs in all URI
// fields. It does not dereference, verify or establish trust in those URLs.
func (d *Document) ValidateHTTPS() error { return d.validate(true) }

func (d *Document) validate(httpsOnly bool) error {
	v := &validator{httpsOnly: httpsOnly}

	if d.AEOVersion != ProtocolVersion {
		v.addf("aeo_version", "must be %q, got %q", ProtocolVersion, d.AEOVersion)
	}

	// entity
	v.uri("entity.id", d.Entity.ID, true)
	if !validEntityType(d.Entity.Type) {
		v.addf("entity.type", "must be one of Person, Organization, Product, Place, Concept, got %q", d.Entity.Type)
	}
	if d.Entity.Name == "" {
		v.add("entity.name", "is required and must be a non-empty string")
	}
	for i, a := range d.Entity.Aliases {
		if a == "" {
			v.add(idx("entity.aliases", i), "must be a non-empty string")
		}
	}
	v.uri("entity.canonical_url", d.Entity.CanonicalURL, true)

	// authority
	if len(d.Authority.PrimarySources) == 0 {
		v.add("authority.primary_sources", "is required and must contain at least one URI")
	}
	v.uris("authority.primary_sources", d.Authority.PrimarySources)
	v.uris("authority.evidence_links", d.Authority.EvidenceLinks)
	for i, ver := range d.Authority.Verifications {
		p := idx("authority.verifications", i)
		if !validVerificationType(ver.Type) {
			v.addf(p+".type", "must be one of domain, dns, github, linkedin, gpg, well-known-uri, got %q", ver.Type)
		}
		if ver.Value == "" {
			v.add(p+".value", "is required and must be a non-empty string")
		}
		v.uri(p+".proof_uri", ver.ProofURI, false)
	}

	// claims
	if len(d.Claims) == 0 {
		v.add("claims", "is required and must contain at least one claim")
	}
	seen := make(map[string]int, len(d.Claims))
	for i := range d.Claims {
		c := &d.Claims[i]
		p := idx("claims", i)
		if !claimIDPattern.MatchString(c.ID) {
			v.addf(p+".id", "must match %s (lowercase kebab-case, at least 2 characters), got %q", claimIDPattern.String(), c.ID)
		} else if first, dup := seen[c.ID]; dup {
			v.addf(p+".id", "duplicates the id of claims[%d]; ids must be unique within the document", first)
		} else {
			seen[c.ID] = i
		}
		for _, missing := range d.raw.claimMissing[i] {
			switch {
			case missing == "predicate" && c.Predicate == "":
				v.add(p+".predicate", "is required")
			case missing == "value" && c.Value == nil:
				v.add(p+".value", "is required (null is allowed, absent is not)")
			}
		}
		v.uris(p+".evidence", c.Evidence)
		v.date(p+".valid_from", c.ValidFrom, false)
		if c.ValidUntil != nil {
			v.date(p+".valid_until", *c.ValidUntil, true)
			if c.ValidUntilOngoing {
				v.add(p+".valid_until", "ValidUntil and ValidUntilOngoing are both set; use one")
			}
		}
		switch c.Confidence {
		case "", ConfidenceHigh, ConfidenceMedium, ConfidenceLow:
		default:
			v.addf(p+".confidence", "must be one of high, medium, low, got %q", c.Confidence)
		}
	}

	// citation_preferences
	if cp := d.CitationPreferences; cp != nil {
		v.uris("citation_preferences.canonical_links", cp.CanonicalLinks)
		v.uris("citation_preferences.do_not_cite", cp.DoNotCite)
	}

	// answer_constraints
	if ac := d.AnswerConstraints; ac != nil {
		if ac.FreshnessWindowDays < 0 || (ac.FreshnessWindowDays == 0 && d.raw.freshnessZero) {
			v.addf("answer_constraints.freshness_window_days", "must be an integer >= 1, got %d", ac.FreshnessWindowDays)
		}
	}

	// audit
	if a := d.Audit; a != nil {
		switch a.Mode {
		case AuditNone, AuditSignature, AuditEndpoint:
		case "":
			v.add("audit.mode", "is required when audit is present")
		default:
			v.addf("audit.mode", "must be one of none, signature, endpoint, got %q", a.Mode)
		}
		if a.Mode == AuditSignature {
			if a.SigningKeyURI == "" {
				v.add("audit.signing_key_uri", "is required when audit.mode is signature")
			}
			if a.Signature == "" {
				v.add("audit.signature", "is required when audit.mode is signature")
			}
		}
		if a.Mode == AuditEndpoint && a.EndpointURI == "" {
			v.add("audit.endpoint_uri", "is required when audit.mode is endpoint")
		}
		v.uri("audit.signing_key_uri", a.SigningKeyURI, false)
		v.uri("audit.endpoint_uri", a.EndpointURI, false)
		v.uri("audit.endpoint_schema", a.EndpointSchema, false)
	}

	for _, p := range d.raw.nullPaths {
		v.add(p, "must not be null")
	}

	return v.err()
}

type validator struct {
	httpsOnly bool
	issues    []ValidationIssue
}

func (v *validator) add(path, msg string) {
	v.issues = append(v.issues, ValidationIssue{Path: path, Message: msg})
}

func (v *validator) addf(path, format string, args ...interface{}) {
	v.add(path, fmt.Sprintf(format, args...))
}

// uri checks the JSON Schema "uri" format: an absolute URI with a scheme.
// An empty optional value counts as absent.
func (v *validator) uri(path, s string, required bool) {
	if s == "" {
		if required {
			v.add(path, "is required and must be an absolute URI")
		}
		return
	}
	if !isAbsoluteURI(s) {
		v.addf(path, "must be an absolute URI, got %q", s)
	} else if v.httpsOnly {
		u, _ := url.Parse(s)
		if u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			v.add(path, "must be an HTTPS link without credentials")
		}
	}
}

func (v *validator) uris(path string, list []string) {
	for i, s := range list {
		p := idx(path, i)
		if s == "" {
			v.add(p, "must be an absolute URI, got \"\"")
			continue
		}
		v.uri(p, s, true)
	}
}

// date checks the JSON Schema "date" format (RFC 3339 full-date).
func (v *validator) date(path, s string, required bool) {
	if s == "" && !required {
		return
	}
	if !isFullDate(s) {
		v.addf(path, "must be an ISO-8601 date (YYYY-MM-DD), got %q", s)
	}
}

func (v *validator) err() error {
	if len(v.issues) == 0 {
		return nil
	}
	sort.SliceStable(v.issues, func(i, j int) bool { return v.issues[i].Path < v.issues[j].Path })
	return &ValidationError{Issues: v.issues}
}

func idx(path string, i int) string {
	return path + "[" + strconv.Itoa(i) + "]"
}

func isAbsoluteURI(s string) bool {
	if strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme != ""
}

func isFullDate(s string) bool {
	if len(s) != len("2006-01-02") {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func validEntityType(t EntityType) bool {
	switch t {
	case EntityPerson, EntityOrganization, EntityProduct, EntityPlace, EntityConcept:
		return true
	}
	return false
}

func validVerificationType(t VerificationType) bool {
	switch t {
	case VerificationDomain, VerificationDNS, VerificationGitHub, VerificationLinkedIn, VerificationGPG, VerificationWellKnownURI:
		return true
	}
	return false
}
