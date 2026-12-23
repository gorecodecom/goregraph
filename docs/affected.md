# Change impact

Use an existing project or workspace agent index. The report goes to stdout
as JSON. Approved automatic SCIP results are checked against local inputs.
No Git operation, index update, external compiler or test execution occurs.

```sh
goregraph affected . --file src/order.ts
goregraph affected . --file api/Order.java --file web/orders.ts --depth 3
goregraph affected . --file src/order.ts --scip /tmp/index.scip
```

Pass a clean path relative to the supplied root for each changed file. A file
must be part of the index. If the root belongs to a larger indexed workspace,
results include the workspace-relative prefix and can reach other projects.
Use the workspace root for changes across projects. An unindexed path fails
the request, including a new file. For a deletion, use a
snapshot that still contains the original path.

The report follows incoming calls, uses, references, imports, inheritance,
implementation, persistence, HTTP and test links between files. Relative
imports in JavaScript and TypeScript also count for files without symbols of
their own, such as entry points. Each dependent
has one shortest witness. Follow `depends_on` back to a changed file. For
ordinary links, line numbers identify indexed facts. For SCIP, they mark the
reference and definition. When several links explain a file, only one is
shown. The optional [SCIP](scip.md) summary counts matching cross-file
references across the artifact, including those outside the selected paths.
Only indexed files participate. An explicit file takes precedence
over automatic references and lasts one invocation.

The analysis is conservative at file granularity. For example, callers of two
unrelated methods in a shared file may both be listed. `projects` includes the
starting files' projects. `tests` lists reached files with indexed test evidence.
It cannot prove coverage or a passing test. Dynamic calls and unindexed
relationships may be missing. Review `health` for the index generation and
reported freshness. Explicit SCIP freshness remains unverified. Automatic
references are checked against the selected local inputs described in the
[SCIP guide](scip.md).

Depth defaults to five hops, with valid values from 1 to 32. The report stops
at 500 dependents. `truncated` indicates that a reachable file was omitted by
these limits. An empty list cannot establish that a change is safe.
