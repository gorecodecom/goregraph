# Agent plugins

The GoreGraph repository includes one installable plugin for Codex and Claude
Code. Both clients use the same local `goregraph mcp --protocol adaptive-v2`
server configuration and context follow-up skill. The marketplace uses the
Claude-compatible path supported by both clients.
Claude's marketplace validator may warn about the Codex-specific `policy`
field. Claude ignores that field at runtime.

## Prerequisites

For guided setup, ask the plugin to “Set up GoreGraph for this project”.
The setup skill checks the local CLI and explains the one-time authorization
for [automatic SCIP](scip.md). If MCP already works, keep the current
registration and run `goregraph setup .` directly. No plugin is required.

- Install GoreGraph 1.4.4 or newer and make `goregraph` available on the agent
  client's executable search path. For automatic SCIP, verify that
  `goregraph setup --help` works. Earlier builds can also report 1.4.5.
  Supervised watchers adopt a replacement at the same path automatically.
  See `goregraph help watch` for older watchers.
- Check that the existing local project or workspace index is available with
  `goregraph doctor <root>` and `goregraph watch status <root>`. Request manual
  indexing or watcher setup from the maintainer when needed.
- If you already registered a standalone GoreGraph MCP server, use only one
  registration in the agent client to avoid duplicate tools. Disconnect the
  standalone registration in that client when switching to the plugin.

## Install in Codex

Run these commands from the GoreGraph repository root.

```sh
codex plugin marketplace add "$PWD"
codex plugin add goregraph@goregraph
```

In the desktop app, you can also discover the plugin in the repository
marketplace and install it from Plugins. Restart the client or start a new
session after installation.

## Install in Claude Code

Run these commands from the GoreGraph repository root.

```sh
claude plugin marketplace add "$PWD"
claude plugin install goregraph@goregraph
```

Run `/reload-plugins` in Claude Code or start a new session. To try the plugin
only in one Claude Code session, launch it with
`claude --plugin-dir ./plugins/goregraph` from the GoreGraph repository.

## Verify the connection

Open an indexed project. Check the client MCP status for the plugin-provided
GoreGraph server and its `task_context` tool. Ask the agent to use
`task_context` with that project's absolute root and a concrete code question.
Inspect the first investigative action and the Context Pack.

For general automatic GoreGraph-first use, retain the project's governing
instructions described in the README. The packaged skill supports follow-up
after a Context Pack is available and the local MCP server supplies its own
tool instructions. Plugin installation does not edit governing instructions or
grant tool permissions.

Official client references

- [OpenAI plugin packaging and marketplaces](https://developers.openai.com/plugins/build/plugins)
- [Claude Code plugin installation](https://code.claude.com/docs/en/plugins/install)
