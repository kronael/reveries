# Implementation Status

Status: active migration; not release-ready.

The reviewed checkpoint replaces the Node ML package with `ml-api/`, a locked
Python 3.13 FastAPI service. It preserves the five extractor-facing routes,
uses one versioned SigLIP space for image and text embeddings, bounds uploads,
and keeps inference off the event loop. Object and face responses retain their
legacy fields while exposing the actual runtime model and descriptor space.

The TypeScript gallery now persists signed versioned SigLIP vectors, prepares
semantic queries asynchronously, scores only compatible vector spaces, and
proxies text embedding through the gallery server. Legacy visual similarity
and face descriptors remain readable. Migration guidance does not delete old
embeddings.

Verified on the pinned oracle runtime:

- Python model-free API suite: 11 passing tests.
- Ruff lint and format checks: passing.
- Web semantic/UI suite: 7 passing tests in the reviewed worktree.
- Plugin, database, extractor, CLI proxy, and migration contract tests: passing
  in the reviewed worktree.

Not yet verified:

- strict Pyright completion under current host memory pressure;
- real model adapter parity and production ML image startup;
- full gallery end-to-end extraction on production data;
- Go backend/CLI differential parity and deployment.

The Go port is specified in `specs/2/1-go-gallery-port.md`. The TypeScript tree
is the oracle until all parity gates pass.
