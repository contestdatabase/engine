package engine

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/contestdatabase/spec"
)

func TestGate3AcceptsSpec(t *testing.T) {
	var paths []string
	for _, glob := range []string{"contests/*.acd.yaml", "examples/*.acd.yaml"} {
		p, _ := fs.Glob(spec.FS, glob)
		paths = append(paths, p...)
	}
	for _, path := range paths {
		for _, p := range Gate3(decodeSpec(t, path)) {
			if p.Warning {
				t.Log(path, p)
			} else {
				t.Error(path, p)
			}
		}
	}
}

func TestGate3Rejects(t *testing.T) {
	src := string(readSpec(t, "contests/iaru-r1-145mhz.acd.yaml"))
	cases := []struct {
		find, to, path, msg string
	}{
		{"claimed_score: 3138", "claimed_score: 3139", "/conformance/1/expected", "the engine gets 3138 points, 0 multipliers, score 3138"},
		{"      locator: IO91WM\n", "", "/conformance/1", "profile: locator is required"},
		{"category: so-lp", "category: so-nope", "/conformance/1", `"so-nope" is not a category`},
		{"  qso_points:\n    - else:", "  qso_points:\n    - when: band == '70cm'\n      then: 1\n    - else:", "/scoring/qso_points/0", "warning: never matched"},
	}
	for _, c := range cases {
		if strings.Count(src, c.find) != 1 {
			t.Errorf("anchor %q does not occur exactly once", c.find)
			continue
		}
		var contest Contest
		if err := Decode([]byte(strings.Replace(src, c.find, c.to, 1)), &contest); err != nil {
			t.Fatal(err)
		}
		found := false
		ps := Gate3(contest)
		for _, p := range ps {
			found = found || p.Path == c.path && strings.Contains(p.String(), c.msg)
		}
		if !found {
			t.Errorf("no problem at %s with %q; got %v", c.path, c.msg, ps)
		}
	}
}
