---
status: shipped
---

# Semantic search quality

## Problem

The Go server prepares `semantic:` queries through the configured inference
service and ranks stored image embeddings. Unit and local fixture tests prove
the request and ranking path. They do not prove retrieval quality with real
model weights.

Captioning is outside the active product scope. Semantic image retrieval must
have measured value before another model, artifact, and provider boundary is
added.

## Embedding contract

An embedding carries a model, revision or version, dimensions, and vector.
Two embeddings share a comparison space only when all identity fields and the
dimensions match exactly. A stored embedding whose version or dimensions
differ from the query embedding fails the query with an error that names the
entry and both identities. An entry without a stored embedding does not match.

The legacy `similarityHash` remains readable for existing galleries. It is not
converted into a SigLIP vector and is not compared with a SigLIP text vector.

The gallery forwards text to the configured embedding service. A service
failure returns a query failure. It does not return the unranked library as a
successful semantic result.

## Quality evidence

The quality corpus contains licensed photos, fixed source credits, and
hand-reviewed relevance labels. Queries cover objects, scenes, descriptions
without people, and compound phrases.

The primary score is mean Recall@5. The acceptance threshold is more than
three times the corpus random-chance Recall@5. Chance for one query is
`min(5, corpus_size) / corpus_size` when the query has at least one relevant photo.
Freeze relevance labels before evaluation. Use separate tuning and held-out queries;
the held-out score must not use the same labels that selected the cutoff.

The held-out report records the corpus size, the chance and held-out Recall@5,
top-1 and F1, the shipped cutoff and the F1-maximizing tuning cutoff, the model
identity, each query's top five names and IDs with its relevant and irrelevant
scores, and the test process peak memory. The pipeline evidence records the
same retrieval metrics through the native gallery, the artifact and database
checks, the failure manifest size, and the exit status, signal, peak memory,
and elapsed time of each service and command.

Real-adapter evidence uses pinned local weights and bounded sequential
processes. A readiness response alone does not satisfy the quality gate.

## Deferred captioning

Captioning stays deferred while semantic retrieval clears the quality gate.
A failed quality gate permits a separate design decision after model size and
image preprocessing are measured. No caption field, caption service, hosted
provider call, or fused embedding score is part of this contract.

## Code pointers

- `go/internal/server/semantic.go` checks embedding identity and ranking.
- `go/internal/server/query_executor.go` prepares semantic queries.
- `go/cmd/reveries/text_embed_test.go` covers the server inference boundary.
- `inference-api/siglip.py` owns real SigLIP inference.
- `tests/e2e/specs/search.spec.js` covers semantic API results when the
  service is up; `tests/e2e/specs/local-flow.spec.js` covers the visible
  semantic result in the browser.
- `inference-api/tests/models/test_siglip.py` owns held-out retrieval quality.
- `inference-api/tests/models/test_pipeline.py` owns full-library artifacts and
  native retrieval checks.
