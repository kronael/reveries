# Reveries

Reveries is a self-hosted photo and video gallery derived from
[HomeGallery](https://github.com/xemle/home-gallery). It keeps HomeGallery's
file-based data formats and React browser while providing a native Go backend
and CLI plus local SigLIP text-to-image search.

## Architecture

- `go/cmd/reveries` owns the CLI, index, extraction, database, server, export,
  fetch, cast, and plugin-service integration.
- `packages/webapp` is the React 19 and Vite frontend. The other retained
  `@home-gallery/*` packages are browser support libraries.
- `inference-api` is the Python 3.13 FastAPI service for SigLIP embeddings,
  object detection, and face descriptors. It produces separate embeddings and
  vision processes from one codebase.
- `tests/e2e` contains independent HTTP, browser, and whole-flow tests.

Node is required to build and test the browser. It is not part of the product
runtime. The runtime image contains the Go executable, the built webapp, media
tools, schemas, examples, and license notices.

The pipeline is index → extract → database → server. `reveries run import`
runs the first three stages for configured sources. The server can import on
startup and watch sources for later changes.

## Development

Use Node 22.23.2, pnpm 10.14.0, Go 1.27.2, and the Python version managed by
`uv`:

```sh
make prepare
make build
make test
make right
```

`make test` runs independent harness, Go, browser-package, inference, and
migration tests. `make test-all` adds component tests, the disposable local
whole-flow test, and real-model inference tests. Those checks need more time,
memory, media tools, and browser dependencies than the fast suite.

The root `reveries.config.schema.json` is generated. Its sources are
`schema/base.schema.json`, the other `schema/*.schema.json` fragments, and
`packages/webapp/webapp.schema.json`:

```sh
pnpm build:config
```

## Configuration

The default configuration file is `reveries.config.yml`. Set `REVERIES_CONFIG`
to select another file. `reveries.config-example.yml` is a minimal starting
point; `reveries.config.schema.json` is the complete contract.

An instance normally keeps its photos, configuration, indexes, database,
events, and extracted storage under one directory:

```yaml
sources:
  - dir: /srv/data/reveries_dev/photos
    index: /srv/data/reveries_dev/photos.idx
storage:
  dir: /srv/data/reveries_dev/storage
database:
  file: /srv/data/reveries_dev/database.db
events:
  file: /srv/data/reveries_dev/events.db
extractor:
  apiServer:
    url: http://127.0.0.1:49180
server:
  host: 127.0.0.1
  port: 49179
  openBrowser: false
webapp:
  title: Reveries
```

HomeGallery database/index/event/storage formats, `similarityHash`, and legacy
face-api descriptors remain supported. Embeddings are compared only when their
model, revision, and dimensions match.

## Containers

The root `Dockerfile` is the canonical native runtime image.
`inference-api/Dockerfile` builds both inference deployables:

```sh
make image
```

The default image names are `reveries:local` and
`reveries-inference:local`. The checked-in Compose file uses host networking,
stores data at `/srv/data/reveries_dev`, exposes Reveries on
`127.0.0.1:49179`, embeddings on `127.0.0.1:49180`, and vision on
`127.0.0.1:49181`.

```sh
REVERIES_DATA=/srv/data/reveries_dev docker compose up -d \
  inference-embeddings reveries
docker compose --profile extraction run --rm extract
```

The inference services are optional. Without them, gallery browsing and the
native pipeline still work, while ML-backed features are unavailable.

## Plugins

A plugin is an HTTP service configured by base URL. It declares its name,
version, capabilities, hooks, and field mappings through `GET /plugin.json`;
it does not ship a mapper module. See
[the plugin service contract](specs/3/2-plugins-as-microservices.md).

## Tests

The Playwright suite can target an existing server or launch a disposable
native flow:

```sh
REVERIES_URL=http://127.0.0.1:49179 make e2e
make e2e-local
```

See [tests/e2e/README.md](tests/e2e/README.md) for the environment and fixture
contracts.

## Project records

- [specs/index.md](specs/index.md) lists accepted design documents.
- [BUGS.md](BUGS.md) is the open defect queue.
- [USELESS.md](USELESS.md) records the case against the project.
- [INSTALL.md](INSTALL.md) covers installation.
- [docs/MIGRATION.md](docs/MIGRATION.md) covers migration from MobileNet
  similarity data to SigLIP embeddings.

## License and attribution

Reveries is GPL-3.0-only. It retains HomeGallery's MIT-licensed work and
attribution to Sebastian Felis; see [LICENSE](LICENSE), [NOTICE](NOTICE), and
[licenses/homegallery-MIT.txt](licenses/homegallery-MIT.txt).
