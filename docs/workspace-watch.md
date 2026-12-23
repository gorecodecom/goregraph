# Watching large workspaces

## Selection

Use `.goregraph-workspace.yml` at a workspace root to prune directories before
project discovery and workspace API contract collection. Entries are literal
paths relative to that root, with forward slashes and an optional trailing
slash. Glob patterns, absolute paths and parent references are invalid.

```yaml
exclude:
  - game/Art/_work/
  - game/Sicherung/
```

Once discovery reaches a project, its own `goregraph.yml` controls the project
file inventory. Use that file for archives inside a project.

```yaml
exclude:
  - Archive/
```

Do not put a project configuration at a multi-project root. It is itself a
project marker. The separate workspace list does not change Git tracking.
An excluded project's existing outputs remain on disk.

## Watching and recovery

On macOS with cgo, a workspace watcher uses FSEvents to wake its file checks.
Events are hints. The normal snapshot still decides whether inputs changed.
With events, the watcher also checks after 45 seconds of idle time, subject to
scheduling and check duration. Without a native stream it keeps polling every
few seconds, less often when a check itself takes long. This applies to Linux,
Windows and the release binaries, which are built without cgo. Active changes
still use the settle window.

If a project's files change during analysis or project output validation,
the automatic workspace update discards the incomplete stage. It retries
from committed outputs with that project deferred. Each retry removes a
further unstable project, so the number of attempts is bounded by the
number of projects to build. A deferred project keeps its previously
published index if available. The watcher reports the update as incomplete
and schedules another attempt. Manual updates retain their fail-fast
behavior. Configuration, I/O and workspace validation errors still stop
publication.

Check `goregraph watch status <root>` for pending errors, the last file
check and the last successful update. `goregraph doctor <root>` checks
output integrity. Neither proves that all live source inputs are current.

## Measuring context cost

The adaptive MCP size regression measures instruction bytes. The broad-query
benchmark measures ranking time and allocations. For a cost comparison,
use the paired runs in [Benchmarking](BENCHMARKING.md) and compare successful
answers on the same tasks, including follow-up reads, tool calls, cached
and uncached input, output and elapsed time. Report answer quality and
failed attempts separately. A smaller tool description alone cannot
establish the token reduction for a completed task.
