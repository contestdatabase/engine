package engine

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Result is a claimed score and its reasons.
type Result struct {
	QSOPoints   float64     `json:"qso_points"`
	Multipliers int         `json:"multipliers"`
	Claimed     float64     `json:"claimed_score"`
	QSOs        []QSOResult `json:"qsos"`
	// Advisory lists the qso_valid entries that apply but are never checked.
	Advisory []string `json:"advisory,omitempty"`
	// NotChecked names what this engine does not evaluate yet.
	NotChecked []string `json:"not_checked,omitempty"`
}

// QSOResult is the breakdown of one line of the log.
type QSOResult struct {
	Valid       bool     `json:"valid"`
	Invalid     string   `json:"invalid,omitempty"` // why not
	Requirement int      `json:"requirement"`       // index into qso_valid that rejected it, -1 if none
	Dupe        bool     `json:"dupe,omitempty"`
	Points      float64  `json:"points"`
	Rule        int      `json:"rule"` // index into qso_points, -1 if none
	Multipliers []string `json:"multipliers,omitempty"`
	Absent      []string `json:"absent,omitempty"` // absent values that were read
}

// Score computes the claimed score of a log, in the order derive, validity,
// dupe, points, multipliers, formula. Constraints are not evaluated yet.
func Score(c Contest, profile OperatorProfile, log []LogRecord) (Result, error) {
	s := &scorer{c: c, profile: profile, me: map[string]any{}, datasets: map[string]any{}, parsed: map[string]Expr{}}
	if err := s.checkProfile(); err != nil {
		return Result{}, err
	}
	res := Result{NotChecked: []string{"constraints"}}
	for _, r := range c.Scoring.QSOValid {
		if r.Enforcement == "advisory" {
			res.Advisory = append(res.Advisory, r.Reason)
		}
	}
	readsReceived := s.receivedReadInScoring()
	seen := map[string]bool{} // dupe keys
	mults := map[string]bool{}
	for _, rec := range log {
		e := &env{s: s, rec: rec, received: map[string]any{}, worked: map[string]any{}, qso: map[string]any{}}
		q := QSOResult{Rule: -1}
		q.Invalid, q.Requirement = e.validity(readsReceived)
		if q.Invalid == "" {
			q.Valid = true
			key := e.dupeKey()
			q.Dupe = seen[key]
			seen[key] = true
		}
		if q.Valid && !q.Dupe {
			q.Points, q.Rule = e.points()
			for _, m := range e.multipliers() {
				if !mults[m] {
					mults[m] = true
					q.Multipliers = append(q.Multipliers, m)
				}
			}
			res.QSOPoints += q.Points
		}
		q.Absent = e.absent
		res.QSOs = append(res.QSOs, q)
		if s.err != nil {
			return Result{}, s.err
		}
	}
	res.Multipliers = len(mults)
	f, err := ParseFormula(c.Scoring.Formula)
	if err != nil {
		return Result{}, fmt.Errorf("formula: %w", err)
	}
	res.Claimed = formula(f, res.QSOPoints, float64(res.Multipliers))
	return res, nil
}

// checkProfile validates me.* before anything is scored
// (operator-profile.md, section 5).
func (s *scorer) checkProfile() error {
	p := s.profile
	if p.Call == "" {
		return fmt.Errorf("profile: call is missing")
	}
	i := slices.IndexFunc(Categories(s.c), func(c Category) bool { return c.ID == p.Category })
	if i < 0 {
		return fmt.Errorf("profile: %q is not a category of this contest", p.Category)
	}
	s.cat = Categories(s.c)[i]
	s.me["call"] = p.Call
	s.me["category"] = p.Category
	s.me["overlays"] = strings2any(p.Overlays)
	if p.Overlays == nil {
		s.me["overlays"] = []any{}
	}
	if p.DXCC != "" {
		s.me["dxcc"] = p.DXCC
	}
	if p.Cont != "" {
		s.me["cont"] = p.Cont
	}
	for name, v := range p.Fields {
		s.me[name] = v // a definition given explicitly, a boolean already
		if f, declared := s.profileField(name); declared {
			s.me[name] = coerce(v, f.Type, f.Multiple != nil && *f.Multiple)
		}
	}
	e := &env{s: s}
	for _, f := range s.c.OperatorProfile {
		required := f.Required != nil && *f.Required
		if f.RequiredWhen != "" {
			required = e.eval(s.parse(f.RequiredWhen), "") == true
		}
		if required && isAbsent(e.meValue(f.Name)) {
			return fmt.Errorf("profile: %s is required", f.Name)
		}
	}
	return s.err
}

