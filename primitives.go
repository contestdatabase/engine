package engine

import (
	"math"
	"regexp"
	"strings"
)

// Absent is a value that is not there (spec/absent-values.md).
type Absent struct{}

// Unknown is the third truth value, the result of a question about an
// absent value.
type Unknown struct{}

// signature is a primitive's contract as the first lines of
// spec/primitives/<name>.md state it. Parameter and return types are ACD
// types; "dataset" means the argument is a dataset name.
type signature struct {
	Version string
	Params  []string
	Returns string
	Call    func(args []any) any // nil until the primitive is implemented
}

// primitives are the contracts this engine implements.
var primitives = map[string]signature{
	"resolve_dxcc":           {"1", []string{"callsign", "dataset"}, "string", ctyPrimitive(func(h ctyHit) string { return h.Key })},
	"resolve_continent":      {"1", []string{"callsign", "dataset"}, "string", ctyPrimitive(func(h ctyHit) string { return h.Cont })},
	"resolve_country":        {"1", []string{"callsign", "dataset"}, "string", ctyPrimitive(func(h ctyHit) string { return h.Key })},
	"resolve_wpx_prefix":     {"1", []string{"callsign", "dataset"}, "string", nil},
	"is_maritime_mobile":     {"1", []string{"callsign"}, "boolean", hasPart("MM")},
	"is_aeronautical_mobile": {"1", []string{"callsign"}, "boolean", hasPart("AM")},
	"is_in_dataset":          {"1", []string{"string", "dataset"}, "boolean", nil},
	"normalize_call":         {"1", []string{"callsign"}, "callsign", normalizeCall},
	"qrb":                    {"1", []string{"locator", "locator"}, "number", qrb},
}

// hasPart: true when a /-separated part of the callsign is part, in any
// case. Absent input is false, not unknown.
func hasPart(part string) func([]any) any {
	return func(args []any) any {
		call, ok := args[0].(string)
		if !ok {
			return false
		}
		for _, p := range strings.Split(strings.ToUpper(call), "/") {
			if p == part {
				return true
			}
		}
		return false
	}
}

// completeCall: at least one letter, then a digit, then suffix letters.
var completeCall = regexp.MustCompile(`^[A-Z0-9]*[A-Z][A-Z0-9]*[0-9][A-Z]+$`)

// normalizeCall keeps the one part that is a complete callsign. If there is
// none or more than one, it does not guess and returns the input.
func normalizeCall(args []any) any {
	call, ok := args[0].(string)
	if !ok {
		return Absent{}
	}
	call = strings.ToUpper(call)
	var found []string
	for _, p := range strings.Split(call, "/") {
		if completeCall.MatchString(p) {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return call
	}
	return found[0]
}

// qrb is the great-circle distance in km between the centres of two
// locator squares: haversine on a sphere, 111.2 km per degree, rounded
// half-up to three decimals.
func qrb(args []any) any {
	lat1, lon1, ok1 := locatorCentre(args[0])
	lat2, lon2, ok2 := locatorCentre(args[1])
	if !ok1 || !ok2 {
		return Absent{}
	}
	rad := math.Pi / 180
	h := math.Pow(math.Sin((lat2-lat1)*rad/2), 2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin((lon2-lon1)*rad/2), 2)
	sigma := 2 * math.Asin(math.Sqrt(h)) / rad
	return math.Floor(sigma*111.2*1000+0.5) / 1000
}

// ponytail: four and six characters only; eight-character locators are
// absent until a contest needs them.
var locator = regexp.MustCompile(`^[A-R]{2}[0-9]{2}([A-X]{2})?$`)

// locatorCentre returns the centre of a four- or six-character square.
func locatorCentre(v any) (lat, lon float64, ok bool) {
	s, _ := v.(string)
	s = strings.ToUpper(s)
	if !locator.MatchString(s) {
		return 0, 0, false
	}
	lon = float64(s[0]-'A')*20 - 180 + float64(s[2]-'0')*2
	lat = float64(s[1]-'A')*10 - 90 + float64(s[3]-'0')
	if len(s) == 4 {
		return lat + 0.5, lon + 1, true
	}
	lon += float64(s[4]-'A') * 5 / 60
	lat += float64(s[5]-'A') * 2.5 / 60
	return lat + 1.25/60, lon + 2.5/60, true
}
