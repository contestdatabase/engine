package engine

import (
	"io/fs"
	"reflect"
	"testing"

	"github.com/contestdatabase/spec"
)

// Every hand-calculated conformance case must come out exactly.
func TestConformance(t *testing.T) {
	paths, _ := fs.Glob(spec.FS, "contests/*.acd.yaml")
	cases := 0
	for _, path := range paths {
		var c Contest
		if err := Decode(readSpec(t, path), &c); err != nil {
			t.Fatal(err)
		}
		for i, cc := range c.Conformance {
			if cc.Expected == nil {
				continue
			}
			cases++
			res, err := Score(c, cc.Operator, cc.Log)
			if err != nil {
				t.Errorf("%s case %d: %v", path, i, err)
				continue
			}
			want := cc.Expected
			bad := res.Claimed != want.ClaimedScore ||
				(want.QSOPoints != nil && res.QSOPoints != *want.QSOPoints) ||
				(want.Multipliers != nil && float64(res.Multipliers) != *want.Multipliers)
			if bad {
				t.Errorf("%s case %d: got %v points, %d multipliers, %v; want %v, %v, %v",
					path, i, res.QSOPoints, res.Multipliers, res.Claimed, deref(want.QSOPoints), deref(want.Multipliers), want.ClaimedScore)
				for j, q := range res.QSOs {
					t.Logf("  %d %s: %+v", j, cc.Log[j].Call, q)
				}
			}
		}
	}
	if cases != 11 {
		t.Errorf("%d cases with expected results, want 11", cases)
	}
}

func deref(f *float64) any {
	if f == nil {
		return "-"
	}
	return *f
}

func decodeSpec(t *testing.T, path string) Contest {
	t.Helper()
	var c Contest
	if err := Decode(readSpec(t, path), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// An invalid QSO is no dupe candidate: the same station worked again,
// this time with a complete exchange, counts.
func TestInvalidIsNoDupeCandidate(t *testing.T) {
	c := decodeSpec(t, "contests/iaru-r1-145mhz.acd.yaml")
	cc := c.Conformance[0]
	log := append(cc.Log, LogRecord{Time: "2026-09-05T15:10Z", Band: "2m", Mode: "SSB", Call: "IK2XXX",
		Exchange: map[string]any{"rst": 59.0, "serial": "008", "locator": "JN45OL"}})
	res, err := Score(c, cc.Operator, log)
	if err != nil {
		t.Fatal(err)
	}
	first, again := res.QSOs[6], res.QSOs[7]
	if first.Valid || !again.Valid || again.Dupe || again.Points == 0 {
		t.Errorf("IK2XXX without locator, then with: %+v, %+v", first, again)
	}
}

// The else branch applies to every sender no earlier branch matched.
func TestElseBranch(t *testing.T) {
	c := decodeSpec(t, "contests/helvetia.acd.yaml")
	s := &scorer{c: c, me: map[string]any{}, parsed: map[string]Expr{}, datasets: map[string]any{}}
	for call, want := range map[string]*ElseSend{"HB9AA": nil, "DL1ABC": c.Exchange[len(c.Exchange)-1].Else} {
		e := &env{s: s, rec: LogRecord{Call: call}, worked: map[string]any{}, qso: map[string]any{}}
		got := e.branch()
		if want != nil && !reflect.DeepEqual(got, want.Send) || want == nil && reflect.DeepEqual(got, c.Exchange[len(c.Exchange)-1].Else.Send) {
			t.Errorf("%s: got branch %v", call, got)
		}
	}
}
