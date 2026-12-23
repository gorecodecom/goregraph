# GoreGraph Release Checklist

## 1.4.5 — Unreleased

Add project-scoped review context with source candidates and gaps per topic, including indexed Go route registrations and locally named handlers. Focused context excludes unrelated projects while retaining explicit project references and resolved links. Dashboard builds print the output path and next step. Service Code distinguishes filtered results from missing evidence and limited analysis. The first-look example demonstrates navigation from a function to its callers. Schema remains 3.

## 1.4.4 — GitHub Release

Version 1.4.4 retains Schema 3 and adds language/asset analysis, scoped context improvements, supervised process updates and Windows console fixes. See [release notes](RELEASE-1.4.4.md) for features, migration and limitations. Winget 1.4.4 requires its own manifest review; 1.4.3 was published through Winget on October 2, 2026.

## 1.4.3 — GitHub Release

Version 1.4.3 is the previous GitHub release. Its Winget manifest was merged and published on October 2, 2026.

Explicit tooling inventories now use `task_context` with `mode: "audit"` or `goregraph context <path> --mode audit`. Both context protocols return bounded current sources for Storybook configuration, stories and their literal file references, package scripts, runner configuration, local CI includes, visual-test preparation and documentation. Audits allow multiple source roots, retain the full query for retrieval and report scoped coverage, static links and unknowns. Ordinary production-entrypoint requests retain their existing contract.

The mandatory synthetic acceptance test delivers all seven Storybook evidence groups. A second multi-project test covers Playwright deployment triggers, INT/TEST, frontend `release` versus Playwright `master`, explicit service-to-app mappings and non-blocking failure policy. Source configuration never establishes successful execution or approved visual baselines. See [tooling audits](TOOLING-AUDITS.md) for limits, examples and index refresh requirements.

The Service Code area now includes a **Tests & Tooling** subview alongside the existing classes and usages. It shows a project-scoped, filterable inventory, static source links, literal A11y/CI declarations and explicit evidence limits. Missing older exports are distinguished from an empty inventory. The four primary dashboard areas and the agent-context workflow remain unchanged. Rebuild the dashboard projection with this version to populate the new view.

Normal watcher shutdown no longer appears as an update error. Version 1.4.4
adds the Windows Script Host launcher and console-free supervised workers.

## 1.4.2 — Workspace Explorer

Version 1.4.2 makes the redesigned Workspace Explorer the default offline dashboard.

The offline Workspace Explorer now opens with four areas: Architecture, Interfaces, Service Code and Data Quality. Service selection is shared across areas. Architecture shows a directed domain matrix and service focus with side-by-side evidence. Interfaces combine offered APIs and consumer traces. Service Code shows canonical symbols with grouped incoming and outgoing usages, source lines and separate API-reachability evidence. Data Quality combines coverage and diagnostic drilldowns. Existing Feature Flow, Data Flow and layout editing remain available under the extended analysis tools.

Only dashboard presentation changes: source indexing, reconciliation, agent/MCP contracts, Schema 3 and original grouping assignments remain unchanged. Usage evidence continues to load from the existing offline assets; retain workspace-map-assets next to workspace-map.html.

## Current Release Status

<!-- goregraph:generated current-contract start -->
Source version: GoreGraph 1.4.5 with output Schema 3.
<!-- goregraph:generated current-contract end -->

`v1.4.4` is the current GoreGraph release. Its tag publishes GitHub archives and updates Homebrew and Scoop when configured. This release also submits Winget 1.4.4 for separate Microsoft approval.

Release scope: reliable scoped file selection, indexed script extraction,
cooperative cancellation and progress, build/input identities, last-good-output
recovery, independent integrity/freshness/coverage labels, investigation
navigation, and an opt-in adaptive agent protocol. No new end-to-end token-saving
general performance claim is made from the single frozen-workspace result; the
historical strict benchmark remains the baseline. The offline [effectiveness
harness](AGENT-EFFECTIVENESS.md) prepares independent evaluation.

The 1.4.1 release adds adaptive evidence retrieval, bounded source
reads and pagination, answer citation validation, and the reliability changes
listed above while preserving output Schema 3.

The 1.4.0 minor release added `goregraph workspace update`, a content-aware
workspace maintenance command. It detects added, modified, and deleted project
files independently of Git, rebuilds only changed or incomplete projects, and
then reconciles the selected workspace projections once. Schema 3 and generated
output formats remain unchanged.

The 1.3.0 release moved generated output to Schema 3 and added
preview-first safe Git updates, target-aware agent/dashboard builds, a bounded
Context Pack workflow, and the exact cross-project Code Explorer from Issue
#25:

- Schema 3 output roots with `manifest.json` plus `index/`, `agent/`, and
  `dashboard/` ownership boundaries for projects and workspaces;
- project targets `goregraph build agent|dashboard|all .` and target-aware
  `goregraph update . --target agent|dashboard|all`;
