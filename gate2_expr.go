package engine

import (
	"slices"
	"strings"
)

// Value types of the expression language (expression-language.md, section 2).
// A list carries its element type, "list<string>". The empty type means
// unknown: a problem has already been reported, and nothing that builds on
// it is reported again.
const (
	typeString  = "string"
	typeNumber  = "number"
	typeBoolean = "boolean"
	typeList    = "list<>" // the empty list literal, fits any list
)

func listOf(t string) string {
	if t == "" {
		return ""
	}
	return "list<" + t + ">"
}

func isList(t string) bool { return strings.HasPrefix(t, "list<") }

func elemOf(t string) string { return strings.TrimSuffix(strings.TrimPrefix(t, "list<"), ">") }

// valueType maps an ACD type — of an element, a profile field, or a
// primitive's result — to the language type it reads as.
func valueType(acd string) string {
	switch acd {
	case "serial", "number":
		return typeNumber
	case "boolean":
		return typeBoolean
	}
	return typeString
}

var core = map[string]string{
	"call": typeString, "category": typeString, "overlays": listOf(typeString),
	"dxcc": typeString, "cont": typeString,
}

// 15, 16, 17, 18 and the error half of 8 and 9: every path names a field
// that exists and may be read where it stands, and every expression is
// well typed.
func (g *gate2) typeCheck() {
	for _, l := range g.exprs {
		if l.Expr == nil || l.Formula {
			continue
		}
		t := typer{g: g, l: l}
		got := t.typeOf(l.Expr)
		if l.Kind == "derive" {
			c, ok := l.Expr.(Call)
			if ok && slices.ContainsFunc(c.Args, func(a Expr) bool { _, nested := a.(Call); return nested }) {
				ok = false
			}
			if !ok {
				g.fail(l.Path, "must be exactly one primitive call, without nesting")
			}
			continue
		}
		if got != "" && got != typeBoolean {
			g.fail(l.Path, "must be boolean, not %s", got)
		}
	}
	// Paths outside expressions follow the same rules.
	scoring := func(path, src string) string {
		t := typer{g: g, l: located{Path: path, Kind: "scoring"}}
		return t.typeOf(Path{strings.Split(src, ".")})
	}
	for i, d := range g.c.Scoring.Dupe {
		scoring(ptr("scoring", "dupe", i), d)
	}
	for i, m := range g.c.Scoring.Multipliers {
		scoring(ptr("scoring", "multipliers", i, "source"), m.Source)
	}
	for i, r := range g.c.Scoring.QSOPoints {
		for key, f := range map[string]*PointForm{"then": r.Then, "else": r.Else} {
			if f != nil && f.ValueOf != "" {
				path := ptr("scoring", "qso_points", i, key, "value_of")
				if got := scoring(path, f.ValueOf); got != "" && got != typeNumber {
					g.fail(path, "%s is %s, value_of needs a number", f.ValueOf, got)
				}
			}
		}
	}
}

// The warning half of 8: a declared profile field nobody reads or sends.
func (g *gate2) unreadProfileFields() {
	sent := map[string]bool{}
	g.eachElement(func(el Element, _ ...any) { sent[el.Name] = true })
	for i, f := range g.c.OperatorProfile {
		if !g.meRead[f.Name] && !sent[f.Name] {
			g.warn(ptr("operator_profile", i), "me.%s is declared but never read and never sent", f.Name)
		}
	}
}

type typer struct {
	g *gate2
	l located
}

func (t typer) typeOf(e Expr) string {
	switch e := e.(type) {
	case String:
		return typeString
	case Number:
		return typeNumber
	case List:
		return t.list(e)
	case Path:
		return t.path(e)
	case Call:
		return t.call(e)
	case Not:
		t.need(e.X, typeBoolean)
		return typeBoolean
	case Binary:
		switch e.Op {
		case "and", "or":
			t.need(e.L, typeBoolean)
			t.need(e.R, typeBoolean)
		case "==", "!=":
			l, r := t.typeOf(e.L), t.typeOf(e.R)
			if l != "" && r != "" && l != r {
				t.g.fail(t.l.Path, "%s compares %s with %s", e, l, r)
			}
		case "in":
			l, r := t.typeOf(e.L), t.typeOf(e.R)
			switch {
			case r == "" || r == typeList:
			case !isList(r):
				t.g.fail(t.l.Path, "right of in must be a list, %s is %s", e.R, r)
			case l != "" && l != elemOf(r):
				t.g.fail(t.l.Path, "%s looks for %s in a list of %s", e, l, elemOf(r))
			}
		}
		return typeBoolean
	}
	return ""
}

func (t typer) need(e Expr, want string) {
	if got := t.typeOf(e); got != "" && got != want {
		t.g.fail(t.l.Path, "%s is %s, expected %s", e, got, want)
	}
}

func (t typer) list(e List) string {
	if len(e.Items) == 0 {
		return typeList
	}
	elem := ""
	for _, it := range e.Items {
		got := t.typeOf(it)
		switch {
		case got == "":
			return ""
		case elem == "":
			elem = got
		case got != elem:
			t.g.fail(t.l.Path, "%s mixes %s and %s", e, elem, got)
			return ""
		}
	}
	return listOf(elem)
}

func (t typer) call(e Call) string {
	sig, ok := primitives[e.Name]
	if !ok || len(e.Args) != len(sig.Params) {
		return "" // check 5
	}
	for i, p := range sig.Params {
		if p == "dataset" {
			continue // check 4
		}
		if got := t.typeOf(e.Args[i]); got != "" && got != valueType(p) {
			t.g.fail(t.l.Path, "argument %d of %s must be %s, %s is %s", i+1, e.Name, valueType(p), e.Args[i], got)
		}
	}
	return valueType(sig.Returns)
}

