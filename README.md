<p align="center">
  <img src="assets/brand/gorecode-logo.svg" alt="GoreCode" width="240">
</p>

# GoreGraph

[Quick Start](#quick-start) · [Kurzanleitung auf Deutsch](docs/KURZANLEITUNG.md) · [All commands](COMMANDS.md) · [Codex and Claude Code](docs/agent-plugins.md)

GoreGraph is a local, deterministic code-intelligence CLI. It scans source code without executing it and creates evidence-backed project maps for developers and AI coding assistants.

It answers practical orientation questions: where a symbol is defined, what it calls, which HTTP route reaches it, which frontend API usage maps to a backend endpoint, and which tests or persistence boundaries are connected to it.

The tool is intentionally conservative:

- no AI calls
- no network access during scans or Git-update previews; only an explicit Git
  update command with `--execute` fetches `origin`
- no telemetry
- no project code execution by the static analyzer. Separately authorized
  background SCIP tools may run project builds and download dependencies
- no Git hooks
- no agent config writes
- no global project modifications
- writes scan output to `goregraph-out/` and, when a workspace is detected, workspace metadata to `.goregraph-workspace/`
- may add generated GoreGraph output paths to the relevant `.gitignore` files

## Historical token measurements

The [September 2026 development comparison](docs/AGENT-ADAPTIVE-MCP-MEASUREMENT-2026-09-23.md)
recorded **32.97% fewer effective tokens** across two unchanged pairs on one
frozen diagnosis task. This is a historical result, not a measurement of the
current checkout or a general savings guarantee.

The report retains the observed evidence-selection, answer-composition and
citation gaps for those runs. They are not a current bug inventory: later
changes require fresh reproductions before a gap can be called still present
or fixed. No new end-to-end savings or answer-quality result is claimed here.

## What GoreGraph does

- Indexes symbols, imports, calls, routes, tests, API clients, and persistence patterns from source code.
- Connects frontend API usage to backend routes and shows the surrounding implementation path.
- Builds a workspace map across repositories or services, including confidence, diagnostics, and source evidence.
- Produces human-readable reports, machine-readable JSON, and an offline workspace dashboard.

The workspace dashboard opens with Architecture, Interfaces, Service Code and Data Quality. The same selected service carries across these views. Extended analysis tools retain Feature Flow, Data Flow and layout editing. All displays use the existing evidence-backed local projections.

For command reference, see [`COMMANDS.md`](COMMANDS.md). The output contract is
documented in [`docs/OUTPUTS.md`](docs/OUTPUTS.md) and [`SCHEMA.md`](SCHEMA.md); future
work is in [`ROADMAP.md`](ROADMAP.md). The
[monotonic regression workflow](docs/BENCHMARKING.md#monotonic-regression-benchmark)
defines the frozen Golden comparison, full-run gates, and external G1 evidence
handling.

Local 1.4.1 testing and rollback are documented in
[`docs/LOCAL-1.4.1.md`](docs/LOCAL-1.4.1.md).

## 1.4.5 — Unreleased

Run `goregraph setup .` in a project for a read-only check. Once a compatible
indexer is installed, an operator can run `goregraph setup . --enable-scip --watch`
in a **trusted project**. External indexers may execute project build scripts,
modify files and fetch dependencies. The optional worker runs independently
of standard scans. See [automatic SCIP](docs/scip.md) for scope and revocation.

- [Trace change impact](docs/affected.md) from a changed file to callers, API
  consumers and tests. Current, approved SCIP references also supplement
  adaptive MCP context without rewriting the static graph.
- [Install the local MCP plugin](docs/agent-plugins.md) in Codex or Claude Code.
- [Serve an immutable team snapshot](docs/team.md) over existing SSH infrastructure.
  The optional CI publisher selects a validated release on the serving host.
- [Compare ordinary search, GoreGraph and SpannerCG](docs/spannercg-comparison.md)
  using matched, independently recorded attempts.

Adaptive context can suggest indexed directories from opt-in, human-authored
module purposes. It explains the matched terms and can prepare a read request
for exact missing evidence. See [agent navigation](COMMANDS.md#module-purposes-and-follow-up-reads).

Use `goregraph context <project-root> --mode review --query "HTTP routes and authentication; Git branch scan and checkout"` to gather source candidates for independent review topics. The response shares the existing budget across topics, stays within the requested root, and reports evidence gaps. The same mode is available through MCP `task_context`.

## 1.4.4 — GitHub Release

Windows watcher autostart uses Task Scheduler and the built-in Windows Script
Host (JScript), and supervised workers start without a visible console window.
Re-register older Windows tasks with `goregraph watch autostart on .` after
upgrading. See [1.4.4 release notes](docs/RELEASE-1.4.4.md) for upgrade notes and limits.

On macOS and Linux, MCP servers now adopt a validated replacement at their stable
installation path automatically, including while idle. Active requests finish
before the process is replaced; the stdio connection, protocol options and unread
request bytes survive. Supervised watchers retain their existing automatic
upgrade behavior. This uses the locally installed executable and does not download
updates or enable watchers. Older MCP builds require one client reconnection to
activate this lifecycle. See [process updates](docs/PROCESS-UPDATES.md), including
the Windows reconnect requirement and verification steps.

When adaptive context cannot find a sufficiently relevant entrypoint, lexical
fallback candidates now use the full question and stay within the requested
directory unless another project or an exact source identity is explicitly
named. A project name alone does not make a declaration relevant. Unsupported
broad questions can therefore return no candidate source and require focused
source discovery. This change does not restrict verified cross-project call
paths or turn normal Context Packs into a general documentation search.

C# and Swift now have structured, source-backed static adapters. C# covers typed overloads, inherited members, named/optional/ref arguments, ASP.NET controllers and literal minimal API registrations, HttpClient, DI registrations, EF Core operations and entity links. Swift covers types, extensions, actor/protocol declarations, labeled methods, inherited calls, SwiftUI state/query references, URLSession, SwiftData/Core Data/UserDefaults and XCTest/Swift Testing links. Ambiguous, conditional and unsupported compiler bindings remain explicit. Neither adapter executes application code, a compiler or an editor during indexing or context retrieval. See [language analysis](docs/LANGUAGE-ANALYSIS.md) and [Unity/Blender evidence](docs/ASSET-ANALYSIS.md). Godot projects also have [GDScript and text-resource analysis](docs/GODOT-ANALYSIS.md), including literal resource paths, script calls, scene callbacks and test-source links.

Project-root tooling audits now select sources only within the requested directory, even when GoreGraph uses a parent workspace index. Older neighboring projects no longer consume the audit's source budget. Pass the workspace root explicitly when the audit should include multiple projects. Ordinary production-code context keeps its existing cross-project behavior.

The Data Quality dashboard now explains capability coverage and diagnostic guidance consistently in German. Unsupported capabilities that are expected for configuration, documentation, and build metadata are distinguished from missing code analysis. Workspace diagnostic groups use reconciled cross-service contracts, so resolved calls no longer retain stale missing-route warnings.

The Workspace Explorer offers Light, Dark, and System appearance choices in its header. The selected preference is stored locally in the browser when storage is available and applied before rendering. System mode follows operating-system appearance changes. Tables, service diagrams, status badges, and detail views use the corresponding palette.

Data Quality also shows Swagger 2.0 and OpenAPI 3.x contract documents, including files in documentation repositories without a build manifest. The separate contract projection preserves Git-repository ownership, source hashes, operation/model lines, and compatible indexed backend-route evidence. It respects workspace and repository selection rules; malformed documents remain visible without replacing code facts. Ambiguous service matches remain open. This addition does not add documentation to normal AI Context Packs or change existing code-project boundaries and runtime-call relationships.

The coverage table includes separate JSON/YAML API-contract rows with context counts and links to contract details. A service-local path matching the documented HTTP method is shown as a `prefix_candidate` when only the documented server prefix differs; the gateway mapping remains explicitly unverified. Fully matching paths take precedence, and multiple candidate services remain ambiguous.

Contract analysis can be disabled with `api_specifications: false` in the workspace's `.goregraph-workspace.yml`. The user-enabled workspace watcher tracks contract additions, changes, removals and ownership changes. Supervised watchers restart failed workers and automatically adopt a replaced binary at the same installation path after the current update finishes. Installation does not enable a watcher or start a stopped watcher. Older, unsupervised watchers need one explicit `goregraph watch restart <workspace-path>` to activate this lifecycle; autostart is preserved. A timed-out restart reports the pending stop and does not launch a competing process.

## 1.4.3 — GitHub Release

Version 1.4.3 is the previous GitHub release and is available through Winget. The [1.4.3 manifest](https://github.com/microsoft/winget-pkgs/pull/445609) was merged and published on October 2, 2026. Version 1.4.4 adds the capabilities described above; these are not a promise about older 1.4.3 binaries.

The regular MCP server now defaults to `adaptive-v2`, matching the existing adaptive CLI workflow. Incomplete context can lead to bounded verification or caller-authorized source fallback. Explicit `strict-v1` replay and tooling-audit boundaries remain available. Optional parameter limits are described in plain language, and invalid budget/file limits are reported together. Persistent agent instructions must allow the selected protocol while keeping GoreGraph ahead of optional skills.

Explicit tooling inventories now use `task_context` with `mode: "audit"` or `goregraph context <path> --mode audit`. Both context protocols return bounded current sources for Storybook configuration, stories and their literal file references, package scripts, runner configuration, local CI includes, visual-test preparation and documentation. Audits allow multiple source roots, retain the full query for retrieval and report scoped coverage, static links and unknowns. Audit support does not alter ordinary production-entrypoint selection.

The mandatory synthetic acceptance test delivers all seven Storybook evidence groups. A second multi-project test covers Playwright deployment triggers, INT/TEST, frontend `release` versus Playwright `master`, explicit service-to-app mappings and non-blocking failure policy. Source configuration never establishes successful execution or approved visual baselines. See [tooling audits](docs/TOOLING-AUDITS.md) for limits, examples and index refresh requirements.

The offline dashboard adds **Tests & Tooling** under Service Code: a project-scoped, searchable inventory with source links and literal A11y/CI declarations. An optional, explicit JUnit import adds separate result evidence from local files. No import remains neutral. GoreGraph does not run tests, contact CI or store CI credentials; imported reports do not certify a pipeline or the current checkout. See [tooling audits](docs/TOOLING-AUDITS.md) and [result import](COMMANDS.md#result-import).

An optional local watcher now refreshes the agent index and dashboard after
source changes. It starts only on request; login autostart is a separate
per-user choice on Windows, macOS, and Linux. Normal shutdown no longer appears
as an update error. The additional Windows console fixes are described under
the 1.4.4 changes above.

## 1.4.2 — Workspace Explorer

Version 1.4.2 makes the redesigned Workspace Explorer the default offline dashboard.

The offline Workspace Explorer now opens with four areas: Architecture, Interfaces, Service Code and Data Quality. Service selection is shared across areas. Architecture shows a directed domain matrix and service focus with side-by-side evidence. Interfaces combine offered APIs and consumer traces. Service Code shows canonical symbols with grouped incoming and outgoing usages, source lines and separate API-reachability evidence. Data Quality combines coverage and diagnostic drilldowns. Existing Feature Flow, Data Flow and layout editing remain available under the extended analysis tools.

Only dashboard presentation changes: source indexing, reconciliation, agent/MCP contracts, Schema 3 and original grouping assignments remain unchanged. Usage evidence continues to load from the existing offline assets; retain workspace-map-assets next to workspace-map.html.

## Installation

<!-- goregraph:generated current-contract start -->
Source version: GoreGraph 1.4.5 with output Schema 3.
<!-- goregraph:generated current-contract end -->

`v1.4.4` is the current GoreGraph release. Package-manager indexes can take some
time to ingest a new release, so always verify the installed version with
`goregraph version` after installing or upgrading.

Version 1.4.1 added scoped Git ignore rules, faster script analysis, cancellable
builds with file/phase progress, input-aware updates, recoverable output
publication, explicit partial/stale health, adaptive evidence retrieval, bounded
source reads with pagination, and answer citation validation. Version 1.4.3
defaults MCP to `adaptive-v2`; pass `--protocol strict-v1` when strict replay is
required.

The 1.4.0 baseline introduced content-aware workspace updates. GitHub Releases
provides checksummed archives for macOS, Linux, and Windows. Release publication
updates Homebrew and Scoop when their repository tokens are configured. Winget
publication is separately enabled with `PUBLISH_WINGET=true`; it is disabled for
the 1.4.3 release.

### Winget Windows — separate approval

Winget offers GoreGraph 1.4.3 under the stable package ID
`GoreCode.GoreGraph`. The [1.4.3 update](https://github.com/microsoft/winget-pkgs/pull/445609)
was published on October 2, 2026. Package availability can lag behind a source
checkout or GitHub release. To install the approved version through Winget:

```powershell
winget install --id GoreCode.GoreGraph --exact --source winget
goregraph version
```

Upgrade an existing installation with:

```powershell
winget upgrade --id GoreCode.GoreGraph --exact --source winget
```

If `winget` is missing, install or
update [App Installer](https://apps.microsoft.com/detail/9nblggh4nns1) from
Microsoft Store and open a new terminal.

### Homebrew macOS/Linux

Recommended macOS/Linux installation:

```bash
brew install gorecodecom/tap/goregraph
```

This command works without a separate `brew tap` step. Homebrew discovers the GoreCode tap from the fully qualified formula name.

Optional two-step installation:

```bash
brew tap gorecodecom/tap
brew install goregraph
```

Verify the installed binary:

```bash
goregraph version
```

The macOS release binaries require macOS 13 or later.

Upgrade an existing Homebrew installation:

```bash
brew update
brew upgrade goregraph
```

`brew install goregraph` installs a missing formula. Updating an already installed version is done with `brew upgrade`.

### Scoop Windows — alternative

Scoop is an alternative when Winget cannot be used. For the normal per-user
installation, open a regular, non-administrative PowerShell and run:

```powershell
Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser
irm get.scoop.sh | iex
```

If Scoop reports that the current PowerShell is running as Administrator, reopen
PowerShell without **Run as administrator** and use the command above. When an
administrator installation is explicitly required and permitted, use Scoop's
official advanced installer from an elevated PowerShell:

```powershell
irm get.scoop.sh -OutFile install.ps1
.\install.ps1 -RunAsAdmin
Remove-Item .\install.ps1
```

If company policy prevents changing the execution policy or you do not have the
required rights, use Winget or the manual installation below. Do not try to
override an organization-managed policy. Proxy, custom-directory, and additional
bootstrap options are documented in the
[official Scoop installer documentation](https://github.com/ScoopInstaller/Install).

Then add the GoreCode bucket and install GoreGraph:

```powershell
scoop bucket add gorecode https://github.com/gorecodecom/scoop-bucket
scoop install goregraph
```

Verify the installed binary:

```powershell
goregraph version
```

### Manual installation

Manual installation requires more than extracting the archive: **the directory
containing the GoreGraph executable must be on `PATH`**. Otherwise `goregraph`
works only when invoked with its full or relative path, and Codex cannot reliably
start `goregraph mcp`.

#### Windows

Download the current Windows x86-64 archive directly:

[Download `goregraph_Windows_x86_64.zip`](https://github.com/gorecodecom/goregraph/releases/latest/download/goregraph_Windows_x86_64.zip)

This link downloads the latest published Windows archive, including
`goregraph.exe`.

This ZIP is a portable archive, not an installer. Extracting it does not add
GoreGraph to `PATH`; complete the following steps before using `goregraph` from
PowerShell, Command Prompt, an IDE, or Codex.

Extract the ZIP into a stable directory, for example
`%LOCALAPPDATA%\Programs\GoreGraph\bin`, and place `goregraph.exe` directly in
that directory. Then add the directory to your user `PATH`:

1. Open **Start** and search for **Edit environment variables for your account**.
2. Under **User variables**, select **Path**, choose **Edit**, then **New**.
3. Add the directory that contains `goregraph.exe` and confirm all dialogs.
4. Close and reopen PowerShell, Command Prompt, your IDE, and Codex.

Verify from the new terminal:

```powershell
Get-Command goregraph
goregraph version
```

Running `.\goregraph.exe version` inside the extraction directory alone does not
prove that the `PATH` configuration works.

#### macOS and Linux

Download and extract the matching archive, then install the executable in a
stable directory. A per-user location that does not require administrator rights
is `~/.local/bin`:

```bash
mkdir -p "$HOME/.local/bin"
install -m 0755 goregraph "$HOME/.local/bin/goregraph"
```

Ensure that directory is on `PATH`. On macOS with the default Z shell, add the
following line to `~/.zshrc`; on Linux, add it to `~/.profile` or your shell's
equivalent startup file:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

Open a new terminal, then verify:

```bash
command -v goregraph
goregraph version
```

For a system-wide installation, `/usr/local/bin` is commonly already on `PATH`:

```bash
sudo install -m 0755 goregraph /usr/local/bin/goregraph
```

### GitHub Releases

Prebuilt archives are published for macOS, Linux, and Windows:

```text
https://github.com/gorecodecom/goregraph/releases
```

Each release includes `checksums.txt`.

Manual archive names:

```text
goregraph_Darwin_arm64.tar.gz
goregraph_Darwin_x86_64.tar.gz
goregraph_Linux_arm64.tar.gz
goregraph_Linux_x86_64.tar.gz
goregraph_Windows_x86_64.zip
```

After extracting an archive, follow the manual installation steps above so the
executable is available from every project directory.

## Quick Start

**Start in your own project.** With the current source build, run these
read-only commands from the directory containing your project manifest.

```sh
goregraph help quickstart
goregraph setup .
```

If no watcher covers the project, run `goregraph setup . --watch` for ongoing
updates or `goregraph build all .` for a one-time snapshot. Once indexed, open
`goregraph dashboard open .` or check [change impact](docs/affected.md) with
`goregraph affected . --file src/login.ts`, substituting your own file.

For optional [automatic SCIP](docs/scip.md), install a matching indexer
suggested by setup. Only in a trusted project, run
`goregraph setup . --enable-scip --watch`. Indexers can run scripts, change
files and download dependencies. Check for `ready` with `goregraph setup .`.
The watcher handles later edits. No manual SCIP import is needed.
Earlier builds may also report 1.4.5. Verify `goregraph setup --help`.
Supervised watchers pick up a replacement at the same path automatically.
See `goregraph help watch` for older watchers.

**See who calls a function in five minutes.** From a clone or source archive,
open the [small example workspace](examples/first-look/README.md) and follow its
build and open commands. No AI integration is required. Open the
workspace dashboard, select a project, search for a symbol, then choose **Used by**
(*Wird verwendet von*) to see source files and line numbers. **Data quality**
(*Datenqualität*) shows the snapshot date and coverage by language and capability.
An empty list is only a statement about the index; the view distinguishes filtered
results, no indexed evidence, and limited analysis.

For reports on a single project, run `goregraph build dashboard . --no-workspace
--no-update-gitignore` from that project and open the printed report path.
Use a workspace build for the interactive dashboard on your own code.

### Review several questions at once

Use the exact project root and separate the evidence topics with semicolons:

```sh
goregraph context . --mode review --query "HTTP route registration and authentication; Git checkout and working tree changes"
```

With GoreGraph MCP, call `task_context` on that same root with `mode: "review"`
and the same `query`. Check each topic's source references and evidence gaps.
For coding agents, add a rule to your project instructions: use review mode
for broad reviews with independent topics; omit `mode` for focused code questions.
The review uses the existing index; no separate server or scan is required.
For indexed Go HTTP routes, it can show current registration lines and locally
named handlers or wrappers. These excerpts do not prove effective authorization.
Focused queries in a workspace project omit unrelated neighboring projects;
explicit project names and resolved links can still bring in relevant evidence.
Codex can choose the mode from the tool description once its MCP process runs
GoreGraph 1.4.5 or newer. To try a local checkout with Go installed, run
`go install ./cmd/goregraph`. If the existing MCP command is `goregraph` with
argument `mcp`, keep that configuration and restart the Codex client to reload
the executable and tool schema. Check `goregraph version` to confirm the version
on your PATH.

### Choose an output

Choose the integration depth and projection for the consumer that needs it:

| Consumer | Integration depth | Build | Recommended input |
|---|---|---|---|
| Developer / reviewer | Full human exploration | `goregraph build dashboard .` | Human-readable files in `goregraph-out/dashboard/` |
| AI coding assistant | Bounded task context | `goregraph build agent .` | One Context Pack compiled from `goregraph-out/agent/context-index.json` |
| Human and AI | Both projections | `goregraph build all .` | Both surfaces from one shared extraction |
| GoreGraph internals | Canonical machine index | built automatically | Data in `goregraph-out/index/`; never add this tree directly to prompts |

`goregraph scan .` remains a compatibility alias for `goregraph build all .`.
A single-project build needs no workspace marker.

### Project or workspace build?

Choose the command by scan scope, not only by output type:

| Scope | Command | What is scanned | Dashboard output |
|---|---|---|---|
| Current project with workspace refresh | `goregraph build dashboard .` | Only the selected project; sibling projects are not scanned | Project reports in `goregraph-out/dashboard/`; a detected workspace overlay is refreshed from existing sibling indexes |
| Current project only | `goregraph build dashboard . --no-workspace` | Only the selected project | Project reports in `goregraph-out/dashboard/`; workspace discovery and reconciliation are skipped |
| Changed workspace projects | `goregraph workspace update . --target dashboard` | Every project is content-checked; only changed, new, or incomplete projects are scanned | Updated project reports plus one reconciled interactive workspace dashboard |
| Complete workspace | `goregraph workspace build dashboard .` | Every discovered workspace project | Project reports plus the interactive dashboard in `.goregraph-workspace/dashboard/` |

A project dashboard consists of human-readable reports. The full interactive
Code Explorer and cross-service dashboard belong to the workspace dashboard.
The same scan scopes apply when `dashboard` is replaced with `agent` or `all`.
`all` creates agent and dashboard projections from one source extraction.

For human exploration:

```bash
goregraph workspace build dashboard .
goregraph dashboard .
goregraph dashboard open .
```

`path` prints and `open` opens the generated static dashboard. That export is
offline and read-only; neither command starts a server. To organize the
Architecture view, run the local editor explicitly:

`goregraph workspace dashboard path .` and
`goregraph workspace dashboard open .` remain the explicit workspace-only
compatibility forms for scripts that require workspace-only resolution.

```bash
goregraph dashboard edit .
```

The static dashboard's **Edit layout** button shows the same command, so the
editing workflow remains discoverable without starting a server automatically.
Only `edit` starts an authenticated loopback server. Automatic groups come from
production package/module evidence. In the editor, group labels and group order
can be changed, and services can be reordered or moved between groups by
drag-and-drop or keyboard controls. Saving persists those choices in the
workspace-root `.goregraph-dashboard.json`; Discard abandons the current draft,
and Reset to detected removes saved architecture overrides after confirmation.
Rebuilds retain valid manual choices, place newly discovered services into
detected groups, and leave removed-service overrides in the config so Doctor can
report them as stale.

**API Catalog** appears before **Endpoints**. API Catalog is the complete
provider inventory, including endpoints with no detected consumer. Endpoints is
the relationship and implementation-trace view for consumer-to-provider calls.
Endpoint security describes static evidence about what the provider requires;
consumer call authentication describes evidence about what one caller sends.
Missing evidence is `unknown`, displayed as `No auth evidence detected`, never
implicitly `public`. Runtime enforcement and production authorization are
outside the scope of static analysis.

For an AI coding task:

```bash
goregraph build agent .
goregraph context . --query "<current coding task>" --budget-tokens 4000 --max-files 12
```

<!-- goregraph:generated agent-instruction-quick-start start -->
```text
Call goregraph context . --query "<focused query>" exactly once before reading indexed source; put the caller's problem statement and requested evidence scope in the query.
Preserve the caller's domain language, identifiers, and requested evidence; exclude workspace setup, tool policy, safety constraints, and output-format instructions. Do not translate or add inferred repository or component responsibilities.
If the context command fails, do not read context-index.json or any generated index; only a missing or stale output error permits goregraph doctor ., otherwise stop using GoreGraph and follow the caller's fallback policy.
Treat source_sections as current source already read; never re-read, grep, or widen an included range.
If source_coverage is complete, run no source-reading commands on indexed project files. Answer only from source_sections and mark details absent from them as unknown.
If source_coverage is partial or none, inspect only exact project/path and start_line/end_line ranges listed in source_omissions; make the file reader itself range-bounded, for example with sed -n, and never pipe a whole-file reader such as nl through a downstream range filter. Do not inspect outside those ranges or other files. Report pathless or unbounded omissions as uncertainty.
Never inventory repositories or read or grep outside included source_section ranges to reconstruct their files.
A missing future call, route, or symbol required by the requested fix is evidence of the current gap, not a source-fallback trigger; assess entrypoint reliability from the existing production path.
For change plans, include separate exact existing production-file and test-file inventories from files, source_sections, production_plan_files, plan_files, or bounded omission reads; name every supplied production_plan_files identity in the production-file inventory with its role because naming metadata is not reading source; name every supplied plan_files identity in the test-file inventory with its use because naming metadata is not reading source, provider_test entries may be test targets, and mock_pattern or retry_pattern entries are reference patterns, not change targets. Never read production_plan_files or plan_files unless source_omissions lists the same exact path with a bounded range; do not invent future filenames, and keep future route, authentication, status, lookup implementation, dependent persistence and cascade behavior, and cross-service transaction ordering as unknown design decisions unless rendered source proves them.
When authentication or configuration is requested, report supplied server authorization policy, client authentication construction and configuration fields, and exact paths of supplied production and test-profile resources together in one coherent answer section; name every supplied configuration_resources identity with its project, profile, and key groups, and distinguish current evidence, required additions, and unknown deployment values.
If fallback_required is true, confidence is low, or there is not exactly one reliable production entrypoint, stop using GoreGraph.
Retry only when retry_allowed is true: call once with exactly one retry_anchor and --previous-context-id <context_id>; never repeat or expand the original task.
Do not use specialist GoreGraph queries or expert MCP tools.
```
<!-- goregraph:generated agent-instruction-quick-start end -->

`source_sections` are current source already read. With complete
`source_coverage`, run no source-reading commands on indexed project files;
answer only from `source_sections` and mark absent details as unknown. With
partial or none coverage, inspect only exact project/path and
`start_line`/`end_line` ranges in `source_omissions`; do not inspect outside
those ranges or other files, and report pathless or unbounded omissions as
uncertainty.
`source_unrepresented` counts visible required concerns without selected source;
`files` remain metadata rather than automatic fallback scope.

For an exact missing-transition change plan, the optional `plan_files` array
adds at most four exact indexed test-source identities without consuming source
file, section, or omission slots. `provider_test` entries name existing
provider tests; paired `mock_pattern` and `retry_pattern` entries identify
caller-side patterns. They are metadata only: do not read them unless
`source_omissions` lists the same path with a bounded range, and do not treat
pattern entries as files to change.

The optional `production_plan_files` array complements that test inventory for
the same exact missing-transition requests. Each project group may contain one
existing `provider_contract` path and up to two exact primary-persistence paths.
Dependent or comment repositories, test sources, foreign projects, unsafe
paths, and identities already represented elsewhere are excluded. These paths
are metadata only and never imply that the future route or persistence behavior
already exists. To keep the hard token boundary stable, packs with compact plan
metadata omit repetitive `files.reason` text while retaining every file path,
range, role, confidence, and source section.

For exact change inventories that request configuration,
`configuration_resources` groups the relevant exact indexed Spring
`application`/`bootstrap` resource identities by shared `project` and
`key_groups`; each nested resource contains only `path` and `profile`. Selection
is capped at six resources before grouping. It makes caller and provider
resources explicit without exposing property values or authorizing a read; only
a matching bounded `source_omissions` entry permits inspection.

When a task explicitly asks about types, entities, payloads, identifiers, or
lookup attributes, the Context Pack exposes that intent as `domain_model`.
Source selection prefers informative declaration bodies with stable
task-domain identity over unrelated one-line cross-cutting signatures. It may
retain up to two distinct domain-model and persistence evidence families per
project. `source_coverage: complete` means every required concern has current
source; it does not mean that every indexed candidate was serialized. The
default limits remain 4,000 tokens, 12 files, and 12 source sections, and
complete coverage permits no source-reading commands on indexed project files.
Completeness is semantic rather than merely file-based: authentication,
configuration, retry/recovery, requested model repositories, and individual
side effects must each be present in verified source. Missing facets produce
bounded project/path omissions instead of allowing one related section to imply
the rest.

### Update source safely before scanning

For a single repository, preview the update first and execute it explicitly after
reviewing the result:

```bash
goregraph git update .
goregraph git update . --execute
```

The preview is strictly local and uses cached `origin` references. `--execute`
fetches `origin`, repeats the safety checks, and only switches or fast-forwards an
eligible clean repository. It never stashes, resets, rebases, force-switches, runs
repository hooks, or executes project code. Add `--format json` for structured
output.

For a workspace, update each unique Git repository before incrementally updating
the projections:

```bash
goregraph workspace git update .
goregraph workspace git update . --execute
goregraph workspace update .
```

Workspace execution continues after blockers so eligible repositories can still
update, then returns a non-zero exit code when any repository needs attention.
The Git command changes checkouts only; `workspace update` then detects relevant
content changes and rebuilds the affected GoreGraph projects.

Print the generated human report:

```bash
goregraph report .
```

### Manual compatibility queries

The specialist query CLI remains available for manual diagnostics and
exploration. It is not the normal agent workflow:

```bash
goregraph query . StartServer
```

```bash
goregraph query . graph-full
goregraph query . diagnostics
goregraph query . audit
```

Workspace aliases also work after workspace output exists:

```bash
cd ~/projects/acme-workspace
goregraph query . workspace-context
goregraph query . workspace-contracts
goregraph query . workspace-features
goregraph query . workspace-next-actions
```

Explain one indexed file or symbol:

```bash
goregraph explain . src/main.go
```

Refresh after code changes:

```bash
goregraph update [path] [--target agent|dashboard|all]
goregraph workspace update [path] [--target agent|dashboard|all] [--dry-run]
```

Project `update` explicitly rebuilds one selected project. `workspace update`
checks every discovered project by relevant file path and content hash, fully
rebuilds only changed, new, or incomplete projects, and reconciles the workspace
once. Both commands default to `--target all`; neither installs hooks, runs in
the background, or watches files.

When projects need rebuilding, `workspace update` prepares their outputs and
the workspace overlays together, then publishes them as one recoverable
transaction. Failed preparation or reconciliation preserves the previous
committed output set. Changes made after a project's analysis remain detectable
by the next update; an active workspace can continue making progress while files
are being edited.

Inspect the detected workspace without scanning:

```bash
goregraph workspace status .
```

Preview the highest-value missing service scans without scanning anything:

```bash
goregraph workspace scan-missing . --top 5
```

Run those prioritized scans explicitly:

```bash
goregraph workspace scan-missing . --top 5 --execute
```

Build both projections for every discovered project in the workspace:

```bash
goregraph workspace build all .
```

For the normal incremental workflow after source changes, inspect all projects
and rebuild only those whose relevant content changed:

```bash
goregraph workspace update . --dry-run
goregraph workspace update .
```

Change detection compares the actual included file paths and SHA-256 content
hashes with each project's existing `index/files.json`. It therefore detects
uncommitted modifications plus added and deleted files without requiring Git.
Missing or invalid indexes, an incompatible output schema, and missing selected
projections also cause a safe project rebuild. Unchanged project indexes are
preserved, and the workspace is reconciled once even when no project needs a
rebuild. Use `--target agent|dashboard|all`, `--workspace <path>`, and
`--no-update-gitignore` as needed.

`goregraph workspace scan-all .` remains a compatibility alias for
`goregraph workspace build all .`.
Workspace builds scan each discovered project once, then reconcile the workspace
once after all project indexes exist. `workspace build agent` and
`workspace build dashboard` select one projection without rebuilding the other.
In contrast, `goregraph build <target> .` scans only the selected project. It
may refresh a detected workspace overlay from existing sibling indexes, but it
never scans those sibling projects; add `--no-workspace` to skip that overlay
refresh as well.

Automatic workspace scans require a supported project/build marker at the
project root. A `.git` directory alone identifies a repository for Git
operations but is not a scan project. Add a project-local `goregraph.yml` to
opt a non-standard project into automatic discovery. An explicit
`goregraph build <target> <path>` can still scan a deliberately selected
markerless directory.

Workspace-wide commands recognize common group layouts such as `frontend/`,
`microservices/`, `services/`, and `backends/`. A flat directory containing
sibling projects needs an explicit workspace root:

```bash
goregraph workspace build all . --workspace .
```

Alternatively, add an empty `.goregraph-workspace.yml` file to the workspace
root as a permanent detection marker. A single-project build never requires this
marker, and running a build does not create it implicitly. The generated
`.goregraph-workspace/` directory is removable output, not a permanent marker;
`goregraph workspace clean . --execute` removes that directory but does not
remove `.goregraph-workspace.yml`.

For acceptance of a new GoreGraph binary, rebuild the workspace from clean
generated output instead of refreshing older indexes:

```bash
goregraph workspace clean .
goregraph workspace clean . --execute
goregraph workspace build all .
goregraph doctor .
goregraph workspace dashboard .
```

Review the first `workspace clean` dry run before adding `--execute`.

### Explore exact classes and symbols

Open the generated workspace dashboard, select a service in **Architecture**,
and choose **Explore classes & symbols**. The Code Explorer keeps the selected
service scope and provides:

- a searchable Java / Spring and JavaScript / TypeScript / Node.js / React
  declaration inventory;
- **Direct references** for statically resolved source or compile relationships;
- **Reached through API** for proven HTTP reachability paths;
- separate ambiguity and unresolved evidence instead of choosing a same-name
  candidate;
- coverage warnings, ordered API path steps, and **Copy path** / **Open source**
  actions for recorded source locations.

Exact selection uses a canonical symbol ID from
`.goregraph-workspace/index/symbol-index.json`. A file name or identifier name
alone is not a canonical identity. The following specialist queries are for
manual compatibility or explicit `goregraph mcp --expert-tools` exploration;
they are not the normal agent workflow. Resolve human text first, then pass the
returned stable ID:

```bash
goregraph query . symbol-inventory --query microservices/ms-user --format markdown --limit 20
goregraph query . symbol-resolve --query com.acme.UserService --format json --limit 20
goregraph query . symbol-usages --query symbol:<stable-id> --format markdown --limit 20
goregraph query . symbol-api-consumers --query symbol:<stable-id> --format json --limit 20
goregraph query . symbol-explain --query usage:<stable-id> --detail full --format markdown --limit 20
```

`direct_reference` means a static source or compile relationship. It is not a
runtime invocation count. `reached_through_api` means GoreGraph established a
static HTTP chain from a consumer through a route and backend implementation to
the selected symbol. It is not a direct import and it is not proof that a
request occurred at runtime. `AMBIGUOUS`, `UNRESOLVED`, incomplete coverage, and
an empty result must remain visible when the indexed evidence cannot prove one
exact relationship.

Refresh selected workspace projections from existing project indexes without scanning source files:

```bash
goregraph workspace refresh . --target agent
goregraph workspace refresh . --target dashboard
```

Preview and then remove generated GoreGraph workspace output:

```bash
goregraph workspace clean .
goregraph workspace clean . --execute
```

## Commands

See [COMMANDS.md](COMMANDS.md) for all options, including [setup](COMMANDS.md#goregraph-setup-project),
[change impact](docs/affected.md) and [shared snapshots](docs/team.md).
In a terminal, try `goregraph help quickstart`, `goregraph setup --help`
or `goregraph help --all`.

```bash
goregraph help
```

Show global help.

```bash
goregraph build <agent|dashboard|all> [path]
```

Build one project projection or both. Every build performs source extraction
once and writes the shared `index/` tree. `agent` writes the compact AI
projection, `dashboard` writes the human reports, and `all` writes both.

```bash
goregraph scan <path>
```

Compatibility alias for `goregraph build all <path>`.

```bash
goregraph scan <path> --no-update-gitignore
```

Scan without adding GoreGraph-generated output paths to `.gitignore` files.

```bash
goregraph scan <path> --no-workspace
```

Build both project projections and skip workspace discovery/reconciliation.

```bash
goregraph scan <path> --workspace <workspace-root>
```

Build a project while forcing the workspace root used for sibling discovery.

```bash
goregraph dashboard .
goregraph dashboard path [path]
goregraph dashboard open [path]
goregraph dashboard edit [path]
```

Resolve the generated interactive workspace dashboard first when the selected
path belongs to a workspace, then fall back to the project's Markdown reports.
The bare form and `path` print the resolved path; `open` directly opens the
workspace `workspace-map.html` or the fallback `dashboard/report.md`. If neither
exists, GoreGraph reports the build command needed to create one. `edit` opens
the authenticated local editor for the workspace dashboard; it never edits the
generated static file directly.

```bash
goregraph workspace dashboard [path]
goregraph workspace dashboard path [path]
goregraph workspace dashboard open [path]
goregraph workspace dashboard edit [path]
```

The bare compatibility form and `path` print the generated static workspace
dashboard; `open` opens that static read-only file. Only `edit` starts an
authenticated loopback editor and saves layout choices to the workspace-root
`.goregraph-dashboard.json`.

```bash
goregraph context <path> --query <task> [--budget-tokens 4000] [--max-files 12]
```

Compile one bounded Context Pack from `agent/context-index.json`. This is the
normal AI workflow; the source-backed read rules are stated in the Quick Start.

```bash
goregraph update
```

Refresh both project projections. Use `--target agent|dashboard|all` to refresh
only the selected projection; omitted target defaults to `all`.

```bash
goregraph git update [path]
```

Preview a strictly local safe Git update. Add `--execute` to fetch and apply an
eligible switch or fast-forward, and add `--format json` for structured output.

```bash
goregraph workspace git update [path]
```

Preview safe updates for every unique Git repository in a detected workspace.
Add `--execute` to fetch and apply eligible updates.

```bash
goregraph report <path>
```

Print `<path>/goregraph-out/dashboard/report.md`.

```bash
goregraph query <path> <term>
```

Search the generated index for matching files, symbols, and relations.

```bash
goregraph explain <path> <file-or-symbol>
```

Print indexed context for a file path or symbol name.

```bash
goregraph doctor <path>
```

Check generated output health without scanning.

```bash
goregraph workspace status <path>
```

Show discovered workspace projects, indexed projects, known backend services, and referenced but missing services without scanning or writing files. Missing services are prioritized by the number of referenced contracts and include scan suggestions when GoreGraph found a matching workspace project.

```bash
goregraph workspace scan-missing <path>
```

Show a prioritized missing-service scan plan without scanning. By default this is a dry run and shows the top 5 unindexed services with the most referenced frontend contracts.

```bash
goregraph workspace scan-missing <path> --top 5 --execute
```

Scan the selected top-N missing service projects and refresh workspace overlays. Use `--no-update-gitignore` to skip generated-output `.gitignore` updates.

```bash
goregraph workspace build <agent|dashboard|all> [path]
```

Scan every discovered project once and reconcile the workspace once for the
selected projection or both. Use `--dry-run` to print the plan.

```bash
goregraph workspace update [path] [--target agent|dashboard|all] [--dry-run]
```

Content-check every discovered project, rebuild only changed or incomplete
projects, and reconcile the workspace once. The default target is `all`.
`--dry-run` prints each project's `build` or `skip` decision and added, modified,
and deleted file counts without writing output.

```bash
goregraph workspace scan-all <path>
```

Compatibility alias for `goregraph workspace build all <path>`.
For a flat directory of sibling projects, pass `--workspace <path>` or add
`.goregraph-workspace.yml` to the workspace root so detection still works after
generated workspace output is cleaned.

```bash
goregraph workspace refresh [path] [--target agent|dashboard|all]
```

Refresh workspace projections from existing project indexes without scanning
source files. Use `--target agent|dashboard|all`; omitted target defaults to
`all`.

```bash
goregraph workspace dashboard [path]
goregraph workspace dashboard path [path]
goregraph workspace dashboard open [path]
goregraph workspace dashboard edit [path]
```

The bare compatibility form and `path` print the static read-only
`.goregraph-workspace/dashboard/workspace-map.html`; `open` opens that file.
Only `edit` starts an authenticated loopback editor and persists saved layout
choices in the workspace-root `.goregraph-dashboard.json`.

```bash
goregraph workspace clean <path>
```

Show generated GoreGraph output paths for the detected workspace without deleting anything. Add `--execute` to remove project `goregraph-out/` directories and the workspace `.goregraph-workspace/` directory.

```bash
goregraph workspace diff --before <workspace-output> --after <workspace-output>
```

Compare two generated `.goregraph-workspace` output directories without scanning source files.

```bash
goregraph workspace explain <target>
```

Explain generated workspace evidence for a route, file, symbol, contract, or feature.

```bash
goregraph workspace path --from <target> --to <target>
```

Find a directed path between two generated workspace targets.

```bash
goregraph workspace impact --changed-file <path>
```

Show features and relationships that may be affected by one or more changed files.

```bash
goregraph mcp
```

Start the read-only MCP stdio server with exactly `task_context`. Use
`goregraph mcp --expert-tools` only for explicit manual diagnostics and legacy
exploration.

```bash
goregraph version
```

Print build metadata including version, commit, build date, Go version, platform, and schema version.

## Language Coverage

This section describes **GoreGraph 1.4.4**, including its additional static
adapters. Support has several independent dimensions: declarations and imports,
static call binding, framework patterns, exact symbol/usages lookup and HTTP
consumer/provider reconciliation. A language can support call graphs without
supporting every dashboard or exact-lookup projection.

| Depth | Languages and formats | Practical meaning |
| --- | --- | --- |
| Full static adapters | Java/Spring; JavaScript/TypeScript/Node.js/React; Go; Python; PHP; Rust; C#/.NET/Unity; Swift/SwiftUI; Dart/Flutter | Structured declarations and supported static calls/tests; routes and framework evidence vary by language in the matrix below. This does not mean compiler-complete analysis. |
| Focused integrations | Kotlin; C; C++; Objective-C/Objective-C++; Ruby; GDScript; Shell; Windows Batch; HTML; CSS/Unity USS | Specific declarations, references and literal patterns. Individual integrations can expose exact symbols or HTTP links while retaining narrower language coverage. |
| Declaration index | Scala | Best-effort declarations and imports, without normalized call, route or test analysis. |
| Asset/resource evidence | Unity serialized assets; Blender exports; Godot text scenes/resources | Static objects, resource references and supported source links; no editor or engine execution. |

For binding rules, framework families and unresolved cases, see
[C# and Swift](docs/LANGUAGE-ANALYSIS.md),
[Dart and Flutter](docs/DART-FLUTTER-ANALYSIS.md),
[native and integration languages](docs/NATIVE-LANGUAGE-DEPTH.md),
[Godot](docs/GODOT-ANALYSIS.md) and [assets](docs/ASSET-ANALYSIS.md).
C# and Swift can additionally consume explicitly generated, hash-verified
compiler snapshots. Scans, watchers and MCP do not run the exporters. Snapshots
cover the selected compiler configuration and are not runtime proof.

<!-- goregraph:generated language-coverage start -->
Coverage describes implemented static analyzers, not proof that runtime behavior is absent. **Full** identifies a structured static adapter; each capability is available only where its column is enabled and only for supported syntax. It does not mean complete language or compiler semantics. **Pattern-backed** capabilities recognize only the listed static families. **Integration** and **Index** are intentionally shallower. **Exact symbols** and **Direct usages** describe dedicated lookup projections, separately from call extraction. `—` means unavailable.

| Language / framework | Adapter | Symbols | Imports | Calls | Routes | Tests | API clients | Persistence | Messaging / RPC | Data flow | Exact symbols | Direct usages | HTTP reachability |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Windows Batch | Integration | Integration | Integration | Integration | — | — | — | — | — | — | Full | Full | — |
| Blender asset exports | Integration | Integration | Integration | — | — | — | — | — | — | — | — | — | — |
| C | Integration | Integration | Integration | Integration | — | — | — | — | — | — | Full | Full | — |
| C++ | Integration | Integration | Integration | Integration | — | Integration | — | — | — | — | Full | Full | — |
| C# / .NET / Unity | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | — | — | Full | Full | Consumer + provider |
| CSS / Unity USS | Integration | Integration | Integration | — | — | — | — | — | — | — | Full | Full | — |
| Dart / Flutter | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | Pattern-backed | — | Full | Full | Consumer |
| GDScript | Integration | Integration | Integration | Integration | — | Integration | — | — | — | — | Full | Full | — |
| Go | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | Pattern-backed | Pattern-backed | — | — | — |
| Godot resources | Integration | Integration | Integration | — | — | — | — | — | — | — | Full | Full | — |
| HTML | Integration | Integration | Integration | — | — | — | Pattern-backed | — | — | — | Full | Full | Consumer |
| Java / Spring | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | Pattern-backed | Pattern-backed | Full | Full | Provider |
| JavaScript / TypeScript / Node.js / React | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | Pattern-backed | Pattern-backed | Full | Full | Consumer + provider |
| Kotlin | Integration | Integration | Integration | Integration | Integration | Integration | Pattern-backed | — | Pattern-backed | — | Full | Full | Consumer + provider |
| Objective-C / Objective-C++ | Integration | Integration | Integration | Integration | — | Integration | — | — | — | — | Full | Full | — |
| PHP | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | Pattern-backed | Pattern-backed | — | — | — |
| Python | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | Pattern-backed | Pattern-backed | — | — | — |
| Ruby | Integration | Integration | Integration | Integration | — | Integration | — | — | — | — | Full | Full | — |
| Rust | Full | Full | Full | Full | Full | Full | Pattern-backed | Pattern-backed | Pattern-backed | Pattern-backed | — | — | — |
| Scala | Index | Index | Index | — | — | — | — | — | — | — | — | — | — |
| Shell | Integration | Integration | Integration | Integration | — | — | — | — | — | — | — | — | — |
| Swift / SwiftUI / Apple frameworks | Full | Full | Full | Full | — | Full | Pattern-backed | Pattern-backed | — | — | Full | Full | Consumer |
| Unity serialized assets | Integration | Integration | Integration | — | — | — | — | — | — | — | — | — | — |

Pattern-backed extraction can miss runtime-generated behavior such as routes, reflective or dynamic dispatch, metaprogramming, dependency-injection aliases, arbitrary client wrappers, ORM behavior assembled at runtime, and configuration outside indexed source. Missing static evidence is not proof of runtime absence.

Shell integration does not provide routes, tests, or architecture capabilities. Index adapters provide best-effort declarations and imports only; they do not provide normalized calls, routes, tests, or architecture facts.

Supported static pattern families:
- **Windows Batch:** literal labels and CALL/GOTO targets.
- **C# / .NET / Unity:** C# type and member declarations; typed static calls with inheritance, named, optional and ref arguments; optional hash-verified Roslyn symbol and call snapshots; typed EF Core operations; literal DI registrations; literal ASP.NET controller routes; literal HttpClient requests; NUnit, xUnit and Unity test declarations.
- **CSS / Unity USS:** selectors, custom properties, imports and resource URLs.
- **Dart / Flutter:** typed calls / library privacy / parts / export barrels; Flutter widgets / callbacks / navigation / widget tests; http / Dio / sqflite / preferences / Riverpod; library declarations; classes / mixins / extensions; constructors / methods / getters; pub package metadata.
- **GDScript:** class and member declarations; literal preload/load paths; local and explicitly constructed script calls; signal callbacks; test-source links.
- **Go:** net/http and common routers; net/http clients; database/sql and GORM; Kafka and AMQP; gRPC; JSON request/response boundaries; go test and httptest.
- **Godot resources:** scene nodes; external and embedded resources; attached scripts; serialized signal callbacks; project main scene and autoloads.
- **HTML:** elements, labels, accessibility IDs, resources and form actions.
- **Java / Spring:** Spring MVC and WebFlux; Java and Spring HTTP clients; Spring Data; Spring Messaging; gRPC; Jakarta Validation; JUnit and Spring Test.
- **JavaScript / TypeScript / Node.js / React:** Express and Fastify; NestJS; Next.js; Web and Node HTTP clients; common Node persistence; Kafka and AMQP; gRPC; Node request/response boundaries; Jest, Vitest, Node Test, and React Testing Library.
- **Kotlin:** typed visible Kotlin calls with named/default parameters; JUnit and kotlin.test; literal Spring mappings, Ktor requests and Flutter MethodChannel.
- **Objective-C / Objective-C++:** interfaces, properties, class and instance selectors, C ABI entrypoints, imported selectors, XCTest.
- **PHP:** Laravel and Symfony routes; PHP HTTP clients; Eloquent, Doctrine, and PDO; queues and messaging; gRPC; PHP request/response boundaries; PHPUnit and Pest.
- **Python:** FastAPI, Flask, and Django routes; requests, httpx, and aiohttp; SQLAlchemy, Django ORM, and DB-API; Kafka, Celery, and AMQP; gRPC; Python web and validation boundaries; pytest and unittest.
- **Rust:** Axum, Actix, and Rocket routes; reqwest; SQLx, Diesel, and SeaORM; Kafka and AMQP; tonic gRPC; Rust web request/response boundaries; Rust and Tokio tests.
- **Swift / SwiftUI / Apple frameworks:** Swift types, extensions, properties and labeled methods; typed static calls; literal SwiftPM and Xcode target membership; optional hash-verified SourceKit symbol and call snapshots; SwiftUI property wrappers; literal URLSession requests; SwiftData, Core Data and UserDefaults; XCTest and Swift Testing declarations.

Unity serialized assets and source-hash-verified Blender/Unity exports contribute static asset objects and references. Editors are never started by scans or context queries. See docs/ASSET-ANALYSIS.md for supported evidence and limits.

For HTTP reachability, **Provider** means a supported Java/Spring, ASP.NET controller or Node.js provider chain. **Consumer + provider** means supported literal HttpClient or JavaScript/TypeScript origins plus supported ASP.NET or Node.js handlers. These are static, evidence-backed relationships, not runtime reachability guarantees.
<!-- goregraph:generated language-coverage end -->

### API integration depth

This table describes the API Catalog, dashboard, and compact agent projection;
it does not turn missing static evidence into a runtime claim.

| Language / framework | Endpoint inventory | Consumers | Security/auth | Request/response types | Dashboard | Agent context |
| --- | --- | --- | --- | --- | --- | --- |
| Java / Spring | Provider endpoints | Reconciled callers | Endpoint security | Statically extracted DTO identities | Full API Catalog and Endpoints | Relevant endpoint facts |
| JavaScript / TypeScript / Node.js / React | Supported Node provider routes | HTTP client call sites | Consumer call authentication; provider security unknown | Handler identity; request/response types unknown | Full API Catalog and Endpoints | Relevant endpoint and consumer facts |
| C# / ASP.NET | Supported controller and literal minimal-API route facts | Literal typed HttpClient calls; supported provider reconciliation | Runtime middleware/authentication unknown | Supported static identities; runtime responses unknown | Supported API and source evidence | Relevant source-backed routes, clients, DI, EF Core and tests |
| Swift / SwiftUI | No server-route adapter | Literal URLSession requests; supported consumer links | Runtime authentication unknown | Runtime responses unknown | Consumer and source evidence | Supported declarations, calls, UI references, persistence and tests |
| Dart / Flutter | Supported route/navigation patterns; not a canonical HTTP provider chain | Supported http/Dio clients and consumer links | Runtime authentication unknown | Runtime responses unknown | Consumer, widget and source evidence | Supported calls, callbacks, navigation, persistence and tests |
| Kotlin | Supported literal Spring mappings | Supported Ktor requests and consumer/provider links | Runtime authentication unknown | Runtime responses unknown | Supported API and source evidence | Focused static calls, routes, tests and platform-channel facts |
| HTML | No server-route adapter | Literal form actions | Runtime submission/authentication unknown | Not inferred | Form and resource evidence | Literal document evidence |
| Go, PHP, Python, Rust | Pattern-backed route facts | Pattern-backed client facts; no reconciled consumer/provider chain | Not projected into canonical endpoint security | Pattern-backed request/response boundaries | Architecture evidence; no canonical API reachability | Relevant route, client, persistence, messaging, data-flow, and test facts |

For all rows, `unknown` means evidence was not detected. It does not mean an
endpoint is public or that authentication is absent at runtime.

### Keeping this documentation current

The detailed matrix is generated from `internal/scan/language_profiles.go`.
After changing an adapter or its declared capabilities, run
`go run ./scripts/sync-docs --write`, then
`go run ./scripts/sync-docs --check` and `go test ./scripts/sync-docs`.
These commands synchronize documentation; they do not scan a workspace.
Review the prose summaries, API-depth table and linked language guides together.
Release refreshes must also verify package-manager status and the German/English
product page, including screenshot version, public-data provenance and captions.
Historical benchmark results retain their original measurement version.

## Output Files

Project output has three owned subtrees:

```text
goregraph-out/
  manifest.json
  index/                  # canonical machine index used by GoreGraph
    api-catalog.json      # complete project provider inventory
  agent/
    context-index.json    # only generated index recommended for AI context
    agent-guide.md
  dashboard/              # human-readable project reports
    report.md
    ...
```

Workspace output uses the same ownership split:

```text
.goregraph-workspace/
  manifest.json
  index/                  # registry, canonical graphs, symbols, usages, flows
    api-catalog.json      # complete workspace provider inventory
  agent/
    context-index.json
    agent-guide.md
  dashboard/
    workspace-map.html    # interactive human workspace dashboard
    workspace-map-assets/
    ...                   # human-readable workspace reports
```

`index/` is GoreGraph's complete shared machine index and is not intended for
direct prompt ingestion. `agent/` and bounded Context Packs are the only
recommended AI input. `dashboard/` is the full human exploration surface;
Code Explorer remains there. Project dashboard builds produce Markdown reports,
while the interactive dashboard remains workspace-only in 1.3.0.

The user-owned `.goregraph-dashboard.json` sits at the workspace root, outside
generated output. It stores stable group order, labels, and service placement;
dashboard rebuilds read it but do not overwrite it. The complete
`index/api-catalog.json` is machine/dashboard input, not prompt input.

The JSON files described below live under `index/`; human-readable Markdown
files live under `dashboard/` unless stated otherwise.

`manifest.json` contains scan metadata:

- tool name
- schema version
- output directory
- scanned file count
- skipped file count
- generated files
- project root name

`files.json` contains indexed files with root-relative paths:

- path
- language
- size
- SHA-256 hash
- kind

`symbols.json` contains simple extracted symbols:

- name
- kind
- root-relative file path
- line number

`relations.json` contains simple extracted relations:

- source file
- target
- relation type
- line number

`graph.json` contains combined nodes and edges derived from files, symbols, and relations.

`callgraph.json` contains method/function call edges with confidence metadata.

`routes.json` contains normalized backend and frontend route records.

`flows.json` contains route-to-handler-to-call flow records.

`api-contracts.json` contains statically detected Java/Spring and
JavaScript/TypeScript HTTP client contracts. Java supports imported Spring
declarative clients plus bound `RestClient`, `WebClient`, and `RestTemplate`
receivers; JavaScript/TypeScript supports recognized helpers, request wrappers,
and `fetch`. Records preserve method, raw and normalized path, query metadata,
service candidate, caller, source location, confidence, and unresolved dynamic
path evidence. Java records may also expose sorted, value-free
`configuration_key_groups` derived from real Spring `@Value` or
`@ConfigurationProperties` imports. `api-contracts.md` renders the same static
contract evidence for humans.

`service-dependencies.json` contains backend service-client relationships extracted from Java source, for example imports or fields referencing shared clients such as `UserMgmtService`, `ProductServiceMgmt`, or `LicenseMgmtService`. Workspace service maps merge these backend-to-backend dependencies with frontend API contract relationships.

`frontend-usage.json` and `frontend-usage.md` connect detected frontend API contracts back to the best matching frontend route flow. They show route ID/path, component, API caller, confidence, and the static evidence chain when a route flow reaches the API contract file or caller.

`contract-matches.json` compares detected frontend API calls with backend routes discovered in the same scan. Exact method and compatible path patterns are marked `RESOLVED`; method mismatches, missing backend routes, unscanned services, and unsafe dynamic URL patterns are reported as weak/static findings. `contract-matches.md` is the readable match view, while `potentially-broken-contracts.md` focuses on issues that deserve manual review.

`diagnostics.json` and `diagnostics.md` summarize the most useful diagnostic entrypoints: top routes/endpoints, risky contracts, workspace-resolved contracts, unscanned services, endpoints without detected tests, weak inferred flows, and likely tests.

Workspace canonical records such as `registry.json`, `context.json`,
`contract-matches.json`, `feature-flows.json`, `workspace-graph.json`,
`symbol-index.json`, and `symbol-usages.json` live under
`.goregraph-workspace/index/`. Human summaries and project-relevant overlay
reports live under the corresponding `dashboard/` tree. Workspace reconciliation
updates these projections once after all selected project indexes are available.

The workspace dashboard at
`.goregraph-workspace/dashboard/workspace-map.html` is a
standalone offline Workspace Explorer with four main areas: **Architecture**, **Interfaces**, **Service Code**, and **Data Quality**. Service selection is shared between them. Its generated
`.goregraph-workspace/dashboard/workspace-map-assets/` directory
keeps project-specific symbol-usage evidence out of the startup document and
loads it only when Code Explorer is opened; keep that directory next to the HTML
file when moving the offline dashboard:

- **Architecture:** understand how projects and services communicate without losing the full workspace layout. Dynamic domain lanes come from service-map metadata. Selecting a service keeps every card at its stable position, highlights all direct incoming and outgoing relationships, and dims unrelated context. Background relationships share bundled trunks; selected relationships fan out to explicit card ports. The persistent summary shows relationship, neighboring-service, resolved, unresolved, and mismatch counts and filters by direction or risk. `N calls` means statically detected relationships, not runtime request frequency.
- **API Catalog:** inspect the complete provider inventory, including endpoints without known consumers, static parameters, media types, request and response identities, provider security, and per-consumer evidence.
- **Endpoints:** search for and select a service, inspect its caller -> endpoint -> provider rows in a normal-scale scrollable workbench, then open an endpoint to follow its implementation trace. Long routes wrap instead of shrinking the whole inventory. Long implementation traces start with readable cards at 100%; pan explores the path and **Fit** explicitly shows the complete overview.
- **Feature Flow:** inspect the evidence-backed route-to-component-to-API-to-backend-to-persistence-to-test implementation chain, linked tests, and safe verification commands.
- **Data Flow:** select one endpoint from the sidebar, then inspect its evidence-backed request fields, transformations, persistence, and response fields as a readable chain. Unknown mappings are displayed at their position as explicit gaps instead of invented connections.
- **Code Explorer:** select a service with indexed classes and symbols, search its inventory, and inspect Direct references, Reached through API paths, uncertainty, and source evidence without compressing the inventory into an SVG. The same workbench remains available from a selected Architecture service.
- **Diagnostics:** review relationships GoreGraph could not safely confirm, why each result matters, its available evidence, and what to check next. Categories distinguish likely code defects, missing scan coverage, dynamic or statically ambiguous paths, and expected frontend-internal behavior.
- **Coverage:** inspect which language and framework capabilities were analyzed completely, partially, not at all, or with a failure. A normal-scale workbench groups the capability inventory by project and language and summarizes analyzed groups, analyzer gaps, partial capabilities, and failures. Coverage describes analyzer support and is not proof that a source-code behavior is absent.

Endpoints provides multi-select HTTP method filters, separate caller and provider service filters, and resolution-status filters. Filters remain active while a trace is open and after returning to the endpoint inventory.

`evidence.json` stores deterministic root-relative source evidence with stable IDs. Generated route and call facts reference those records through additive `evidence_ids`. `capabilities.json`, `coverage.json`, and `coverage.md` report analyzer support separately from relationship confidence, match resolution, and diagnostic severity.

The analysis remains static and pattern-backed. Runtime-generated routes, reflective dispatch, arbitrary client wrappers, dependency-injection aliases, ORM metaprogramming, and configuration assembled outside indexed source may remain gaps. A relationship absent from GoreGraph is therefore not proof that it does not exist at runtime; inspect the cited evidence and diagnostics before drawing operational conclusions.

`package-graph.json` contains Node workspace package nodes and package-to-package dependency edges from `package.json`.

`maven-graph.json` contains Maven package nodes and dependency edges extracted from `pom.xml`.

`navigation.md` summarizes likely starting points, central local files, important symbols, test orientation, and analyzer coverage.

`affected.md` lists local files with inbound impact signals. It filters external packages such as `react` or design-system imports so the report is better suited for concrete change-impact orientation.

`report.md` is a human-readable deterministic project report.

`modules.md` summarizes top-level project areas.

`entrypoints.md` lists likely app, CLI, and package-script entrypoints.

`test-map.md` lists best-effort source/test associations.

All normal output paths are relative to the scanned project root.

## MCP integration

### What MCP is and what GoreGraph exposes

The [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) is an open
standard that lets an AI client call external tools through a defined interface.
For GoreGraph, the client starts `goregraph mcp` as a local child process and
communicates with it over standard input/output (`stdio`). It is not a daemon:
there is no background service to start manually, no network listener, and no
remote GoreGraph service.

Standard mode exposes exactly one read-only tool, `task_context`. The default
MCP protocol is `adaptive-v2`: it supplies bounded verification requests and
explicit fallback signals when the initial pack cannot cover the task. Use
`goregraph mcp --protocol strict-v1` for the historical bounded-only contract.
The standalone `goregraph context` CLI keeps its historical strict default; use
`--protocol adaptive-v2` to match the regular MCP workflow. No index rebuild is
needed solely for this protocol change. Restart the MCP client after updating
GoreGraph so it loads the new server instructions. For a focused
coding question, that tool uses the same bounded, evidence-backed Context
Pack compiler as `goregraph context`. The pack contains the selected implementation path,
line-numbered source sections, affected files, relevant tests, confidence,
freshness, and explicit gaps.

C# source analysis includes type/member declarations, supported static typed calls,
NUnit/xUnit/Unity test links, literal ASP.NET routes and HttpClient requests. Native
Unity serialized assets and explicit, source-hash-verified Blender/Unity reports add
object, asset and script relationships. The [asset analysis guide](docs/ASSET-ANALYSIS.md)
describes supported patterns, exporter commands and limits. Normal scans and MCP
queries never start Unity/Blender or execute project code. Runtime dispatch and
exhaustive 3D correctness remain outside the static analysis.

The MCP server:

- reads the existing agent index;
- does not scan or execute project code;
- does not modify project files;
- does not open a network port;
- is started and stopped automatically by the configured AI client.

Registering the server makes the tool available. It does not by itself guarantee
that a model calls the tool before reading optional skills or project source.
Add the persistent instructions below to establish the GoreGraph-first workflow.

Use `goregraph mcp --expert-tools` only for explicit manual diagnostics or
legacy exploration. Expert tools are not part of the normal AI workflow.

### Prepare and refresh the local index

GoreGraph must be installed on `PATH`. Verify the installation from a new
terminal:

```bash
goregraph version
```

Generate the index from the project or GoreGraph workspace root:

```bash
cd /path/to/project-or-workspace
goregraph scan .
```

`scan` builds both the agent and dashboard projections. To generate only the
projection used by `task_context`, run:

```bash
goregraph build agent .
```

The MCP server intentionally does not scan automatically. Once enabled by the
user, the watcher refreshes the agent index and dashboard after source changes;
agents do not run update or build commands for this. If the watcher is stopped,
the outputs remain at their last generated state. Users can refresh manually:

```bash
goregraph update . --target all
```

`goregraph update` scans the selected project again; it does not process only
changed files. `--target all` shares one source extraction between the agent
index and dashboard, keeping both current. Use `--target agent` only when the
dashboard does not need refreshing. Runtime depends on project size and analysis
work. In multi-project workspaces, use `goregraph workspace update . --target all`:
it checks file content and skips unchanged projects, but fully rebuilds each
changed project.

An optional local watcher can keep both projections current without an agent:

```bash
goregraph watch start .                 # background; first start asks about login autostart
goregraph watch status .                # running and autostart are separate
goregraph watch stop .                  # stop now; keeps the autostart choice
goregraph watch autostart off .         # remove future login startup
```

Recognized workspace roots are watched in workspace mode automatically; use
`--workspace` for a flat or otherwise unrecognized workspace. `watch status`
shows the output being updated and warns if an older project-mode watcher is
pointed at a recognized workspace. Stop that watcher, then start it again with
`--workspace` to switch modes. Installation never starts the watcher or enables
autostart. The same commands work on Windows,
macOS, and Linux; login autostart is opt-in and user-specific. The watcher checks
selected file contents every few seconds, coalesces saves, and runs the existing
project or workspace update for agent index and dashboard. Static analysis runs
no tests or application code. Separately approved [SCIP indexers](docs/scip.md)
can run project scripts, change files and download dependencies.
An already open static dashboard may need a browser reload.
See the [watcher design and platform behavior](docs/file-watcher-proposal.md).

Watcher status reports the last successful file check separately from the last
successful index update, and shows when an update is in progress. Unchanged files
advance the file-check timestamp without claiming a new index update. Readers
can use the previous committed index while replacement outputs are prepared;
the final cross-project publication remains protected against mixed generations.
During an update, status also reports the observed build phase, current project
and file, phase counts, prepared-project counts, and last observed progress.
Process heartbeats do not advance this progress timestamp. Completed or failed
attempts stop being shown as active work.

Status also reports elapsed time for the current phase and the duration and
slowest observed phases of the last update attempt, including failed attempts.
Workspace preparation writes project and reconciliation overlays directly into
private transaction snapshots, avoiding repeated copies and flushes. Final
artifact validation, durable synchronization, input guards and cross-project
rollback still run before the new outputs become available.

Go call chains use parsed imports, package identity, receiver types and argument
counts, including typed struct fields and declared interface methods. Interface
bindings identify the declaration without guessing a runtime implementation.
Same-named functions in unrelated packages are not substituted for an
unresolved target. Dynamic receivers and ambiguous bindings remain unresolved;
the analyzer does not invoke a compiler or execute application code.

Each `task_context` call should pass the active project or workspace root
explicitly. This avoids depending on the working directory from which an MCP
client launches the local process.

### Codex — recommended

Codex is the recommended MCP client for GoreGraph. The Codex desktop app, CLI,
and IDE extension share the same local MCP configuration. Register GoreGraph
once:

```bash
codex mcp add goregraph -- goregraph mcp
codex mcp list
```

Restart Codex after adding the server. In the desktop app or Codex terminal,
enter `/mcp` and verify that `goregraph` is connected and exposes
`task_context`. Codex then starts and stops `goregraph mcp` automatically for
its sessions; do not run a second MCP process manually.

Alternatively, add the server to `~/.codex/config.toml`:

```toml
[mcp_servers.goregraph]
enabled = true
command = "goregraph"
args = ["mcp"]
```

The desktop app also supports **Settings → MCP servers → Add server**. Select
**STDIO**, use `goregraph` as the command, add `mcp` as the argument, save, and
restart Codex. See the
[official Codex MCP documentation](https://developers.openai.com/codex/mcp/)
for current client-specific configuration options.

### Claude Code

Register GoreGraph once at user scope so it is available in every local Claude
Code project:

```bash
claude mcp add --transport stdio --scope user goregraph -- goregraph mcp
claude mcp list
```

Inside Claude Code, `/mcp` shows the connection and the `task_context` tool.
Claude Code starts the local process when needed. A team can instead commit a
project-scoped `.mcp.json`; see the
[official Claude Code MCP documentation](https://code.claude.com/docs/en/mcp).

Claude Code reads `CLAUDE.md`, not `AGENTS.md`. To keep one shared instruction
source, add this project-root `CLAUDE.md`:

```markdown
@AGENTS.md
```

Claude Code expands that import at session start. Additional Claude-specific
instructions may follow it.

### GitHub Copilot CLI

Register the local stdio server once in the user configuration:

```bash
copilot mcp add goregraph -- goregraph mcp
copilot mcp list
```

Copilot CLI then starts the server automatically and can use `task_context` when
it is relevant or explicitly requested. The configuration is stored in
`~/.copilot/mcp-config.json`. See the
[official Copilot CLI MCP documentation](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers).

### GitHub Copilot in VS Code

For repository-local configuration, create `.vscode/mcp.json`:

```json
{
  "servers": {
    "goregraph": {
      "command": "goregraph",
      "args": ["mcp"]
    }
  }
}
```

Save the file, select **Start** above the server definition, and approve the
workspace trust prompt. In Copilot Chat, select **Agent** mode and use the tools
button to verify that `goregraph` exposes `task_context`. VS Code retains the
configuration and starts the local server for later sessions. See the
[official GitHub Copilot MCP guide](https://docs.github.com/en/copilot/how-tos/provide-context/use-mcp-in-your-ide/extend-copilot-chat-with-mcp).

### Focused source follow-up

Normal adaptive MCP context prioritizes the selected local call chain, including
helpers in the same file, before related supporting evidence. Existing token,
file, and source-coverage limits still apply; missing evidence remains explicit.
The strict context and audit workflows retain their bounded contracts.

`goregraph read` returns optional `next_request` navigation when matching source
or deferred files remain. Pass that object as the next read request for the same
root only when those remaining results are relevant and authorized. It preserves
independent search cursors and cumulative receipts, avoiding repeated source
delivery. `files[].citations` gives exact newly delivered `path:line` or
`path:start-end` references; disjoint ranges remain separate. These fields do not
grant additional read permissions or prove that an investigation is complete.

### Persistent GoreGraph-first instructions

Put the following block in the project-root `AGENTS.md`. For a personal Codex
default across every repository, the same block can be placed in
`~/.codex/AGENTS.md` instead.

```markdown
## GoreGraph-first source workflow

- Agents must only use read-only GoreGraph commands. Never initiate scans, builds, updates, workspace refreshes, or watcher/autostart changes. Report required actions to the user instead.
- For every coding task that requires repository knowledge, the first investigative action must be exactly one GoreGraph MCP `task_context` call.
- Before receiving and evaluating that Context Pack, do not read optional `SKILL.md` files, search or read project source, or start another analysis workflow. This also applies to debugging, code-review, and planning skills.
- Required loading of governing instructions and minimal discovery of the workspace root or GoreGraph tool may precede the call; this does not permit skill or source investigation.
- After evaluating the Context Pack, use optional skills only when needed for the remaining task. Skills must not override GoreGraph source-coverage, read-scope, or retry restrictions.
- For normal calls pass only `root` and `query`; omit `budget_tokens` and `max_files`. Use the active project or workspace root and the caller's technical problem and requested evidence scope, without inferred component responsibilities, tool policy, or output-format instructions.
- Treat returned `source_sections` as source already read. Never re-read or reconstruct delivered ranges; preserve exact range and receipt bookkeeping.
- Follow the returned protocol. With `protocol_version: adaptive-v2`, resolve material gaps using exact `verification_requests` first. If task-relevant evidence is still missing or `fallback_required` is true, stop context retrieval and use focused source discovery and bounded reads within the caller-authorized workspace. Start from supplied projects and identities; metadata is navigation, not proof of unread source. Do not bypass filesystem permissions, reader scope, redaction, or other safety restrictions.
- In adaptive source investigation, batch independent filename discovery and permitted `goregraph read` requests, carry forward read receipts, and read only still-missing evidence. Complete the requested production, configuration, and test inventories and verify behavior before claiming coverage. Do not declare a task complete merely because the initial pack is exhausted.
- For `strict-v1` (no `protocol_version`) or explicit audit mode, keep the bounded contract: complete coverage permits no additional indexed source reads; partial or missing coverage permits only exact project/path/ranges in `source_omissions`. Mark other details unknown. Audit mode never grants ordinary source fallback.
- Retry context only when `retry_allowed` is true, using exactly one supplied `retry_anchor` and the returned `context_id` as `previous_context_id`. Never repeat or expand the original query to force coverage.
- Low confidence or an unreliable production entrypoint means stop context retrieval; ordinary source fallback remains limited to the caller's task and permissions. Multiple roots are valid only for explicitly requested audit mode.
- If the agent index is missing or stale, use `goregraph doctor <root>` and `goregraph watch status <root>` to diagnose it. Do not run build or update commands; report the problem so the user can start or repair the watcher. Partial evidence alone is not a reason to rescan.
- After edits to indexed source, tests, or relevant configuration, do not run build or update commands. The user-enabled watcher refreshes the agent index and dashboard. Check `goregraph watch status <root>` when freshness matters, and report a stopped watcher, an error, or stale output instead of updating it yourself.
- Do not use specialist GoreGraph queries or expert MCP tools during the normal workflow.
```

Instruction files guide model behavior; they are not a hard technical gate.
GoreGraph does not intercept ordinary file reads performed by an AI client.
Keep the instruction concise and verify that the client loaded it. Check the
first investigative action in normal sessions with the usual skills and settings
enabled: it must be `task_context`, before any optional skill or source read.
Explicitly name `task_context` in a prompt when diagnosing a new client setup.

Client instruction-file support differs:

- **Codex:** project `AGENTS.md`, or `~/.codex/AGENTS.md` for a personal global
  default.
- **Claude Code:** project `CLAUDE.md`; import the shared file with
  `@AGENTS.md`. Personal global instructions belong in
  `~/.claude/CLAUDE.md`.
- **GitHub Copilot:** current VS Code and Copilot CLI versions support
  `AGENTS.md`. For the broadest compatibility across Copilot surfaces, put the
  same GoreGraph block in `.github/copilot-instructions.md` as well. Avoid
  conflicting copies.

Open the indexed project as the active workspace and test with a request such
as:

```text
Use GoreGraph task_context first to identify the current implementation path,
affected files, and relevant tests for this task.
```

### Other MCP clients and cloud agents

For another local MCP-capable client, register a stdio server whose command is
`goregraph` and whose argument list is `["mcp"]`, then add equivalent persistent
instructions using that client's supported instruction mechanism.

The setup above is local. A cloud coding agent cannot reach the GoreGraph
process or index on a developer workstation. To use GoreGraph in a cloud agent,
the cloud environment must install the binary, obtain the source, build or
restore a current agent index, and start `goregraph mcp` there. Do not point a
cloud agent at a workstation-local stdio configuration.

If a client cannot connect to the server, verify the executable and registration:

```bash
goregraph version
codex mcp list       # Codex
claude mcp list      # Claude Code
copilot mcp list     # GitHub Copilot CLI
```

After installing GoreGraph or changing `PATH`, close and restart the affected
terminals, IDEs, and AI clients before testing the connection.

## Exclusions

GoreGraph skips common generated, dependency, build, VCS, editor, and local output paths by default:

```text
.git/
node_modules/
vendor/
target/
build/
dist/
coverage/
.idea/
.vscode/
.gitignore
goregraph-out/
.goregraph-workspace/
```

It also skips:

- binary files
- files over the configured size limit
- symlinks by default

## Generated Output .gitignore

GoreGraph reads the project `.gitignore` and uses it as additional scan exclusions.

By default, `goregraph scan` also ensures the project `.gitignore` contains:

```gitignore
# GoreGraph local scan output
goregraph-out/
```

This prevents local scan output from being committed.

When workspace discovery is active and a workspace root is detected, GoreGraph also ensures the workspace root `.gitignore` contains:

```gitignore
# GoreGraph local workspace output
.goregraph-workspace/
```

This prevents central workspace overlays from being committed when the workspace root itself is a Git repository.

To opt out:

```bash
goregraph scan . --no-update-gitignore
```

GoreGraph only modifies `.gitignore` files in the scanned project and detected workspace root. It does not modify global Git config.

## Configuration

GoreGraph works without config. Projects can optionally add:

```text
goregraph.yml
```

Supported keys:

```yaml
version: 1
output: goregraph-out
include:
  - src/**
  - tests/**
exclude:
  - generated/**
max_file_size_kb: 512
follow_symlinks: false
use_gitignore: true
update_gitignore: true
```

Config values are merged with built-in safety defaults. Configured `exclude` patterns are added to the default exclusions; they do not remove safety exclusions such as `.git/` or `node_modules/`.

`include` limits the scan to matching root-relative paths. If `include` is omitted, GoreGraph scans the whole project except exclusions and safety skips.

The configured `output` directory is used by `scan`, `report`, `query`, and `explain`.

Unsupported nested config sections are intentionally rejected for now so configuration mistakes do not silently change scan behavior.

`module_purposes` is optional descriptive metadata for source navigation. Valid
entries are kept; malformed, unsafe, duplicate, or excess entries are ignored
with a warning containing the config path and line number. Scan/build/update
commands continue, and operational settings such as `include`, `exclude`, and
`output` are still validated normally. Unknown keys remain errors, including
unknown list headings: check the spelling or use a version that supports the
configuration. This behavior requires the updated development version; it cannot
change how an older installed binary parses the same file.

## Explain Context

```text
goregraph explain . src/main.go
```

`explain` prints:

- file metadata
- symbols in the file
- outbound relations
- inbound relations
- likely tests

## Compact task context

Use the direct command for normal agent work:

```bash
goregraph context <path> --query "<current coding task>" --budget-tokens 4000 --max-files 12
```

The result contains bounded entrypoints, relationships, tests, risks, source
files, evidence IDs, confidence, freshness, and explicit uncertainty.
The public `query` is the normalized request text verbatim when it is at most
256 runes and its JSON encoding is at most 256 bytes; otherwise it is a compact
primary-task summary. The complete request remains internal to that request
lifecycle for selection and is neither emitted nor included in the Context ID
hash.

<!-- goregraph:generated agent-instruction-reference start -->
```text
Call goregraph context . --query "<focused query>" exactly once before reading indexed source; put the caller's problem statement and requested evidence scope in the query.
Preserve the caller's domain language, identifiers, and requested evidence; exclude workspace setup, tool policy, safety constraints, and output-format instructions. Do not translate or add inferred repository or component responsibilities.
If the context command fails, do not read context-index.json or any generated index; only a missing or stale output error permits goregraph doctor ., otherwise stop using GoreGraph and follow the caller's fallback policy.
Treat source_sections as current source already read; never re-read, grep, or widen an included range.
If source_coverage is complete, run no source-reading commands on indexed project files. Answer only from source_sections and mark details absent from them as unknown.
If source_coverage is partial or none, inspect only exact project/path and start_line/end_line ranges listed in source_omissions; make the file reader itself range-bounded, for example with sed -n, and never pipe a whole-file reader such as nl through a downstream range filter. Do not inspect outside those ranges or other files. Report pathless or unbounded omissions as uncertainty.
Never inventory repositories or read or grep outside included source_section ranges to reconstruct their files.
A missing future call, route, or symbol required by the requested fix is evidence of the current gap, not a source-fallback trigger; assess entrypoint reliability from the existing production path.
For change plans, include separate exact existing production-file and test-file inventories from files, source_sections, production_plan_files, plan_files, or bounded omission reads; name every supplied production_plan_files identity in the production-file inventory with its role because naming metadata is not reading source; name every supplied plan_files identity in the test-file inventory with its use because naming metadata is not reading source, provider_test entries may be test targets, and mock_pattern or retry_pattern entries are reference patterns, not change targets. Never read production_plan_files or plan_files unless source_omissions lists the same exact path with a bounded range; do not invent future filenames, and keep future route, authentication, status, lookup implementation, dependent persistence and cascade behavior, and cross-service transaction ordering as unknown design decisions unless rendered source proves them.
When authentication or configuration is requested, report supplied server authorization policy, client authentication construction and configuration fields, and exact paths of supplied production and test-profile resources together in one coherent answer section; name every supplied configuration_resources identity with its project, profile, and key groups, and distinguish current evidence, required additions, and unknown deployment values.
If fallback_required is true, confidence is low, or there is not exactly one reliable production entrypoint, stop using GoreGraph.
Retry only when retry_allowed is true: call once with exactly one retry_anchor and --previous-context-id <context_id>; never repeat or expand the original task.
Do not use specialist GoreGraph queries or expert MCP tools.
```
<!-- goregraph:generated agent-instruction-reference end -->

For an endpoint task, the compact projection keeps at most one selected endpoint
and eight consumer call sites with an explicit omitted count. It preserves the
4000-token default budget and does not include the full `index/api-catalog.json`,
dashboard payload, or `.goregraph-dashboard.json`.

Legacy `query task-context`, workspace-delta, diagnostics, service-context, and
other specialist queries remain available for manual compatibility. They are not
part of the normal AI workflow. Workspace-root Context Packs remain neutral and
derive requested scope only from the actual invocation.

## Agent workflow skills and plugins

For Codex and Claude Code, follow the [plugin installation guide](docs/agent-plugins.md).
If your client already has a working GoreGraph MCP connection, keep it and
skip the plugin. Either option can use current approved SCIP references.

Normal GoreGraph use remains compatible with Brainstorming, TDD, debugging,
and review skills. The generated Agent Guide should remain the authority for
source acquisition; complementary workflow skills should run after the guide
and Context Pack have established the source boundary.

Always-on bootstrap or broad debugging skills that require their own reads
before project instructions can preempt that workflow. Their precedence is
controlled by the agent host, not by GoreGraph. For controlled benchmarks,
`external_skill_read_calls` is plugin-agnostic transcript evidence: it counts
read or search targets outside the benchmark workspace that resolve to a skill
bundle. Both controlled variants require zero external skill reads across the
complete transcript. `--ignore-user-config` is not a skill-isolation guarantee.
The harness records plugin state but never mutates it. Do not add skill-control
instructions to the task prompt.

## Agent context benchmark and release gate

The 1.3.0 Context integration uses a matched-prompt three-by-three benchmark:
three independent baseline and assisted Codex runs alternate against the same
immutable workspace, neutral base prompt, model, reasoning setting, sandbox,
approval mode, and other execution arguments. Every raw transcript is retained
outside the repository.

Both raw and effective counters are retained. `effective_tokens` is
`input_tokens - cached_input_tokens + output_tokens`, or uncached input plus
output; `total_tokens` is `input_tokens + output_tokens`. Reasoning output is
recorded separately but is already part of output, so reasoning output is not
double-counted. The 80% matched threshold uses effective tokens, and the
116,560 absolute cap uses effective tokens. Release also requires tool calls at
most 70% of baseline, source reads at most 50% of a nonzero baseline, and no
repeated full assisted Context Pack. A manually completed, externally retained
and signed 12-point evidence rubric must score assisted quality at least as high
as baseline quality. Context Pack `estimated_tokens` remains unrelated to
end-to-end usage.

<!-- goregraph:generated release-evidence-status start -->
The last controlled three-by-three release benchmark passed for candidate 0edc6d8. Effective-token medians were 142796 baseline and 20105 assisted, an 85.92% reduction; mean effective tokens were 138549 baseline and 23000 assisted, an 83.40% reduction. Tool-call medians were 28 and 3, and source-read medians were 19 and 2. All six runs had zero external skill reads. The signed 12-point review scored baseline quality at a median of 11 and assisted quality at 12, with every assisted run scoring 12/12. That result qualifies the runtime candidate 0edc6d8 and the final release descendant, whose later changes are confined to documentation, tests, and documentation-sync tooling. This evidence covers one frozen historical three-repository Java case and is not a general token-savings guarantee.
<!-- goregraph:generated release-evidence-status end -->

The previous failed controlled result remains retained and is not rescored.
The passing matrix above qualifies runtime candidate `0edc6d8` and the final
release descendant, whose later changes are confined to documentation, tests,
and documentation-sync tooling. A different runtime candidate requires a fresh
matched matrix before publication, which remains a separate explicit release
action.

Independently of that external efficiency gate, repository tests now exercise
source-derived transfer on a synthetic three-service Java workspace with
unrelated order, client-library, and inventory names. The test requires one
public entrypoint, a unique resolved secondary contract/provider path, exact
value-free Spring configuration evidence, persistence, side effects, tests,
retained uncertainty for the intentionally missing call, deterministic output,
and no private benchmark vocabulary. The committed G2–G6 matrix remains a
separate regression gate. These checks guard transfer beyond the historical
benchmark case; they are not token-savings measurements.

The benchmark consumes Codex JSONL logs and distinguishes compact
`duplicate_of` Context Packs from a repeated full payload: compact duplicates
are retained as diagnostic evidence, while a repeated full `context_id` fails
the release gate.

The exact one-line baseline instruction, thirteen-line assisted instruction,
execution protocol, rubric, and dashboard-only decision when a gate fails are
defined in [`docs/BENCHMARKING.md`](docs/BENCHMARKING.md). A failed gate blocks
the 1.3.0 release.

### Local 1.4.1 development follow-up

The [reader auto-paging follow-up from September 11, 2026](docs/AGENT-READER-AUTOPAGE-2026-09-11.md)
retains the historical measurements and limitations of a local 1.4.1 experiment.
Its saved baseline was not rerun alongside the candidate. It is separate from
both the controlled release comparison above and the September 23 MCP pairs;
none of these results establishes the performance of the current checkout.

Effective tokens mean input tokens minus cached input tokens plus output tokens.
They are not total tokens or a monetary cost measure; cached tokens are not
universally free. Generated `goregraph-out/` indexes and Context Pack
`estimated_tokens` describe analysis artifacts or response budgets, not measured
end-to-end token savings.

## Security Model

GoreGraph is local and explicit.

GoreGraph does not:

- call AI providers
- access the network during scans, Git-update previews, or other read-only commands
- install Git hooks
- modify agent instruction files
- modify editor settings
- start a watcher during installation
- follow symlinks by default

GoreGraph does:

- run a background watcher when enabled by the user
- allow separately approved SCIP indexers to run project builds, write
  files and download dependencies for the authorized project
- read files under the selected scan root
- write to `goregraph-out/`
- write workspace registry/overlay files under a detected workspace root and already indexed sibling output directories
- fetch `origin` and safely switch or fast-forward eligible repositories only
  when a Git update command with `--execute` is explicitly requested
- optionally update project and workspace root `.gitignore` files for generated GoreGraph output

API security and authentication results are static source evidence. Endpoint
security and consumer call authentication remain separate, `unknown` is shown
as `No auth evidence detected` rather than `public`, and GoreGraph does not
claim to validate runtime enforcement or production authorization.

## License

Apache-2.0. See `LICENSE`.
