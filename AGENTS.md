# AGENTS.md

Reveries is a HomeGallery fork with a native Go backend and CLI. Preserve the
HomeGallery persisted formats, React frontend, and the
browser-facing `@home-gallery/webapp` package ID.

## Current topology

- `packages/webapp`: React 19, Tailwind 4, Vite; the retained frontend.
- Node 22.23.2 and pnpm 10.14.0 are build and test tools, not a product runtime.
  The webapp owns its API types and uses the server query routes.
- `inference-api`: Python 3.13 FastAPI inference services managed with
  uv/`pyproject.toml`. One FastAPI app mounts the `embeddings` sub-app at
  `/embeddings` and the `vision` (objects plus faces) sub-app at `/vision`.
- `go`: native gallery backend and CLI.

The pipeline remains index → extract → database → server. Inference is an HTTP
boundary used by extraction and semantic query preparation. The Python services
own SigLIP, object detection, and face descriptors.

## Code rule

All code is minimal, trivial to read, plainly structured, and tested. A design
that needs clever code is the wrong design: cut scope before adding mechanism.

- ALWAYS build the smallest thing that covers today's cases. NEVER add a
  setting, layer or special case for a case nobody has.
- ALWAYS write so that a newcomer understands a file in one reading: one job
  per file and function, the plain name for a thing, no trick.
- ALWAYS deliver work that is easy to review: one subject per commit, moved
  code apart from changed code, and every commit passes its tests.
- ALWAYS delete what a change replaces, in the same change.

## Algorithm rule

The gallery runs on a Raspberry Pi beside normal use.

- NEVER touch a disk on a timer: regular work runs only while a signed-in
  person is there.
- ALWAYS work in small background batches that can stop at any photo and
  resume, and show a useful early result that improves with every batch.
- ALWAYS keep little per photo on disk and in memory. NEVER hold the vectors of
  the whole library in memory, and NEVER rebuild everything for one new photo.
- ALWAYS take the small method that is nearly as good over the large one that is
  slightly better, and state the measured difference.

## Compatibility rules

- Do not remove legacy `similarityHash` or face-api descriptor support.
- Compare embeddings only when model, revision, and dimensions match.
- Preserve JSON field omission, ordering, timestamps, exit codes, and file
  naming unless an accepted contract authorizes a change.
- New Go features are plain function calls inside the server; do not use
  runtime `.so` loading or a Go plugin registry.
- A plugin service is configured by its base URL alone and declares the rest in
  its own `GET /plugin.json`; plugins declare field paths, they never ship a
  mapper module (`ARCHITECTURE.md`, Extension model).

## Commands

```sh
make prepare
make build
make test
make test-all
make right
```

The fast inference suite excludes real model adapters. `make test-all` and
`make image-test` are required before release. Run model and image gates
sequentially. Runtime checks limit the gallery to 512 MiB and the inference
app to 3 GiB.

Edit `reveries.config.schema.json` directly. Reference checkouts outside
this repository are read only.

## Deployment

The server builds its own images: its `deploy` command fetches `master` and runs
`make image-reveries` and `make image-inference` there.

- NEVER build or publish images on GitHub, and NEVER name them in a deploy step
  or wait for them. ALWAYS name the commit on `master` whose tests passed.
- ALWAYS call a version live only when `/about` on the site shows its commit: a
  build that fails on the server leaves the old version running.
