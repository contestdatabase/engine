# ACD reference engine

The reference implementation of [ACD](https://github.com/contestdatabase/spec),
the Amateur Radio Contest Definition. It judges an ACD document and scores a
log against it.

**Only the engine judges ACD.** The contestdatabase.org server compiles it in
as a Go module and never interprets a document itself, so there is exactly one
reading of the standard.

**Status:** phase 1 complete. Every contest in `spec` and the full example
pass gates 1 to 3, and the engine reproduces every hand-calculated
conformance case exactly.

| Step | What | State |
|---|---|---|
| Loader | YAML/JSON → Go types → canonical JSON | done |
| Gate 1 | schema check against the embedded schemas | done |
| Expressions | parser for conditions and `formula` | done |
| Gate 2 | the checks in `spec/GATES.md` the schema cannot do | checks 1–24 done; 25 (instances) comes with phase 2 |
| Primitives | the nine primitives, each against its vectors | done |
| Evaluator | score with a per-QSO breakdown | done; constraints not yet evaluated |
| Gate 3 + CLI | conformance cases, `acd validate`, `acd score` | done |

## Use

```go
import "github.com/contestdatabase/engine"

tree, err := engine.Parse(data)          // YAML or JSON, strict
problems, err := engine.Gate1(tree, engine.SchemaContest)
for _, p := range problems {
	fmt.Println(p)                        // /identity: missing property 'slug'
}

var c engine.Contest
err = engine.Decode(data, &c)
problems = engine.Gate2(c)              // after gate 1 passed
problems = engine.Gate3(c)              // scores the conformance cases

res, err := engine.Score(c, profile, log) // claimed score, per-QSO breakdown
```

A `Problem` with `Warning` set is for the author to judge; it does not stop
publication.

## Command line

```
go install github.com/contestdatabase/engine/cmd/acd@latest

acd validate <document>         gates 1 to 3, one line per finding
acd score <document> <entry>    the claimed score of an entry, as JSON
```

An entry has the shape of a conformance case without `expected`:
`{operator: {...}, log: [...]}`, in YAML or JSON. `acd score` checks the
document with gates 1 and 2 first and refuses to score one that fails. Exit
code 0 means passed, 1 that the input has errors, 2 that the command could
not run.

`Parse` rejects what JSON cannot express: duplicate keys, anchors and aliases,
merge keys, custom tags, non-string keys, infinity and NaN, multiple documents.
`Decode` loads a document into the typed `Contest` struct and refuses unknown
keys. `Canonical` writes compact JSON with sorted keys.

The schemas, contests and test vectors come from the `spec` module, pinned in
`go.mod`. A change in `spec` reaches the engine only through a bump of that pin.

## Testing

```
make test
```

Formatting, `go vet` and the tests. They run the engine against `spec` in both
directions: every contest, the full example and every vector file must pass
gate 1, and every case in `spec/tests/mutations.yaml` must fail it.
