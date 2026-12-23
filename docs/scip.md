# Automatic SCIP and manual imports

## One-time setup

Run `goregraph setup .` at a project root. This read-only check reports the
watcher, detected tools, missing installation commands and current status.
Choose the directory containing the relevant manifest, even when a parent
workspace watcher already covers it. Install a supported
[indexer](scip-indexers.md) if needed. No tool is installed silently.

After reviewing the project and tools, run this once as the local user:

```sh
goregraph setup . --enable-scip --watch
```

The command lists the detected programs and asks for confirmation. Scripts can
add `--yes`. Only use trusted checkouts. This grants the selected programs permission to
process future changes in that directory, including branch changes. Indexers
can run project scripts, change build products, inherit your environment and
download dependencies. Keep untrusted code in a separate checkout. The command
reuses an existing watcher, including a covering workspace watcher, or starts
one via the standard watcher flow. Omit `--watch` to leave watcher settings
alone. The worker needs an updated GoreGraph binary. Check `goregraph setup --help`
since earlier builds can also report version 1.4.5.

The grant pins the detected executables and search directories in the user's
GoreGraph configuration directory under `scip/`. It binds to the canonical
project path and directory identity, including the creation time where the
platform reports it. A project setting cannot opt in. Repeat
the command after installing another indexer or moving it. Approvals apply to
individual project roots. No neighboring project is automatically approved.

Use `goregraph setup . --disable-scip` to revoke authorization. This leaves the
ordinary watcher running and also works with the path of a deleted project.
If no approval matches the path, the command reports an error.
A running external tool is asked to stop. Previous private caches remain on
disk but cannot be reused after a new grant.

## Daily use

Use the [plugin](agent-plugins.md) or your existing MCP registration once.
The worker checks for new approvals in the background and receives normal
watcher update notifications. One worker runs tools sequentially. Unchanged
inputs reuse cached references. Failures back off for five minutes for the
same inputs. If inputs change during a run, the worker retries once right away,
then waits one minute, doubling up to one hour. A later edit starts a new
run after at most one minute. An indexer that rewrites project files on every run therefore
stays `stale` or `failed`. The normal static graph remains available during that
time.

Run `goregraph setup .` to see live status or check the last
[dashboard snapshot](scip-dashboard.md). Adaptive local MCP context can add
up to six `scip_references` touching selected current source sections, subject
to the existing budget. They are navigation hints, with no new source-read
permissions. Strict replay, audit and published team snapshots are unchanged.
`goregraph affected . --file src/Service.java` uses current references by default.
An explicit `--scip` file takes precedence.

The worker compares content fingerprints before and after generation and
before serving links. These cover supported source extensions, manifests and
common dependency lock files. Generated directories, installed dependencies,
external imports, compiler configuration outside the tree and toolchain changes
are outside this check. Repeat authorization after revocation to force a fresh
result. The limits are 100,000 directory entries, 256 MiB of selected inputs
and 32 MiB of cached JSON per project. Unreadable inputs, selected symlink
files and oversized results disable the extra evidence for that attempt.

## Explicit artifact for one query

SCIP is a language-independent code intelligence protocol. Existing SCIP
indexers for Java, TypeScript, Go, and other languages can produce a binary
`index.scip` artifact during a build or as a separate step. GoreGraph can read
that artifact using the published [SCIP schema](https://github.com/sourcegraph/scip/blob/main/scip.proto).

```sh
goregraph affected <project-root> --file src/Service.java --scip /path/to/index.scip
```

Generate the artifact for the same project root and source revision used by
GoreGraph. The producer's analysis quality and artifact freshness depend on the
indexer and its configuration. SCIP has no general per-document source digest
in its schema, so the importer cannot verify freshness from this artifact alone.

The importer reads the artifact in memory and extracts occurrence references
with precise symbol identities. It accepts both packed/unpacked legacy ranges
and typed single-line/multi-line ranges, using the typed form when present.
The output uses one-based start lines. Definitions must have one unique
location within the artifact. Local symbol IDs are scoped to their document.
Unresolved references and conflicting definitions are omitted. Forward
declarations may be references to a concrete definition elsewhere in the
artifact. Equivalent references on the same line are consolidated.

References may represent imports, type mentions, field access, or methods.
They provide change impact evidence; a reference alone cannot establish
a function call or runtime behavior. The importer currently uses occurrence
identities and ranges. It ignores symbol documentation, relationships, external
symbol metadata, and embedded source text.

The artifact reader does not open or write referenced files and ignores the
metadata's absolute project root. It accepts canonical relative paths using
forward slashes, rejects traversal components, Windows drive/stream syntax,
backslashes, control characters, and invalid UTF-8 paths, and rejects duplicate
document paths.

The input limit is 128 MiB, with up to 100,000 documents, 1,000,000 occurrences,
16 KiB per symbol, and 4 KiB per document path. Malformed required fields or
resource limits produce errors without partial reference results. Large
artifacts can be scoped to smaller independently indexed projects.
