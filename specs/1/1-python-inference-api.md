---
status: partial
---

# Python inference API

## Problem

The gallery needs one image/text embedding space for semantic retrieval, but the
prototype mixed a JavaScript inference runtime into the Node monorepo, discarded
image vectors while building the browser database, and performed remote work
inside synchronous query predicates. The gallery also lacked a same-origin route
to the separate inference service.

## Approach

`inference-api/` is a standalone Python 3.13 FastAPI codebase deployed as two
services, `inference-embeddings` and `inference-vision`. It preserves the
existing `/health`, `/embeddings`, `/text-embed`, `/objects`, and `/faces`
contracts so the Node extractor remains an HTTP client. Each service loads only
its own weights and answers 503 `capability_not_served` for a route whose model
it does not hold, so readiness means readiness for what that service claims.
SigLIP image and text
adapters share one loaded model and return normalized vectors carrying the same
model and version identity. Model adapters load once during application
lifespan and are injectable for model-free API tests. Inference runs in worker
threads behind one lock per adapter, so Torch and mutable OpenCV state never
block the event loop or execute concurrently.

The production image contains model assets downloaded during its build and
runs with remote model access disabled. `/health` reports process liveness and
`/ready` reports whether lifespan initialization completed. Errors have a
stable machine code and human message.

Image bodies are read as bounded streams, checked as JPEG before conversion,
and rejected before decode when their dimensions exceed `MAX_PIXELS`.

Object and face inference retain the established HTTP metadata contracts:
`cocossd` with version `mobilenet_v2`, CocoSSD-style `[x, y, width, height]`
boxes, and `face-api` without a version field. Responses also expose honest
`runtimeModel` and `runtimeVersion` values. Face responses carry a versioned
`descriptorModel`; the database and query plugin use it to prevent comparisons
between SFace and legacy face-api vectors.

The database exports a versioned signed SigLIP vector alongside the legacy
MobileNet `similarityHash`. Semantic queries compare vectors only when model,
version, and dimensions match. Query plugins prepare remote state
asynchronously before the existing filter/map/sort phase, leaving predicates
synchronous. Bare text and `semantic:<text>` use descending semantic relevance
unless an explicit order is present.

The gallery router proxies its prefix-relative text-embedding route to the
configured extractor API URL. This keeps browser configuration and
cross-origin policy out of the public client.

Migration preserves old metadata until fresh extraction replaces it. Local
Compose builds explicit Reveries gallery and inference images, exposes only the
gallery port, and mounts project data below `/srv/data/reveries`.

## Code pointers

- `inference-api/main.py` — application composition and lifespan ownership;
  builds the combined app and the two per-service apps.
- `inference-api/services.py` — which models each service loads and what it
  declares to the gallery.
- `inference-api/contract.py` — the plugin-contract routes of specs/3/2.
- `inference-api/routes.py` — stable HTTP compatibility boundary.
- `inference-api/config.py` — environment configuration and pinned model
  locations.
- `inference-api/siglip.py` — shared SigLIP image/text projection space.
- `inference-api/objects.py` — object-detection adapter and legacy response
  mapping.
- `inference-api/faces.py` — face-detection/descriptor adapter and legacy
  mapping.
- `packages/plugin/src/query/queryExecutor.ts` — async preparation seam before
  synchronous execution.
- `packages/webapp/src/plugin/semanticQueryPlugin.ts` — semantic syntax,
  scoring, bounded cache, and relevance order.
- `packages/database/src/media/similarity.js` — browser embedding persistence.
- `packages/server/src/api/text-embed.js` — authenticated same-origin proxy.
- `scripts/migrate-to-siglip.sh` — nondestructive migration guidance.
- `docker-compose.yml` — local two-service topology.
