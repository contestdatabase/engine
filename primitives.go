package engine

// signature is a primitive's contract as the first lines of
// spec/primitives/<name>.md state it. Parameter and return types are ACD
// types; "dataset" means the argument is a dataset name.
type signature struct {
	Version string
	Params  []string
	Returns string
}

// primitives are the contracts this engine implements.
var primitives = map[string]signature{
	"resolve_dxcc":           {"1", []string{"callsign", "dataset"}, "string"},
	"resolve_continent":      {"1", []string{"callsign", "dataset"}, "string"},
	"resolve_country":        {"1", []string{"callsign", "dataset"}, "string"},
	"resolve_wpx_prefix":     {"1", []string{"callsign", "dataset"}, "string"},
	"is_maritime_mobile":     {"1", []string{"callsign"}, "boolean"},
	"is_aeronautical_mobile": {"1", []string{"callsign"}, "boolean"},
	"is_in_dataset":          {"1", []string{"string", "dataset"}, "boolean"},
	"normalize_call":         {"1", []string{"callsign"}, "callsign"},
	"qrb":                    {"1", []string{"locator", "locator"}, "number"},
}
