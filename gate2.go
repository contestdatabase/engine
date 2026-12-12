package engine

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Gate2 runs the checks of spec/GATES.md that weigh two parts of a document
// against each other. It expects a document that passed gate 1. The number in
// each comment is the check's number in GATES.md.
func Gate2(c Contest) []Problem {
	g := &gate2{c: c, cats: expandAll(c), meRead: map[string]bool{}}
	g.expressions()
	g.placeholders()
	g.uniqueIDs()
	g.selectors()
	g.byCategory()
	g.vocabularies()
	g.primitiveRefs()
	g.byGroup()
	g.elementNames()
	g.cabrilloName()
	g.typeCheck()
	g.unreadProfileFields()
	g.conformanceCases()
	g.partialDimensions()
	g.constantDimensions()
	g.contradictions()
	sortProblems(g.out)
	return g.out
}

type gate2 struct {
	c      Contest
	cats   []expanded
	exprs  []located
	meRead map[string]bool // me.* fields some expression reads
	out    []Problem
}

func (g *gate2) fail(path, format string, args ...any) {
	g.out = append(g.out, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
}

func (g *gate2) warn(path, format string, args ...any) {
	g.out = append(g.out, Problem{Path: path, Message: fmt.Sprintf(format, args...), Warning: true})
}

// located is one expression of the document and where it stands.
type located struct {
	Path    string
	Src     string
	Formula bool
	Kind    string // exchange, scoring, derive, definition, required_when, formula
	Def     string // the definition's name, for Kind definition
	Expr    Expr   // nil if it does not parse
}

// expressionsOf lists every expression of a document.
func expressionsOf(c Contest) []located {
	var out []located
	add := func(src, kind string, segs ...any) {
		if src != "" {
			out = append(out, located{Path: ptr(segs...), Src: src, Formula: kind == "formula", Kind: kind})
		}
	}
	for i, b := range c.Exchange {
		add(b.When, "exchange", "exchange", i, "when")
	}
	for i, r := range c.Scoring.QSOValid {
		add(r.When, "scoring", "scoring", "qso_valid", i, "when")
	}
	for i, r := range c.Scoring.QSOPoints {
		add(r.When, "scoring", "scoring", "qso_points", i, "when")
	}
	for i, m := range c.Scoring.Multipliers {
		add(m.When, "scoring", "scoring", "multipliers", i, "when")
	}
	for _, k := range sortedKeys(c.Scoring.Derive) {
		add(c.Scoring.Derive[k], "derive", "scoring", "derive", k)
	}
	for _, k := range sortedKeys(c.Definitions) {
		if e := c.Definitions[k].Expr; e != "" {
			out = append(out, located{Path: ptr("definitions", k, "expr"), Src: e, Kind: "definition", Def: k})
		}
	}
	for i, f := range c.OperatorProfile {
		add(f.RequiredWhen, "required_when", "operator_profile", i, "required_when")
		add(f.Derive, "derive", "operator_profile", i, "derive")
	}
	add(c.Scoring.Formula, "formula", "scoring", "formula")
	return out
}

// 14: every expression parses in the grammar of its position.
func (g *gate2) expressions() {
	g.exprs = expressionsOf(g.c)
	for i, l := range g.exprs {
		var err error
		if l.Formula {
			g.exprs[i].Expr, err = ParseFormula(l.Src)
		} else {
			g.exprs[i].Expr, err = ParseCondition(l.Src)
		}
		if err != nil {
			g.fail(l.Path, "does not parse: %v", err)
		}
	}
}

// 19: every {placeholder} names a dimension this category's expand enumerates.
func (g *gate2) placeholders() {
	for i, cat := range g.c.Categories {
		texts := []string{cat.ID, cat.Label, cat.Assisted.Template}
		for _, dim := range dimensions {
			v, _ := dimension(cat, dim)
			texts = append(texts, v)
		}
		for _, t := range texts {
			for _, m := range placeholder.FindAllStringSubmatch(t, -1) {
				if cat.Expand == nil || len(expandValues(*cat.Expand, m[1])) == 0 {
					g.fail(ptr("categories", i), "{%s} is not enumerated by this category's expand", m[1])
				}
			}
		}
		for _, dim := range dimensions {
			if cat.Expand == nil || len(expandValues(*cat.Expand, dim)) == 0 {
				continue
			}
			if v, _ := dimension(cat, dim); v != "{"+dim+"}" {
				g.fail(ptr("categories", i, dim), "expand enumerates %s, so the field must be \"{%s}\"", dim, dim)
			}
		}
	}
}

// 10, 11 and the reserved id of 20.
func (g *gate2) uniqueIDs() {
	ids := map[string]bool{}
	tokens := map[string]bool{}
	for _, e := range g.cats {
		if ids[e.ID] {
			g.fail(ptr("categories", e.Source), "category id %q occurs more than once after expansion", e.ID)
		}
		ids[e.ID] = true
		if e.ID == "default" {
			g.fail(ptr("categories", e.Source), "the category id \"default\" is reserved for by_category")
		}
		if e.NativeToken != "" {
			if tokens[e.NativeToken] {
				g.fail(ptr("categories", e.Source), "native_token %q occurs more than once after expansion", e.NativeToken)
			}
			tokens[e.NativeToken] = true
		}
	}
	ids = map[string]bool{}
	tokens = map[string]bool{}
	for i, o := range g.c.Overlays {
		if ids[o.ID] {
			g.fail(ptr("overlays", i), "overlay id %q occurs more than once", o.ID)
		}
		ids[o.ID] = true
		if o.NativeToken != "" {
			if tokens[o.NativeToken] {
				g.fail(ptr("overlays", i), "native_token %q occurs more than once", o.NativeToken)
			}
			tokens[o.NativeToken] = true
		}
	}
}

// 1 and 2: every id and every dimension value in a selector exists.
func (g *gate2) selectors() {
	check := func(s *Selector, segs ...any) {
		if s == nil {
			return
		}
		for i, id := range s.IDs {
			if !g.hasCategory(id) {
				g.fail(ptr(append(segs, "ids", i)...), "%q is not a category id", id)
			}
		}
		for _, dim := range dimensions {
			for _, v := range selectorValues(*s, dim) {
				if !g.hasDimensionValue(dim, v) {
					g.fail(ptr(append(segs, dim)...), "no category sets %s to %q", dim, v)
				}
			}
		}
	}
	constraints := func(cs []Constraint, segs ...any) {
		for i, c := range cs {
			check(c.AppliesTo, append(segs, i, "applies_to")...)
			check(c.Except, append(segs, i, "except")...)
		}
	}
	constraints(g.c.Constraints, "constraints")
	for i, o := range g.c.Overlays {
		check(o.AppliesTo, "overlays", i, "applies_to")
		check(o.Except, "overlays", i, "except")
		constraints(o.Constraints, "overlays", i, "constraints")
	}
}

func selectorValues(s Selector, dim string) []string {
	switch dim {
	case "operator":
		return s.Operator.Values
	case "band":
		return s.Band.Values
	case "mode":
		return s.Mode.Values
	case "power":
		return s.Power.Values
	case "assisted":
		var out []string
		for _, b := range s.Assisted.Values {
			out = append(out, strconv.FormatBool(b))
		}
		return out
	case "transmitters":
		return s.Transmitters.Values
	case "station":
		return s.Station.Values
	case "time":
		return s.Time.Values
	}
	return nil
}

func (g *gate2) hasCategory(id string) bool {
	return slices.ContainsFunc(g.cats, func(e expanded) bool { return e.ID == id })
}

func (g *gate2) hasDimensionValue(dim, v string) bool {
	return slices.ContainsFunc(g.cats, func(e expanded) bool {
		got, ok := dimension(e.Category, dim)
		return ok && got == v
	})
}

// 1 and 20: a by_category names categories, and all of them unless it has a
// default.
func (g *gate2) byCategory() {
	check := func(keys []string, segs ...any) {
		path := ptr(append(segs, "by_category")...)
		for _, k := range keys {
			if k != "default" && !g.hasCategory(k) {
				g.fail(path, "%q is not a category id", k)
			}
		}
		if slices.Contains(keys, "default") {
			return
		}
		var missing []string
		for _, e := range g.cats {
			if !slices.Contains(keys, e.ID) {
				missing = append(missing, e.ID)
			}
		}
		if len(missing) > 0 {
			g.fail(path, "no value and no default for %s", strings.Join(missing, ", "))
		}
	}
	g.eachElement(func(el Element, segs ...any) {
		if el.Value != nil && el.Value.ByCategory != nil {
			check(sortedKeys(el.Value.ByCategory), append(segs, "value")...)
		}
		if el.Scope != nil && el.Scope.ByCategory != nil {
			check(sortedKeys(el.Scope.ByCategory), append(segs, "scope")...)
		}
	})
}

// eachElement calls f for every exchange element with its path segments.
func (g *gate2) eachElement(f func(el Element, segs ...any)) {
	for i, b := range g.c.Exchange {
		for j, el := range b.Send {
			f(el, "exchange", i, "send", j)
		}
		if b.Else != nil {
			for j, el := range b.Else.Send {
				f(el, "exchange", i, "else", "send", j)
			}
		}
	}
}

// 3: every vocabulary is pinned in reference_data.
func (g *gate2) vocabularies() {
	g.eachElement(func(el Element, segs ...any) {
		if el.Vocabulary != "" && !g.hasDataset(el.Vocabulary) {
			g.fail(ptr(append(segs, "vocabulary")...), "%q is not listed in scoring.reference_data", el.Vocabulary)
		}
	})
	for i, f := range g.c.OperatorProfile {
		if f.Vocabulary != "" && !g.hasDataset(f.Vocabulary) {
			g.fail(ptr("operator_profile", i, "vocabulary"), "%q is not listed in scoring.reference_data", f.Vocabulary)
		}
	}
}

func (g *gate2) hasDataset(name string) bool {
	return slices.ContainsFunc(g.c.Scoring.ReferenceData, func(d DatasetRef) bool { return d.Name == name })
}

// 4, 5 and 6: calls name listed primitives with the right arguments, and
// group paths name declared groups.
func (g *gate2) primitiveRefs() {
	listed := map[string]bool{}
	for i, p := range g.c.Primitives {
		listed[p.Name] = true
		sig, ok := primitives[p.Name]
		switch {
		case !ok:
			g.fail(ptr("primitives", i), "no primitive %q exists", p.Name)
		case sig.Version != p.Version:
			g.fail(ptr("primitives", i), "%s has no contract version %q", p.Name, p.Version)
		}
	}
	for _, l := range g.exprs {
		walk(l.Expr, func(e Expr) {
			switch e := e.(type) {
			case Call:
				g.call(l.Path, e, listed[e.Name])
			case Path:
				g.groupPath(l.Path, e)
			}
		})
	}
}

func (g *gate2) call(path string, e Call, listed bool) {
	if !listed {
		g.fail(path, "%s is not listed in primitives", e.Name)
	}
	sig, ok := primitives[e.Name]
	if !ok {
		return
	}
	if len(e.Args) != len(sig.Params) {
		g.fail(path, "%s takes %d arguments, not %d", e.Name, len(sig.Params), len(e.Args))
		return
	}
	for i, typ := range sig.Params {
		if typ != "dataset" {
			continue
		}
		p, ok := e.Args[i].(Path)
		switch {
		case !ok || len(p.Parts) != 1:
			g.fail(path, "argument %d of %s must be a dataset name, not %s", i+1, e.Name, e.Args[i])
		case !g.hasDataset(p.Parts[0]):
			g.fail(path, "dataset %q is not listed in scoring.reference_data", p.Parts[0])
		}
	}
}

func (g *gate2) groupPath(path string, p Path) {
	if len(p.Parts) != 2 {
		return
	}
	var groups map[string][]string
	switch p.Parts[0] {
	case "band_groups":
		groups = g.c.Operating.BandGroups
	case "mode_groups":
		groups = g.c.Operating.ModeGroups
	default:
		return
	}
	if _, ok := groups[p.Parts[1]]; !ok {
		g.fail(path, "%s is not declared in operating", p)
	}
}

// 7: the keys of a by_group all come from one declaration block.
func (g *gate2) byGroup() {
	check := func(f *PointForm, segs ...any) {
		if f == nil || f.ByGroup == nil {
			return
		}
		inBand, inMode := true, true
		for k := range f.ByGroup {
			_, b := g.c.Operating.BandGroups[k]
			_, m := g.c.Operating.ModeGroups[k]
			inBand = inBand && b
			inMode = inMode && m
		}
		if !inBand && !inMode {
			g.fail(ptr(append(segs, "by_group")...), "the groups %s are not all declared in band_groups, nor all in mode_groups",
				strings.Join(sortedKeys(f.ByGroup), ", "))
		}
	}
	for i, r := range g.c.Scoring.QSOPoints {
		check(r.Then, "scoring", "qso_points", i, "then")
		check(r.Else, "scoring", "qso_points", i, "else")
	}
}

// 12: two elements of one branch never share a name.
func (g *gate2) elementNames() {
	check := func(els []Element, segs ...any) {
		seen := map[string]bool{}
		for j, el := range els {
			if seen[el.Name] {
				g.fail(ptr(append(segs, j, "name")...), "%q is sent twice in this branch", el.Name)
			}
			seen[el.Name] = true
		}
	}
	for i, b := range g.c.Exchange {
		check(b.Send, "exchange", i, "send")
		if b.Else != nil {
			check(b.Else.Send, "exchange", i, "else", "send")
		}
	}
}

// 13: cabrillo_name is null exactly when the contest does not submit Cabrillo.
func (g *gate2) cabrilloName() {
	n := g.c.Identity.CabrilloName
	isNull := !n.Set || n.Null
	switch {
	case g.c.Identity.LogFormat == "cabrillo" && isNull:
		g.fail("/identity/cabrillo_name", "a Cabrillo contest needs a cabrillo_name")
	case g.c.Identity.LogFormat != "cabrillo" && !isNull:
		g.fail("/identity/cabrillo_name", "must be null when log_format is %s", g.c.Identity.LogFormat)
	}
}

// walk calls f for e and every node below it.
func walk(e Expr, f func(Expr)) {
	if e == nil {
		return
	}
	f(e)
	switch e := e.(type) {
	case Binary:
		walk(e.L, f)
		walk(e.R, f)
	case Not:
		walk(e.X, f)
	case Call:
		for _, a := range e.Args {
			walk(a, f)
		}
	case List:
		for _, a := range e.Items {
			walk(a, f)
		}
	}
}

// ptr builds a JSON pointer from keys and indices.
func ptr(segs ...any) string {
	s := make([]string, len(segs))
	for i, seg := range segs {
		s[i] = fmt.Sprint(seg)
	}
	return pointer(s)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortProblems(ps []Problem) {
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].Path != ps[j].Path {
			return ps[i].Path < ps[j].Path
		}
		return ps[i].Message < ps[j].Message
	})
}
