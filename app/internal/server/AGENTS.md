# Server and presentation

- Keep web, REST and MCP as sibling adapters within this layer. Shared
  workflows belong in the owning domain; shared presentation code belongs in a
  focused subpackage here.
- `mcpadapter` owns MCP transport, resources and tools. `views` owns template
  loading and HTML/Markdown rendering. `guidance` owns the canonical embedded
  documentation served by web and MCP.

- Keep handlers focused on authorization, parsing, invoking operations and
  rendering responses.
- Direct domain persistence calls are acceptable only for simple one-to-one persistence.
- Use domain workflows for business rules, coordinated operations and transactions.
- Parse and validate input before changing domain state.
- Redirect successful browser form submissions to a GET. When the following
  page must reveal one-time data, keep it in short-lived server-side state
  rather than a URL or client-readable cookie.
- Prefer server-rendered HTML and use HTMX for fragment updates.
- Return explicit HTTP errors without terminating the server.
- Web handlers authenticate through the session middleware and require CSRF
  tokens for state-changing requests. Login also requires cross-origin
  protection because it creates a session before a CSRF token is available.
  REST handlers follow
  `docs/implementation/api.md`, authenticate only with personal bearer tokens
  and do not accept cookie sessions. MCP is documented in
  `docs/implementation/mcp.md`; the root server package owns its OAuth discovery,
  authorization and consent HTTP endpoints.
- Handler tests should emphasize authorization, parsing and validation, status
  and feedback, and important HTTP or HTMX response contracts. Avoid tests that
  only prove a handler forwards values to an already-covered dependency.

- Runtime dependencies are injected by `cmd/server`; do not load process
  secrets or construct infrastructure in this adapter. Graph navigation and
  layout belong in `graphview`; see `docs/implementation/package-dependencies.md`.
