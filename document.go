// Package aeo provides parse, build, and serialization support for
// AEO Protocol v0.1 declaration documents.
//
// Specification: https://github.com/mizcausevic-dev/aeo-protocol-spec
package aeo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ProtocolVersion is the AEO Protocol version this SDK targets. It is the
// value the aeo_version member of a conforming document must carry.
const ProtocolVersion = "0.1"

// SpecVersion is the version of the AEO Protocol specification document
// (SPEC.md, "Version:" header) this SDK implements.
//
// Tested against github.com/mizcausevic-dev/aeo-protocol-spec at commit
// 008bffe0a1797faad86c8f0d36ffa0c0939e8c74. The examples from that commit are
// vendored under testdata/spec/ and checked by the conformance suite.
const SpecVersion = "0.1.0"

// SDKVersion is the version of this SDK module.
const SDKVersion = "0.3.0"

// EntityType enumerates the entity kinds the AEO Protocol defines.
type EntityType string

// Permitted EntityType values.
const (
	EntityPerson       EntityType = "Person"
	EntityOrganization EntityType = "Organization"
	EntityProduct      EntityType = "Product"
	EntityPlace        EntityType = "Place"
	EntityConcept      EntityType = "Concept"
)

// VerificationType enumerates the verification mechanisms an authority block can declare.
type VerificationType string

// Permitted VerificationType values.
const (
	VerificationDomain       VerificationType = "domain"
	VerificationDNS          VerificationType = "dns"
	VerificationGitHub       VerificationType = "github"
	VerificationLinkedIn     VerificationType = "linkedin"
	VerificationGPG          VerificationType = "gpg"
	VerificationWellKnownURI VerificationType = "well-known-uri"
)

// Confidence enumerates a claim's confidence level.
type Confidence string

// Permitted Confidence values.
const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

// AuditMode enumerates the document audit modes.
type AuditMode string

// Permitted AuditMode values.
const (
	AuditNone      AuditMode = "none"
	AuditSignature AuditMode = "signature"
	AuditEndpoint  AuditMode = "endpoint"
)

// Entity is the subject of an AEO declaration.
type Entity struct {
	ID           string     `json:"id"`
	Type         EntityType `json:"type"`
	Name         string     `json:"name"`
	Aliases      []string   `json:"aliases,omitempty"`
	CanonicalURL string     `json:"canonical_url"`
}

// Verification is a proof of ownership or control over an identifier.
type Verification struct {
	Type     VerificationType `json:"type"`
	Value    string           `json:"value"`
	ProofURI string           `json:"proof_uri,omitempty"`
}

// Authority captures what the entity considers authoritative about itself.
type Authority struct {
	PrimarySources []string       `json:"primary_sources"`
	EvidenceLinks  []string       `json:"evidence_links,omitempty"`
	Verifications  []Verification `json:"verifications,omitempty"`
}

// Claim is a single asserted fact about the entity.
type Claim struct {
	ID         string      `json:"id"`
	Predicate  string      `json:"predicate"`
	Value      interface{} `json:"value"`
	Evidence   []string    `json:"evidence,omitempty"`
	ValidFrom  string      `json:"valid_from,omitempty"`
	ValidUntil *string     `json:"valid_until,omitempty"`
	Confidence Confidence  `json:"confidence,omitempty"`

	// ValidUntilOngoing records an explicit "valid_until": null, which the
	// spec defines as "the claim is still true" (as opposed to an absent
	// valid_until, which says nothing). ParseDocument sets it; Marshal writes
	// "valid_until": null when it is true and ValidUntil is nil.
	ValidUntilOngoing bool `json:"-"`
}

// MarshalJSON writes the claim, emitting "valid_until": null when
// ValidUntilOngoing is set and ValidUntil is nil.
func (c Claim) MarshalJSON() ([]byte, error) {
	type plain Claim // same fields, no methods: avoids recursion
	if c.ValidUntil != nil || !c.ValidUntilOngoing {
		return json.Marshal(plain(c))
	}
	return json.Marshal(struct {
		plain
		ValidUntil json.RawMessage `json:"valid_until"`
	}{plain: plain(c), ValidUntil: json.RawMessage("null")})
}

// EffectiveConfidence returns the claim's confidence, applying the spec
// default of ConfidenceHigh when the field is absent.
func (c *Claim) EffectiveConfidence() Confidence {
	if c.Confidence == "" {
		return ConfidenceHigh
	}
	return c.Confidence
}

// CitationPreferences expresses how the entity prefers to be cited.
type CitationPreferences struct {
	PreferredAttribution string   `json:"preferred_attribution,omitempty"`
	CanonicalLinks       []string `json:"canonical_links,omitempty"`
	DoNotCite            []string `json:"do_not_cite,omitempty"`
}

