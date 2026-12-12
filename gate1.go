package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"

	"github.com/contestdatabase/spec"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Problem is one finding of a gate: where in the document, and what is wrong.
type Problem struct {
	Path    string `json:"path"` // JSON pointer, "" is the whole document
	Message string `json:"message"`
	// Warning marks a finding that does not stop publication.
	Warning bool `json:"warning,omitempty"`
}

func (p Problem) String() string {
	path := p.Path
	if path == "" {
		path = "/"
	}
	if p.Warning {
		return path + ": warning: " + p.Message
	}
	return path + ": " + p.Message
}

// The schemas a document can be checked against, by file name in spec/schema.
const (
	SchemaContest  = "contest"
	SchemaInstance = "instance"
	SchemaOperator = "operator"
	SchemaVectors  = "vectors"
)

const schemaBase = "https://spec.contestdatabase.org/0.1/"

// Gate1 checks a tree from Parse against one of the spec's schemas. Problems
// in the document come back as the list; the error is only for a failure of
// the engine itself.
func Gate1(tree any, schema string) ([]Problem, error) {
	schemas, err := compiledSchemas()
	if err != nil {
		return nil, err
	}
	s, ok := schemas[schema]
	if !ok {
		return nil, fmt.Errorf("unknown schema %q", schema)
	}
	err = s.Validate(tree)
	if err == nil {
		return nil, nil
	}
	var verr *jsonschema.ValidationError
	if !errors.As(err, &verr) {
		return nil, err
	}
	return problemsOf(verr), nil
}

// compiledSchemas compiles every schema in spec.FS once, under its $id.
var compiledSchemas = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	files, err := fs.Glob(spec.FS, "schema/*.schema.json")
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	for _, f := range files {
		b, err := fs.ReadFile(spec.FS, f)
		if err != nil {
			return nil, err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if err := c.AddResource(schemaBase+f[len("schema/"):], doc); err != nil {
			return nil, err
		}
	}
	out := map[string]*jsonschema.Schema{}
	for _, name := range []string{SchemaContest, SchemaInstance, SchemaOperator, SchemaVectors} {
		s, err := c.Compile(schemaBase + name + ".schema.json")
		if err != nil {
			return nil, err
		}
		out[name] = s
	}
	return out, nil
})

// problemsOf collects the leaves of the error tree: the inner nodes only say
// "something below failed". The library's own flat output stops at a $ref and
// would hide the actual cause, so the tree is walked here.
func problemsOf(verr *jsonschema.ValidationError) []Problem {
	var out []Problem
	seen := map[Problem]bool{}
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) > 0 {
			for _, c := range e.Causes {
				walk(c)
			}
			return
		}
		p := Problem{Path: pointer(e.InstanceLocation), Message: describe(e.ErrorKind)}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	walk(verr)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Message < out[j].Message
	})
	return out
}

var english = message.NewPrinter(language.English)

func describe(k jsonschema.ErrorKind) string {
	// "false schema" is how JSON Schema says a key may not appear there.
	if _, ok := k.(*kind.FalseSchema); ok {
		return "not allowed here"
	}
	return k.LocalizedString(english)
}

// pointer writes a JSON pointer (RFC 6901).
func pointer(segments []string) string {
	var b strings.Builder
	for _, s := range segments {
		b.WriteByte('/')
		b.WriteString(strings.NewReplacer("~", "~0", "/", "~1").Replace(s))
	}
	return b.String()
}
