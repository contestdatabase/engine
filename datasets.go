package engine

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/contestdatabase/spec"
)

// loadDataset reads a dataset the way a document names it in
// scoring.reference_data.
func loadDataset(name, version string) (any, error) {
	switch name {
	case "cty", "cqww-countries", "prefix-allocations":
		b, err := fs.ReadFile(spec.FS, "data/cty/"+version+"/cty.dat")
		if err != nil {
			return nil, fmt.Errorf("dataset %s %s: %w", name, version, err)
		}
		return parseCty(string(b), name == "cqww-countries")
	case "arrl-sections":
		b, err := fs.ReadFile(spec.FS, "data/adif/"+version+"/arrl_section.tsv")
		if err != nil {
			return nil, fmt.Errorf("dataset %s %s: %w", name, version, err)
		}
		return parseSections(string(b))
	}
	return nil, fmt.Errorf("dataset %s: unknown to this engine", name)
}

// cty is a cty.dat read as one country list.
type cty struct {
	calls    map[string]ctyHit // =CALL entries, exact callsigns
	prefixes map[string]ctyHit
}

type ctyHit struct {
	Key  string // the entity's primary prefix, without "*"
	Cont string
}

// Overrides an alias may carry: (CQ zone) [ITU zone] <lat/lon> {continent} ~UTC offset~.
var ctyOverride = regexp.MustCompile(`\(.*?\)|\[.*?\]|<.*?>|\{.*?\}|~.*?~`)

var ctyCont = regexp.MustCompile(`\{(\w+)\}`)

// parseCty reads the entity records. Entities whose primary prefix starts
// with "*" count for CQ WW and WAE only; without starred, their prefixes
// fall through to the DXCC entity they belong to.
func parseCty(data string, starred bool) (*cty, error) {
	c := &cty{calls: map[string]ctyHit{}, prefixes: map[string]ctyHit{}}
	data = strings.ReplaceAll(data, "\r", "")
	for record := range strings.SplitSeq(data, ";") {
		record = strings.TrimSpace(record)
		if record == "" {
			continue
		}
		head, aliases, ok := strings.Cut(record, "\n")
		fields := strings.Split(head, ":")
		if !ok || len(fields) < 8 {
			return nil, fmt.Errorf("cty: malformed record %q", head)
		}
		key := strings.TrimSpace(fields[7])
		if strings.HasPrefix(key, "*") {
			if !starred {
				continue
			}
			key = key[1:]
		}
		cont := strings.TrimSpace(fields[3])
		for alias := range strings.SplitSeq(aliases, ",") {
			alias = strings.TrimSpace(alias)
			hit := ctyHit{Key: key, Cont: cont}
			if m := ctyCont.FindStringSubmatch(alias); m != nil {
				hit.Cont = m[1]
			}
			alias = ctyOverride.ReplaceAllString(alias, "")
			if exact, ok := strings.CutPrefix(alias, "="); ok {
				c.calls[exact] = hit
			} else if alias != "" {
				c.prefixes[alias] = hit
			}
		}
	}
	return c, nil
}

// Parts after a "/" that say how a station operates, not where.
var ctySuffix = map[string]bool{"P": true, "M": true, "MM": true, "AM": true, "QRP": true, "A": true, "B": true, "J": true, "LH": true}

// lookup resolves a callsign. An exact entry wins; otherwise an added
// prefix with its own entity wins over the base callsign, by longest match.
func (c *cty) lookup(call string) (ctyHit, bool) {
	call = strings.ToUpper(call)
	if hit, ok := c.calls[call]; ok {
		return hit, true
	}
	var parts []string
	for p := range strings.SplitSeq(call, "/") {
		if !ctySuffix[p] && !(len(p) == 1 && p[0] >= '0' && p[0] <= '9') {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return ctyHit{}, false
	}
	// ponytail: of two parts the shorter one is the prefix; a call area
	// digit after a "/" (W1AW/4) is dropped, not applied.
	base := parts[0]
	for _, p := range parts[1:] {
		if len(p) < len(base) {
			base = p
		}
	}
	if hit, ok := c.calls[base]; ok {
		return hit, true
	}
	for n := len(base); n > 0; n-- {
		if hit, ok := c.prefixes[base[:n]]; ok {
			return hit, true
		}
	}
	return ctyHit{}, false
}

// ctyPrimitive looks a callsign up and returns one field of the result.
func ctyPrimitive(field func(ctyHit) string) func([]any) any {
	return func(args []any) any {
		call, ok := args[0].(string)
		c, isCty := args[1].(*cty)
		if !ok || !isCty {
			return Absent{}
		}
		hit, found := c.lookup(call)
		if !found {
			return Absent{}
		}
		return field(hit)
	}
}

// keys is a dataset that is only a set of valid values.
type keys map[string]bool

// parseSections reads the ADIF ARRL Section table: abbreviation, from date,
// deleted date. A deleted section is not a key.
func parseSections(data string) (keys, error) {
	out := keys{}
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	for _, line := range lines[1:] {
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("arrl-sections: malformed line %q", line)
		}
		if f[2] == "" {
			out[f[0]] = true
		}
	}
	return out, nil
}

// isInDataset compares exactly: no case folding, no trimming. An absent
// value is unknown, not false.
func isInDataset(args []any) any {
	v, ok := args[0].(string)
	k, isKeys := args[1].(keys)
	if !ok || !isKeys {
		return Unknown{}
	}
	return k[v]
}

// Mode identifiers that are dropped before anything else (WPX rule 5).
var wpxDrop = map[string]bool{"MM": true, "M": true, "A": true, "E": true, "J": true, "P": true}

var wpxPrefix = regexp.MustCompile(`^[A-Z0-9]*[0-9]`)

// resolveWPXPrefix applies the WPX rules in the order 5, 2, 3, 4, 1.
func resolveWPXPrefix(args []any) any {
	call, ok := args[0].(string)
	c, isCty := args[1].(*cty)
	if !ok || !isCty {
		return Absent{}
	}
	var parts []string
	for p := range strings.SplitSeq(strings.ToUpper(call), "/") {
		if !wpxDrop[p] {
			parts = append(parts, p)
		}
	}
	switch len(parts) {
	case 1:
		call := parts[0]
		if !strings.ContainsAny(call, "0123456789") {
			if len(call) < 2 {
				return Absent{}
			}
			return call[:2] + "0" // rule 4
		}
		if p := wpxPrefix.FindString(call); p != "" {
			return p // rule 1
		}
	case 2:
		added := parts[0]
		if len(parts[1]) < len(added) {
			added = parts[1]
		}
		if _, allocated := c.lookup(added); !allocated {
			return Absent{} // rule 2
		}
		if !strings.ContainsAny(added, "0123456789") {
			if len(added) < 2 {
				return Absent{}
			}
			return added[:2] + "0" // rule 3
		}
		if p := wpxPrefix.FindString(added); p != "" {
			return p
		}
	}
	return Absent{}
}
