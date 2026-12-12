package engine

// The types below mirror contest.schema.json, instance.schema.json and
// operator.schema.json of the spec. They carry shape only: whether a value is
// allowed is decided by the schema (gate 1) and the linter (gate 2), not here.
// Fields that the schema makes conditional on a `type` (element, constraint,
// profile field) sit flat on one struct; the schema says which may be set.

// Contest is one ACD contest document.
type Contest struct {
	ACD             string                `json:"acd"`
	Version         int                   `json:"version"`
	Status          string                `json:"status"`
	Identity        Identity              `json:"identity"`
	Schedule        Schedule              `json:"schedule"`
	Operating       Operating             `json:"operating"`
	PowerClasses    map[string]PowerClass `json:"power_classes,omitempty"`
	Categories      []Category            `json:"categories"`
	Definitions     map[string]Definition `json:"definitions,omitempty"`
	Exchange        []ExchangeBranch      `json:"exchange"`
	Scoring         Scoring               `json:"scoring"`
	Constraints     []Constraint          `json:"constraints,omitempty"`
	Overlays        []Overlay             `json:"overlays,omitempty"`
	OperatorProfile []ProfileField        `json:"operator_profile,omitempty"`
	Primitives      []PrimitiveRef        `json:"primitives,omitempty"`
	Conformance     []ConformanceCase     `json:"conformance,omitempty"`
}

