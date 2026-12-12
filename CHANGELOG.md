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
- Requires `spec` 8f70c89 or later: earlier versions carry a `duration`
  pattern with a lookahead that Go cannot compile.
