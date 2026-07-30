## RV1 — Semantic filters cannot run through the synchronous query engine (2026-07-30, proposed)

The semantic plugin installs an async predicate, but the query executor passes it
to synchronous `Array.filter`. Every Promise is truthy, so queries retain the
entire library before scoring finishes. Semantic ordering also captures empty
score state. Supporting remote query preparation requires an explicit async
query contract rather than an async predicate hidden in the existing contract.

- **Severity:** high
- **Scope:** webapp query execution
- **Affected:** semantic search and semantic ordering
- **Source:** packages/webapp/src/plugin/semanticQueryPlugin.ts:94
- **Status:** proposed
- **Fix:**

## RV2 — Database discards the vectors semantic search needs (2026-07-30, proposed)

The database exports only the lossy MobileNet-oriented `similarityHash`, while
the semantic plugin expects raw SigLIP embeddings. The fallback decoder reads
base64 characters as bytes and cannot reconstruct the signed, downsampled
vector, so its dimension does not match the text vector and every score is zero.
A versioned browser embedding representation needs sign-off as a data-contract
change.

- **Severity:** high
- **Scope:** extractor/database/webapp embedding contract
- **Affected:** all semantic image scoring
- **Source:** packages/database/src/media/similarity.js:5
- **Status:** proposed
- **Fix:**

## RV3 — Browser cannot reach the text embedding endpoint (2026-07-30, proposed)

The browser posts to same-origin `/text-embed`, but only the separate ML API
defines that route. The gallery server does not proxy it and the current
container topology exposes only gallery. The endpoint must be deliberately
funnelled through the authenticated gallery boundary or given a configured
cross-origin contract.

- **Severity:** high
- **Scope:** gallery server / ML API boundary
- **Affected:** every semantic text query
- **Source:** packages/webapp/src/plugin/semanticQueryPlugin.ts:40
- **Status:** proposed
- **Fix:**

## RV4 — SigLIP text inference uses the wrong padding contract (2026-07-30, open)

The tokenizer uses `padding: true`, but SigLIP requires max-length padding.
Single-query token shapes therefore differ from the expected 64-token input and
can produce semantically incorrect embeddings. The current test checks only
vector length, not retrieval behavior.

- **Severity:** high
- **Scope:** ML API inference
- **Affected:** text embeddings and retrieval quality
- **Source:** packages/api-server/src/tensorflow/models/clip.js:74
- **Status:** open
- **Fix:**

## RV5 — Migration deletes embeddings before an unusable recovery path (2026-07-30, open)

The migration script deletes every `similarity-embeddings.json` before proving a
replacement can be generated. It then tells users to run nonexistent
`extract --force-similarity` and `build` commands, and absolute storage paths
are incorrectly prefixed with the home directory.

- **Severity:** high
- **Scope:** migration
- **Affected:** existing galleries upgrading from MobileNet
- **Source:** scripts/migrate-to-siglip.sh:17
- **Status:** open
- **Fix:**

## RV6 — Docker artifacts deploy upstream rather than Reveries (2026-07-30, open)

Compose references upstream HomeGallery images, so none of the local SigLIP
changes are present. The API image can also succeed after a failed model
download, and the repository has no `make image` target required by Morha.
Both services default to port 3000, which conflicts under Morha host networking.

- **Severity:** high
- **Scope:** Docker and Morha deployment
- **Affected:** image builds and hel1v5 deployment
- **Source:** docker-compose.yml:3
- **Status:** open
- **Fix:**

## RV7 — hel1v5 lacks safe capacity for the ML image (2026-07-30, open)

The host has about 9.2 GB free disk at 97% utilization, roughly 1 GB available
RAM, and full 5 GB swap. Docker reports 25.94 GB of build cache, but reclaiming
it is a separate destructive operation requiring explicit authorization.

- **Severity:** high
- **Scope:** hel1v5 capacity
- **Affected:** Reveries image build and SigLIP runtime
- **Source:** host metrics observed 2026-07-30 19:21 UTC
- **Status:** open
- **Fix:**
