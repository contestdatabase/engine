package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// 21: scoring that reads me.* needs two conformance cases whose profiles
// differ in a field it reads.
func (g *gate2) conformanceCases() {
	read := map[string]bool{}
	for _, l := range g.exprs {
		if l.Expr == nil || !strings.HasPrefix(l.Path, "/scoring/") {
			continue
		}
		walk(l.Expr, func(e Expr) {
			if p, ok := e.(Path); ok && len(p.Parts) == 2 && p.Parts[0] == "me" {
				read[p.Parts[1]] = true
			}
		})
	}
	if len(read) == 0 {
		return
	}
	names := sortedKeys(read)
	cases := g.c.Conformance
	for i := range cases {
		for j := i + 1; j < len(cases); j++ {
			for _, name := range names {
				if g.differs(cases[i].Operator, cases[j].Operator, name, map[string]bool{}) {
					return
				}
			}
		}
	}
	if len(cases) < 2 {
		g.fail("/conformance", "scoring reads me.%s, so at least two cases are needed, not %d", strings.Join(names, ", me."), len(cases))
		return
	}
	g.fail("/conformance", "no two cases differ in me.%s, which scoring reads", strings.Join(names, ", me."))
}

// differs reports whether me.name can differ between two profiles. A field
// that is not given counts as differing when its source differs.
func (g *gate2) differs(a, b OperatorProfile, name string, seen map[string]bool) bool {
	if seen[name] {
		return false
	}
	seen[name] = true
	switch name {
	case "call":
		return a.Call != b.Call
	case "category":
		return a.Category != b.Category
	case "overlays":
		return !slices.Equal(a.Overlays, b.Overlays)
	}
	if va, vb, ok := given(a, name), given(b, name), true; va != nil && vb != nil && ok {
		return !reflect.DeepEqual(va, vb)
	}
	if slices.Contains(dimensions, name) {
		return a.Category != b.Category
	}
	if name == "dxcc" || name == "cont" {
		return a.Call != b.Call
	}
	if d, ok := g.c.Definitions[name]; ok && slices.Contains(d.AppliesTo, "me") {
		e, err := ParseCondition(d.Expr)
		if err != nil {
			return false // check 14
		}
		out := false
		walk(e, func(e Expr) {
			if p, ok := e.(Path); ok && len(p.Parts) == 1 {
				out = out || g.differs(a, b, p.Parts[0], seen)
			}
		})
		return out
	}
	if f, ok := g.profileField(name); ok && f.Derive != "" {
		return a.Call != b.Call
	}
	return !reflect.DeepEqual(given(a, name), given(b, name))
}

// given is the value a profile states for name, or nil.
func given(p OperatorProfile, name string) any {
	switch name {
	case "dxcc":
		if p.DXCC != "" {
			return p.DXCC
		}
		return nil
	case "cont":
		if p.Cont != "" {
			return p.Cont
		}
		return nil
	}
	return p.Fields[name]
}

// 22: a dimension set in some categories but not all.
func (g *gate2) partialDimensions() {
	for _, dim := range dimensions {
		var set, unset []string
		for _, e := range g.cats {
			if _, ok := dimension(e.Category, dim); ok {
				set = append(set, e.ID)
			} else {
				unset = append(unset, e.ID)
			}
		}
		switch {
		case len(set) == 0 || len(unset) == 0:
		case len(set) <= len(unset):
			g.warn("/categories", "%s is set only in %s", dim, strings.Join(set, ", "))
		default:
			g.warn("/categories", "%s is set everywhere except in %s", dim, strings.Join(unset, ", "))
		}
	}
}

// 23: a constant dimension, the same value wherever it is set, that no
// constraint selects on.
func (g *gate2) constantDimensions() {
	used := map[string]bool{}
	mark := func(s *Selector) {
		if s == nil {
			return
		}
		for _, dim := range dimensions {
			if len(selectorValues(*s, dim)) > 0 {
				used[dim] = true
			}
		}
	}
	g.eachConstraint(func(c Constraint, _ ...any) {
		mark(c.AppliesTo)
		mark(c.Except)
	})
	for _, dim := range dimensions {
		values := map[string]bool{}
		for _, e := range g.cats {
			if v, ok := dimension(e.Category, dim); ok {
				values[v] = true
			}
		}
		if len(values) == 1 && !used[dim] {
			g.warn("/categories", "%s is %s in every category that sets it, and no constraint selects on it", dim, sortedKeys(values)[0])
		}
	}
}

// 24: two constraints of one type, in one list, that apply to the same
// category and set the same field to different values. Constraints whose
// qualifiers differ are separate rules that hold side by side.
func (g *gate2) contradictions() {
	check := func(cs []Constraint, segs ...any) {
		for j := range cs {
			for i := range j {
				a, b := cs[i], cs[j]
				if a.Type != b.Type {
					continue
				}
				field := conflict(fieldsOf(a), fieldsOf(b))
				if field == "" {
					continue
				}
				var both []string
				for _, e := range g.cats {
					if applies(a, e.Category) && applies(b, e.Category) {
						both = append(both, e.ID)
					}
				}
				if len(both) > 0 {
					g.warn(ptr(append(segs, j)...), "contradicts %s on %s for %s", ptr(append(segs, i)...), field, strings.Join(both, ", "))
				}
			}
		}
	}
	check(g.c.Constraints, "constraints")
	for i, o := range g.c.Overlays {
		check(o.Constraints, "overlays", i, "constraints")
	}
}

var qualifiers = []string{"scope", "window", "window_type", "per_transmitter"}

// conflict names a field both set differently, or "" if there is none or
// the qualifiers differ.
func conflict(a, b map[string]any) string {
	for _, q := range qualifiers {
		if !reflect.DeepEqual(a[q], b[q]) {
			return ""
		}
	}
	for _, k := range sortedKeys(a) {
		if v, ok := b[k]; ok && !reflect.DeepEqual(a[k], v) {
			return k
		}
	}
	return ""
}

// fieldsOf is what a constraint says, without whom it says it to and without
// fields that add up rather than conflict.
func fieldsOf(c Constraint) map[string]any {
	c.AppliesTo, c.Except, c.Note, c.Fields, c.Description = nil, nil, "", nil, ""
	b, err := json.Marshal(c)
	if err != nil {
		panic(fmt.Sprint("marshal constraint: ", err)) // plain struct, cannot fail
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		panic(fmt.Sprint("unmarshal constraint: ", err))
	}
	return m
}

func applies(c Constraint, cat Category) bool {
	return (c.AppliesTo == nil || selects(*c.AppliesTo, cat)) && (c.Except == nil || !selects(*c.Except, cat))
}

// selects: keys combined with AND, the values of one key with OR.
func selects(s Selector, cat Category) bool {
	if len(s.IDs) > 0 && !slices.Contains(s.IDs, cat.ID) {
		return false
	}
	for _, dim := range dimensions {
		want := selectorValues(s, dim)
		if len(want) == 0 {
			continue
		}
		if v, ok := dimension(cat, dim); !ok || !slices.Contains(want, v) {
			return false
		}
	}
	return true
}

func (g *gate2) eachConstraint(f func(c Constraint, segs ...any)) {
	for i, c := range g.c.Constraints {
		f(c, "constraints", i)
	}
	for i, o := range g.c.Overlays {
		for j, c := range o.Constraints {
			f(c, "overlays", i, "constraints", j)
		}
	}
}
