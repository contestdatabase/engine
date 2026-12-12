package engine

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// env is everything an expression can read while one QSO is scored.
// Derived values and definitions are computed on first read and kept.
type env struct {
	s        *scorer
	rec      LogRecord
	received map[string]any // only the elements of the sender's branch
	worked   map[string]any
	qso      map[string]any
	absent   []string // paths that were read and had no value
}

// scorer holds what stays the same for every QSO of one log.
type scorer struct {
	c        Contest
	cat      Category
	profile  OperatorProfile
	me       map[string]any
	datasets map[string]any
	parsed   map[string]Expr
	err      error // the first dataset that could not be loaded
}

func (s *scorer) parse(src string) Expr {
	if e, ok := s.parsed[src]; ok {
		return e
	}
	e, _ := ParseCondition(src) // gate 2 has parsed every expression
	s.parsed[src] = e
	return e
}

func (s *scorer) dataset(name string) any {
	if d, ok := s.datasets[name]; ok {
		return d
	}
	i := slices.IndexFunc(s.c.Scoring.ReferenceData, func(r DatasetRef) bool { return r.Name == name })
	if i < 0 {
		s.fail(fmt.Errorf("dataset %s is not in scoring.reference_data", name))
		return nil
	}
	d, err := loadDataset(name, s.c.Scoring.ReferenceData[i].Version)
	if err != nil {
		s.fail(err)
	}
	s.datasets[name] = d
	return d
}

func (s *scorer) fail(err error) {
	if s.err == nil {
		s.err = err
	}
}

func isAbsent(v any) bool {
	switch v.(type) {
	case Absent, Unknown, nil:
		return true
	}
	return false
}

// eval evaluates e. scope is "me" or "worked" inside a definition, where
// paths carry no prefix, and "" everywhere else.
func (e *env) eval(x Expr, scope string) any {
	switch x := x.(type) {
	case String:
		return x.Value
	case Number:
		return x.Value
	case List:
		out := make([]any, len(x.Items))
		for i, it := range x.Items {
			out[i] = e.eval(it, scope)
		}
		return out
	case Path:
		var v any
		switch {
		case scope != "" && len(x.Parts) == 1:
			v = e.lookup(scope, x.Parts[0])
		case len(x.Parts) == 1:
			v = e.free(x.Parts[0])
		default:
			v = e.lookup(x.Parts[0], x.Parts[1])
		}
		if isAbsent(v) {
			e.noteAbsent(x.String())
			return Absent{}
		}
		return v
	case Call:
		return e.call(x, scope)
	case Not:
		switch v := e.eval(x.X, scope).(type) {
		case bool:
			return !v
		}
		return Unknown{}
	case Binary:
		return e.binary(x, scope)
	}
	return Unknown{}
}

func (e *env) binary(x Binary, scope string) any {
	l := e.eval(x.L, scope)
	switch x.Op {
	case "and", "or":
		stop := x.Op == "or" // or stops on true, and on false
		if l == stop {
			return stop
		}
		r := e.eval(x.R, scope)
		if r == stop {
			return stop
		}
		if l == !stop && r == !stop {
			return !stop
		}
		return Unknown{}
	case "==", "!=":
		r := e.eval(x.R, scope)
		if isAbsent(l) || isAbsent(r) {
			return Unknown{}
		}
		return reflect.DeepEqual(l, r) == (x.Op == "==")
	case "in":
		r, ok := e.eval(x.R, scope).([]any)
		if isAbsent(l) || !ok {
			return Unknown{}
		}
		return slices.ContainsFunc(r, func(v any) bool { return reflect.DeepEqual(v, l) })
	}
	return Unknown{}
}

func (e *env) call(x Call, scope string) any {
	sig := primitives[x.Name]
	args := make([]any, len(x.Args))
	for i, a := range x.Args {
		if sig.Params[i] == "dataset" {
			args[i] = e.s.dataset(a.String())
			continue
		}
		args[i] = e.eval(a, scope)
	}
	return sig.Call(args)
}

