package engine

import (
	"regexp"
	"strconv"
	"strings"
)

// dimensions in the order of the spec's dimension table. expand crosses them
// in this order, the first varying slowest.
var dimensions = []string{"operator", "band", "mode", "power", "assisted", "transmitters", "station", "time"}

var placeholder = regexp.MustCompile(`\{([a-z_]+)\}`)

// expanded is one category after expand, with the index of the entry in the
// document it came from.
type expanded struct {
	Category
	Source int
}

// Categories returns the category list with every expand resolved, in the
// order the spec fixes (document-structure.md, section 1).
func Categories(c Contest) []Category {
	var out []Category
	for _, e := range expandAll(c) {
		out = append(out, e.Category)
	}
	return out
}

func expandAll(c Contest) []expanded {
	var out []expanded
	for i, cat := range c.Categories {
		for _, e := range expandOne(cat) {
			out = append(out, expanded{e, i})
		}
	}
	return out
}

func expandOne(cat Category) []Category {
	if cat.Expand == nil {
		return []Category{cat}
	}
	out := []Category{cat}
	for _, dim := range dimensions {
		values := expandValues(*cat.Expand, dim)
		if len(values) == 0 {
			continue
		}
		var next []Category
		for _, c := range out {
			for _, v := range values {
				next = append(next, substitute(c, dim, v))
			}
		}
		out = next
	}
	for i := range out {
		out[i].Expand = nil
	}
	return out
}

func expandValues(e Expand, dim string) []string {
	switch dim {
	case "operator":
		return e.Operator
	case "band":
		return e.Band
	case "mode":
		return e.Mode
	case "power":
		return e.Power
	case "assisted":
		var s []string
		for _, b := range e.Assisted {
			s = append(s, strconv.FormatBool(b))
		}
		return s
	case "transmitters":
		return e.Transmitters
	case "station":
		return e.Station
	case "time":
		return e.Time
	}
	return nil
}

// substitute replaces {dim} with v in the id, the label and every dimension
// value of one category.
func substitute(c Category, dim, v string) Category {
	r := strings.NewReplacer("{"+dim+"}", v)
	c.ID = r.Replace(c.ID)
	c.Label = r.Replace(c.Label)
	for _, f := range []*string{&c.Operator, &c.Band, &c.Mode, &c.Power, &c.Transmitters, &c.Station, &c.Time} {
		*f = r.Replace(*f)
	}
	if c.Assisted.Template == "{"+dim+"}" {
		b := v == "true"
		c.Assisted = BoolOrTemplate{Bool: &b}
	}
	return c
}

// dimension returns the value a category declares for a dimension; ok is
// false when the category does not set it.
func dimension(c Category, dim string) (v string, ok bool) {
	switch dim {
	case "operator":
		v = c.Operator
	case "band":
		v = c.Band
	case "mode":
		v = c.Mode
	case "power":
		v = c.Power
	case "assisted":
		if c.Assisted.Bool != nil {
			return strconv.FormatBool(*c.Assisted.Bool), true
		}
		v = c.Assisted.Template
	case "transmitters":
		v = c.Transmitters
	case "station":
		v = c.Station
	case "time":
		v = c.Time
	}
	return v, v != ""
}
