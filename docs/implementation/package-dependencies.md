# Go package dependencies

The Go module remains in `app`. Packages are organized by responsibility and
domain ownership, following the same vertical structure as Ganora System.
Domains contain cohesive Go packages with their models, rules, workflows, raw
PostgreSQL queries and tests. A large domain may have subpackages with explicit,
one-way dependencies. File prefixes (`model_`, `workflow_`, `postgres_`)
make those responsibilities visible without rebuilding horizontal layers.

```text
app/
├── cmd/server/                    # process composition and startup
├── cmd/migrate/                   # Goose command
└── internal/
    ├── domain/curriculum/         # proposals, history and atomic publication
    │   ├── graph/                # graph models, published reads and publication lock
    │   └── learning/             # progress, evidence, paths and recommendations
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
| `curriculum` | proposals, draft isolation/rebase, submission/decisions, historical graphs, projection writes and recognition definitions; coordinates publication | accounts, HTTP, templates, graph screen coordinates |
| `curriculum/graph` | units, dependencies, graph index, published graph/unit reads, publication identity and shared/exclusive projection locks | proposals, progress, paths, presentation |
| `curriculum/learning` | direct and recognized completion evidence, paths, target migration, availability and recommendations | proposal authoring, publication orchestration, accounts, HTTP |
| `identity` | user identity and contributor/admin flags, credentials, registration, invitations, password recovery, sessions, API/OAuth token lifecycle and authentication rate limits | curriculum changes, HTTP request context, cookies, OAuth metadata transport |
| `database` | connection pool, executor/context contracts, migrations | business SQL or domain types |
| `mailer` | provider-neutral email message/sender contract and Resend delivery | recovery and invitation decisions |
| `storage` | opaque object keys and local byte storage | curriculum or file metadata; no active feature consumes assets yet |
| `config` | validated process settings shared by the server and migration commands | domain behavior, constructing runtime dependencies |
| `server` | HTTP authorization, parsing, responses, cookies/CSRF context, OAuth discovery/consent and client metadata transport, screen composition | business rules and multi-entity mutation transactions |
| `graphview` | bounded graph neighborhoods, proposal view context, node order, lanes and layout hints | curriculum persistence or publication validation |

Progress and learning paths share the `curriculum/learning` package. Both use
published graph models and acquire the projection lock through `curriculum/graph`
before validating mutable state. `graph` owns the published-state read and lock
contract, not proposal authoring or historical reconstruction.

The parent `curriculum` package coordinates publication: it acquires the exclusive
projection lock, accepts the proposal, materializes recognition evidence and
migrates path targets through `learning`, then updates the graph projection,
all in the same transaction. Child packages never import the parent. Learning's
SQL may read recognition definitions and accepted lineage to derive evidence;
that read contract does not transfer ownership of proposal mutations. Cross-area
publication and concurrency tests remain in the parent package; graph and
learning rule tests live with their owners. Domain models use scalar user IDs.

Contributor invitations stay in `identity`. Sending reserves the contributor's
invitation under a lock on the inviter's account. Availability is derived
from the latest quota-consuming invitation and the current renewal period.
Failed delivery revokes the link and releases the reservation if the link has
not been redeemed. Administrators can still send invitations independently
of the contributor policy. Redemption consumes a credential tied to an email
and grants an account capability. Curriculum adapters enforce that capability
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
| `curriculum` | `curriculum/graph`, `curriculum/learning`, `database` | proposal workflows and atomic publication |
| `curriculum/graph` | `database` | published reads and projection locks |
| `curriculum/learning` | `curriculum/graph`, `database` | graph rules, publication locking and learning persistence |
| `identity` | `database`, `mailer` | persistence primitives and injected email delivery |
| `server` and `server/mcpadapter` | `curriculum` and its subpackages, `identity`, `database`, `mailer`, presentation subpackages | sibling adapters invoke canonical workflows and simple domain reads |
| `graphview` | `curriculum`, `curriculum/graph`, `curriculum/learning` | project domain graphs into navigable layouts |
| `views` | presentation packages as needed | render domain-independent HTML and Markdown |
| `cmd/server` | concrete domains, infrastructure and server packages | application composition |
| `cmd/migrate` | `config`, `database`, `database/migrations` | migrate and inspect schema |
| tests | `testutil`, domains and migrations | create isolated schemas and domain fixtures |

Infrastructure packages do not import domains or server. Domains do not import
server, commands or other domains. Curriculum subpackages follow the explicit
acyclic edges above; do not add compatibility aliases in the parent package. Web, REST and MCP must not invoke one another;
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

## Embedding providers

The graph domain defines the Embedder contract and indexes published units.
Learning indexes private semantic descriptions. The server command schedules
both jobs and injects an optional HTTP client from infrastructure/embeddings.
See [embedding operations](embeddings.md) for deployment and migration.
