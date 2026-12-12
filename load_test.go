package engine

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/contestdatabase/spec"
)

// Every YAML file of the spec must load, and JSON input must give the same
// canonical bytes as YAML input.
func TestParseSpecFiles(t *testing.T) {
	err := fs.WalkDir(spec.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		t.Run(path, func(t *testing.T) {
			canon := canonicalOf(t, readSpec(t, path))
			if again := canonicalOf(t, canon); !bytes.Equal(again, canon) {
				t.Errorf("JSON input gives other bytes than YAML input")
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Decoding into Contest and encoding again must give exactly the canonical
// bytes. A field the structs lack fails the decode, a field they invent or
// reshape fails the comparison.
func TestContestRoundTrip(t *testing.T) {
	paths, _ := fs.Glob(spec.FS, "contests/*.acd.yaml")
	examples, _ := fs.Glob(spec.FS, "examples/*.acd.yaml")
	paths = append(paths, examples...)
	if len(paths) < 7 {
		t.Fatalf("found %d documents, want at least 7", len(paths))
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			data := readSpec(t, path)
			var c Contest
			if err := Decode(data, &c); err != nil {
				t.Fatal(err)
			}
			out, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			want, got := canonicalOf(t, data), canonicalOf(t, out)
			if !bytes.Equal(got, want) {
				t.Errorf("round trip differs at byte %d:\n got  …%s\n want …%s", diffAt(got, want), around(got, want), around(want, got))
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"duplicate key":  "a: 1\na: 2\n",
		"anchor":         "a: &x 1\n",
		"alias":          "a: &x 1\nb: *x\n",
		"merge key":      "base: {x: 1}\nother:\n  <<: {x: 2}\n",
		"non-string key": "1: a\n",
		"custom tag":     "a: !thing x\n",
		"binary":         "a: !!binary aGk=\n",
		"infinity":       "a: .inf\n",
		"nan":            "a: .nan\n",
		"two documents":  "a: 1\n---\nb: 2\n",
		"empty":          "",
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(doc)); err == nil {
				t.Errorf("accepted %q", doc)
			}
		})
	}
}

func TestParseValues(t *testing.T) {
	cases := map[string]string{
		"a: 2026-10-24T00:00:00Z": `{"a":"2026-10-24T00:00:00Z"}`, // timestamp stays as written
		"a: 1\nb: 1.50\nc: 0.000": `{"a":1,"b":1.5,"c":0}`,
		`a: "1"`:                  `{"a":"1"}`,
		"a: no\nb: true":          `{"a":"no","b":true}`, // YAML 1.2: only true/false are booleans
		"a: null\nb: ~":           `{"a":null,"b":null}`,
		`{"z": 1, "a": "<&>"}`:    `{"a":"<&>","z":1}`, // JSON input, sorted, no HTML escaping
	}
	for doc, want := range cases {
		if got := string(canonicalOf(t, []byte(doc))); got != want {
			t.Errorf("%q: got %s, want %s", doc, got, want)
		}
	}
}

// A key the structs do not know is an error, also inside a union type.
func TestDecodeUnknownKey(t *testing.T) {
	cases := map[string]string{
		"top level":  "acd: \"0.1\"\nbogus: 1\n",
		"point form": "scoring: {qso_points: [{else: {by_group: {a: 1}, bogus: 1}}]}\n",
	}
	for name, doc := range cases {
		var c Contest
		if err := Decode([]byte(doc), &c); err == nil {
			t.Errorf("%s: accepted an unknown key", name)
		}
	}
}

func readSpec(t *testing.T, path string) []byte {
	t.Helper()
	b, err := fs.ReadFile(spec.FS, path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func canonicalOf(t *testing.T, data []byte) []byte {
	t.Helper()
	tree, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Canonical(tree)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func diffAt(a, b []byte) int {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i
}

func around(a, b []byte) []byte {
	i := diffAt(a, b)
	lo, hi := max(i-60, 0), min(i+60, len(a))
	return a[lo:hi]
}
