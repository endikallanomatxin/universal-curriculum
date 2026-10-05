# Identity platform

- Own accounts, credentials, account capabilities, invitations, sessions,
  tokens and authentication workflows with their PostgreSQL persistence.
- Use parameterized SQL and atomic workflows. Store credential/token secrets
  only as hashes; never expose persisted hashes as transport secrets.
- Local login must check credentials and create its session under the same
  credential lock; recovery must update that row before revoking sessions.
- Session rotation must tolerate in-flight requests without replacing the new
  cookie; see `docs/implementation/sessions.md`.
- Email decisions belong here; provider delivery belongs in infrastructure.
- HTTP session context, cookies, CSRF parsing and OAuth client metadata transport
  stay in server. Do not import curriculum or HTTP adapters.
- See `docs/implementation/package-dependencies.md` for allowed imports.
