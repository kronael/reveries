# Reveries

Reveries is a self-hosted photo and video gallery derived from
[HomeGallery](https://github.com/xemle/home-gallery). It keeps the existing
file-based indexing, extraction, database, server, and React browser workflow,
and adds local SigLIP text-to-image search.

The repository is currently in a migration checkpoint:

- `packages/*` is the pinned TypeScript behavior oracle.
- `ml-api/` is the standalone Python 3.13 FastAPI inference service.
- the gallery backend and CLI are being ported to Go against differential
  fixtures; React remains the frontend.
- extensions will be ordinary Go packages linked into one deterministic
  registry. Runtime Go `.so` loading is not part of the portable contract.

Do not treat this checkpoint as a release. The lightweight Python and semantic
query tests pass, but the production ML image and full extraction path have not
been exercised on this host because available memory is insufficient.

## Development

The TypeScript oracle is pinned to Node 22.23.2 and pnpm 10.14.0. Python
dependencies are locked by uv.

```sh
make prepare
make build
make test
```

Start the ML service during development:

```sh
cd ml-api
uv run uvicorn main:app --host 127.0.0.1 --port 3001
```

The gallery extractor defaults to `http://127.0.0.1:3001`. The gallery server
proxies text-embedding requests through its own route, so the ML service does
not need a public port.

The ML API retains the extractor-facing routes:

- `GET /health`
- `GET /ready`
- `POST /embeddings`
- `POST /text-embed`
- `POST /objects`
- `POST /faces`

See [the Python boundary spec](specs/1/1-python-ml-api.md),
[the Go port spec](specs/2/1-go-gallery-port.md), and
[the migration guide](docs/MIGRATION.md).

## Data and deployment

Persistent project data belongs below `/srv/data/reveries/`. Compose builds
local gallery and ML images and exposes only the gallery on port 3000. Image
build and deployment are still verification gates, not completed release work.

## License and attribution

MIT. Reveries retains attribution to HomeGallery and its author Sebastian
Felis; see [LICENSE](LICENSE).
