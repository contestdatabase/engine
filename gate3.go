package engine

import (
	"fmt"
	"strconv"
	"strings"
)

// Gate3 scores every conformance case. A case that cannot be scored, or
// whose totals differ from its expected ones, is an error. A point rule,
// multiplier source or checkable requirement that never matched in any case
// is a warning (document-structure.md, section 4.2).
func Gate3(c Contest) []Problem {
	var out []Problem
	rules, sources, rejected := map[int]bool{}, map[int]bool{}, map[int]bool{}
	for i, cc := range c.Conformance {
		path := ptr("conformance", i)
		res, err := Score(c, cc.Operator, cc.Log)
		if err != nil {
			out = append(out, Problem{Path: path, Message: err.Error()})
			continue
		}
		if w := cc.Expected; w != nil {
			if res.Claimed != w.ClaimedScore ||
				w.QSOPoints != nil && res.QSOPoints != *w.QSOPoints ||
				w.Multipliers != nil && float64(res.Multipliers) != *w.Multipliers {
				out = append(out, Problem{Path: path + "/expected", Message: fmt.Sprintf(
					"the engine gets %s points, %d multipliers, score %s",
					num(res.QSOPoints), res.Multipliers, num(res.Claimed))})
			}
		}
		for _, q := range res.QSOs {
			rules[q.Rule] = true
			rejected[q.Requirement] = true
			for _, m := range q.Multipliers {
				n, _, _ := strings.Cut(m, ":")
				i, _ := strconv.Atoi(n)
				sources[i] = true
			}
		}
	}
	never := func(seen map[int]bool, n int, what string, skip func(int) bool) {
		for i := range n {
			if !seen[i] && !skip(i) {
				out = append(out, Problem{Path: ptr("scoring", what, i), Message: "never matched in any conformance case", Warning: true})
			}
		}
	}
	s := c.Scoring
	none := func(int) bool { return false }
	never(rules, len(s.QSOPoints), "qso_points", none)
	never(sources, len(s.Multipliers), "multipliers", none)
	never(rejected, len(s.QSOValid), "qso_valid", func(i int) bool { return s.QSOValid[i].When == "" })
	return out
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
