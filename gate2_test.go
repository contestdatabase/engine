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
				if p.Warning && !strings.Contains(p.Message, "contradicts") {
					t.Log(p) // for the author to judge, not a failure
				} else {
					t.Error(p)
				}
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
		{8, "worked.country == me.country", "worked.country == me.nope", "/scoring/qso_points/2/when", "me.nope is not declared"},
		{8, "worked.country == me.country", "worked.country == 'DL'", "/operator_profile/7", "warning: me.country is declared but never read"},
		{9, "dupe: [worked.call, band, mode]", "dupe: [qso.call, band, mode]", "/scoring/dupe/0", "qso.call does not exist: no derive writes it"},
		{15, "when: worked.dxcc == 'HB'", "when: sender.dxcc == 'HB'", "/scoring/qso_points/1/when", "only available in exchange"},
		{15, "when: sender.dxcc == 'HB'", "when: worked.dxcc == 'HB'", "/exchange/0/when", "not available in exchange"},
		{15, "when: worked.dxcc == 'HB'", "when: dxcc == 'HB'", "/scoring/qso_points/1/when", "needs a namespace"},
		{15, "when: worked.dxcc == 'HB'", "when: worked.dxcc.x == 'HB'", "/scoring/qso_points/1/when", "exactly two levels"},
		{15, "when: worked.dxcc == 'HB'", "when: other.dxcc == 'HB'", "/scoring/qso_points/1/when", "unknown namespace"},
		{15, "is_in_dataset(received.section", "is_in_dataset(received.district", "/scoring/qso_valid/2/when", "no exchange branch sends it"},
		{15, "when: worked.dxcc == 'HB'", "when: worked.zone == 'HB'", "/scoring/qso_points/1/when", "worked.zone does not exist"},
		{15, `expr: "dxcc in ['K', 'VE']"`, `expr: "worked.dxcc in ['K', 'VE']"`, "/definitions/wve/expr", "carry no prefix"},
		{16, "when: worked.dxcc == 'HB'", "when: worked.dxcc == 14", "/scoring/qso_points/1/when", "compares string with number"},
		{16, "when: me.operator == 'swl'", "when: me.operator", "/scoring/qso_points/0/when", "must be boolean, not string"},
		{16, "in me.team_members", "in me.check", "/scoring/qso_valid/", "must be a list"},
		{16, `expr: "dxcc in ['K', 'VE']"`, `expr: "dxcc in ['K', 1]"`, "/definitions/wve/expr", "mixes string and number"},
		{16, "qrb(me.locator, received.locator)", "qrb(me.locator, received.serial)", "/scoring/derive/qso.qrb", "argument 2 of qrb must be string"},
		{16, "resolve_wpx_prefix(worked.call, prefix-allocations)", "resolve_wpx_prefix(normalize_call(worked.call), prefix-allocations)", "/scoring/derive/worked.prefix", "without nesting"},
		{16, "    - else: 1\n", "    - else: { value_of: worked.dxcc }\n", "/scoring/qso_points/4/else/value_of", "value_of needs a number"},
		{17, `required_when: "me.wve"`, `required_when: "me.check == 'AB'"`, "/operator_profile/4/required_when", "may not read the profile field me.check"},
		{17, `required_when: "me.wve"`, `required_when: "band == '20m'"`, "/operator_profile/4/required_when", "may only read me.*"},
		{18, `expr: "dxcc in ['K', 'VE']"`, `expr: "wve"`, "/definitions/wve/expr", "definitions do not call each other"},
		{19, "    mode: ssb\n    power: \"{power}\"\n", "    mode: ssb\n", "/categories/3/power", `the field must be "{power}"`},
		{21, "call: W1AW\n      category: so-low-20m\n      check: \"72\"\n      locator: FN31PR\n", "call: HB9HIL\n      category: soab-mixed-hp\n      check: \"72\"\n", "/conformance", "no two cases differ in me.band"},
		{21, secondCase, "", "/conformance", "at least two cases are needed, not 1"},
		{22, "    mode: ssb\n    power: \"{power}\"\n", "    power: \"{power}\"\n", "/categories", "warning: mode is set only in soab-mixed-hp, soab-cw-lp, ms-high, md, school, swl"},
		{23, "    mode: ssb\n    power: \"{power}\"\n", "    mode: ssb\n    time: 6-hours\n    power: \"{power}\"\n", "/categories", "warning: time is 6-hours in every category"},
		{24, "    except: { station: school } # otherwise it contradicts the entry below\n", "", "/constraints/7", "warning: contradicts /constraints/6 on required for school"},
	}
	for _, c := range cases {
		if strings.Count(src, c.find) != 1 {
			t.Errorf("check %d: anchor %q does not occur exactly once", c.check, c.find)
			continue
		}
		found := false
		ps := runGate2(t, strings.Replace(src, c.find, c.to, 1))
		for _, p := range ps {
			if strings.Contains(p.Path, c.path) && strings.Contains(p.String(), c.msg) {
				found = true
			}
		}
		if !found {
			t.Errorf("check %d: no problem at %q with %q; got %v", c.check, c.path, c.msg, ps)
		}
	}
}

const secondCase = `  - operator:
      call: W1AW
      category: so-low-20m
      check: "72"
      locator: FN31PR
      location: CT
      zone: 5

    log:
      - { time: "2026-04-25T14:10Z", band: 20m, mode: SSB, call: HB9AA, rst: 59, canton: ZH }
      - { time: "2026-04-25T14:12Z", band: 20m, mode: SSB, call: DL1ABC, rst: 59, serial: "012" }
`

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