- workspace targets `goregraph workspace build agent|dashboard|all .` and
  target-aware `goregraph workspace refresh . --target agent|dashboard|all`;
- compatibility aliases `goregraph scan .` for `build all` and
  `goregraph workspace scan-all .` for `workspace build all`;
- one shared project source extraction per build, with `all` writing both
  projections without rescanning, and one workspace reconciliation after each
  project has been scanned once;
- marker-free single-project builds; workspace-wide commands use an
  auto-detectable grouped layout, explicit `--workspace <root>`, or a persistent
  `.goregraph-workspace.yml` marker;
- no implicit YAML marker creation: `.goregraph-workspace/` remains removable
  generated output rather than a persistent workspace marker;
- compact generated AI input in `goregraph-out/agent/` and
  `.goregraph-workspace/agent/`, separate from the shared machine `index/` and
  human `dashboard/` projections;
- compact `agent/context-index.json` endpoint projection with at most one
  selected endpoint and eight consumers plus an explicit omitted count; the
  4,000-token default and existing fallback behavior remain unchanged;
- `goregraph context` with defaults of 4,000 estimated tokens and 12 files,
  source-backed sections, authoritative coverage, and bounded omission detail;
- standard MCP with exactly `task_context`; explicit
  `goregraph mcp --expert-tools` retains legacy diagnostics and exploration for
  manual use only;
- preview-first project Git updates through `goregraph git update [path]`;
- preview-first updates for each unique workspace repository through `goregraph workspace git update [path]`;
- strictly local previews that use cached `origin` references and perform no network access;
- explicit `--execute` updates that fetch, repeat safety checks, and only switch or fast-forward eligible clean repositories;
- dynamic metadata-derived Architecture domain lanes with stable service-card positions;
- simultaneous incoming/outgoing selected-service focus with unrelated context dimmed;
- deterministic background relationship trunks and direct card-port fan-out;
- a persistent relationship summary with domain, direction, risk, and reset controls;
- keyboard-accessible static-call badges whose details remain separate from runtime traffic claims;
- `goregraph workspace dashboard edit .` for an authenticated loopback editor,
  while dashboard `path` and `open` remain static and read-only;
- generic production package/module grouping with group rename/reorder and
  service drag-and-drop or keyboard movement persisted in the user-owned
  `.goregraph-dashboard.json`; rebuilds keep valid overrides, auto-place new
  services, and report stale removed-service overrides through Doctor;
- API Catalog before Endpoints, backed by project and workspace
  `index/api-catalog.json`, with complete provider inventory separated from
  relationship traces;
- separate Endpoint security and consumer call authentication evidence;
  missing evidence is `unknown` / `No auth evidence detected`, never inferred as
  `public`, and runtime enforcement remains out of scope;
- canonical Java / Spring and JavaScript / TypeScript / Node.js / React
  declarations in `.goregraph-workspace/index/symbol-index.json`;
- exact direct, ambiguous, unresolved, and HTTP-reachable symbol usages in
  `.goregraph-workspace/index/symbol-usages.json`;
- selected-service **Explore classes & symbols** navigation with separate
  **Direct references** and **Reached through API** evidence;
- legacy/manual Query operations `symbol-inventory`, `symbol-resolve`,
  `symbol-usages`, `symbol-api-consumers`, and `symbol-explain`, with matching
  tools in explicit expert MCP mode;
- canonical symbol and usage IDs, project-namespaced evidence, ordered API path
  steps, pagination, coverage warnings, and Doctor validation/remediation;
- full exact-symbol and direct-usage depth for Java and JavaScript/TypeScript,
  Java/Spring HTTP provider reachability, and JavaScript/TypeScript/Node.js/React
  HTTP consumer plus provider reachability;
- a project Markdown dashboard under `goregraph-out/dashboard/` and the
  interactive eight-view workspace dashboard under
  `.goregraph-workspace/dashboard/`;
- a matched-prompt Context benchmark with three independent baseline and three
  independent assisted runs in alternating order, identical neutral prompt,
  workspace snapshot, model, reasoning, sandbox, approval, and execution
  arguments, plus retained raw transcripts;
- an assisted effective-token median no greater than 80% of the matched
  baseline median and no greater than the 116,560 effective-token absolute cap;
- an assisted tool-call median no greater than 70% of the matched baseline,
  an assisted source-read median no greater than 50%, no repeated full Context
  Pack, and no read of source already supplied by a complete Context Pack in an
  assisted transcript;
- a manually completed and signed external 12-point evidence rubric whose
  assisted quality score is greater than or equal to the baseline score.
- source-derived cross-service selection with no private production vocabulary,
  guarded by an independent synthetic three-service acceptance workspace and
  the committed G2–G6 regression matrix;
- Java/Spring outbound contract extraction for declarative clients and bound
  `RestClient`, `WebClient`, and `RestTemplate` receivers, including exact
  value-free Spring configuration key-group links where source proves them.

