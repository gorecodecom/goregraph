---
name: goregraph-setup
description: Guide a user through local GoreGraph setup, watcher coverage, and optional automatic SCIP when they ask to set up GoreGraph or check indexer availability.
---

# Set up GoreGraph

Use the user's project root. Follow any governing source workflow before
investigating repository code. Never register the same MCP server twice.

1. Check `goregraph version` and `goregraph setup --help`. If the executable
   is missing, direct the user to the GoreGraph installation instructions.
   Older builds with the same version can lack the setup command.
2. Run only the read-only preview `goregraph setup .` from the project root.
   Explain its detected tools and any missing installation steps. For a
   workspace, choose the actual project containing the build manifest.
3. For a trusted project, show the user the single command
   `goregraph setup . --enable-scip --watch`. Explain that this authorizes
   future external builds, which can run scripts, change files and fetch
   dependencies. It reuses existing watcher coverage or starts a watcher.
   It asks for confirmation. Never run this command or add `--yes` for the user. Leave installation, grants, watcher
   and autostart changes to the operator.
4. Verify with `goregraph setup .` and `goregraph watch status .`.
   Confirm readiness only when reported. Static context works without SCIP.
   To revoke approval, the user runs `goregraph setup . --disable-scip`.
   No manual index path is needed for daily use.