// free is one of the three values of the QSO itself.
func (e *env) free(name string) any {
	v := map[string]string{"band": e.rec.Band, "mode": e.rec.Mode, "time": e.rec.Time}[name]
	if v == "" {
		return Absent{}
	}
	return v
}

func (e *env) lookup(ns, name string) any {
	switch ns {
	case "me":
		return e.meValue(name)
	case "worked", "sender":
		if name == "call" {
			return orAbsent(e.rec.Call)
		}
		return e.memo(e.worked, name, "worked")
	case "received":
		if v, ok := e.received[name]; ok {
			return v
		}
		return Absent{}
	case "qso":
		return e.memo(e.qso, name, "qso")
	case "band_groups":
		return strings2any(e.s.c.Operating.BandGroups[name])
	case "mode_groups":
		return strings2any(e.s.c.Operating.ModeGroups[name])
	}
	return Absent{}
}

// memo returns a derived field or a definition, computing it once.
func (e *env) memo(m map[string]any, name, ns string) any {
	if v, ok := m[name]; ok {
		return v
	}
	var v any = Absent{}
	if src, ok := e.s.c.Scoring.Derive[ns+"."+name]; ok {
		v = e.eval(e.s.parse(src), "")
	} else if d, ok := e.s.c.Definitions[name]; ok && slices.Contains(d.AppliesTo, ns) {
		v = e.eval(e.s.parse(d.Expr), ns)
	}
	m[name] = v
	return v
}

// meValue: a value the profile gives wins, then the core, the category, the
// derived location fields, a derived profile field and a definition.
func (e *env) meValue(name string) any {
	s := e.s
	if v, ok := s.me[name]; ok {
		return v
	}
	var v any = Absent{}
	if f, declared := s.profileField(name); declared && f.Derive != "" {
		v = e.eval(s.parse(f.Derive), "")
	} else if dim := slices.Index(dimensions, name); dim >= 0 {
		if d, ok := dimension(s.cat, name); ok {
			v = d
			if name == "assisted" {
				v = d == "true"
			}
		}
	} else if name == "dxcc" || name == "cont" {
		if slices.ContainsFunc(s.c.Scoring.ReferenceData, func(r DatasetRef) bool { return r.Name == "cty" }) {
			prim := map[string]string{"dxcc": "resolve_dxcc", "cont": "resolve_continent"}[name]
			v = primitives[prim].Call([]any{s.profile.Call, s.dataset("cty")})
		}
	} else if d, ok := s.c.Definitions[name]; ok && slices.Contains(d.AppliesTo, "me") {
		v = e.eval(s.parse(d.Expr), "me")
	}
	s.me[name] = v
	return v
}

func (s *scorer) profileField(name string) (ProfileField, bool) {
	i := slices.IndexFunc(s.c.OperatorProfile, func(f ProfileField) bool { return f.Name == name })
	if i < 0 {
		return ProfileField{}, false
	}
	return s.c.OperatorProfile[i], true
}

func (e *env) noteAbsent(path string) {
	if !slices.Contains(e.absent, path) {
		e.absent = append(e.absent, path)
	}
}

func orAbsent(s string) any {
	if s == "" {
		return Absent{}
	}
	return s
}

func strings2any(ss []string) any {
	if ss == nil {
		return Absent{}
	}
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// coerce brings a value from a log or a profile to the language type of its
// declared ACD type: an enum zone written as 14 is the string "14", a serial
// written as "003" is the number 3. null and "" are absent; 0 and false are
// values.
func coerce(v any, acdType string, multiple bool) any {
	if list, ok := v.([]any); ok && multiple {
		out := make([]any, 0, len(list))
		for _, it := range list {
			if c := coerce(it, acdType, false); !isAbsent(c) {
				out = append(out, c)
			}
		}
		return out
	}
	switch v := v.(type) {
	case nil:
		return Absent{}
	case string:
		if v == "" {
			return Absent{}
		}
		if valueType(acdType) == typeNumber {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				return f
			}
		}
		return v
	case float64:
		if valueType(acdType) == typeNumber {
			return v
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		if valueType(acdType) == typeBoolean {
			return v
		}
		return strconv.FormatBool(v)
	}
	return v
}