// AnswerConstraints expresses soft constraints for answer engines.
type AnswerConstraints struct {
	MustInclude         []string `json:"must_include,omitempty"`
	MustNotInclude      []string `json:"must_not_include,omitempty"`
	FreshnessWindowDays int      `json:"freshness_window_days,omitempty"`
}

// Audit configures the audit surface for the declaration.
type Audit struct {
	Mode           AuditMode `json:"mode"`
	SigningKeyURI  string    `json:"signing_key_uri,omitempty"`
	Signature      string    `json:"signature,omitempty"`
	EndpointURI    string    `json:"endpoint_uri,omitempty"`
	EndpointSchema string    `json:"endpoint_schema,omitempty"`
}

// Document is a complete AEO Protocol v0.1 declaration document.
type Document struct {
	AEOVersion          string               `json:"aeo_version"`
	Entity              Entity               `json:"entity"`
	Authority           Authority            `json:"authority"`
	Claims              []Claim              `json:"claims"`
	CitationPreferences *CitationPreferences `json:"citation_preferences,omitempty"`
	AnswerConstraints   *AnswerConstraints   `json:"answer_constraints,omitempty"`
	Audit               *Audit               `json:"audit,omitempty"`

	// raw holds facts about the parsed JSON that the typed fields cannot
	// represent (absent vs null vs zero). Validate reports them.
	raw rawFacts
}

// rawFacts are schema-relevant observations ParseDocument makes on the raw
// JSON. Go's decoder maps an absent member, a JSON null and a zero value to
// the same Go zero value, so these are recorded before that information is
// lost.
type rawFacts struct {
	// nullPaths lists members that were JSON null where the schema does not
	// permit null (everywhere except claims[*].value and claims[*].valid_until).
	nullPaths []string
	// claimMissing maps a claim index to the required members ("predicate",
	// "value") that were absent from that claim object.
	claimMissing map[int][]string
	// freshnessZero is true when answer_constraints.freshness_window_days
	// was present with the value 0 (schema minimum is 1).
	freshnessZero bool
}

// ParseDocument parses a byte slice into a Document. It rejects unknown
// fields anywhere in the structure, type mismatches, and any data after the
// JSON document.
//
// ParseDocument checks JSON syntax and shape only. Call Validate on the
// result to check the schema rules (required members, enums, formats,
// patterns, conditional audit fields).
func ParseDocument(raw []byte) (*Document, error) {
	if int64(len(raw)) > DefaultMaxBodyBytes {
		return nil, ErrResponseTooLarge
	}
	return parseDocument(raw)
}

// The HTTP client already enforced its caller-configured size policy.
func parseDocument(raw []byte) (*Document, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("aeo: invalid UTF-8")
	}
	keys := json.NewDecoder(bytes.NewReader(raw))
	keys.UseNumber()
	if err := checkObjectKeys(keys, 0); err != nil {
		return nil, fmt.Errorf("aeo: parse document: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d Document
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("aeo: parse document: %w", err)
	}
	if err := expectEOF(dec); err != nil {
		return nil, err
	}

	// Second pass over the same bytes as untyped JSON to recover what the
	// typed decode cannot see. The first pass succeeded, so this cannot fail
	// on syntax.
	var tree interface{}
	tdec := json.NewDecoder(bytes.NewReader(raw))
	tdec.UseNumber()
	if err := tdec.Decode(&tree); err != nil {
		return nil, fmt.Errorf("aeo: parse document: %w", err)
	}
	// encoding/json matches member names case-insensitively, and
	// DisallowUnknownFields does not reject a case variant such as "CLAIMS".
	// The schema's member names are exact (additionalProperties: false), so
	// a variant is an unknown member and is rejected here, like any other
	// unknown field. This also keeps the exact-name lookups in inspectRaw
	// sound.
	if err := checkMemberNames("", tree, reflect.TypeOf(d)); err != nil {
		return nil, err
	}
	d.raw = inspectRaw(tree, &d)
	return &d, nil
}

// checkMemberNames walks the untyped tree alongside the Go type it was
// decoded into and returns an error for any object key whose exact spelling
// is not a JSON member name of that type. Member names are read from the
// struct tags, so the check follows the types. claims[*].value (an
// interface{}) holds arbitrary JSON and is not checked.
func checkMemberNames(path string, v interface{}, t reflect.Type) error {
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		obj, ok := v.(map[string]interface{})
		if !ok {
			return nil // null or a shape the typed decode already accepted
		}
		fields := jsonFields(t)
		for key, child := range obj {
			ft, known := fields[key]
			if !known {
				where := path
				if where == "" {
					where = "top level"
				}
				return fmt.Errorf("aeo: parse document: unknown field %q at %s (member names are case-sensitive)", key, where)
			}
			childPath := key
			if path != "" {
				childPath = path + "." + key
			}
			if err := checkMemberNames(childPath, child, ft); err != nil {
				return err
			}
		}
	case reflect.Slice:
		arr, ok := v.([]interface{})
		if !ok {
			return nil
		}
		for i, child := range arr {
			if err := checkMemberNames(path+"["+strconv.Itoa(i)+"]", child, t.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}

// jsonFields maps the JSON member names of struct type t to their Go types.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	out := make(map[string]reflect.Type, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" || name == "" {
			continue
		}
		out[name] = f.Type
	}
	return out
}

