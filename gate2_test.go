package engine

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/contestdatabase/spec"
)

func TestGate2AcceptsSpec(t *testing.T) {
	var paths []string
	for _, glob := range []string{"contests/*.acd.yaml", "examples/*.acd.yaml"} {
		p, _ := fs.Glob(spec.FS, glob)
		paths = append(paths, p...)
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			for _, p := range runGate2(t, string(readSpec(t, path))) {
				t.Error(p)
			}
		})
	}
}

func runGate2(t *testing.T, src string) []Problem {
	t.Helper()
	var c Contest
	if err := Decode([]byte(src), &c); err != nil {
		t.Fatal(err)
	}
	return Gate2(c)
}

// Each case breaks full-spec in one place and names the check that must
// catch it, with a piece of the expected message.
func TestGate2Rejects(t *testing.T) {
	src := string(readSpec(t, "examples/full-spec.acd.yaml"))
	cases := []struct {
		check     int
		find, to  string
		path, msg string
	}{
		{1, "ids: [ms-high] } # cq-ww-ssb", "ids: [ms-nope] } # cq-ww-ssb", "/constraints/3/applies_to/ids/0", "not a category id"},
		{2, "applies_to: { station: distributed }", "applies_to: { station: rover }", "/applies_to/station", "no category sets station"},
		{3, "vocabulary: ss-precedence", "vocabulary: nope", "/vocabulary", "not listed in scoring.reference_data"},
		{4, "resolve_wpx_prefix(worked.call, prefix-allocations)", "resolve_wpx_prefix(worked.call, nope)", "/scoring/derive/worked.prefix", `dataset "nope"`},
		{4, "resolve_wpx_prefix(worked.call, prefix-allocations)", "resolve_wpx_prefix(worked.call, 'cty')", "/scoring/derive/worked.prefix", "must be a dataset name"},
		{5, "qrb(me.locator, received.locator)", "qrb(me.locator)", "/scoring/derive/qso.qrb", "takes 2 arguments, not 1"},
		{5, "  - { name: qrb, version: \"1\" }\n", "", "/scoring/derive/qso.qrb", "qrb is not listed"},
		{5, "{ name: qrb, version: \"1\" }", "{ name: qrb, version: \"2\" }", "/primitives/5", "no contract version"},
		{5, "{ name: qrb, version: \"1\" }", "{ name: qrz, version: \"1\" }", "/primitives/5", "no primitive \"qrz\""},
		{6, "when: worked.cont != me.cont", "when: worked.cont != me.cont and band in band_groups.nope", "/scoring/qso_points/", "band_groups.nope is not declared"},
		{7, "by_group: { low: 6, high: 3 }", "by_group: { low: 6, digital: 3 }", "/by_group", "not all declared in band_groups"},
		{10, "  - id: md\n", "  - id: school\n", "/categories/", `"school" occurs more than once`},
		{11, "native_token: CLASSIC", "native_token: ROOKIE", "/overlays/", `native_token "ROOKIE"`},
		{12, "- { name: locator, type: locator, length: 6 }\n", "- { name: rst, type: locator, length: 6 }\n", "/name", `"rst" is sent twice`},
		{13, "log_format: cabrillo # cabrillo | edi", "log_format: edi", "/identity/cabrillo_name", "must be null"},
		{14, "formula: sum(qso_points) * count(multipliers)", "formula: sum(qso_points) *", "/scoring/formula", "does not parse"},
		{19, `label: "Single Operator {band} {power}"`, `label: "Single Operator {band} {mode}"`, "/categories/", "{mode} is not enumerated"},
		{20, "              default: A\n", "", "/value/by_category", "no value and no default for so-high-all"},
		{20, "  - id: md\n", "  - id: default\n", "/categories/", "reserved"},
	}
	for _, c := range cases {
		if strings.Count(src, c.find) != 1 {
			t.Errorf("check %d: anchor %q does not occur exactly once", c.check, c.find)
			continue
		}
		found := false
		ps := runGate2(t, strings.Replace(src, c.find, c.to, 1))
		for _, p := range ps {
			if strings.Contains(p.Path, c.path) && strings.Contains(p.Message, c.msg) {
				found = true
			}
		}
		if !found {
			t.Errorf("check %d: no problem at %q with %q; got %v", c.check, c.path, c.msg, ps)
		}
	}
}

func TestCategoriesOrder(t *testing.T) {
	var c Contest
	if err := Decode(readSpec(t, "examples/full-spec.acd.yaml"), &c); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, cat := range Categories(c) {
		ids = append(ids, cat.ID)
		if strings.Contains(cat.ID+cat.Label+cat.Band+cat.Power, "{") {
			t.Errorf("%s: placeholder left after expansion", cat.ID)
		}
	}
	want := "soab-mixed-hp soab-cw-lp ms-high so-high-all so-low-all so-qrp-all so-high-160m"
	if got := strings.Join(ids[:7], " "); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if len(ids) != 3+21+3 {
		t.Errorf("got %d categories, want 27", len(ids))
	}
}

// The table of signatures must agree with the vectors the spec ships.
func TestPrimitiveTableMatchesVectors(t *testing.T) {
	paths, _ := fs.Glob(spec.FS, "primitives/*.vectors.yaml")
	if len(paths) != len(primitives) {
		t.Errorf("%d vector files, %d primitives in the table", len(paths), len(primitives))
	}
	for _, path := range paths {
		var v struct {
			Primitive string           `json:"primitive"`
			Version   string           `json:"version"`
			Datasets  map[string]any   `json:"datasets"`
			Vectors   []map[string]any `json:"vectors"`
		}
		tree, err := Parse(readSpec(t, path))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Canonical(tree)
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		sig, ok := primitives[v.Primitive]
		if !ok || sig.Version != v.Version {
			t.Errorf("%s: %s version %s is not in the table", path, v.Primitive, v.Version)
			continue
		}
		for _, vec := range v.Vectors {
			args, _ := vec["args"].([]any)
			if len(args) != len(sig.Params) {
				t.Errorf("%s vector %v: %d arguments, the table says %d", path, vec["id"], len(args), len(sig.Params))
			}
			for i, a := range args {
				m, _ := a.(map[string]any)
				_, isDataset := m["dataset"]
				if isDataset != (sig.Params[i] == "dataset") {
					t.Errorf("%s vector %v: argument %d does not match %s", path, vec["id"], i+1, sig.Params[i])
				}
			}
		}
	}
}
