# Embedding operations

Apply Goose migrations before starting the server. With no configuration
the worker is off. Existing resolved vectors remain usable for paths.

Set these variables in the server environment. A local Ollama example uses
a model already installed on the host accessible from the server.

```sh
EMBEDDING_ENDPOINT=http://localhost:11434/api/embed
EMBEDDING_MODEL=embeddinggemma
```

For OpenAI set EMBEDDING_ENDPOINT to https://api.openai.com/v1/embeddings,
EMBEDDING_MODEL to text-embedding-3-small and EMBEDDING_API_KEY to a secret
provided by the deployment. Never commit credentials. Use HTTPS for remote
services. Both response formats accept single text inputs. Other protocols
can implement graph.Embedder in infrastructure.

Enabling a service sends published titles and content, search queries and
semantic goal descriptions to it. Review consent, retention and billing
before enabling or switching. Keep the public search endpoint behind a rate
limit and set a provider budget. The worker retries individual failures.
Oversized documents may need a model with a longer context.

The endpoint, model and optional EMBEDDING_REVISION identify a vector space.
Change the revision when replacing a model in place. Run a single indexing
process with consistent configuration. The worker rebuilds from source texts
without a data export. During a rebuild matches can temporarily disappear.
Different spaces or dimensions never match. Recalibrate thresholds against
representative queries after a change.

## Published search

Web search, REST and MCP use the same published search. Literal matches
rank by exact title, title prefix, title substring and then content.
Cosine similarity breaks ties before name and ID. Include additional
semantic hits above 0.5. To recover weaker queries, also include scores
above 0.44 within 0.05 of the best indexed score for that query. These
values were calibrated with embeddinggemma on English and Spanish queries.
They do not change semantic goal selection.

The web filters local titles immediately, ignoring accents. With embeddings
enabled it requests up to 100 published results after 400 ms of inactivity
for 3–200 characters, keeping only options available in the current view.
A failed embedding request still returns literal matches. If the HTTP
request itself fails, local title filtering continues.

## PostgreSQL and pgvector

PostgreSQL must have the pgvector extension available even with no provider
configured. Migration 10 installs vector in public unless already present.
On managed databases, have the database owner enable it in public first
if the migration role lacks extension privileges. Development Compose
uses the PostgreSQL 18 image with pgvector installed.

On Render, the existing Blueprint runs `/usr/local/bin/migrate up` before
deploying the web service. That command enables pgvector with
`CREATE EXTENSION vector WITH SCHEMA public` on Render Postgres.
Check the extension after deployment with
`SELECT extversion, extnamespace::regnamespace FROM pg_extension WHERE extname = 'vector';`
The migration gives legacy manual targets weight one and creates vector
columns directly. Rollback retains the shared extension.

Search, previews and saved goals use pgvector cosine distance. Exact scans
preserve every match above the threshold, including when many units qualify.
There is no approximate nearest-neighbor index or fixed model dimension.

## Global duplicate review

Contributors can open Check for duplicates in Curriculum modification.
The review compares published titles ignoring case and repeated whitespace.
It also reports cosine similarity of at least 0.85 between current vectors
in the configured space. It makes no provider requests. Draft units are
excluded. Matching titles appear first and a pair is shown only once.

The exact pairwise scan runs on demand with a ten-second timeout. Paging
limits the response to 25 pairs but repeats the scan. Revisit this approach
as the number of indexed units grows, since comparison work is quadratic.
