# Compare GoreGraph and SpannerCG

The existing effectiveness suite can compare a plain coding agent, GoreGraph and
SpannerCG using independently recorded attempts. The optional report keeps the
existing GoreGraph release gate separate from external product comparisons.
The benchmark does not install agents, start databases or send code to any
external service.

## Prepare the experiment

Use the [existing workspace precision suite](workspace-precision.md) or another
valid effectiveness manifest. Choose a fixed repository snapshot per task.
Create three separate, fresh copies from each snapshot:

| Treatment | Agent configuration |
| --- | --- |
| `ordinary` | Native file search and reads, without either code graph |
| `adaptive-v2` | GoreGraph MCP in normal adaptive mode |
| `spannercg` | SpannerCG MCP, with the same native file access |

Use the same agent version, model, reasoning effort, permissions, prompts and
evaluation rubric. Keep the treatment-specific configuration and index version
fixed throughout the experiment. Record the SpannerCG storage backend, source
storage and optional SCIP settings. Use a disposable fixture and only authorized
repositories if SpannerCG stores data remotely. Follow the
[SpannerCG agent documentation](https://github.com/cloudspannerecosystem/spannercg/blob/main/using-spannercg.md)
to prepare that treatment.

Randomize treatment order. Use at least three fresh sessions per treatment, task
and prompt language. Evaluate answers or changes against the same rubric and
checks. Preserve unfinished and incorrect attempts.

Run cold-index and preindexed experiments separately. In a cold-index experiment,
record setup and update time separately from the task duration. The comparison
includes those times in cold-start medians. Use the same definition of token
counters for every treatment, including cached input and all output.

## Record attempts

Use the existing effectiveness attempt JSONL schema with these fields:

- `environment_id` identifies the fixed agent settings, runner and measurement
  configuration. Use the same nonempty value for all attempts in this report.
  Keep the actual setup alongside the original transcripts.
- `snapshot_id` identifies the starting source tree. It must match across
  treatments, repetitions and languages for a task.
- `candidate_commit` identifies the tested treatment revision or package version.
  All attempts for that treatment must use the same value.
- `treatment` is one of the three exact names above.
- `cold_start` must match throughout the experiment.
- `case_id`, `language`, and `repetition` identify the expected trial.

For example, the following is one synthetic attempt (no actual agent was run).
Each JSON object occupies its own line in the attempts file.

```json
{"schema":1,"case_id":"example-task","language":"en","treatment":"spannercg","snapshot_id":"fixture-sha","candidate_commit":"spannercg-version","environment_id":"agent-model-settings-v1","repetition":1,"completed":true,"correct":true,"rubric_score":1,"duration_milliseconds":1000,"cold_start":false,"usage_recorded":true,"input_tokens":800,"cached_input_tokens":200,"output_tokens":100,"tool_calls":3,"source_reads":1}
```

Set `usage_recorded` to false and omit token counters when instrumentation
did not return usage. Record a failure reason on every incorrect or incomplete
attempt.

## Generate the report

```sh
go run ./scripts/agent-effectiveness summarize \
  --manifest testdata/agent-effectiveness/workspace-precision/manifest.json \
  --compare-spannercg --repetitions 3 \
  --attempts attempts.jsonl --output spannercg-report.json
```

The workspace precision suite contains 24 tasks in two languages, so three
repetitions require 144 matched triples (432 attempts).

The report includes expected and complete trials and quality, activity, token
and timing totals per treatment across all observed attempts. Missing trials are
listed by task and language. Complete coverage is required before comparative
medians appear. Those medians use the same trials for all treatments, and only
trials where all three attempts completed correctly. Token medians are omitted
if any such trial lacks token data. The report shows the number of eligible
trials alongside the metrics. Compare quality rates and failure counts before
interpreting medians. Lower duration, fewer tool calls and lower effective token
usage capture different aspects of performance.

The CLI validates recorded trial identities and input consistency. Independent
scoring and the environment and snapshot identifiers remain the evaluator's
responsibility. A synthetic report verifies the measurement logic only. Actual
product performance requires running the three treatments and recording their
observations.
