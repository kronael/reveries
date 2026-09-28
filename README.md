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

## Running it

Two images. The gallery is a Go binary that serves the React build and the
HTTP API; the ML service is a Python process that owns the models. The gallery
runs without the ML service — semantic search, object detection and faces are
simply absent.

```sh
make image                        # builds both images
```

An instance is a directory holding its own configuration and data:

```sh
DIR=/srv/data/reveries_dev
mkdir -p $DIR/photos $DIR/config
```

Write `$DIR/config/gallery.config.yml` with container paths, because the
directory is mounted at `/srv/data/reveries` inside the container. Relative
paths in a configuration resolve against the configuration file's own
directory, not the working directory:

```yaml
sources:
  - dir: /srv/data/reveries/photos
    index: /srv/data/reveries/photos.idx
storage:
  dir: /srv/data/reveries/storage
database:
  file: /srv/data/reveries/database.db
events:
  file: /srv/data/reveries/events.db
server:
  host: 0.0.0.0
  port: 3000
```

Put photos in `$DIR/photos` and build the gallery. Indexing, extraction and
database building are still the TypeScript CLI — the Go binary serves, it does
not yet build:

```sh
RUN="docker run --rm -u $(id -u):$(id -g) -v $DIR:/srv/data/reveries \
  -e GALLERY_CONFIG=/srv/data/reveries/config/gallery.config.yml"

$RUN reveries-gallery:local index -d /srv/data/reveries/photos \
  -i /srv/data/reveries/photos.idx
$RUN reveries-gallery:local extract
$RUN reveries-gallery:local database
```

Check the result rather than the exit status. Extraction reports success even
when every ML call fails, so a gallery can look complete and carry no AI data
at all:

```sh
find $DIR/storage -name '*-image-preview-*.jpg' | wc -l
```

Then serve it:

```sh
docker run -d --name reveries -p 49179:3000 \
  -u $(id -u):$(id -g) -v $DIR:/srv/data/reveries \
  reveries-go:local
```

The gallery is on http://localhost:49179.

### With the ML service

Semantic search needs `ml-api` reachable while extraction runs. `docker-compose.yml`
in the instance directory runs both; point extraction at it with
`GALLERY_API_SERVER=http://ml-api:3001` and re-run `extract`. Extraction skips
an entry whose embedding file already exists, so entries extracted without the
ML service do not gain embeddings until those artifacts are removed.

The ML service loads SigLIP, a detector and a face recogniser, and wants
roughly 4GB. Without that much memory it is OOM-killed and the gallery serves
without AI features.

### Checking a running gallery

```sh
cd tests/e2e && npm install
GALLERY_URL=http://localhost:49179 npx playwright test
```

The suite runs against whatever is already serving, so it holds for the Go
server, the TypeScript server, or a deployed instance. Give it `PARITY_URL` to
compare two servers byte for byte.

## License and attribution

MIT. Reveries retains attribution to HomeGallery and its author Sebastian
Felis; see [LICENSE](LICENSE).

The fork point is upstream commit `bb6c774` (2026-01-26): HomeGallery 1.20.0
plus its then-unreleased Vite webapp work. This is a shallow clone, so
upstream's history and changelog are not carried here — they are at
[xemle/home-gallery](https://github.com/xemle/home-gallery).
