package aeo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// specExampleDir holds unmodified copies of the spec's examples/ folder.
// See testdata/spec/README.md for the source commit and license.
var specExampleDir = filepath.Join("testdata", "spec")

// wantSpecExamples is the number of examples vendored from the spec. The
// suite fails if the glob finds fewer, so an emptied or renamed folder can
// not pass silently.
const wantSpecExamples = 3

func specExamples(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(specExampleDir, "*.json"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) < wantSpecExamples {
		t.Fatalf("found %d spec examples in %s, want at least %d", len(files), specExampleDir, wantSpecExamples)
	}
	return files
}

// TestSpecConformance parses and validates every vendored spec example and
// requires each to pass, then checks that Marshal round-trips it without
// changing its meaning.
func TestSpecConformance(t *testing.T) {
	for _, path := range specExamples(t) {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			doc, err := ParseDocument(raw)
			if err != nil {
				t.Fatalf("ParseDocument: %v", err)
			}
			if err := doc.Validate(); err != nil {
				t.Fatalf("Validate: %v", err)
			}

			out, err := doc.Marshal()
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			again, err := ParseDocument(out)
			if err != nil {
				t.Fatalf("re-parse: %v", err)
			}
			if err := again.Validate(); err != nil {
				t.Fatalf("re-validate: %v", err)
			}
			if got, want := normalizeJSON(t, out), normalizeJSON(t, raw); !reflect.DeepEqual(got, want) {
				t.Errorf("round trip changed the document\n got: %s\nwant: %s", out, raw)
			}
		})
	}
}

// TestSpecExamplesMatchUpstream compares the vendored examples with a spec
// checkout. Set AEO_SPEC_DIR to the root of an aeo-protocol-spec clone.
func TestSpecExamplesMatchUpstream(t *testing.T) {
	dir := os.Getenv("AEO_SPEC_DIR")
	if dir == "" {
		t.Skip("AEO_SPEC_DIR not set")
	}
	upstream, err := filepath.Glob(filepath.Join(dir, "examples", "*.json"))
	if err != nil || len(upstream) == 0 {
		t.Fatalf("no examples under %s/examples (err=%v)", dir, err)
	}
	vendored := specExamples(t)
	if len(upstream) != len(vendored) {
		t.Errorf("upstream has %d examples, vendored %d", len(upstream), len(vendored))
	}
	for _, up := range upstream {
		name := filepath.Base(up)
		a := readNormalized(t, up)
		b := readNormalized(t, filepath.Join(specExampleDir, name))
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs from upstream", name)
		}
	}
}

// TestLegacyFixtureMatchesSpecCopy keeps testdata/aeo-person.json, used by
// the older tests, identical to the vendored spec copy.
func TestLegacyFixtureMatchesSpecCopy(t *testing.T) {
	a := readNormalized(t, filepath.Join("testdata", "aeo-person.json"))
	b := readNormalized(t, filepath.Join(specExampleDir, "aeo-person.json"))
	if !bytes.Equal(a, b) {
		t.Error("testdata/aeo-person.json differs from testdata/spec/aeo-person.json")
	}
}

func readNormalized(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

// normalizeJSON decodes b and drops empty arrays, which Marshal omits
// (omitempty cannot tell an empty list from an absent one; both mean "none").
func normalizeJSON(t *testing.T, b []byte) interface{} {
	t.Helper()
	var v interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return dropEmptyArrays(v)
}

func dropEmptyArrays(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		for k, child := range t {
			if arr, ok := child.([]interface{}); ok && len(arr) == 0 {
				delete(t, k)
				continue
			}
			t[k] = dropEmptyArrays(child)
		}
	case []interface{}:
		for i, child := range t {
			t[i] = dropEmptyArrays(child)
		}
	}
	return v
}
