package engine

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/contestdatabase/spec"
)

func TestGate1AcceptsSpec(t *testing.T) {
	cases := map[string]string{
		"contests/*.acd.yaml":       SchemaContest,
		"examples/*.acd.yaml":       SchemaContest,
		"instances/*.acd.yaml":      SchemaInstance,
		"primitives/*.vectors.yaml": SchemaVectors,
	}
	n := 0
	for glob, schema := range cases {
		paths, _ := fs.Glob(spec.FS, glob)
		for _, path := range paths {
			n++
			t.Run(path, func(t *testing.T) {
				for _, p := range gate1(t, readSpec(t, path), schema) {
					t.Error(p)
				}
			})
		}
	}
	if n < 22 {
		t.Fatalf("checked %d files, want at least 22", n)
	}
}

// The negative cases of the spec: each breaks a real document in exactly one
// way, and each must be rejected. This is the half with teeth — a schema that
// accepts everything passes the test above.
func TestGate1RejectsMutations(t *testing.T) {
	var mutations []struct {
		Name       string `json:"name"`
		Proves     string `json:"proves"`
		From       string `json:"from"`
		Find       string `json:"find"`
		To         string `json:"to"`
		TruncateAt string `json:"truncate_at"`
	}
	if err := Decode(readSpec(t, "tests/mutations.yaml"), &mutations); err != nil {
		t.Fatal(err)
	}
	if len(mutations) < 12 {
		t.Fatalf("found %d mutations, want at least 12", len(mutations))
	}
	for _, m := range mutations {
		t.Run(m.Name, func(t *testing.T) {
			src := string(readSpec(t, "contests/"+m.From+".acd.yaml"))
			// An anchor that matches nothing or twice is a broken test, not a
			// passing one.
			if n := strings.Count(src, m.Find); n != 1 {
				t.Fatalf("anchor occurs %d times in %s, want 1", n, m.From)
			}
			out := strings.Replace(src, m.Find, m.To, 1)
			if m.TruncateAt != "" {
				out, _, _ = strings.Cut(out, m.TruncateAt)
			}
			ps := gate1(t, []byte(out), SchemaContest)
			for _, p := range ps {
				t.Log(p)
			}
			if len(ps) == 0 {
				t.Errorf("not rejected, but it should prove: %s", m.Proves)
			}
		})
	}
}

func TestGate1UnknownSchema(t *testing.T) {
	if _, err := Gate1(map[string]any{}, "nope"); err == nil {
		t.Error("accepted an unknown schema name")
	}
}

func gate1(t *testing.T, data []byte, schema string) []Problem {
	t.Helper()
	tree, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	problems, err := Gate1(tree, schema)
	if err != nil {
		t.Fatal(err)
	}
	return problems
}
