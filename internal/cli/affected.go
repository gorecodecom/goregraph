package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/gorecodecom/goregraph/internal/agent"
	"github.com/gorecodecom/goregraph/internal/scip"
)

const affectedHelp = `Usage: goregraph affected <root> --file <relative-path> [--file ...] [--depth 1..32] [--scip <index.scip>]

Which files, projects and tests might a change affect? Read the existing agent
index and return JSON. Use indexed paths relative to the supplied root.
  goregraph affected . --file src/login.ts
  goregraph affected . --file src/login.ts --file src/user.ts --depth 2

Follow depends_on back to a changed file. Defaults to 5 hops and at most 500
dependents. Output paths are relative to the index root. No tests are run.
Current approved SCIP references are included automatically. They do not prove
calls. Optional --scip overrides them once. Use the same revision and root.
`

func runAffected(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && isHelp(args[0]) {
		fmt.Fprint(stdout, affectedHelp)
		return 0
	}
	if len(args) < 3 || len(args)%2 == 0 {
		fmt.Fprint(stderr, affectedHelp)
		return 2
	}
	var files []string
	var artifact string
	depth := 5
	for i := 1; i < len(args); i += 2 {
		flag, value := args[i], args[i+1]
		switch flag {
		case "--file":
			files = append(files, value)
		case "--depth":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 32 {
				fmt.Fprintln(stderr, "error: --depth must be 1..32")
				return 2
			}
			depth = n
		case "--scip":
			if artifact != "" || value == "" {
				fmt.Fprintln(stderr, "error: provide exactly one non-empty SCIP path")
				return 2
			}
			artifact = value
		default:
			fmt.Fprint(stderr, affectedHelp)
			return 2
		}
	}
	if len(files) == 0 {
		fmt.Fprint(stderr, affectedHelp)
		return 2
	}
	var refs []scip.Reference
	if artifact != "" {
		var err error
		refs, err = readSCIP(artifact)
		if err != nil {
			fmt.Fprintln(stderr, "error: SCIP:", err)
			return 1
		}
		if refs == nil {
			refs = []scip.Reference{}
		}
	}
	report, err := agent.Affected(args[0], files, refs, depth)
	if err == nil {
		err = json.NewEncoder(stdout).Encode(report)
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func readSCIP(name string) ([]scip.Reference, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file")
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return scip.Read(file)
}
