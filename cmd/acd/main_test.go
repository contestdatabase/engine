package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contestdatabase/engine"
	"github.com/contestdatabase/spec"
)

func specFile(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(spec.FS, name)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), filepath.Base(name))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestValidate(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"validate", specFile(t, "examples/full-spec.acd.yaml")}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out.String(), errOut.String())
	}
	if !strings.HasSuffix(out.String(), "ok\n") || !strings.Contains(out.String(), "gate 2 /categories: warning:") {
		t.Errorf("unexpected output:\n%s", out.String())
	}
	broken := specFile(t, "contests/helvetia.acd.yaml")
	data, _ := os.ReadFile(broken)
	os.WriteFile(broken, bytes.Replace(data, []byte("formula: "), []byte("formula: 2 * "), 1), 0o600)
	out.Reset()
	if code := run([]string{"validate", broken}, &out, &errOut); code != 1 || !strings.Contains(out.String(), "gate 3 /conformance/0/expected") {
		t.Errorf("exit %d for a wrong formula:\n%s", code, out.String())
	}
}

func TestScore(t *testing.T) {
	doc := specFile(t, "contests/iaru-r1-145mhz.acd.yaml")
	var c engine.Contest
	data, _ := os.ReadFile(doc)
	if err := engine.Decode(data, &c); err != nil {
		t.Fatal(err)
	}
	entry, _ := json.Marshal(c.Conformance[1])
	path := filepath.Join(t.TempDir(), "entry.json")
	// an entry is a conformance case without its expected result
	var m map[string]any
	json.Unmarshal(entry, &m)
	delete(m, "expected")
	entry, _ = json.Marshal(m)
	os.WriteFile(path, entry, 0o600)

	var out, errOut bytes.Buffer
	if code := run([]string{"score", doc, path}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var res engine.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Claimed != 3138 || len(res.QSOs) != 5 {
		t.Errorf("got %v with %d QSOs", res.Claimed, len(res.QSOs))
	}
}

func TestUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"frobnicate"}, &out, &errOut); code != 2 || !strings.HasPrefix(errOut.String(), "usage:") {
		t.Errorf("exit %d, %q", code, errOut.String())
	}
}
