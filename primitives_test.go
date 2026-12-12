package engine

import (
	"encoding/json"
	"io/fs"
	"reflect"
	"testing"

	"github.com/contestdatabase/spec"
)

type vectorFile struct {
	Primitive string           `json:"primitive"`
	Version   string           `json:"version"`
	Datasets  map[string]any   `json:"datasets"`
	Vectors   []map[string]any `json:"vectors"`
}

func readVectors(t *testing.T) map[string]vectorFile {
	t.Helper()
	paths, _ := fs.Glob(spec.FS, "primitives/*.vectors.yaml")
	out := map[string]vectorFile{}
	for _, path := range paths {
		tree, err := Parse(readSpec(t, path))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Canonical(tree)
		var v vectorFile
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		out[path] = v
	}
	return out
}

// vectorValue turns { absent: true } and { unknown: true } into values.
func vectorValue(v any) any {
	if m, ok := v.(map[string]any); ok {
		switch {
		case m["absent"] == true:
			return Absent{}
		case m["unknown"] == true:
			return Unknown{}
		}
	}
	return v
}

func TestPrimitiveVectors(t *testing.T) {
	for path, v := range readVectors(t) {
		sig := primitives[v.Primitive]
		if sig.Call == nil {
			t.Logf("%s: not implemented yet", v.Primitive)
			continue
		}
		for _, vec := range v.Vectors {
			raw, _ := vec["args"].([]any)
			args := make([]any, len(raw))
			for i, a := range raw {
				args[i] = vectorValue(a)
				if m, ok := a.(map[string]any); ok && m["dataset"] != nil {
					name := m["dataset"].(string)
					version, _ := v.Datasets[name].(string)
					d, err := loadDataset(name, version)
					if err != nil {
						t.Fatal(err)
					}
					args[i] = d
				}
			}
			got, want := sig.Call(args), vectorValue(vec["expect"])
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s vector %v (%v): got %#v, want %#v", path, vec["id"], vec["checks"], got, want)
			}
		}
	}
}