### 1.3.0 agent-context release gate

The exact matched-prompt protocol and treatment instructions are defined in
[`BENCHMARKING.md`](BENCHMARKING.md). The baseline may append only the specified
one-line prohibition; the assisted variant may append only the specified
thirteen-line bounded Context instruction. All other prompt and execution inputs
must be identical, including plugin and skill availability. Never control
skills through a treatment prompt. `--ignore-user-config` is not a
skill-isolation guarantee. The harness records plugin state but never mutates
it. Because that flag also ignores stored per-skill switches, the harness may
receive at most one explicit `skills.config=[...]` override through
`CODEX_BENCHMARK_ARGS`; it must be identical for both variants and is retained
in the effective argument vector. Retain every raw JSONL transcript, separate
stderr log, analyzer result,
`summary.tsv`, and the signed manual rubric outside the repository. The harness
supplies `--json`; callers must not supply it through
`CODEX_BENCHMARK_ARGS`.

<!-- goregraph:generated agent-instruction start -->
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
<!-- goregraph:generated agent-instruction end -->

The source sections replace reads of included ranges, and `source_coverage` is authoritative:
with complete coverage, run no source-reading commands on indexed project files;
answer only from `source_sections` and mark absent details as unknown. With partial
or none coverage, inspect only exact project/path and `start_line`/`end_line`
ranges in `source_omissions`; do not inspect outside those ranges or other
files, and report pathless or unbounded omissions as uncertainty.
`source_unrepresented` counts visible required concerns without selected source,
while `files` remain metadata rather than automatic fallback scope.

Schema 3 release candidates may include metadata-only
`production_plan_files` groups containing one existing provider-contract path
and up to two primary-persistence paths, plus grouped
`configuration_resources` with at most six nested path/profile identities.
Neither field authorizes source reads or changes the 4,000-token, 12-file,
12-source-section, or three-omission limits. Release qualification must confirm
that assisted answers name every supplied production identity with its role and
do not infer dependent cascade, future route, or transaction-ordering behavior.

Both raw and effective counters are retained. `effective_tokens` is
`input_tokens - cached_input_tokens + output_tokens`, or uncached input plus
output; `total_tokens` is `input_tokens + output_tokens`. Reasoning output is
recorded separately but is already part of output, so reasoning output is not
double-counted. The 80% matched threshold uses effective tokens, and the
116,560 absolute cap uses effective tokens. Context Pack `estimated_tokens`
remains unrelated to end-to-end usage. Assisted runs may use at most two Context
Pack calls and may not fall back to specialist GoreGraph queries.

`external_skill_read_calls` is plugin-agnostic transcript evidence: it counts
read or search targets outside the benchmark workspace that resolve to a skill
bundle. Both controlled variants require zero external skill reads across the
complete transcript. Normal GoreGraph use remains compatible with
Brainstorming, TDD, debugging, and review skills.

The benchmark also requires structural navigation savings: assisted median tool
calls at or below 70% of baseline, assisted median source reads at or below 50%
of baseline, a nonzero baseline source-read median, and no repeated full
Context Pack in assisted transcripts. It also requires zero
`included_source_rereads` across assisted transcripts. This metric counts a
terminal tool item once when it reads or searches source supplied by an earlier
Context Pack. Complete packs protect every included path; partial packs protect
their included line ranges, so non-overlapping range reads remain allowed. The
analyzer distinguishes a compact `duplicate_of` response, which is retained as
diagnostic evidence, from a repeated full payload reusing a prior full
`context_id`; only the latter fails that gate.

The monotonic Golden-versus-candidate runner additionally distinguishes total
`source_read_calls`, exact `bounded_omission_read_calls`, and
`unauthorized_source_read_calls`. Its candidate gate compares unauthorized
reads and caps bounded reads by the case contract. That diagnostic
classification does not weaken this release gate, which continues comparing
the total source-read median.

The historical 1.3.0 benchmark used explicit offline analysis without a watcher. Current versions additionally provide an optional user-enabled watcher.

If a token or structural threshold fails, assisted quality is below baseline,
the run protocol is violated, or the required external evidence is missing, do
not release 1.3.0. Keep the dashboard, remove the standard MCP integration from
release documentation, and decide explicitly whether to ship dashboard-only or
continue Context-ranking work in a later version.

<!-- goregraph:generated release-evidence-status start -->
The last controlled three-by-three release benchmark passed for candidate 0edc6d8. Effective-token medians were 142796 baseline and 20105 assisted, an 85.92% reduction; mean effective tokens were 138549 baseline and 23000 assisted, an 83.40% reduction. Tool-call medians were 28 and 3, and source-read medians were 19 and 2. All six runs had zero external skill reads. The signed 12-point review scored baseline quality at a median of 11 and assisted quality at 12, with every assisted run scoring 12/12. That result qualifies the runtime candidate 0edc6d8 and the final release descendant, whose later changes are confined to documentation, tests, and documentation-sync tooling. This evidence covers one frozen historical three-repository Java case and is not a general token-savings guarantee.
<!-- goregraph:generated release-evidence-status end -->

