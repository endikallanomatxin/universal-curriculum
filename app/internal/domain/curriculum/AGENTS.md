# Curriculum domain

- Follow the package ownership and dependency edges in
  `docs/implementation/package-dependencies.md`: parent coordinates proposals
  and publication, `graph` owns published reads and locks, `learning` owns
  progress and paths. Children must not import the parent.
- Publication passes one transaction to learning evidence/target migration and
  graph projection writes; never commit a child operation independently.
- Keep coordinated mutations atomic. Acquire the projection lock before draft,
  progress or path locks; validate mutable state inside that transaction.
- New completions and path targets must refer to units published after the
  shared projection lock is acquired.
- Preserve original recognition evidence when reaffirming current mastery;
  see `docs/implementation/recognitions.md` and `learning-paths.md`.
- Published graph and publication identity must come from one statement.
- Use parameterized raw SQL, wrap persistence errors and let PostgreSQL enforce
  structural invariants. Do not add wrappers without business responsibilities.
- HTTP, screen composition, graph layout and transport objects stay in server.
- Test meaningful domain outcomes and PostgreSQL concurrency, not exact query
  text or private call sequences except to protect an actual transaction risk.
