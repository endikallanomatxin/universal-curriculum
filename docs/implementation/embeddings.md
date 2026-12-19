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
private semantic descriptions to it. Review consent, retention and billing
before enabling or switching. Keep the public search endpoint behind a rate
limit and set a provider budget. The worker retries individual failures.
Oversized documents may need a model with a longer context.

The endpoint, model and optional EMBEDDING_REVISION identify a vector space.
Change the revision when replacing a model in place. Run a single indexing
process with consistent configuration. The worker rebuilds from source texts
without a data export. During a rebuild matches can temporarily disappear.
Different spaces or dimensions never match. Recalibrate thresholds against
representative queries after a change.

## PostgreSQL and pgvector

PostgreSQL must have the pgvector extension available even with no provider
configured. Migration 12 installs vector in public unless already present.
On managed databases, have the database owner enable it in public first
if the migration role lacks extension privileges. Development Compose
uses the PostgreSQL 18 image with pgvector installed.

The migration converts existing arrays to variable-dimension vector columns.
Rollback restores arrays and retains the shared extension. Vector elements
use single precision, so scores near a threshold can shift slightly.

Search, previews and saved goals use pgvector cosine distance. Exact scans
preserve every match above the threshold, including when many units qualify.
There is no approximate nearest-neighbor index or fixed model dimension.
