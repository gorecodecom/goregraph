# SCIP status in the workspace dashboard

Open the existing workspace dashboard and select **Datenqualität**. The optional
**SCIP-Referenzen** table reports the project's SCIP state at dashboard generation,
including the available indexers and the resolved-reference count for a ready
index.

The workspace and service filters apply to this table. Projects without SCIP
configured do not add a row.

The offline dashboard contains a snapshot. A running, failed, or stale SCIP
index may complete after that dashboard was generated. Reloading the same
dashboard file keeps its embedded SCIP status. The next normal dashboard
generation captures an updated status. Run `goregraph setup <project>` to
check current SCIP status in the meantime. A reference count describes
symbol references and cannot establish runtime call coverage.
