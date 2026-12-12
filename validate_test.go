package aeo

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type jsonObj = map[string]interface{}

// loadSpecTree returns a vendored spec example as an untyped JSON tree.
func loadSpecTree(t *testing.T, name string) jsonObj {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(specExampleDir, name))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var m jsonObj
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return m
}

func obj(m jsonObj, key string) jsonObj { return m[key].(jsonObj) }

func claim(m jsonObj, i int) jsonObj { return m["claims"].([]interface{})[i].(jsonObj) }

// TestValidate_RejectsSchemaViolations mutates a valid spec example so it
// breaks exactly one schema rule, and checks Validate reports that rule at
// the expected path.
func TestValidate_RejectsSchemaViolations(t *testing.T) {
	cases := []struct {
		name     string
		example  string
		mutate   func(m jsonObj)
		wantPath string
	}{
		{"aeo_version not 0.1", "aeo-person.json", func(m jsonObj) { m["aeo_version"] = "0.2" }, "aeo_version"},
		{"entity type outside enum", "aeo-person.json", func(m jsonObj) { obj(m, "entity")["type"] = "Robot" }, "entity.type"},
		{"entity name empty", "aeo-person.json", func(m jsonObj) { obj(m, "entity")["name"] = "" }, "entity.name"},
		{"entity id not a URI", "aeo-person.json", func(m jsonObj) { obj(m, "entity")["id"] = "not a uri" }, "entity.id"},
		{"entity id relative", "aeo-person.json", func(m jsonObj) { obj(m, "entity")["id"] = "/people/miz" }, "entity.id"},
		{"canonical_url missing", "aeo-person.json", func(m jsonObj) { delete(obj(m, "entity"), "canonical_url") }, "entity.canonical_url"},
		{"alias empty", "aeo-person.json", func(m jsonObj) { obj(m, "entity")["aliases"] = []interface{}{""} }, "entity.aliases[0]"},
		{"primary_sources empty", "aeo-person.json", func(m jsonObj) { obj(m, "authority")["primary_sources"] = []interface{}{} }, "authority.primary_sources"},
		{"evidence link relative", "aeo-person.json", func(m jsonObj) { obj(m, "authority")["evidence_links"] = []interface{}{"relative/path"} }, "authority.evidence_links[0]"},
		{"verification type outside enum", "aeo-person.json", func(m jsonObj) {
			obj(m, "authority")["verifications"].([]interface{})[0].(jsonObj)["type"] = "twitter"
		}, "authority.verifications[0].type"},
		{"verification value empty", "aeo-person.json", func(m jsonObj) {
			obj(m, "authority")["verifications"].([]interface{})[0].(jsonObj)["value"] = ""
		}, "authority.verifications[0].value"},
		{"claims empty", "aeo-person.json", func(m jsonObj) { m["claims"] = []interface{}{} }, "claims"},
		{"claim id not kebab-case", "aeo-person.json", func(m jsonObj) { claim(m, 0)["id"] = "Current_Role" }, "claims[0].id"},
		{"claim id single character", "aeo-person.json", func(m jsonObj) { claim(m, 0)["id"] = "a" }, "claims[0].id"},
		{"claim id trailing hyphen", "aeo-person.json", func(m jsonObj) { claim(m, 0)["id"] = "role-" }, "claims[0].id"},
		{"claim id duplicated", "aeo-person.json", func(m jsonObj) { claim(m, 1)["id"] = claim(m, 0)["id"] }, "claims[1].id"},
		{"claim value absent", "aeo-person.json", func(m jsonObj) { delete(claim(m, 0), "value") }, "claims[0].value"},
		{"claim predicate absent", "aeo-person.json", func(m jsonObj) { delete(claim(m, 0), "predicate") }, "claims[0].predicate"},
		{"claim evidence relative", "aeo-person.json", func(m jsonObj) { claim(m, 0)["evidence"] = []interface{}{"nope"} }, "claims[0].evidence[0]"},
		{"valid_from month 13", "aeo-person.json", func(m jsonObj) { claim(m, 0)["valid_from"] = "2026-13-01" }, "claims[0].valid_from"},
		{"valid_from not a date", "aeo-person.json", func(m jsonObj) { claim(m, 0)["valid_from"] = "2026-01-01T00:00:00Z" }, "claims[0].valid_from"},
		{"valid_until not a date", "aeo-person.json", func(m jsonObj) { claim(m, 0)["valid_until"] = "yesterday" }, "claims[0].valid_until"},
		{"confidence outside enum", "aeo-person.json", func(m jsonObj) { claim(m, 0)["confidence"] = "certain" }, "claims[0].confidence"},
		{"canonical_links relative", "aeo-person.json", func(m jsonObj) {
			obj(m, "citation_preferences")["canonical_links"] = []interface{}{"github.com/x"}
		}, "citation_preferences.canonical_links[0]"},
		{"do_not_cite relative", "aeo-organization.json", func(m jsonObj) {
			obj(m, "citation_preferences")["do_not_cite"] = []interface{}{"old page"}
		}, "citation_preferences.do_not_cite[0]"},
		{"freshness zero", "aeo-person.json", func(m jsonObj) { obj(m, "answer_constraints")["freshness_window_days"] = 0 }, "answer_constraints.freshness_window_days"},
		{"freshness negative", "aeo-person.json", func(m jsonObj) { obj(m, "answer_constraints")["freshness_window_days"] = -5 }, "answer_constraints.freshness_window_days"},
		{"audit mode outside enum", "aeo-person.json", func(m jsonObj) { obj(m, "audit")["mode"] = "magic" }, "audit.mode"},
		{"audit mode absent", "aeo-person.json", func(m jsonObj) { delete(obj(m, "audit"), "mode") }, "audit.mode"},
		{"signature mode without signature", "aeo-organization.json", func(m jsonObj) { delete(obj(m, "audit"), "signature") }, "audit.signature"},
		{"signature mode without key", "aeo-organization.json", func(m jsonObj) { delete(obj(m, "audit"), "signing_key_uri") }, "audit.signing_key_uri"},
		{"endpoint mode without endpoint_uri", "aeo-person.json", func(m jsonObj) { obj(m, "audit")["mode"] = "endpoint" }, "audit.endpoint_uri"},
		{"endpoint_uri relative", "aeo-person.json", func(m jsonObj) {
			obj(m, "audit")["mode"] = "endpoint"
			obj(m, "audit")["endpoint_uri"] = "/audit"
		}, "audit.endpoint_uri"},
		{"aliases null", "aeo-person.json", func(m jsonObj) { obj(m, "entity")["aliases"] = nil }, "entity.aliases"},
		{"audit null", "aeo-person.json", func(m jsonObj) { m["audit"] = nil }, "audit"},
		{"claim evidence null", "aeo-person.json", func(m jsonObj) { claim(m, 0)["evidence"] = nil }, "claims[0].evidence"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			m := loadSpecTree(t, tc.example)
			tc.mutate(m)
			raw, err := json.Marshal(m)
			if err != nil {
				t.Fatalf("marshal mutated doc: %v", err)
			}
			doc, err := ParseDocument(raw)
			if err != nil {
				t.Fatalf("ParseDocument should accept the shape, got: %v", err)
			}
			err = doc.Validate()
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("Validate = %v, want *ValidationError", err)
			}
			for _, iss := range verr.Issues {
				if iss.Path == tc.wantPath {
					return
				}
			}
			t.Errorf("no issue at %q; got %v", tc.wantPath, verr.Issues)
		})
	}
}