The previous failed controlled result remains retained and is not rescored.
The passing prospectively calibrated matrix above supersedes it and qualifies
runtime candidate `0edc6d8` plus the final release descendant, whose later
changes are confined to documentation, tests, and documentation-sync tooling. A
different runtime candidate requires a fresh matched matrix before entering the
1.3.0 release flow.

`v1.4.4`, prepared on 2026-10-12, publishes checksummed macOS, Linux and Windows archives. Homebrew and Scoop are configured; Winget publication follows Microsoft approval of the 1.4.4 manifest. Prior releases: v1.4.3 (2026-09-29), v1.4.2 (2026-09-21), and v1.4.1 (2026-09-11).
`v1.4.0` was prepared on 2026-08-27.

## Completed v1.2.0 Milestone

`v1.2.0` was the completed local minor milestone for workspace understanding. It preserved Schema 2 while adding canonical feature flows, prioritized workspace coverage, evidence-backed test and verification guidance, bounded impact summaries, and a six-view offline dashboard.

`v1.2.0` acceptance included:

- canonical route-to-component-to-API-to-backend-to-persistence feature flows;
- Architecture, Endpoints, Feature Flow, Data Flow, Diagnostics, and Coverage views;
- prioritized next scans that distinguish workspace coverage from analyzer support;
- linked tests and safe, evidence-backed verification commands;
- `goregraph query <path> impact-summary` and MCP `impact_summary` parity;
- additive Schema 2 compatibility for all new records and fields;
- focused tests, full tests, vet, JavaScript syntax, and visual browser acceptance;
- a clean installed-binary scan of the acceptance workspace.

## Required Secrets

GitHub repository secrets:

- `HOMEBREW_TAP_TOKEN`: token with write access to `gorecodecom/homebrew-tap`.
- `SCOOP_BUCKET_TOKEN`: token with write access to `gorecodecom/scoop-bucket`.
- `WINGET_TOKEN`: token for pushing Winget manifests to the configured
  `gorecodecom/winget-pkgs` fork and opening the upstream manifest PR, used only
  when repository variable `PUBLISH_WINGET` is set to `true`.

`GITHUB_TOKEN` is provided by GitHub Actions for publishing the GoreGraph release.

## Public Release Status

`v0.1.0` through `v0.9.8` established packaging, the Architecture-first dashboard, evidence, diagnostics, Query/MCP, directed traces, Data Flow, full Java/Spring, JS/TS/Node/React, Go, PHP, Rust, and Python adapters, honest Shell integration, and generic workspace discovery. `v1.0.0-rc.1` froze and passed the Schema 2 plus CLI/Query/MCP contracts. `v1.0.0` was the first stable public release and changed no frozen contract from the release candidate.

Milestone history includes `v0.9.4` for directed traces and Data Flow.

`v0.9.2` acceptance requires `evidence.json`, `capabilities.json`, `coverage.json`, and `coverage.md`; additive `evidence_ids` on supported public facts; valid Doctor integrity checks; and a clean installed-binary workspace rescan. It does not claim full language parity, directed trace branching, or the Schema 2 public freeze.

Completed release checks:

- `HOMEBREW_TAP_TOKEN` exists and can publish to `gorecodecom/homebrew-tap`.
- `gorecodecom/goregraph` is public.
- `gorecodecom/homebrew-tap` is public.
- GitHub release workflow completed successfully.
- Release artifacts and `checksums.txt` are present.
- Homebrew Formula was generated in `gorecodecom/homebrew-tap`.
- `brew audit --formula --strict gorecodecom/tap/goregraph` passes.
- `brew install gorecodecom/tap/goregraph` installs `v0.1.0`.
- `goregraph version` works for the Homebrew-installed binary.
- `brew test gorecodecom/tap/goregraph` passes.
- `gorecodecom/scoop-bucket` is public.
- Scoop manifest `bucket/goregraph.json` exists for `v0.1.0`.
- `gorecodecom/winget-pkgs` fork exists for Winget manifest publishing.
- `SCOOP_BUCKET_TOKEN` is visible in `gorecodecom/goregraph`.
- `WINGET_TOKEN` is visible in `gorecodecom/goregraph`.
- `GoreCode.GoreGraph` is available from the public Winget source.

`v0.2.0` feature checks:

- `graph-full.json`, `symbols-full.json`, and `relations-full.json` are generated.
- `audit.json` confirms normal scans use no network and execute no external commands.
- `spring.json`, `endpoints.md`, and `dependencies.md` are generated for Java/Spring projects.
- `workspace.md` captures Maven and Node package metadata.
- `goregraph query . graph-full`, `goregraph query . endpoints`, and `goregraph query . audit` work.

`v0.2.1` release checks:

