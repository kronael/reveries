# CLAUDE.md

Reveries is a HomeGallery fork with a native Go backend and CLI. Preserve the
HomeGallery persisted formats, CLI behavior, React frontend, and the
browser-facing `@home-gallery/webapp` package ID.

## Current topology

- `packages/webapp`: React 19, Tailwind 4, Vite; the retained frontend.
- Node 22.23.2 and pnpm 10.14.0 are build and test tools, not a product runtime.
  The webapp owns its API types and uses the server query routes.
- `inference-api`: Python 3.13 FastAPI inference services managed with
  uv/`pyproject.toml`. One FastAPI app mounts the `embeddings` sub-app at
  `/embeddings` and the `vision` (objects plus faces) sub-app at `/vision`.
- `go`: native gallery backend and CLI.
- `specs`: accepted component contracts and migration gates.

The pipeline remains index → extract → database → server. Inference is an HTTP
boundary used by extraction and semantic query preparation. The Python services
own SigLIP, object detection, and face descriptors.

## Code rule

All code is minimal, trivial to read, plainly structured, and tested. A design
that needs clever code is the wrong design: cut scope before adding mechanism.

## Compatibility rules

- Do not remove legacy `similarityHash` or face-api descriptor support.
- Compare embeddings only when model, revision, and dimensions match.
- Preserve JSON field omission, ordering, timestamps, exit codes, and file
  naming unless an accepted contract authorizes a change.
- Go extensions are normal compiled packages registered in deterministic
  order; do not use runtime `.so` loading.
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

`reveries.config.schema.json` is generated from `schema/base.schema.json`, the
other `schema/*.schema.json` fragments, and `packages/webapp/webapp.schema.json`.
Edit those sources, then run `pnpm build:config`. Reference checkouts outside
this repository are read only.
