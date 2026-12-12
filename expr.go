package engine

import (
	"fmt"
	"strconv"
	"strings"
)

// Expr is a node of a parsed expression. String writes it fully
// parenthesised, so two trees are equal exactly when their strings are.
type Expr interface {
	String() string
}

// Binary is and, or, ==, !=, in in a condition, and + - * / in a formula.
type Binary struct {
	Op   string
	L, R Expr
}

type Not struct{ X Expr }

// Path is a dotted name. A single part is a bare name: band, a dataset, or a
// field inside definitions[].expr.
type Path struct{ Parts []string }

type Call struct {
	Name string
	Args []Expr
}

type String struct{ Value string }

type Number struct{ Value float64 }

type List struct{ Items []Expr }

// Aggregate is sum(qso_points) or count(multipliers) in a formula.
type Aggregate struct{ Name string }

func (e Binary) String() string { return "(" + e.L.String() + " " + e.Op + " " + e.R.String() + ")" }
func (e Not) String() string    { return "(not " + e.X.String() + ")" }
func (e Path) String() string   { return strings.Join(e.Parts, ".") }
func (e Call) String() string   { return e.Name + "(" + join(e.Args) + ")" }
func (e String) String() string { return "'" + e.Value + "'" }
func (e Number) String() string { return strconv.FormatFloat(e.Value, 'f', -1, 64) }
func (e List) String() string   { return "[" + join(e.Items) + "]" }
func (e Aggregate) String() string {
	if e.Name == "sum" {
		return "sum(qso_points)"
	}
	return "count(multipliers)"
}

func join(es []Expr) string {
	s := make([]string, len(es))
	for i, e := range es {
		s[i] = e.String()
	}
	return strings.Join(s, ", ")
}

// SyntaxError says where in the source an expression stopped making sense.
type SyntaxError struct {
	Offset int // byte offset into the source
	Msg    string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("at %d: %s", e.Offset, e.Msg) }

// ParseCondition parses the boolean grammar of when, expr, required_when and
// derive (expression-language.md 1.1). It checks the grammar only: path
// depth, namespaces and types are gate 2.
func ParseCondition(src string) (Expr, error) {
	p, err := newParser(src)
	if err != nil {
		return nil, err
	}
	e, err := p.or()
	if err != nil {
		return nil, err
	}
	return e, p.end()
}

// ParseFormula parses the arithmetic grammar of formula
// (expression-language.md 1.2).
func ParseFormula(src string) (Expr, error) {
	p, err := newParser(src)
	if err != nil {
		return nil, err
	}
	e, err := p.additive()
	if err != nil {
		return nil, err
	}
	return e, p.end()
}

// Token kinds. Operators and punctuation are their own text.
const (
	tIdent  = "identifier"
	tNumber = "number"
	tString = "string"
	tEOF    = "end of expression"
)

type token struct {
	kind string // tIdent, tNumber, tString, tEOF, or the operator itself
	text string
	pos  int
}

func (t token) describe() string {
	if t.kind == tEOF {
		return t.kind
	}
	return "'" + t.text + "'"
}

var reserved = map[string]bool{"and": true, "or": true, "not": true, "in": true}

func lex(src string) ([]token, error) {
	var out []token
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case isLetter(c):
			j := i + 1
			for j < len(src) && (isLetter(src[j]) || isDigit(src[j]) || src[j] == '_' || src[j] == '-') {
				j++
			}
			word := src[i:j]
			kind := tIdent
			if reserved[word] {
				kind = word
			}
			out = append(out, token{kind, word, i})
			i = j
		case isDigit(c):
			j := i + 1
			for j < len(src) && isDigit(src[j]) {
				j++
			}
			if j+1 < len(src) && src[j] == '.' && isDigit(src[j+1]) {
				j += 2
				for j < len(src) && isDigit(src[j]) {
					j++
				}
			}
			out = append(out, token{tNumber, src[i:j], i})
			i = j
		case c == '\'':
			j := strings.IndexByte(src[i+1:], '\'')
			if j < 0 {
				return nil, &SyntaxError{i, "string is not closed"}
			}
			out = append(out, token{tString, src[i+1 : i+1+j], i})
			i += j + 2
		case strings.HasPrefix(src[i:], "==") || strings.HasPrefix(src[i:], "!="):
			out = append(out, token{src[i : i+2], src[i : i+2], i})
			i += 2
		case strings.IndexByte("()[],.+-*/", c) >= 0:
			out = append(out, token{string(c), string(c), i})
			i++
		default:
			return nil, &SyntaxError{i, fmt.Sprintf("unexpected character %q", c)}
		}
	}
	return append(out, token{tEOF, "", len(src)}), nil
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }

type parser struct {
	toks []token
	i    int
}

func newParser(src string) (*parser, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	return &parser{toks: toks}, nil
}

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

func (p *parser) expect(kind string) (token, error) {
	t := p.next()
	if t.kind != kind {
		return t, &SyntaxError{t.pos, fmt.Sprintf("expected '%s', found %s", kind, t.describe())}
	}
	return t, nil
}

