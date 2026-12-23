# Workspace reliability and retrieval checks

Workspace watchers track the last stable file inventory separately for each project.
While an input is changing, the watcher can publish other projects, preserve the
previous valid output for the busy project, and retry after it settles. A project
without prior output remains `not_indexed`. Watch status lists projects currently
settling. A conflict detected later during preparation appears as a pending retry.
A completed inventory can still remove a deleted project.

Only identifiable input races get this treatment. Configuration, access, resource
and output errors still interrupt the operation. Shared workspace discovery and
projection failures cannot safely be assigned to an individual project. Manual
updates retain their error behavior. Native events are hints backed by polling.

## What is reused

- Unity projects may write `.unity-animation-cache.json` in the generated project
  output. It stores file-local parse results for `.anim` files up to an 8 MiB
  cache limit. A hit checks path, source digest, format, extractor revision and
  payload checksum. The checksum detects damage and provides no authentication.
  Current project metadata, GUIDs and links are resolved again. Missing, invalid
  and incompatible entries fall back to parsing. Scenes and prefabs use the
  existing analysis path.
- Each MCP stream can keep one validated decoded context index for two minutes.
  Files larger than 160 MiB are ineligible. This is a limit on encoded size.
  Memory for decoded Go objects can be larger. A request still reads and hashes
  the index, checks health, matches generation and canonical output path, and
  resolves sources in the current request's scope. Closing the stream drops the
  entry. The CLI continues to work without the session cache.

## Retrieval checks

The adaptive protocol treats bare Unity and Godot mentions as technology terms.
An explicit project, path or unique supported qualified symbol can select a
neighbor. Existing resolved cross-project relationships remain available.
Short, single-anchor location and diagnosis questions default to 800 and 1,600
tokens respectively. Explicit budgets win. Broader queries, retries, audit,
review and strict mode keep the existing defaults.

Run from the repository root with the usual Go toolchain.

```sh
suite=testdata/agent-effectiveness/workspace-precision
go run ./scripts/agent-effectiveness validate --manifest "$suite/manifest.json"
go test ./internal/agent -run '^TestWorkspacePrecision$' -count=1 -v
go test ./internal/agent -run '^$' -bench '^BenchmarkContextIndexStages$' -benchmem -count=3 -benchtime=3x
go test ./internal/scan -run '^TestUnityAnimationCache' -bench '^BenchmarkUnityAnimationProjectScan$' -benchmem -count=3 -benchtime=250ms
go test ./internal/cli -run '^$' -bench '^BenchmarkWorkspaceUpdateProcessing$' -benchmem -count=3 -benchtime=1x
```

The bilingual suite has four cases in each of six families. The cases ending in
`-holdout` are reserved for final evaluation. Keep the prompts, declarations,
projection and expected results fixed when comparing revisions. The test uses a
synthetic projection so that extractor changes cannot move the target. For an
older revision use a disposable source snapshot with just the same corpus and
`context_precision_corpus_test.go` added. The workspace benchmark can likewise
be copied into the baseline. Tests use temporary directories.

At least 90% of answerable cases in each language must have a relevant
declaration among the first three returned sections. Multi-declaration cases
also require all designated evidence across the response. Forbidden projects
fail independently. Unknown cases require low confidence and no returned source.
The test logs case IDs, holdout membership, confidence, counts and estimated pack
tokens. It does not evaluate the correctness of a model's final answer.

The index benchmark separates loading, decoding, validation, scoping, scoped
ranking and serialization and measures a complete warm request including source
resolution. Component times overlap. The Unity benchmark measures extraction,
including reading and hashing, before publication. The small workspace benchmark
includes publication and checks which inventories changed. It excludes setup,
file edits outside the update, observation and the settling window. Three
repetitions are useful as a smoke test. Use isolated runs for performance claims.

## Complete task comparisons

Use the attempt format in [Agent effectiveness](AGENT-EFFECTIVENESS.md).
For a pilot, compare treatments on matched tasks without the manifest flag.
For the full check, use a fresh session per attempt and rotate the order of
`ordinary` (A), `branch-baseline` (B) and `adaptive-v2` (C). Pin the same
snapshot, permissions, model and language for a trial. Record distinct revision
IDs for B and C. Give the agent only the project input under `workspace/` and
the individual prompt, keeping evaluation labels separate. Start in `engine`.
Score against the manifest and preserve failed attempts and original usage.

```sh
go run ./scripts/agent-effectiveness summarize \
  --manifest testdata/agent-effectiveness/workspace-precision/manifest.json \
  --attempts attempts.jsonl --output report.json
```

Inspect `release_readiness.ready` and the failure list. The minimum run has
24 tasks × 2 languages × 3 repetitions × 3 treatments, or 432 attempts.
A/C checks completion, answer quality and critical failures, with minimum
median reductions of 25% in effective tokens and 20% in time. Effective tokens
are uncached input plus output. B/C reports paired changes, missing usage and
regressions. Duration p95 requires at least 20 relevant observations.

Before deployment, measure the actual workspaces separately with permission.
Record save-to-generation latency alongside active processing, CPU, peak heap,
RSS, volume written, cache hits, follow-up reads and total task costs. A smaller
first response or faster extraction alone cannot establish those results.
