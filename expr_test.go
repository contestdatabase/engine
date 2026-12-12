package engine

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/contestdatabase/spec"
)

// Every expression the spec's documents actually contain must parse, in the
// grammar of its position.
func TestParseSpecExpressions(t *testing.T) {
	var docs []string
	for _, glob := range []string{"contests/*.acd.yaml", "examples/*.acd.yaml"} {
		paths, _ := fs.Glob(spec.FS, glob)
		docs = append(docs, paths...)
	}
	n := 0
	for _, path := range docs {
		var c Contest
		if err := Decode(readSpec(t, path), &c); err != nil {
			t.Fatal(err)
		}
		conds, formula := expressionsOf(c)
		for _, src := range conds {
			n++
			if _, err := ParseCondition(src); err != nil {
				t.Errorf("%s: %q: %v", path, src, err)
			}
		}
		n++
		if _, err := ParseFormula(formula); err != nil {
			t.Errorf("%s: formula %q: %v", path, formula, err)
		}
	}
	if n < 50 {
		t.Fatalf("parsed %d expressions, want at least 50", n)
	}
}

func expressionsOf(c Contest) (conds []string, formula string) {
	add := func(s string) {
		if s != "" {
			conds = append(conds, s)
		}
	}
	for _, b := range c.Exchange {
		add(b.When)
	}
	for _, r := range c.Scoring.QSOValid {
		add(r.When)
	}
	for _, r := range c.Scoring.QSOPoints {
		add(r.When)
	}
	for _, m := range c.Scoring.Multipliers {
		add(m.When)
	}
	for _, d := range c.Scoring.Derive {
		add(d)
	}
	for _, d := range c.Definitions {
		add(d.Expr)
	}
	for _, f := range c.OperatorProfile {
		add(f.RequiredWhen)
		add(f.Derive)
	}
	return conds, c.Scoring.Formula
}

func TestParseCondition(t *testing.T) {
	cases := map[string]string{
		"a or b and c":               "(a or (b and c))",
		"a and b or c":               "((a and b) or c)",
		"not a and b":                "((not a) and b)",
		"not (a or b)":               "(not (a or b))",
		"me.wve":                     "me.wve",
		"worked.dxcc in ['K', 'VE']": "(worked.dxcc in ['K', 'VE'])",
		"received.zone == 14":        "(received.zone == 14)",
		"x != -1.5":                  "(x != -1.5)",
		"f()":                        "f()",
		"resolve_country(worked.call, cqww-countries)": "resolve_country(worked.call, cqww-countries)",
		"[]":                    "[]",
		"  sender.dxcc=='HB'  ": "(sender.dxcc == 'HB')",
		"'' == x":               "('' == x)",
		"andy or notary":        "(andy or notary)",
	}
	for src, want := range cases {
		e, err := ParseCondition(src)
		if err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got := e.String(); got != want {
			t.Errorf("%q: got %s, want %s", src, got, want)
		}
	}
}

func TestParseConditionRejects(t *testing.T) {
	for _, src := range []string{
		"",
		"a < b",
		"a + b",
		"a == b == c",
		"not not a",
		"(a",
		"a)",
		"'open",
		`"x" == a`,
		"f(a,)",
		"[a,]",
		"a.",
		"a..b",
		"x == - 1",
		"a b",
		"and",
		"x in",
		"1.",
	} {
		_, err := ParseCondition(src)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%q: got %v, want a SyntaxError", src, err)
		}
	}
}

func TestParseFormula(t *testing.T) {
	cases := map[string]string{
		"sum(qso_points) * count(multipliers)": "(sum(qso_points) * count(multipliers))",
		"sum(qso_points)":                      "sum(qso_points)",
		"1 + 2 * 3":                            "(1 + (2 * 3))",
		"(1 + 2) * 3":                          "((1 + 2) * 3)",
		"8 - 2 - 1":                            "((8 - 2) - 1)",
		"2 - -1":                               "(2 - -1)",
		"2 -1":                                 "(2 - 1)",
		"2-1":                                  "(2 - 1)",
		"sum( qso_points ) / count( multipliers )": "(sum(qso_points) / count(multipliers))",
	}
	for src, want := range cases {
		e, err := ParseFormula(src)
		if err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got := e.String(); got != want {
			t.Errorf("%q: got %s, want %s", src, got, want)
		}
	}
}

func TestParseFormulaRejects(t *testing.T) {
	for _, src := range []string{
		"",
		"sum(x)",
		"count(qso_points)",
		"worked.call * 2",
		"qso_points",
		"sum(qso_points) == 1",
		"max(1, 2)",
		"'a' + 1",
		"1 +",
		"2 - - 1",
	} {
		_, err := ParseFormula(src)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%q: got %v, want a SyntaxError", src, err)
		}
	}
}