- GitHub release artifacts are published.
- Homebrew tap update succeeds.
- Scoop bucket update succeeds.
- Winget manifests are generated and pushed to the configured fork branch.
- Automatic PR creation against `microsoft/winget-pkgs` is disabled until a token/workflow with upstream PR permissions is chosen.

`v0.4.0` feature checks:

- `callgraph.json` and `callgraph.md` are generated.
- `endpoint-flows.json` and `endpoint-flows.md` are generated.
- `test-map.json` is generated and `test-map.md` contains method/endpoint mappings.
- `analyzers.json` and `analyzers.md` are generated.
- `graph-full.json` edges contain `type` while keeping `relation`.
- multipart Spring endpoints include request kind/type metadata.

`v0.5.0` feature checks:

- `routes.json` and `routes.md` are generated.
- `flows.json` and `flows.md` are generated.
- `navigation.md` is generated.
- `callgraph.json` includes best-effort non-Java call edges for Go, PHP, JS/TS, Python, and Shell.
- `test-map.json` includes best-effort non-Java test-to-production mappings.
- Analyzer inventory marks implemented route/call/test support for Go, PHP, JS/TS, Python, and Shell.

`v0.6.0` feature checks:

- `api-contracts.json` and `api-contracts.md` are generated.
- `package-graph.json` and `package-graph.md` are generated.
- `routes.json` includes app-specific `route_id` values for frontend monorepos.
- Redux Little Router `Fragment forRoute` records prefer statically rendered components when visible.
- JS/TS callgraph output filters low-signal declaration/archive/storybook paths and common test/helper call targets.
- `goregraph query . api-contracts` and `goregraph query . package-graph` work.

`v0.7.0` feature checks:

- realistic helper calls such as `GetHelper(dispatch, "/path")` populate `api-contracts.json`.
- multiline helper calls populate `api-contracts.json`.
- template placeholders are normalized from `${id}` to `{id}`.
- same-name frontend route handlers prefer the owning `apps/<name>` tree.
- `maven-graph.json` and `maven-graph.md` are generated.
- `goregraph query . maven-graph` and `goregraph query . maven-graph-json` work.

`v0.8.0` feature checks:

- `contract-matches.json`, `contract-matches.md`, and `potentially-broken-contracts.md` are generated.
- `api-contracts.json` preserves raw path, normalized path, query metadata, service candidate, and unsafe dynamic URL markers.
- exact frontend API method/path patterns match backend routes as `RESOLVED`.
- backend path matches with different HTTP methods are reported as `method_mismatch`.
- unsafe dynamic frontend template URLs are reported as `unsafe_dynamic`.
- `goregraph query . contract-matches`, `goregraph query . contracts`, `goregraph query . contract-matches-json`, and `goregraph query . broken-contracts` work.

`v0.8.1` local feature checks:

- `diagnostics.json` and `diagnostics.md` are generated.
- `contract-matches.json` reports recognized frontend service calls as `unscanned_service` when that backend service was not scanned.
- same-scope missing backend routes continue to report `missing_backend_route`.
- `affected.md` filters external dependency labels and focuses on local file impact.
- `goregraph query . diagnostics` and `goregraph query . diagnostics-json` work.

`v0.8.2` local feature checks:

- `goregraph scan .` auto-detects common workspaces such as `frontend/` plus `microservices/`.
- `.goregraph-workspace/registry.json` lists discovered sibling projects with `current`, `indexed`, or `not_indexed` status.
- later scans refresh `workspace-context.md`, `workspace-contract-matches.md`, and `frontend-consumers.md` in already indexed sibling outputs.
- cross-project frontend API contracts match backend routes from already indexed sibling services.
- `goregraph scan . --no-workspace` skips workspace registry and overlay writes.
- `goregraph workspace status .` shows the detected workspace without scanning or writing files.

`v0.8.3` local feature checks:

- `goregraph query . workspace-contracts` works from the workspace root when `.goregraph-workspace/` exists.
- project `workspace-context.md` distinguishes `This project` from `Last refreshed by`.
- project `diagnostics.md` and `diagnostics.json` include workspace-resolved contracts.
- backend `endpoints.md` includes a `Frontend Consumers` section.
- `workspace-feature-flows.json` and `workspace-feature-flows.md` connect frontend API calls to backend endpoint flow steps and tests.
- `goregraph query . workspace-features` works from scanned projects and workspace roots.
- `manifest.json` and `audit.json` list workspace overlay files.
- static path segments no longer method-mismatch against backend `{param}` routes.
- `goregraph scan .` adds `.goregraph-workspace/` to the detected workspace root `.gitignore` unless `--no-update-gitignore` is used.

`v0.8.4` local feature checks:

- backend `diagnostics.md` lists incoming workspace-resolved frontend contracts instead of showing `none detected` when `frontend-consumers.md` has callers.
- frontend `frontend-consumers.md` explains that the backend-consumer report is not applicable and points to workspace contract/feature reports.
- `workspace-feature-flows.md` explains why resolved flows have no linked tests and points to backend diagnostics `Endpoints Without Tests`.
- `goregraph version` reports `0.8.4`.

