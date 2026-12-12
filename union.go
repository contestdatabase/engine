package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// The schema has a handful of values that take more than one JSON shape. Each
// type here keeps which shape it was given, so that encoding it again yields
// the same JSON.

// Nullable tells an absent value (the zero Nullable) from an explicit null.
type Nullable[T any] struct {
	Set   bool // the key was present
	Null  bool // ... and its value was null
	Value T
}

func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if n.Null {
		return []byte("null"), nil
	}
	return json.Marshal(n.Value)
}

func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if string(b) == "null" {
		n.Null = true
		return nil
	}
	return json.Unmarshal(b, &n.Value)
}

// BoolOrTemplate is a boolean dimension value, or a {placeholder} that
// Expand resolves.
type BoolOrTemplate struct {
	Bool     *bool
	Template string
}

func (v BoolOrTemplate) MarshalJSON() ([]byte, error) {
	if v.Template != "" {
		return json.Marshal(v.Template)
	}
	return json.Marshal(v.Bool)
}

func (v *BoolOrTemplate) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &v.Template)
	}
	return json.Unmarshal(b, &v.Bool)
}

// OneOrMany is a single value or a list of values, as a selector writes them.
type OneOrMany[T any] struct {
	Values []T
	List   bool // written as a list, even with one element
}

func (v OneOrMany[T]) MarshalJSON() ([]byte, error) {
	if v.List || len(v.Values) != 1 {
		return json.Marshal(v.Values)
	}
	return json.Marshal(v.Values[0])
}

func (v *OneOrMany[T]) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '[' {
		v.List = true
		return json.Unmarshal(b, &v.Values)
	}
	var one T
	if err := json.Unmarshal(b, &one); err != nil {
		return err
	}
	v.Values = []T{one}
	return nil
}

// Value is a fixed element value, or one keyed by the entrant's category.
// Scalars are string, float64 or bool.
type Value struct {
	Scalar     any
	ByCategory map[string]any
}

func (v Value) MarshalJSON() ([]byte, error) {
	if v.ByCategory != nil {
		return json.Marshal(map[string]any{"by_category": v.ByCategory})
	}
	return json.Marshal(v.Scalar)
}

func (v *Value) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '{' {
		var o struct {
			ByCategory map[string]any `json:"by_category"`
		}
		if err := strictUnmarshal(b, &o); err != nil {
			return err
		}
		v.ByCategory = o.ByCategory
		return nil
	}
	return json.Unmarshal(b, &v.Scalar)
}

// SerialScope is per_contest or per_band, or one keyed by the entrant's
// category.
type SerialScope struct {
	Value      string
	ByCategory map[string]string
}

func (s SerialScope) MarshalJSON() ([]byte, error) {
	if s.ByCategory != nil {
		return json.Marshal(map[string]any{"by_category": s.ByCategory})
	}
	return json.Marshal(s.Value)
}

func (s *SerialScope) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '{' {
		var o struct {
			ByCategory map[string]string `json:"by_category"`
		}
		if err := strictUnmarshal(b, &o); err != nil {
			return err
		}
		s.ByCategory = o.ByCategory
		return nil
	}
	return json.Unmarshal(b, &s.Value)
}

// PointForm is one of three forms: a number, `{by_group}`, or the transform
// `{value_of, round, plus}`.
type PointForm struct {
	Points *float64
	pointObject
}

type pointObject struct {
	ByGroup map[string]float64 `json:"by_group,omitempty"`
	ValueOf string             `json:"value_of,omitempty"`
	Round   string             `json:"round,omitempty"`
	Plus    *float64           `json:"plus,omitempty"`
}

func (p PointForm) MarshalJSON() ([]byte, error) {
	if p.Points != nil {
		return json.Marshal(*p.Points)
	}
	return json.Marshal(p.pointObject)
}

func (p *PointForm) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '{' {
		return strictUnmarshal(b, &p.pointObject)
	}
	return json.Unmarshal(b, &p.Points)
}

// OperatorProfile is me.*: a fixed core plus the contest-specific fields the
// document declares, which land in Fields.
type OperatorProfile struct {
	Call     string
	Category string
	Overlays []string
	DXCC     string
	Cont     string
	Fields   map[string]any
}

func (p OperatorProfile) MarshalJSON() ([]byte, error) {
	m := map[string]any{"call": p.Call, "category": p.Category}
	if p.Overlays != nil {
		m["overlays"] = p.Overlays
	}
	if p.DXCC != "" {
		m["dxcc"] = p.DXCC
	}
	if p.Cont != "" {
		m["cont"] = p.Cont
	}
	return marshalWithExtra(m, p.Fields)
}

func (p *OperatorProfile) UnmarshalJSON(b []byte) error {
	known := map[string]any{
		"call": &p.Call, "category": &p.Category, "overlays": &p.Overlays,
		"dxcc": &p.DXCC, "cont": &p.Cont,
	}
	extra, err := unmarshalWithExtra(b, known)
	p.Fields = extra
	return err
}

// LogRecord is one contact: four fixed fields plus the received exchange,
// keyed by element name.
type LogRecord struct {
	Time     string
	Band     string
	Mode     string
	Call     string
	Exchange map[string]any
}

func (r LogRecord) MarshalJSON() ([]byte, error) {
	m := map[string]any{"time": r.Time, "band": r.Band, "mode": r.Mode, "call": r.Call}
	return marshalWithExtra(m, r.Exchange)
}

func (r *LogRecord) UnmarshalJSON(b []byte) error {
	known := map[string]any{"time": &r.Time, "band": &r.Band, "mode": &r.Mode, "call": &r.Call}
	extra, err := unmarshalWithExtra(b, known)
	r.Exchange = extra
	return err
}

// unmarshalWithExtra decodes the keys in known into their targets and returns
// every other key as a plain value.
func unmarshalWithExtra(b []byte, known map[string]any) (map[string]any, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	var extra map[string]any
	for k, v := range raw {
		if target, ok := known[k]; ok {
			if err := json.Unmarshal(v, target); err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			continue
		}
		var val any
		if err := json.Unmarshal(v, &val); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		if extra == nil {
			extra = map[string]any{}
		}
		extra[k] = val
	}
	return extra, nil
}

func marshalWithExtra(m, extra map[string]any) ([]byte, error) {
	for k, v := range extra {
		m[k] = v
	}
	return json.Marshal(m)
}

// strictUnmarshal is json.Unmarshal that rejects unknown keys. The decoder's
// own setting does not reach into a custom UnmarshalJSON, so every union that
// decodes an object calls this.
func strictUnmarshal(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(v)
}
