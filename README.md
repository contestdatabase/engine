# ACD reference engine

The reference implementation of [ACD](https://github.com/contestdatabase/spec),
the Amateur Radio Contest Definition. It judges an ACD document and, once
complete, scores a log against it.

**Only the engine judges ACD.** The contestdatabase.org server compiles it in
as a Go module and never interprets a document itself, so there is exactly one
reading of the standard.

**Status: under construction.** Loader, gate 1 and the expression parser
work; the rest follows.

| Step | What | State |
|---|---|---|
| Loader | YAML/JSON → Go types → canonical JSON | done |
| Gate 1 | schema check against the embedded schemas | done |
| Expressions | parser for conditions and `formula` | done |
| Gate 2 | the checks in `spec/GATES.md` the schema cannot do | checks 1–24 done; 25 (instances) comes with phase 2 |
| Primitives | the nine primitives, each against its vectors | seven done; `is_in_dataset` and `resolve_wpx_prefix` wait for their data |
| Evaluator | score with a per-QSO breakdown | open |
| Gate 3 + CLI | conformance cases, `acd validate`, `acd score` | open |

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
```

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