func (p *parser) end() error {
	if t := p.peek(); t.kind != tEOF {
		return &SyntaxError{t.pos, "unexpected " + t.describe()}
	}
	return nil
}

// --- condition grammar ---

func (p *parser) or() (Expr, error) {
	l, err := p.and()
	for err == nil && p.peek().kind == "or" {
		p.next()
		var r Expr
		if r, err = p.and(); err == nil {
			l = Binary{"or", l, r}
		}
	}
	return l, err
}

func (p *parser) and() (Expr, error) {
	l, err := p.not()
	for err == nil && p.peek().kind == "and" {
		p.next()
		var r Expr
		if r, err = p.not(); err == nil {
			l = Binary{"and", l, r}
		}
	}
	return l, err
}

func (p *parser) not() (Expr, error) {
	if p.peek().kind != "not" {
		return p.comparison()
	}
	p.next()
	x, err := p.comparison()
	if err != nil {
		return nil, err
	}
	return Not{x}, nil
}

func (p *parser) comparison() (Expr, error) {
	l, err := p.primary()
	if err != nil {
		return nil, err
	}
	switch op := p.peek().kind; op {
	case "==", "!=", "in":
		p.next()
		r, err := p.primary()
		if err != nil {
			return nil, err
		}
		return Binary{op, l, r}, nil
	}
	return l, nil
}

func (p *parser) primary() (Expr, error) {
	t := p.peek()
	switch t.kind {
	case "(":
		p.next()
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		_, err = p.expect(")")
		return e, err
	case "[":
		p.next()
		items, err := p.items("]")
		return List{items}, err
	case tString:
		p.next()
		return String{t.text}, nil
	case tNumber, "-":
		return p.number()
	case tIdent:
		p.next()
		if p.peek().kind == "(" {
			p.next()
			args, err := p.items(")")
			return Call{t.text, args}, err
		}
		parts := []string{t.text}
		for p.peek().kind == "." {
			p.next()
			id, err := p.expect(tIdent)
			if err != nil {
				return nil, err
			}
			parts = append(parts, id.text)
		}
		return Path{parts}, nil
	}
	return nil, &SyntaxError{t.pos, "expected a value, found " + t.describe()}
}

// items parses a comma-separated list of conditions up to the closing token.
func (p *parser) items(closing string) ([]Expr, error) {
	var out []Expr
	if p.peek().kind == closing {
		p.next()
		return out, nil
	}
	for {
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		out = append(out, e)
		if p.peek().kind != "," {
			_, err = p.expect(closing)
			return out, err
		}
		p.next()
	}
}

// number reads a number literal. A minus belongs to it only when it touches
// the digits: "-1" is a number, "- 1" is not.
func (p *parser) number() (Expr, error) {
	t := p.next()
	text := t.text
	if t.kind == "-" {
		d := p.next()
		if d.kind != tNumber || d.pos != t.pos+1 {
			return nil, &SyntaxError{t.pos, "'-' must be followed directly by a digit"}
		}
		text = "-" + d.text
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, &SyntaxError{t.pos, err.Error()}
	}
	return Number{v}, nil
}

// --- formula grammar ---

func (p *parser) additive() (Expr, error) {
	l, err := p.multiplicative()
	for err == nil && (p.peek().kind == "+" || p.peek().kind == "-") {
		op := p.next().kind
		var r Expr
		if r, err = p.multiplicative(); err == nil {
			l = Binary{op, l, r}
		}
	}
	return l, err
}

func (p *parser) multiplicative() (Expr, error) {
	l, err := p.formulaPrimary()
	for err == nil && (p.peek().kind == "*" || p.peek().kind == "/") {
		op := p.next().kind
		var r Expr
		if r, err = p.formulaPrimary(); err == nil {
			l = Binary{op, l, r}
		}
	}
	return l, err
}

func (p *parser) formulaPrimary() (Expr, error) {
	t := p.peek()
	switch t.kind {
	case "(":
		p.next()
		e, err := p.additive()
		if err != nil {
			return nil, err
		}
		_, err = p.expect(")")
		return e, err
	case tNumber, "-":
		return p.number()
	case tIdent:
		return p.aggregate()
	}
	return nil, &SyntaxError{t.pos, "expected a number, sum(qso_points) or count(multipliers), found " + t.describe()}
}

// aggregate accepts exactly sum(qso_points) and count(multipliers): two fixed
// names, not calls.
func (p *parser) aggregate() (Expr, error) {
	name := p.next()
	want := map[string]string{"sum": "qso_points", "count": "multipliers"}[name.text]
	if want == "" {
		return nil, &SyntaxError{name.pos, "only sum(qso_points) and count(multipliers) may stand in a formula, found '" + name.text + "'"}
	}
	if _, err := p.expect("("); err != nil {
		return nil, err
	}
	arg, err := p.expect(tIdent)
	if err != nil || arg.text != want {
		return nil, &SyntaxError{arg.pos, fmt.Sprintf("%s takes only %s", name.text, want)}
	}
	if _, err := p.expect(")"); err != nil {
		return nil, err
	}
	return Aggregate{name.text}, nil
}