`v0.8.5` feature checks:

- `workspace-feature-flows.md` includes frontend route/component context when a route flow reaches the API contract caller.
- unresolved frontend route context is explicit instead of silent.
- workspace feature flow JSON includes route ID, route path, component, frontend call steps, confidence, and reason.
- `goregraph version` reports `0.8.5`.

`v0.8.6` feature checks:

- frontend route flows treat JSX child components as callgraph steps when a route component renders the component that calls an API helper.
- workspace feature flows can upgrade from app-scope `WEAK_MATCH` to `RESOLVED` when the component-aware route flow reaches the API contract caller.
- workspace root detection prefers a parent with both frontend and backend group directories over an intermediate frontend-only grouping folder.
- frontend route flows can resolve API callers through React effect calls and local event handlers.
- workspace feature flow reasons distinguish direct, effect, event-handler, and app-scope matches.
- API contracts retain the enclosing helper/fetch caller name and workspace feature flows use it even when route context is only `WEAK_MATCH`.
- API contract, workspace contract, frontend-consumer, and backend endpoint-consumer Markdown reports show the detected API caller name when available.
- workspace context prioritizes referenced but missing services by contract count and suggests `cd <project> && goregraph scan .` for discovered unindexed service projects.
- `frontend-usage.json` and `frontend-usage.md` explain frontend route/component/API usage chains with confidence and evidence.
- `workspace-next-actions.md` summarizes workspace coverage, high-value missing service scans, weak workspace matches, and resolved flows without linked tests.
- `goregraph workspace scan-missing` previews prioritized missing service scans by default and executes them only with `--execute`.
- `goregraph version` reports `0.8.6`.

`v0.8.7` feature checks:

- workspace diagnostics update local risky contracts from workspace contract classifications after sibling scans.
- indexed workspace services with missing backend routes are no longer kept in the `Unscanned Services` diagnostics section.
- `goregraph version` reports `0.8.7`.

`v0.8.8` feature checks:

- `workspace-contract-matches.json` is generated in each project output as a project-local workspace overlay.
- later sibling scans refresh `workspace-contract-matches.json` for already indexed frontend and backend projects.
- `goregraph version` reports `0.8.8`.

`v0.8.9` feature checks:

- `goregraph workspace scan-all` scans every discovered workspace project and refreshes workspace overlays.
- `goregraph workspace scan-all --dry-run` prints the plan without scanning.
- `goregraph workspace clean` lists generated workspace output paths without deleting by default.
- `goregraph workspace clean --execute` removes project output directories and `.goregraph-workspace/`.
- unresolved contracts for indexed services are classified as `indexed_backend_route_missing` or `dynamic_endpoint_unresolved` instead of staying in the generic missing-route bucket.
- API contracts that match backend routes after dropping a common gateway/proxy prefix are classified as `gateway_or_proxy_prefix` with backend route context.
- frontend-internal Next-style `/api/...` calls are classified as `frontend_internal_api` instead of missing `ms-api` services.
- indexed route-gap reasons include the nearest backend route hints when useful.
- service gateway prefixes and Spring `ApplicationConfig.BASE_PATH` constants are normalized during contract matching.
- known frontend service prefixes such as `documentdownload`, `documenttopic`, and `containertree` are normalized when matching backend base paths.
- optional template suffixes such as `${filter}`, `${filter || ''}`, and ternary path suffixes are normalized to their stable base route.
- unsafe dynamic path placeholders can still resolve when the backend route has a placeholder at the same path position.
- known RegulationChange controller path constants are expanded for workspace contract matching.
- backend route paths and similar-route hints are rendered with expanded controller/config constants for readable reports.
- component/page-local API callers can promote otherwise weak frontend route context to resolved feature-flow context.
- MockMvc tests with Java string-concatenated request paths are normalized with dynamic placeholders for stronger endpoint test mapping.
- workspace reports no longer render missing owners as `none.ControllerName`.
- package UI, package utility, app root, container-local, and relation-backed frontend API callers resolve workspace feature-flow context.
- frontend `relations.json` is loaded into the workspace overlay so component/page/container imports can resolve API caller context.
- WebTestClient request chains, MockMvc builder references, local URI variables, Java `String.format(...)` request paths, and `ApplicationConfig.BASE_PATH + ...` test paths are extracted for endpoint test mapping.
- same-class and unambiguous inherited Java HTTP helper methods are propagated into calling test methods without crossing generic `get/post/put/delete/patch` helper names between classes.
- Java test HTTP paths strip query strings and fragments before endpoint matching.
- endpoint test links from extracted HTTP requests are reported as `MATCHED` instead of `INFERRED`.
- frontend route syntax, same-app callgraph edges, and direct JS/TS test-to-symbol links are reported as `EXTRACTED`/`MATCHED` instead of `INFERRED`.
- name-only cross-app JS/TS callgraph and test-map edges are omitted instead of being kept as weak inferred noise.
- contract gaps now use explicit `MISMATCH`, `PARTIAL_MATCH`, or `UNRESOLVED` confidence labels instead of `WEAK_MATCH`.
- Java callgraph fallback edges with a concrete target type declaration are reported as extracted type matches.
- unresolved workspace contracts include structured owner, resolution, similar-route, and dynamic-endpoint candidate hints for reports and website code maps.
- unresolved workspace contracts include `resolution_class`, `resolution_evidence`, `missing_route_kind`, and equivalent route candidates where derivable.
- Java endpoint test maps classify matched tests by success/auth/permission/validation/not-found/error cases and expected status families when derivable from test names.
- workspace feature flows include backend request kind/type, consumes, return type, stable IDs, and test case/status details.
- workspace feature flows include backend DTO request/response fields, frontend response field usage risks, auth context, and repository/entity/table persistence path data where deterministically extracted.
- `.goregraph-workspace/feature-dossiers.json` and `.md` summarize route, UI, API, backend, tests, DTO, auth, persistence, and risks for website/code-map consumption.
- `goregraph workspace diff --before <dir> --after <dir>` compares workspace output directories and reports contract changes plus lost matched test coverage.
- `docs/OUTPUTS.md` documents the additive output contract and confidence semantics.
- workspace contract matches and feature flows include stable IDs for future diff and deep-link use.
- `goregraph version` reports `0.8.9`.

