# Go package dependencies

The Go module remains in `app`. Packages are organized by responsibility and
domain ownership, following the same vertical structure as Ganora System.
Each domain is one Go package containing its models, rules, workflows, raw
PostgreSQL queries and tests. File prefixes (`model_`, `workflow_`, `postgres_`)
make those responsibilities visible without rebuilding horizontal layers.

```text
app/
├── cmd/server/                    # process composition and startup
├── cmd/migrate/                   # Goose command
└── internal/
    ├── domain/curriculum/         # curriculum and curriculum-dependent learning
    ├── platform/identity/         # accounts, credentials and access lifecycle
    ├── infrastructure/
    │   ├── config/                # process environment configuration
    │   ├── database/migrations/   # PostgreSQL primitives and Goose
    │   ├── mailer/                # email delivery adapter
    │   └── storage/               # independent byte-store implementation
    ├── server/                    # web and REST adapters, HTTP lifecycle
    │   ├── mcpadapter/            # sibling MCP adapter
    │   ├── graphview/             # graph navigation and visual layout
    │   ├── views/                 # HTML/Markdown rendering
    │   ├── guidance/              # embedded authoring documentation
    │   ├── releaseinfo/           # generated release catalogue
    │   └── appinfo/               # application version
    └── testutil/                  # isolated PostgreSQL test fixtures
```

## Ownership decisions

| Package | Owns | Does not own |
| --- | --- | --- |
| `curriculum` | units, dependencies, proposals, draft isolation/rebase, submission/decisions, projection, recognition rules and evidence, progress, personal goals and recommendations | accounts, HTTP, templates, graph screen coordinates |
| `identity` | user identity and contributor/admin flags, credentials, registration, invitations, password recovery, sessions, API/OAuth token lifecycle and authentication rate limits | curriculum changes, HTTP request context, cookies, OAuth metadata transport |
| `database` | connection pool, executor/context contracts, migrations | business SQL or domain types |
| `mailer` | provider-neutral email message/sender contract and Resend delivery | recovery and invitation decisions |
| `storage` | opaque object keys and local byte storage | curriculum or file metadata; no active feature consumes assets yet |
| `config` | validated process settings shared by the server and migration commands | domain behavior, constructing runtime dependencies |
| `server` | HTTP authorization, parsing, responses, cookies/CSRF context, OAuth discovery/consent and client metadata transport, screen composition | business rules and multi-entity mutation transactions |
| `graphview` | bounded graph neighborhoods, proposal view context, node order, lanes and layout hints | curriculum persistence or publication validation |

Progress and learning paths deliberately stay in `curriculum`: accepting a
proposal migrates evidence and goals in the same transaction as the graph,
using one publication lock and the same historical lineage. A separate learning
package would introduce a cycle or require extracting coordination that is
already governed by curriculum publication. Domain models do not import user
models merely to hold user IDs; references remain scalar identities.

Contributor invitations stay in `identity`: their complete mutation consumes a
credential tied to an email and grants an account capability. They neither
read nor modify curriculum state. Curriculum adapters enforce that capability
before invoking author workflows.

Graph layout is presentation. The reusable graph structure/index and proposal
preview remain in `curriculum`; layout coordinates and screen neighborhood
limits live in `graphview`. Existing algorithms and behavior are preserved.

## Composition and permitted edges

`cmd/server` reads process configuration, opens PostgreSQL, loads templates,
constructs the email adapter and runs explicit administrator bootstrap. It
injects dependencies into `server.New`. The server receives only HTTP runtime
settings, not database credentials or email secrets. `cmd/migrate` uses config
and database/migrations directly; it does not depend on the HTTP adapter.

| Importer | May import | Purpose |
| --- | --- | --- |
| `curriculum` | `database` | executor and context contracts for domain SQL |
| `identity` | `database`, `mailer` | persistence primitives and injected email delivery |
| `server` and `server/mcpadapter` | `curriculum`, `identity`, `database`, `mailer`, presentation subpackages | sibling adapters invoke canonical workflows and simple domain reads |
| `graphview` | `curriculum` | project domain graphs into navigable layouts |
| `views` | presentation packages as needed | render domain-independent HTML and Markdown |
| `cmd/server` | concrete domains, infrastructure and server packages | application composition |
| `cmd/migrate` | `config`, `database`, `database/migrations` | migrate and inspect schema |
| tests | `testutil`, domains and migrations | create isolated schemas and domain fixtures |

Infrastructure packages do not import domains or server. Domains do not import
server, commands or each other. Web, REST and MCP must not invoke one another;
shared mutations belong to their owning domain. Do not add empty domains for
future translations, exercises or certification: introduce them when their
implemented invariants justify a separate boundary.

Migrations moved with database infrastructure without changing their SQL.
Templates/static files and their runtime paths remain under `app/web`.

## Workflow and read contracts

Handlers validate syntax and authorization. Owning workflows check mutable
invariants inside their transaction, after acquiring the locks governing the
mutation; avoid duplicating those checks as handler preflights. Reload committed
state when the response needs it.

Make read hydration explicit with summary/detail contracts where their needs
differ. A loader must not silently change its shape based on the concrete
executor, ignore related-data errors or issue one hydration query per list row.
Prefer batch reads, and keep derived domain meaning in its authoritative owner.
