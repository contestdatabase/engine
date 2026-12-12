# Changelog

## Unreleased

### Added

- **Loader:** `Parse` reads YAML or JSON into a plain tree and rejects what
  JSON cannot express. `Canonical` writes compact JSON with sorted keys.
  `Decode` loads into typed structs and refuses unknown keys. Every spec
  document survives the round trip unchanged.
- **Gate 1:** `Gate1` checks a tree against the `contest`, `instance`,
  `operator` or `vectors` schema from `spec`, formats included. Findings come
  back as `Problem{Path, Message}`, with `Path` as a JSON pointer. Only the
  leaves of the error tree are reported: the actual cause, not "validation
  failed".
- **Expression parser:** `ParseCondition` and `ParseFormula`, recursive
  descent over the two grammars of `expression-language.md`, stdlib only. They
  return a tree whose `String` is fully parenthesised, or a `SyntaxError` with
  the byte offset. Grammar only: path depth, namespaces and types are gate 2.
- **Gate 2, references:** `Gate2` runs checks 1–7, 10–14, 19 and 20 of
  `spec/GATES.md` on a decoded contest. `Categories` expands every `expand`
  in the spec's dimension order. The primitive signatures are a table in the
  engine, held against the spec's vector files by a test.
- **Gate 2, expressions:** checks 8, 9 and 15–18. Every path is resolved to a
  field that exists and may be read where it stands, and every expression is
  type checked against the table in `expression-language.md`. A declared
  profile field that is never read or sent is a warning: `Problem` has a
  `Warning` flag.
- **Gate 2, completeness:** checks 21–24. Scoring that reads `me.*` needs two
  conformance cases that differ in a field it reads; a field that is derived
  counts as differing when its source does. Warnings for a dimension set in
  only some categories, for a constant dimension no constraint selects on,
  and for two constraints of one type that set the same field differently
  for the same category. Check 19 now also requires an expanded dimension to
  be set through its field. Gate 2 is complete except check 25 (instances).
- **Primitives, computing:** `is_maritime_mobile`, `is_aeronautical_mobile`,
  `normalize_call` and `qrb`, each held against its vector file. `Absent`
  and `Unknown` are the values for a field that is not there and for the
  third truth value.
- **Primitives, cty:** `resolve_dxcc`, `resolve_continent` and
  `resolve_country` against `cty.dat` from `spec/data`, read as `cty` (DXCC,
  without the starred entries) or `cqww-countries` (with them).
- **Primitives, complete:** `is_in_dataset` against `arrl-sections`
  (`adif-3.1.8`, deleted sections are no keys) and `resolve_wpx_prefix`
  against `prefix-allocations` (`cty.dat`, asked only whether a prefix is
  allocated). All nine primitives pass all their vectors.
- **Evaluator:** `Score(contest, profile, log)` checks the profile, then per
  QSO: sender's exchange branch, validity, dupe, points, multipliers, and
  the formula. Three-valued logic over absent values; a received element the
  sender's branch carries and scoring names makes the QSO invalid when it is
  missing. Each QSO is broken down with its rule, new multipliers, the reason
  it is invalid and the absent values read. All eleven hand-calculated
  conformance cases come out exactly. Constraints are not evaluated yet.
- **Check 25:** `Gate2Instance(contest, instance)` holds an instance against
  the definition it names: start on the weekday and time of `window.start`,
  end on those of `window.end` at second 59, start plus `duration` one second
  after the end. Checked against the 2026 instances in `spec` and the 2027
  dates of WA7BNM's contest calendar.
- **Gate 3:** `Gate3` scores every conformance case. A case that cannot be
  scored or misses its expected totals is an error; a point rule,
  multiplier source or checkable requirement that never matched in any case
  is a warning. The breakdown records which `qso_valid` requirement rejected
  a QSO.
- **CLI:** `acd validate <document>` runs gates 1 to 3, `acd score <document>
  <entry>` prints the claimed score as JSON.
- `make test` pins `spec` to its latest `main` first; CI fails if the
  committed pin is stale.
- Requires `spec` 8f70c89 or later: earlier versions carry a `duration`
  pattern with a lookahead that Go cannot compile.