`v0.9.0` feature checks:

- `.goregraph-workspace/workspace-graph.json` is generated from projects, contracts, routes, flows, and feature dossiers.
- `.goregraph-workspace/workspace-service-map.json` provides directed service/project relationships with incoming and outgoing API evidence.
- `.goregraph-workspace/workspace-endpoint-traces.json` provides readable endpoint traces from frontend consumer to backend handler and related steps.
- `.goregraph-workspace/workspace-map.html` provides an offline dashboard with Open Issues, Architecture Map, Focused Service, Endpoint Trace, and Endpoint Paths views.
- Open Issues is the default dashboard view and groups unresolved, mismatched, dynamic, and out-of-scope contracts by cause, including repeated `/tree/...` frontend prefix/gateway candidates.
- Endpoint Paths lists a selected service as caller -> endpoint/relation -> provider/next hop and replaces the previous low-level raw node cloud.
- The dashboard keeps scanned frontend projects visible even when no outgoing API contracts were detected, supports graph-node selection in the canvas and sidebar, supports deselection via repeated node click, Escape, or Clear selection, avoids clearing selection on accidental canvas clicks, prevents accidental page text selection while dragging, includes generated source file/line links, and explains status terms such as `RESOLVED`, `MISMATCH`, `UNRESOLVED`, `OUT_OF_SCOPE`, `EXTRACTED`, and `MATCHED`.
- `api-contracts.json` detects supported project-local `<receiver>.request(method, path, ...)` frontend calls and derives service ownership from source and workspace evidence.
- `service-dependencies.json` records Java backend service-client dependencies, and `workspace-service-map.json` merges those backend-to-backend relationships with frontend API contract relationships.
- Architecture Map groups services into generic frontend, document, cadaster/regulation, identity/commerce, and platform/internal domains from scan metadata instead of hardcoding one workspace layout.
- `goregraph workspace refresh` rebuilds workspace overlays from existing project outputs without scanning source files.
- `goregraph workspace dashboard` prints the generated dashboard path.
- `goregraph workspace explain <target>` explains a route, file, symbol, contract, or feature from generated outputs.
- `goregraph workspace path --from <target> --to <target>` reports the shortest graph path between two workspace targets.
- `goregraph workspace impact --changed-file <path>` reports affected feature dossiers for explicit changed files.
- Rust, Kotlin, Scala, Swift, Ruby, C, C++, and C# files are detected in the language inventory with best-effort symbol and import extraction.
- `goregraph version` reports `0.9.0`.

`v0.9.1` feature checks:

- Architecture is the default top-level view and shows service relationships across the full workspace map.
- Selecting a service highlights its direct incoming and outgoing relationships without auto-centering, relayout, or filtering unrelated services.
- **Isolate neighborhood** explicitly limits Architecture to the selected service and its direct neighbors; **Show full architecture** restores the full map.
- Endpoints lets users search for and select a service, inspect its caller -> endpoint -> provider rows, and open an implementation trace; returning from a trace restores the service inventory viewport.
- Diagnostics replaces Open Issues as the top-level name and explains what GoreGraph could not safely confirm, why it matters, the available evidence, and what to check next.
- **100%** resets zoom and pan only. **Fit** fits currently visible content without clearing search or selection, and each top-level view retains its own viewport.
- Static-analysis results remain evidence, not runtime proof. Missing relationships can reflect dynamic behavior, generated code, runtime configuration, unsupported analysis, stale output, or projects that were not indexed.
- Fresh-scan acceptance previews `goregraph workspace clean .`, reviews the listed generated paths, executes `goregraph workspace clean . --execute`, and then runs `goregraph workspace scan-all .` with the newly installed binary. Existing refreshed outputs are not accepted as a substitute.
- `.goregraph-workspace/workspace-map.html` remains compatible with Schema 1 payloads.
- `goregraph version` reports `0.9.1`.

