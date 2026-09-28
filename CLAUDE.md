# CLAUDE.md

Reveries is a HomeGallery fork under an active backend migration. Preserve the
HomeGallery file formats, CLI behavior, React frontend, and existing
`@home-gallery/*` TypeScript packages until differential Go parity is proven.

## Current topology

- `packages/*`: Node 22.23.2 / pnpm 10.14.0 behavior oracle.
- `packages/webapp`: React 19, Tailwind 4, Vite; remains the frontend.
- `inference-api`: Python 3.13 FastAPI inference services managed with
  uv/`pyproject.toml`. One codebase, two deployables: embeddings, and objects
  plus faces.
- `go`: Go gallery backend and CLI port; added incrementally behind parity
  fixtures.
- `specs`: accepted component contracts and migration gates.

The pipeline remains index → extract → database → server. Inference is an HTTP
boundary used by extraction and semantic query preparation. The Python services
own SigLIP, object detection, and face descriptors.

## Compatibility rules

- Do not remove legacy `similarityHash` or face-api descriptor support.
- Compare embeddings only when model, revision, and dimensions match.
- Preserve JSON field omission, ordering, timestamps, exit codes, and file
  naming until a differential test authorizes a change.
- Go extensions are normal compiled packages registered in deterministic
  order; do not use runtime `.so` loading.
- A plugin service is configured by its base URL alone and declares the rest in
  its own `GET /plugin.json`; plugins declare field paths, they never ship a
  mapper module (`specs/3/2`).
- Keep the TypeScript oracle frozen except for deterministic instrumentation or
  a proven bug fix recorded in `BUGS.md`.

## Commands

```sh
make prepare
make build
make test
make test-all
make right
```

The fast inference suite excludes real model adapters. `make test-all` and
image tests are required before release but currently exceed this host's safe
capacity.

Generated root config files come from package schemas. Edit the package schema
first, then regenerate. Reference checkouts outside this repository are read
only.