func TestValidate_AllowsNullClaimValueAndValidUntil(t *testing.T) {
	m := loadSpecTree(t, "aeo-person.json")
	claim(m, 0)["value"] = nil
	claim(m, 1)["valid_until"] = nil
	raw, _ := json.Marshal(m)
	doc, err := ParseDocument(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidate_ReportsEveryIssueSorted(t *testing.T) {
	d := &Document{AEOVersion: "9", Entity: Entity{Type: "Robot"}}
	err := d.Validate()
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("want *ValidationError, got %v", err)
	}
	want := []string{"aeo_version", "authority.primary_sources", "claims", "entity.canonical_url", "entity.id", "entity.name", "entity.type"}
	if len(verr.Issues) != len(want) {
		t.Fatalf("got %d issues %v, want %d", len(verr.Issues), verr.Issues, len(want))
	}
	for i, p := range want {
		if verr.Issues[i].Path != p {
			t.Errorf("issue[%d].Path = %q, want %q", i, verr.Issues[i].Path, p)
		}
	}
	if !strings.Contains(err.Error(), "7 issues") {
		t.Errorf("Error() = %q, want it to count 7 issues", err.Error())
	}
}

func TestValidate_BuiltDocument(t *testing.T) {
	d := &Document{
		AEOVersion: ProtocolVersion,
		Entity: Entity{
			ID: "https://example.com/#org", Type: EntityOrganization,
			Name: "Example", CanonicalURL: "https://example.com/",
		},
		Authority: Authority{PrimarySources: []string{"https://example.com/"}},
		Claims: []Claim{{
			ID: "founded", Predicate: "foundingDate", Value: "2020",
			ValidFrom: "2020-01-01", ValidUntilOngoing: true,
		}},
		AnswerConstraints: &AnswerConstraints{MustInclude: []string{"founded"}},
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	out, err := d.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !strings.Contains(string(out), `"valid_until": null`) {
		t.Errorf("Marshal dropped the ongoing valid_until:\n%s", out)
	}
	if strings.Contains(string(out), "freshness_window_days") {
		t.Errorf("zero FreshnessWindowDays should be omitted:\n%s", out)
	}

	ended := "2024-12-31"
	d.Claims[0].ValidUntil = &ended
	if err := d.Validate(); err == nil {
		t.Error("ValidUntil plus ValidUntilOngoing should be rejected")
	}
}

func TestParseDocument_RecordsOngoingValidUntil(t *testing.T) {
	doc, err := ParseDocument(loadFixture(t))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	c := doc.FindClaim("current-role")
	if c == nil || !c.ValidUntilOngoing || c.ValidUntil != nil {
		t.Fatalf("current-role: want ValidUntilOngoing with nil ValidUntil, got %+v", c)
	}
	if other := doc.FindClaim("authored-spec"); other.ValidUntilOngoing {
		t.Error("authored-spec has no valid_until; ValidUntilOngoing should be false")
	}
	out, _ := doc.Marshal()
	if !strings.Contains(string(out), `"valid_until": null`) {
		t.Errorf("round trip lost valid_until: null:\n%s", out)
	}
}

func TestParseDocument_RejectsTrailingData(t *testing.T) {
	for _, tail := range []string{" {}", "x", `"more"`} {
		if _, err := ParseDocument(append(loadFixture(t), []byte(tail)...)); err == nil {
			t.Errorf("trailing %q: expected error", tail)
		}
	}
	if _, err := ParseDocument(append(loadFixture(t), []byte("\n\t \n")...)); err != nil {
		t.Errorf("trailing whitespace should be accepted: %v", err)
	}
}

func TestParseDocument_RejectsUnknownNestedField(t *testing.T) {
	m := loadSpecTree(t, "aeo-person.json")
	claim(m, 0)["weight"] = 3
	raw, _ := json.Marshal(m)
	if _, err := ParseDocument(raw); err == nil {
		t.Error("expected error on unknown claim field")
	}
}

func TestEffectiveDefaults(t *testing.T) {
	doc, err := LoadDocument(filepath.Join(specExampleDir, "aeo-person.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	loc := doc.FindClaim("location")
	if got := doc.EffectiveEvidence(loc); len(got) != len(doc.Authority.PrimarySources) || got[0] != doc.Authority.PrimarySources[0] {
		t.Errorf("claim without evidence: got %v, want primary_sources", got)
	}
	role := doc.FindClaim("current-role")
	if got := doc.EffectiveEvidence(role); len(got) != 2 || got[0] != "https://mizcausevic-dev.github.io/" {
		t.Errorf("claim with evidence: got %v", got)
	}
	var c Claim
	if c.EffectiveConfidence() != ConfidenceHigh {
		t.Error("absent confidence should default to high")
	}
	c.Confidence = ConfidenceLow
	if c.EffectiveConfidence() != ConfidenceLow {
		t.Error("explicit confidence should be kept")
	}
}

// TestParseDocument_RejectsCaseVariantMemberNames covers encoding/json's
// case-insensitive field matching: a key like "CLAIMS" would otherwise fill
// Claims while the exact-name raw checks never saw it.
func TestParseDocument_RejectsCaseVariantMemberNames(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(m jsonObj)
		want   string
	}{
		{"top-level CLAIMS", func(m jsonObj) {
			m["CLAIMS"] = []interface{}{jsonObj{"id": "ab"}}
			delete(m, "claims")
		}, `"CLAIMS" at top level`},
		{"top-level Answer_Constraints", func(m jsonObj) {
			m["Answer_Constraints"] = jsonObj{"freshness_window_days": 0}
			delete(m, "answer_constraints")
		}, `"Answer_Constraints" at top level`},
		{"nested entity Name", func(m jsonObj) {
			e := obj(m, "entity")
			e["Name"] = e["name"]
			delete(e, "name")
		}, `"Name" at entity`},
		{"claim Value", func(m jsonObj) {
			c := claim(m, 2)
			c["VALUE"] = c["value"]
			delete(c, "value")
		}, `"VALUE" at claims[2]`},
		{"verification Proof_URI", func(m jsonObj) {
			obj(m, "authority")["verifications"].([]interface{})[0].(jsonObj)["Proof_URI"] = "https://example.com/p"
		}, `"Proof_URI" at authority.verifications[0]`},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			m := loadSpecTree(t, "aeo-person.json")
			tc.mutate(m)
			raw, _ := json.Marshal(m)
			_, err := ParseDocument(raw)
			if err == nil {
				t.Fatal("expected parse error for case-variant member name")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %s", err, tc.want)
			}
		})
	}
}

// Keys inside a claim value are free-form and must not be checked.
func TestParseDocument_AllowsAnyKeysInClaimValue(t *testing.T) {
	m := loadSpecTree(t, "aeo-person.json")
	claim(m, 1)["value"] = jsonObj{"AddressLocality": "Cambridge", "Claims": []interface{}{1}}
	raw, _ := json.Marshal(m)
	doc, err := ParseDocument(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
