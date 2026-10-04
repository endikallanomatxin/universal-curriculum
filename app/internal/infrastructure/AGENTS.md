# Technical infrastructure

- Keep implementations independent of curriculum and platform domains and HTTP
  adapters; see `docs/implementation/package-dependencies.md`.
- Database owns pool configuration, generic executor/context contracts and
  Goose migrations, not entity-specific SQL or business transactions.
- Mailer owns delivery; storage owns opaque byte-store keys and backend paths.
- Keep configuration independent of domains. Concrete process dependencies
  are wired by cmd/server, never by a lower technical package.
- Local byte-store I/O must use `os.Root` handles; lexical path validation alone
  cannot confine symlinks or concurrent path changes.
