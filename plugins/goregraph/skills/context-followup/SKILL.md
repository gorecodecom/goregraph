---
name: context-followup
description: Investigate missing code evidence after receiving and evaluating a GoreGraph task_context response. Use for bounded verification and source follow-up.
---

# GoreGraph context follow-up

Follow the governing project instructions and the protocol in the Context Pack.
Call the read-only GoreGraph MCP `task_context` tool first for repository
investigation, with the active root and the user's technical question, unless
that call has already been made for this task.

- Treat delivered `source_sections` as already read. Cite their exact ranges.
- Use optional `scip_references` as navigation hints. A symbol reference does
  not prove a call, authorize additional reads or replace current source evidence.
- With adaptive-v2, resolve material gaps through exact
  `verification_requests` first. Use focused, authorized source fallback only if
  the remaining evidence requires it. Pass prior receipts to `goregraph read`
  and preserve its cumulative receipts.
- With strict-v1 or explicit audit mode, read only the permitted ranges from
  `source_omissions`. Never reconstruct covered or redacted source.
- Retry context at most once, when `retry_allowed` is true. Use one supplied
  retry anchor and the returned context ID.
- Treat unresolved bindings, stale index evidence and missing coverage as
  uncertainty. For a missing or stale index, diagnose with `goregraph doctor`
  and `goregraph watch status`.

Use read-only GoreGraph commands. Index refreshes, scans, builds, watcher
changes and agent configuration remain under the user's control.