type Identity struct {
	UUID    string `json:"uuid"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Sponsor string `json:"sponsor"`
	// LogFormat is "cabrillo" or "edi".
	LogFormat string `json:"log_format"`
	// CabrilloName and ADIFContestID tell absent from null: null states that
	// the contest has no such token.
	CabrilloName  Nullable[string] `json:"cabrillo_name,omitzero"`
	ADIFContestID Nullable[string] `json:"adif_contest_id,omitzero"`
	RulesURL      string           `json:"rules_url,omitempty"`
	RulesLanguage string           `json:"rules_language,omitempty"`
}

type Schedule struct {
	Recurrence string  `json:"recurrence"`
	Window     *Window `json:"window,omitempty"`
}

type Window struct {
	Start    WindowEdge `json:"start"`
	End      WindowEdge `json:"end"`
	Duration string     `json:"duration"`
	Timezone string     `json:"timezone,omitempty"`
}

type WindowEdge struct {
	Weekday string `json:"weekday"`
	Time    string `json:"time"`
}

type Operating struct {
	Bands      []string            `json:"bands"`
	Modes      []string            `json:"modes"`
	BandPlan   string              `json:"band_plan,omitempty"`
	BandGroups map[string][]string `json:"band_groups,omitempty"`
	ModeGroups map[string][]string `json:"mode_groups,omitempty"`
}

type PowerClass struct {
	MaxWatts       *float64           `json:"max_watts,omitempty"`
	MaxWattsByMode map[string]float64 `json:"max_watts_by_mode,omitempty"`
}

// Category is one entry class. Dimension values may still be {placeholders}
// until Expand has been resolved.
type Category struct {
	ID           string         `json:"id"`
	Label        string         `json:"label"`
	Note         string         `json:"note,omitempty"`
	Eligibility  string         `json:"eligibility,omitempty"`
	NativeToken  string         `json:"native_token,omitempty"`
	Expand       *Expand        `json:"expand,omitempty"`
	Operator     string         `json:"operator,omitempty"`
	Band         string         `json:"band,omitempty"`
	Mode         string         `json:"mode,omitempty"`
	Power        string         `json:"power,omitempty"`
	Assisted     BoolOrTemplate `json:"assisted,omitzero"`
	Transmitters string         `json:"transmitters,omitempty"`
	Station      string         `json:"station,omitempty"`
	Time         string         `json:"time,omitempty"`
}

// Expand lists the values to cross for each dimension.
//
// The spec says the cross product follows the order in which the keys are
// written. Neither a struct nor canonical JSON with its sorted keys can keep
// that order. Open in the spec: drop the order, or fix it to the dimension
// order below.
type Expand struct {
	Operator     []string `json:"operator,omitempty"`
	Band         []string `json:"band,omitempty"`
	Mode         []string `json:"mode,omitempty"`
	Power        []string `json:"power,omitempty"`
	Assisted     []bool   `json:"assisted,omitempty"`
	Transmitters []string `json:"transmitters,omitempty"`
	Station      []string `json:"station,omitempty"`
	Time         []string `json:"time,omitempty"`
}

// Selector picks categories. Keys are AND-ed, the values of one key OR-ed.
type Selector struct {
	IDs          []string          `json:"ids,omitempty"`
	Operator     OneOrMany[string] `json:"operator,omitzero"`
	Band         OneOrMany[string] `json:"band,omitzero"`
	Mode         OneOrMany[string] `json:"mode,omitzero"`
	Power        OneOrMany[string] `json:"power,omitzero"`
	Assisted     OneOrMany[bool]   `json:"assisted,omitzero"`
	Transmitters OneOrMany[string] `json:"transmitters,omitzero"`
	Station      OneOrMany[string] `json:"station,omitzero"`
	Time         OneOrMany[string] `json:"time,omitzero"`
}

type Definition struct {
	AppliesTo []string `json:"applies_to"`
	Expr      string   `json:"expr"`
}

// ExchangeBranch is `{when, send}`, `{send}` or `{else: {send}}`.
type ExchangeBranch struct {
	When string    `json:"when,omitempty"`
	Send []Element `json:"send,omitempty"`
	Else *ElseSend `json:"else,omitempty"`
}

type ElseSend struct {
	Send []Element `json:"send"`
}

// Element is one thing that is sent.
type Element struct {
	Name       string       `json:"name"`
	Type       string       `json:"type"`
	Note       string       `json:"note,omitempty"`
	Value      *Value       `json:"value,omitempty"`
	Vocabulary string       `json:"vocabulary,omitempty"`
	Start      *int         `json:"start,omitempty"`
	MinDigits  *int         `json:"min_digits,omitempty"`
	Scope      *SerialScope `json:"scope,omitempty"`
	Length     *int         `json:"length,omitempty"`
	Unit       string       `json:"unit,omitempty"`
}

type Scoring struct {
	ScoreType     string                `json:"score_type"`
	ReferenceData []DatasetRef          `json:"reference_data,omitempty"`
	Derive        map[string]string     `json:"derive,omitempty"`
	QSOValid      []ValidityRequirement `json:"qso_valid,omitempty"`
	Dupe          []string              `json:"dupe,omitempty"`
	QSOPoints     []PointRule           `json:"qso_points"`
	Multipliers   []Multiplier          `json:"multipliers,omitempty"`
	Formula       string                `json:"formula"`
}

type DatasetRef struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ValidityRequirement struct {
	When        string `json:"when,omitempty"`
	Enforcement string `json:"enforcement,omitempty"`
	Reason      string `json:"reason"`
}

// PointRule is `{when, then}` or `{else}`. Order in the list is load-bearing:
// the first rule that matches wins.
type PointRule struct {
	When string     `json:"when,omitempty"`
	Then *PointForm `json:"then,omitempty"`
	Else *PointForm `json:"else,omitempty"`
	Note string     `json:"note,omitempty"`
}

type Multiplier struct {
	Source string `json:"source"`
	Scope  string `json:"scope"`
	When   string `json:"when,omitempty"`
	Note   string `json:"note,omitempty"`
}

// Constraint is one entry of the closed catalogue. Which of the optional
// fields may be set depends on Type.
type Constraint struct {
	Type      string    `json:"type"`
	AppliesTo *Selector `json:"applies_to,omitempty"`
	Except    *Selector `json:"except,omitempty"`
	Note      string    `json:"note,omitempty"`

	// operating_time
	MaxTotal      string `json:"max_total,omitempty"`
	MinOffTotal   string `json:"min_off_total,omitempty"`
	MinOffPeriod  string `json:"min_off_period,omitempty"`
	MaxOffPeriods *int   `json:"max_off_periods,omitempty"`
	MustBeLogged  *bool  `json:"must_be_logged,omitempty"`
	OnExceed      string `json:"on_exceed,omitempty"`

	// band_change_rate
	MaxChanges     *int   `json:"max_changes,omitempty"`
	Window         string `json:"window,omitempty"`
	WindowType     string `json:"window_type,omitempty"`
	MinDwell       string `json:"min_dwell,omitempty"`
	PerTransmitter *bool  `json:"per_transmitter,omitempty"`

	// signal_limit
	MaxSignals *int   `json:"max_signals,omitempty"`
	Scope      string `json:"scope,omitempty"`

	// multiplier_station, distributed_sites, qso_alerting, self_spotting,
	// remote, post_contest_correction
	Permission         string `json:"permission,omitempty"`
	NewMultipliersOnly *bool  `json:"new_multipliers_only,omitempty"`
	SameDXCC           *bool  `json:"same_dxcc,omitempty"`
	SameZone           *bool  `json:"same_zone,omitempty"`
	ReceiversOffsite   *bool  `json:"receivers_offsite,omitempty"`

	// location_fixed
	Value *bool `json:"value,omitempty"`

	// station_extent
	MaxDiameterM *float64 `json:"max_diameter_m,omitempty"`

	// location_region
	Required *bool  `json:"required,omitempty"`
	Region   string `json:"region,omitempty"`

	// required_log_fields
	Fields []string `json:"fields,omitempty"`

	// antenna
	Description string `json:"description,omitempty"`
}

type Overlay struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	NativeToken string       `json:"native_token,omitempty"`
	Note        string       `json:"note,omitempty"`
	AppliesTo   *Selector    `json:"applies_to,omitempty"`
	Except      *Selector    `json:"except,omitempty"`
	Eligibility string       `json:"eligibility,omitempty"`
	Constraints []Constraint `json:"constraints,omitempty"`
}

// ProfileField declares one contest-specific field of me.*. Exactly one of
// Required, RequiredWhen and Derive is set.
type ProfileField struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Multiple     *bool  `json:"multiple,omitempty"`
	UsedFor      string `json:"used_for,omitempty"`
	Note         string `json:"note,omitempty"`
	Required     *bool  `json:"required,omitempty"`
	RequiredWhen string `json:"required_when,omitempty"`
	Derive       string `json:"derive,omitempty"`
	Vocabulary   string `json:"vocabulary,omitempty"`
	Length       *int   `json:"length,omitempty"`
	Unit         string `json:"unit,omitempty"`
}

type PrimitiveRef struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ConformanceCase struct {
	Operator OperatorProfile `json:"operator"`
	Log      []LogRecord     `json:"log"`
	Expected *Expected       `json:"expected,omitempty"`
	Note     string          `json:"note,omitempty"`
}

type Expected struct {
	QSOPoints    *float64 `json:"qso_points,omitempty"`
	Multipliers  *float64 `json:"multipliers,omitempty"`
	ClaimedScore float64  `json:"claimed_score"`
}

// Instance is one running of a contest, with concrete UTC times.
type Instance struct {
	ACD           string       `json:"acd"`
	Contest       string       `json:"contest"`
	Year          int          `json:"year"`
	StartUTC      string       `json:"start_utc"`
	EndUTC        string       `json:"end_utc"`
	ReferenceData []DatasetRef `json:"reference_data,omitempty"`
	Note          string       `json:"note,omitempty"`
}
