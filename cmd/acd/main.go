// Command acd checks and scores ACD contest documents.
//
//	acd validate <document>         gates 1 to 3
//	acd score <document> <entry>    claimed score of {operator, log}, as JSON
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/contestdatabase/engine"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = "usage: acd validate <document>\n       acd score <document> <entry>\n"

// run returns the exit code: 0 passed, 1 the input has errors, 2 the
// command could not run.
func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 2 && args[0] == "validate":
		c, code := gates12(args[1], stdout)
		if code != 0 {
			return code
		}
		if report("gate 3", engine.Gate3(c), stdout) {
			return 1
		}
		fmt.Fprintln(stdout, "ok")
		return 0
	case len(args) == 3 && args[0] == "score":
		c, code := gates12(args[1], stderr)
		if code != 0 {
			return code
		}
		return score(c, args[2], stdout, stderr)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// gates12 reads a contest document and runs gates 1 and 2. Gate 2 only
// runs on a document that passed gate 1.
func gates12(path string, out io.Writer) (engine.Contest, int) {
	var c engine.Contest
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(out, "acd:", err)
		return c, 2
	}
	tree, err := engine.Parse(data)
	if err != nil {
		fmt.Fprintln(out, "gate 1 /:", err)
		return c, 1
	}
	problems, err := engine.Gate1(tree, engine.SchemaContest)
	if err != nil {
		fmt.Fprintln(out, "acd:", err)
		return c, 2
	}
	if report("gate 1", problems, out) {
		return c, 1
	}
	if err := engine.Decode(data, &c); err != nil {
		fmt.Fprintln(out, "gate 1 /:", err)
		return c, 1
	}
	if report("gate 2", engine.Gate2(c), out) {
		return c, 1
	}
	return c, 0
}

// report prints problems and says whether any of them is an error.
func report(gate string, problems []engine.Problem, out io.Writer) bool {
	failed := false
	for _, p := range problems {
		fmt.Fprintln(out, gate, p)
		failed = failed || !p.Warning
	}
	return failed
}

func score(c engine.Contest, path string, stdout, stderr io.Writer) int {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(stderr, "acd:", err)
		return 2
	}
	var entry struct {
		Operator engine.OperatorProfile `json:"operator"`
		Log      []engine.LogRecord     `json:"log"`
	}
	if err := engine.Decode(data, &entry); err != nil {
		fmt.Fprintln(stderr, "acd: entry:", err)
		return 1
	}
	res, err := engine.Score(c, entry.Operator, entry.Log)
	if err != nil {
		fmt.Fprintln(stderr, "acd:", err)
		return 1
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		fmt.Fprintln(stderr, "acd:", err)
		return 2
	}
	return 0
}