// receivedReadInScoring is every received.X that scoring names anywhere: in
// derive, qso_valid, qso_points, multipliers or dupe.
func (s *scorer) receivedReadInScoring() map[string]bool {
	out := map[string]bool{}
	add := func(path string) {
		if name, ok := strings.CutPrefix(path, "received."); ok {
			out[name] = true
		}
	}
	for _, l := range expressionsOf(s.c) {
		if l.Formula || !strings.HasPrefix(l.Path, "/scoring/") {
			continue
		}
		walk(s.parse(l.Src), func(x Expr) {
			if p, ok := x.(Path); ok {
				add(p.String())
			}
		})
	}
	for _, d := range s.c.Scoring.Dupe {
		add(d)
	}
	for _, m := range s.c.Scoring.Multipliers {
		add(m.Source)
	}
	for _, r := range s.c.Scoring.QSOPoints {
		for _, f := range []*PointForm{r.Then, r.Else} {
			if f != nil {
				add(f.ValueOf)
			}
		}
	}
	return out
}

// validity picks the sender's exchange branch, takes the received elements
// from it, and returns why the QSO is invalid, or "", with the index of the
// qso_valid requirement that rejected it, or -1.
func (e *env) validity(readsReceived map[string]bool) (string, int) {
	branch := e.branch()
	for _, el := range branch {
		v := coerce(e.rec.Exchange[el.Name], el.Type, false)
		if isAbsent(v) {
			if readsReceived[el.Name] {
				e.noteAbsent("received." + el.Name)
				return "received." + el.Name + " is missing, and the sender's exchange carries it", -1
			}
			continue
		}
		e.received[el.Name] = v
	}
	for i, r := range e.s.c.Scoring.QSOValid {
		if r.When == "" {
			continue // advisory
		}
		// unknown here comes from a failed derivation: the QSO stays valid
		if e.eval(e.s.parse(r.When), "") == false {
			return r.Reason, i
		}
	}
	return "", -1
}

// branch is the first exchange branch whose condition holds with sender
// bound to the station worked.
func (e *env) branch() []Element {
	for _, b := range e.s.c.Exchange {
		switch {
		case b.Else != nil:
			return b.Else.Send
		case b.When == "" || e.eval(e.s.parse(b.When), "") == true:
			return b.Send
		}
	}
	return nil
}

// dupeKey: absent is a value of its own here, and absent equals absent.
func (e *env) dupeKey() string {
	var parts []string
	for _, path := range e.s.c.Scoring.Dupe {
		v := e.eval(Path{strings.Split(path, ".")}, "")
		if isAbsent(v) {
			parts = append(parts, "\x00")
			continue
		}
		parts = append(parts, text(v))
	}
	return strings.Join(parts, "\x1f")
}

// points: the first rule whose condition is exactly true wins. A form whose
// value is absent does not match either, and the search goes on.
func (e *env) points() (float64, int) {
	for i, r := range e.s.c.Scoring.QSOPoints {
		form := r.Else
		if form == nil {
			if e.eval(e.s.parse(r.When), "") != true {
				continue
			}
			form = r.Then
		}
		if v, ok := e.form(form); ok {
			return v, i
		}
	}
	return 0, -1
}

func (e *env) form(f *PointForm) (float64, bool) {
	switch {
	case f.Points != nil:
		return *f.Points, true
	case f.ByGroup != nil:
		ops := e.s.c.Operating
		for group, pts := range f.ByGroup {
			if slices.Contains(ops.BandGroups[group], e.rec.Band) || slices.Contains(ops.ModeGroups[group], e.rec.Mode) {
				return pts, true
			}
		}
		return 0, false
	}
	v, ok := e.eval(Path{strings.Split(f.ValueOf, ".")}, "").(float64)
	if !ok {
		return 0, false
	}
	switch f.Round {
	case "floor":
		v = math.Floor(v)
	case "ceil":
		v = math.Ceil(v)
	case "nearest":
		v = math.Floor(v + 0.5)
	}
	if f.Plus != nil {
		v += *f.Plus
	}
	return v, true
}

// multipliers returns this QSO's multiplier keys: source index, value and,
// for per_band, the band. An absent source contributes nothing.
func (e *env) multipliers() []string {
	var out []string
	for i, m := range e.s.c.Scoring.Multipliers {
		if m.When != "" && e.eval(e.s.parse(m.When), "") != true {
			continue
		}
		v := e.eval(Path{strings.Split(m.Source, ".")}, "")
		if isAbsent(v) {
			continue
		}
		key := fmt.Sprintf("%d:%s=%s", i, m.Source, text(v))
		if m.Scope == "per_band" {
			key += "@" + e.rec.Band
		}
		out = append(out, key)
	}
	return out
}

func text(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func formula(x Expr, points, mults float64) float64 {
	switch x := x.(type) {
	case Number:
		return x.Value
	case Aggregate:
		if x.Name == "sum" {
			return points
		}
		return mults
	case Binary:
		l, r := formula(x.L, points, mults), formula(x.R, points, mults)
		switch x.Op {
		case "+":
			return l + r
		case "-":
			return l - r
		case "*":
			return l * r
		case "/":
			return l / r
		}
	}
	return math.NaN()
}