## Pre-Release Checks

Run locally before tagging:

```bash
go fmt ./...
go vet ./...
go test ./...
go build -o /tmp/goregraph ./cmd/goregraph
/tmp/goregraph version
```

Expected version output shape:

```text
goregraph 1.4.4
commit: <commit>
built: <timestamp>
go: <go-version>
platform: <os>/<arch>
schema: 3
```

## Release Flow

This is the flow used for the current release. The exact tagged commit must pass
every documented release gate and have explicit release approval. The v1.4.4
release adds language analysis and process lifecycle improvements while retaining Schema 3.

1. Confirm `main` is clean and pushed.
2. Confirm README installation instructions are current.
3. Confirm `CHANGELOG` content through GitHub release notes or generated GoReleaser changelog.
4. Create an annotated release tag:

   ```bash
   git tag -a v1.4.4 -m "Release v1.4.4"
   git push origin v1.4.4
   ```

5. GitHub Actions runs GoReleaser.
6. GoReleaser builds:
   - macOS arm64
   - macOS amd64
   - Linux arm64
   - Linux amd64
   - Windows amd64
7. GoReleaser uploads release archives and `checksums.txt`.
8. GoReleaser updates the Homebrew tap.
9. GoReleaser updates the Scoop bucket when `SCOOP_BUCKET_TOKEN` is present.
10. GoReleaser submits the Winget manifest when `PUBLISH_WINGET=true` and
    `WINGET_TOKEN` is present. Verify the upstream PR; approval is separate.
11. Verify a downloaded binary:

   ```bash
   goregraph version
   ```

The release workflow pins GoReleaser to `v2.20.7`. GoreGraph uses a Homebrew Formula through `brews` for the desired `brew install gorecodecom/tap/goregraph` command. This version marks `brews` as deprecated in favor of casks but still generates the formula, so `goreleaser check` exits with a deprecation error while the release succeeds. Casks would change the install model. Before raising the pin, confirm with `goreleaser release --snapshot --clean` that `dist/homebrew/Formula/goregraph.rb` is still written.

CI and release builds use the latest Go 1.27 patch release for current standard library security fixes. Binaries built with Go 1.27 require macOS 13 or later. `go.mod` keeps Go 1.23 as the minimum for source builds.

## Homebrew

Tap repository:

```text
gorecodecom/homebrew-tap
```

Expected install command after public release:

```bash
brew install gorecodecom/tap/goregraph
```

The tap and GoreGraph release artifacts are public.

After tapping, users can also run:

```bash
brew install goregraph
```

## Winget

Stable package identity:

```text
GoreCode.GoreGraph
```

Winget offers only versions accepted by Microsoft. For 1.4.4 use the GitHub release
archive until its manifest is approved. Install command for an approved version:

```powershell
winget install --id GoreCode.GoreGraph --exact --source winget
```

Upgrade command:

```powershell
winget upgrade --id GoreCode.GoreGraph --exact --source winget
```

The package identity is already live in the public Winget source. A newly tagged
version becomes available only after its generated manifest PR is accepted and
published by Microsoft.

Initial `v0.1.1` submission history:

- GoReleaser generated the Winget manifests.
- GoReleaser pushed branch `goregraph-0.1.1` to `gorecodecom/winget-pkgs`.
- Automatic PR creation failed with GitHub `403 Resource not accessible by personal access token`.
- The PR was opened manually: `https://github.com/microsoft/winget-pkgs/pull/397959`.

That initial limitation no longer describes the current publication setup: the
package is available through Winget and automatic upstream PR creation is enabled.

Winget publication behavior when `PUBLISH_WINGET=true` and `WINGET_TOKEN` is present:

- GoReleaser generates the Winget manifests.
- GoReleaser pushes a `goregraph-<version>` branch to `gorecodecom/winget-pkgs`.
- GoReleaser automatically opens the upstream manifest PR against
  `microsoft/winget-pkgs:master`.

If upstream PR creation fails despite the configured token, retain the generated
fork branch and open the PR manually rather than republishing the release.

## Scoop

Bucket repository:

```text
gorecodecom/scoop-bucket
```

Current Windows install command:

```powershell
scoop bucket add gorecode https://github.com/gorecodecom/scoop-bucket
scoop install goregraph
```

Releases update the bucket automatically when `SCOOP_BUCKET_TOKEN` is present.

## Out Of Scope

- macOS notarization
- Windows paid code signing certificate
- automatic public release before the project is stable
