---
status: shipped
---

# Python inference API

## Purpose

Reveries needs one image and text embedding space for semantic search. Model
weights and native vision dependencies belong in HTTP services with a separate
lifecycle from the gallery.

One Python 3.13 FastAPI codebase supplies two deployables. The embedding service
owns SigLIP image and text inference. The vision service owns object detection
and face descriptors. Each service loads only its declared weights.

## Runtime contract

Model adapters load during application lifespan. One lock per adapter protects
Torch and OpenCV state while worker threads keep the event loop available.
Model-free API tests inject adapters at that boundary.

The image includes pinned model assets and disables remote model access.
`/health` reports process liveness. `/ready` reports completed initialization.
A route outside a service's capabilities returns 503 `capability_not_served`.
Errors carry a stable machine code and a human message.

JPEG request bodies are bounded before decode. Image dimensions are checked
against `MAX_PIXELS`. `/embeddings` and `/text-embed` return normalized vectors
with the full model and revision identity. The gallery compares equal model,
version, optional revision, and dimensions only. Two absent revisions match.

Object responses retain `cocossd` metadata and `[x, y, width, height]` boxes.
Face responses retain `face-api` metadata. Both expose the actual runtime model
identity. Versioned SFace descriptors stay distinct from legacy face-api vectors.

Service discovery and extraction follow
[the plugin contract](../3/2-plugins-as-microservices.md). A semantic query
embeds its text through the service at `extractor.apiServer.url`. The native
gallery proxies that text embedding through its own access middleware. The
browser does not need an inference URL or a separate cross-origin policy.

## Code pointers

- `inference-api/main.py` owns application composition and lifespan.
- `inference-api/services.py` owns the two service profiles and capabilities.
- `inference-api/contract.py` owns plugin discovery and extraction routes.
- `inference-api/routes.py` owns the inference HTTP boundary.
- `inference-api/config.py` owns limits, model pins, and local weight paths.
- `inference-api/siglip.py` owns image and text projection into one space.
- `inference-api/objects.py` and `inference-api/faces.py` own vision inference.
- `go/internal/database/build.go` preserves embedding and descriptor identity.
- `go/internal/server/semantic.go` owns native semantic query preparation.
- `go/internal/server/text_embed.go` owns the same-origin inference proxy.
- `go/internal/server/search_query.go` owns bare-text search preparation.
- `inference-api/tests/models/test_pipeline.py` verifies full native extraction.
- `inference-api/Dockerfile` owns the offline model image.
