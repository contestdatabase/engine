package engine

import (
	"reflect"
	"testing"
)

func testEnv(received map[string]any) *env {
	s := &scorer{me: map[string]any{}, parsed: map[string]Expr{}, datasets: map[string]any{}}
	s.c.Scoring.Dupe = []string{"received.x", "band"}
	return &env{s: s, rec: LogRecord{Band: "20m"}, received: received, worked: map[string]any{}, qso: map[string]any{}}
}

// The cases of absent-values.md, section 5, that a naive scorer gets wrong.
func TestThreeValued(t *testing.T) {
	cases := []struct {
		src      string
		received map[string]any
		want     any
	}{
		{"not (received.x == 'A')", nil, Unknown{}},                                      // 4
		{"received.x == 'A' and received.y == 'B'", map[string]any{"y": "C"}, false},     // 5
		{"received.x == 'A' and received.y == 'B'", map[string]any{"y": "B"}, Unknown{}}, // unknown and true
		{"received.x == 'A' or received.y == 'B'", map[string]any{"y": "B"}, true},       // unknown or true
		{"received.x == 'A' or received.y == 'B'", map[string]any{"y": "C"}, Unknown{}},  // unknown or false
		{"received.x in ['A', 'B']", nil, Unknown{}},                                     // absent in a list
		{"received.x != 'A'", map[string]any{"x": "B"}, true},                            // a plain comparison
		{"received.x == 0", map[string]any{"x": coerce(0.0, "number", false)}, true},     // 8: 0 is a value
	}
	for _, c := range cases {
		e, err := ParseCondition(c.src)
		if err != nil {
			t.Fatal(err)
		}
		if got := testEnv(c.received).eval(e, ""); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s with %v: got %#v, want %#v", c.src, c.received, got, c.want)
		}
	}
}

func TestCoerce(t *testing.T) {
	cases := []struct {
		v    any
		typ  string
		want any
	}{
		{"", "enum", Absent{}},  // 7: "" is the same as a missing key
		{nil, "enum", Absent{}}, // null too
		{0.0, "number", 0.0},    // 8: 0 is a value
		{14.0, "enum", "14"},    // an enum written as a number
		{"003", "serial", 3.0},  // a serial written as a string
		{false, "boolean", false},
	}
	for _, c := range cases {
		if got := coerce(c.v, c.typ, false); !reflect.DeepEqual(got, c.want) {
			t.Errorf("coerce(%#v, %s): got %#v, want %#v", c.v, c.typ, got, c.want)
		}
	}
}

// 6: in the dupe key, absent equals absent, and differs from any value.
func TestDupeKeyAbsent(t *testing.T) {
	a, b := testEnv(nil).dupeKey(), testEnv(map[string]any{}).dupeKey()
	if a != b {
		t.Errorf("two QSOs missing the same field: %q and %q differ", a, b)
	}
	if c := testEnv(map[string]any{"x": "A"}).dupeKey(); c == a {
		t.Errorf("absent and %q give the same key", "A")
	}
	// absent keeps its place: (absent, A) is not (A, absent)
	x, y := testEnv(map[string]any{"y": "A"}), testEnv(map[string]any{"x": "A"})
	x.s.c.Scoring.Dupe = []string{"received.x", "received.y"}
	y.s.c.Scoring.Dupe = x.s.c.Scoring.Dupe
	if x.dupeKey() == y.dupeKey() {
		t.Errorf("(absent, A) and (A, absent) give the same key")
	}
}
