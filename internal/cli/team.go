package cli

import (
	"fmt"
	"io"

	"github.com/gorecodecom/goregraph/internal/mcp"
)

const teamHelp = `Usage: goregraph team <published-root>

Serve read-only task_context over stdio for one trusted, immutable release.
Configure your MCP client or SSH host to launch this command and send requests:
  goregraph team /srv/goregraph/orders/current

Clients cannot select a root. Use a dedicated account with read access only
to the intended source and index. No listener or authentication is provided.
For a local working directory, use goregraph mcp instead. See docs/team.md.
`

func runTeam(args []string, input io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && isHelp(args[0]) {
		fmt.Fprint(stdout, teamHelp)
		return 0
	}
	if len(args) != 1 || args[0] == "" {
		fmt.Fprint(stderr, teamHelp)
		return 2
	}
	if err := mcp.ServePublished(args[0], input, stdout); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}