func (t typer) path(p Path) string {
	g, path, kind := t.g, t.l.Path, t.l.Kind
	if kind == "definition" {
		if len(p.Parts) != 1 {
			g.fail(path, "%s: paths in definitions carry no prefix", p)
			return ""
		}
		return t.definitionField(p.Parts[0])
	}
	if len(p.Parts) == 1 {
		switch p.Parts[0] {
		case "band", "mode", "time":
			if kind == "required_when" {
				g.fail(path, "required_when may only read me.*, not %s", p)
			}
			return typeString
		}
		g.fail(path, "%s is not a value; a field needs a namespace such as worked.%s", p, p)
		return ""
	}
	if len(p.Parts) > 2 {
		g.fail(path, "%s: paths are exactly two levels deep", p)
		return ""
	}
	ns, name := p.Parts[0], p.Parts[1]
	if kind == "required_when" && ns != "me" {
		g.fail(path, "required_when may only read me.*, not %s", p)
		return ""
	}
	switch ns {
	case "me":
		return t.me(name)
	case "worked", "received", "qso":
		if kind == "exchange" {
			g.fail(path, "%s is not available in exchange", p)
			return ""
		}
		var got string
		var ok bool
		switch ns {
		case "worked":
			got, ok = g.workedField(name)
		case "received":
			got, ok = g.receivedField(name)
		default:
			got, ok = g.derived("qso." + name)
		}
		if !ok {
			g.fail(path, "%s does not exist: %s", p, missing[ns])
		}
		return got
	case "sender":
		if kind != "exchange" {
			g.fail(path, "%s: sender. is only available in exchange[].when", p)
			return ""
		}
		w, wok := g.workedField(name)
		m := t.me(name)
		if !wok {
			g.fail(path, "%s needs worked.%s as well: %s", p, name, missing["worked"])
			return ""
		}
		if m != "" && w != "" && m != w {
			g.fail(path, "%s is %s for me and %s for worked", p, m, w)
			return ""
		}
		return w
	case "band_groups", "mode_groups":
		return listOf(typeString) // check 6 says whether it is declared
	}
	g.fail(path, "%s: unknown namespace %s.", p, ns)
	return ""
}

var missing = map[string]string{
	"worked":   "a worked field is call, a derive target or a definition",
	"received": "no exchange branch sends it",
	"qso":      "no derive writes it",
}

// me resolves me.name and records that it was read.
func (t typer) me(name string) string {
	g := t.g
	g.meRead[name] = true
	if t.l.Kind == "required_when" {
		if _, declared := g.profileField(name); declared && core[name] == "" && !slices.Contains(dimensions, name) {
			g.fail(t.l.Path, "required_when may not read the profile field me.%s; only the core, the location fields and definitions", name)
			return ""
		}
	}
	got, ok := g.meField(name)
	if !ok {
		g.fail(t.l.Path, "me.%s is not declared: not core, not in operator_profile, not a definition for me", name)
	}
	return got
}

// definitionField resolves a bare name inside definitions[].expr under every
// prefix the definition applies to.
func (t typer) definitionField(name string) string {
	g := t.g
	def := g.c.Definitions[t.l.Def]
	if _, ok := g.c.Definitions[name]; ok {
		g.fail(t.l.Path, "definition %s reads definition %s; definitions do not call each other", t.l.Def, name)
		return ""
	}
	got := ""
	for _, prefix := range def.AppliesTo {
		var typ string
		var ok bool
		switch prefix {
		case "me":
			g.meRead[name] = true
			typ, ok = g.meField(name)
		case "worked":
			typ, ok = g.workedField(name)
		}
		if !ok {
			g.fail(t.l.Path, "%s is not a field of %s", name, prefix)
			return ""
		}
		if got == "" {
			got = typ
		}
	}
	return got
}

func (g *gate2) meField(name string) (string, bool) {
	if typ, ok := core[name]; ok {
		return typ, true
	}
	if name == "assisted" {
		return typeBoolean, true
	}
	if slices.Contains(dimensions, name) {
		return typeString, true
	}
	if f, ok := g.profileField(name); ok {
		typ := valueType(f.Type)
		if f.Multiple != nil && *f.Multiple {
			typ = listOf(typ)
		}
		return typ, true
	}
	if d, ok := g.c.Definitions[name]; ok && slices.Contains(d.AppliesTo, "me") {
		return typeBoolean, true
	}
	return "", false
}

func (g *gate2) profileField(name string) (ProfileField, bool) {
	i := slices.IndexFunc(g.c.OperatorProfile, func(f ProfileField) bool { return f.Name == name })
	if i < 0 {
		return ProfileField{}, false
	}
	return g.c.OperatorProfile[i], true
}

func (g *gate2) workedField(name string) (string, bool) {
	if name == "call" {
		return typeString, true
	}
	if typ, ok := g.derived("worked." + name); ok {
		return typ, true
	}
	if d, ok := g.c.Definitions[name]; ok && slices.Contains(d.AppliesTo, "worked") {
		return typeBoolean, true
	}
	return "", false
}

func (g *gate2) receivedField(name string) (string, bool) {
	typ, ok := "", false
	g.eachElement(func(el Element, _ ...any) {
		if el.Name == name {
			typ, ok = valueType(el.Type), true
		}
	})
	return typ, ok
}

// derived reports whether a derive writes target, and the result type of its
// primitive ("" if that is not known).
func (g *gate2) derived(target string) (string, bool) {
	src, ok := g.c.Scoring.Derive[target]
	if !ok {
		return "", false
	}
	if e, err := ParseCondition(src); err == nil {
		if c, ok := e.(Call); ok {
			if sig, ok := primitives[c.Name]; ok {
				return valueType(sig.Returns), true
			}
		}
	}
	return "", true
}