// expectEOF reports an error if the decoder has anything left but whitespace.
func expectEOF(dec *json.Decoder) error {
	var extra json.RawMessage
	err := dec.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("aeo: parse document: data after JSON document: %w", err)
	}
	return errors.New("aeo: parse document: data after JSON document")
}

// inspectRaw walks the untyped JSON tree, records rawFacts, and sets
// Claim.ValidUntilOngoing on d for claims whose valid_until is null.
func inspectRaw(tree interface{}, d *Document) rawFacts {
	var f rawFacts
	top, ok := tree.(map[string]interface{})
	if !ok {
		return f
	}
	for key, v := range top {
		if key == "claims" {
			continue
		}
		collectNulls(key, v, &f.nullPaths)
	}
	if claims, ok := top["claims"].([]interface{}); ok {
		for i, item := range claims {
			path := "claims[" + strconv.Itoa(i) + "]"
			obj, ok := item.(map[string]interface{})
			if !ok {
				collectNulls(path, item, &f.nullPaths)
				continue
			}
			for _, req := range []string{"predicate", "value"} {
				if _, present := obj[req]; !present {
					if f.claimMissing == nil {
						f.claimMissing = map[int][]string{}
					}
					f.claimMissing[i] = append(f.claimMissing[i], req)
				}
			}
			for key, v := range obj {
				switch key {
				case "value":
					// Any JSON value, null included, is permitted.
				case "valid_until":
					if v == nil && i < len(d.Claims) {
						d.Claims[i].ValidUntilOngoing = true
					}
				default:
					collectNulls(path+"."+key, v, &f.nullPaths)
				}
			}
		}
	} else if top["claims"] == nil {
		if _, present := top["claims"]; present {
			f.nullPaths = append(f.nullPaths, "claims")
		}
	}
	if ac, ok := top["answer_constraints"].(map[string]interface{}); ok {
		if n, ok := ac["freshness_window_days"].(json.Number); ok {
			if i, err := n.Int64(); err == nil && i == 0 {
				f.freshnessZero = true
			}
		}
	}
	return f
}

// collectNulls appends the path of every JSON null at or below v.
func collectNulls(path string, v interface{}, out *[]string) {
	switch t := v.(type) {
	case nil:
		*out = append(*out, path)
	case map[string]interface{}:
		for k, child := range t {
			collectNulls(path+"."+k, child, out)
		}
	case []interface{}:
		for i, child := range t {
			collectNulls(path+"["+strconv.Itoa(i)+"]", child, out)
		}
	}
}

// ParseDocumentString is a convenience wrapper around ParseDocument.
func ParseDocumentString(raw string) (*Document, error) {
	return ParseDocument([]byte(raw))
}

// LoadDocument reads and parses a document from a file path.
func LoadDocument(path string) (*Document, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("aeo: open document: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, DefaultMaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("aeo: read %s: %w", path, err)
	}
	return ParseDocument(data)
}

// Marshal serializes the document to pretty-printed JSON.
func (d *Document) Marshal() ([]byte, error) {
	return json.MarshalIndent(d, "", "  ")
}

// ClaimIDs returns the IDs of all claims in the document.
func (d *Document) ClaimIDs() []string {
	ids := make([]string, len(d.Claims))
	for i, c := range d.Claims {
		ids[i] = c.ID
	}
	return ids
}

// EffectiveEvidence returns the evidence for c, applying the spec default:
// a claim without its own evidence is backed by authority.primary_sources.
func (d *Document) EffectiveEvidence(c *Claim) []string {
	if c != nil && len(c.Evidence) > 0 {
		return c.Evidence
	}
	return d.Authority.PrimarySources
}

// FindClaim returns a pointer to the claim with the given ID, or nil.
func (d *Document) FindClaim(id string) *Claim {
	for i := range d.Claims {
		if d.Claims[i].ID == id {
			return &d.Claims[i]
		}
	}
	return nil
}

// Decode keys before comparison so escaped and literal spellings collide.
// Include arbitrary objects stored in claim values.
func checkObjectKeys(dec *json.Decoder, depth int) error {
	if depth > 128 {
		return errors.New("JSON nesting exceeds 128 levels")
	}
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	seen := make(map[string]struct{})
	for dec.More() {
		if delim == '{' {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok {
				return errors.New("invalid JSON member")
			}
			if _, exists := seen[name]; exists {
				return errors.New("duplicate JSON member")
			}
			seen[name] = struct{}{}
		}
		if err := checkObjectKeys(dec, depth+1); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}
