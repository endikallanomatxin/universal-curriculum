# Database access

- Keep this package focused on PostgreSQL persistence and retrieval.
- Use parameterized SQL.
- Read a published graph and its publication identity from one statement;
  see `docs/implementation/curriculum-publishing.md`.
- Preserve transaction boundaries established by services.
- Coordinate progress mutations with publication using the projection lock
  first; see `docs/implementation/recognitions.md`.
- Validate new direct completions against the published units after taking
  that lock; a pre-transaction existence check cannot protect retirement races.
- Reaffirming progress must preserve the original evidence used by historical
  recognitions; current content mastery and historical evidence are distinct.
- Let PostgreSQL enforce structural invariants with keys, constraints and
  foreign keys.
- Avoid indexes already provided by `PRIMARY KEY` or `UNIQUE`.
- Wrap errors with enough context to identify the failed operation.
- Store session, API and OAuth token secrets only as cryptographic hashes.
- Session rotation must tolerate in-flight requests without replacing the new
  cookie; see `docs/implementation/sessions.md`.
- Use SQL mocks to protect meaningful arguments, hydration, error handling and
  critical filters or joins. Avoid copying a whole query into a test or testing
  a trivial one-statement wrapper unless that statement carries a real risk.
- Prefer a database-backed test when correctness depends on PostgreSQL
  semantics or constraints that a mock cannot exercise faithfully.
