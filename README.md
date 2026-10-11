# Reveries

Reveries is a self-hosted photo and video gallery forked from HomeGallery, with a React browser app and local inference services.

A **file index** records source files. **Storage** holds extracted metadata and previews.
The **database** is a compressed JSON catalogue. An **event log** records manual tags.
An **embedding** is a numeric vector used to compare images or match a text query to images.

## What works in this checkout

The main checkout is the documentation baseline, reviewed on 2026-10-11 at `3f964db2cbc353d2b92387340afb271804cbcad1`.
Unmerged worktrees and proposed specifications do not define the running product.

- The [React app](packages/webapp/src/AppRoutes.tsx) provides a media stream, search, years, tags, maps, and an image/video viewer.
- The [Node CLI](packages/cli/src/index.js) indexes files, extracts previews and metadata, builds the database, and exports derived data.
- The [Node server](packages/server/src/app.js) defines the behavior reference for query, event, source-download, plugin-status, and browser APIs.
- The [Go executable](go/cmd/gallery/main.go) serves an existing database, storage files, events, and the React bundle. Its only command is `serve`.
- The [Python services](inference-api/services.py) compute SigLIP embeddings, object detections, and face descriptors over HTTP.

The root [Compose file](docker-compose.yml) selects the Go server. That selection does **not** establish full Go parity.
The Go executable ignores database `q=` filters and `server.auth`. It lacks `/text-embed`, plugin status, database trees, and original-source routes.
It also loads the database only at startup and does not apply tag events to its database response.
Go is the product server. Node remains the batch runtime and TypeScript parity reference.
Missing product APIs require Go implementation and verification. See [runtime boundaries](ARCHITECTURE.md#http-boundaries) and [known defects](BUGS.md).

## Browsing and search

Open a thumbnail to inspect an image or play a video. Use Years, Tags, Videos, or Map to narrow the view.
Edit mode applies tags to selected media. The viewer provides details, annotations, similarity search, and a shareable URL.
The [screen reference](SCREENS.md) covers each control, overlay, keyboard shortcut, and failure state.

Browser free text requests a text embedding through the gallery, then ranks compatible image vectors locally.
The Node reference implements that proxy. The current Go product server does not.
The Node database API requires an explicit `semantic:` term for semantic search. Bare API text searches metadata.
Structured browser filters can run over loaded entries even with the limited Go server.
[Query syntax](QUERIES.md) lists every supported field, operator, function, and runtime difference.
[Query paths](ARCHITECTURE.md#query-paths) explain where each form runs.

Face search compares descriptors from a selected face. It does not name people or manage person albums.
Manual tags do not alter original files. [Product flows](FLOWS.md) explain persistence and the separate metadata export command.

## Start from source

Use GNU Make, Node `22.23.2`, pnpm `10.14.0`, Python `3.13`, uv, and a Go toolchain that meets `go.mod`.
The Go module declares `1.25.12` as its minimum version. Check [toolchain issues](BUGS.md) before release.
The versions and commands come from [package.json](package.json), [go.mod](go/go.mod),
[Makefile](Makefile), and the [inference Makefile](inference-api/Makefile).

```sh
make prepare
make build
make -C go prepare
make -C go build
node gallery.js --help
```

Root `make build` runs every pnpm workspace build, including the React webapp, and compiles the Python sources.
It does not build Go. The Go target builds `go/dist/gallery` and `go/dist/parity` separately.
Create the configuration and run the index, extract, and database stages in [INSTALL.md](INSTALL.md).
That guide includes a standalone Go launch with absolute host paths and `GALLERY_WEBAPP_DIR`.
It also configures Node batch jobs, inference services, and checks for the actual output.
`make image` builds **three image tags**: `reveries-gallery:local`, `reveries-go:local`, and `reveries-inference-api:local`.
The Go image takes its webapp bundle from the Node image. Image builds need network access and model-download capacity.

For frontend development, use [packages/webapp/README.md](packages/webapp/README.md).
For inference development and model setup, use [inference-api/README.md](inference-api/README.md).

## Constraints and tradeoffs

Flat files avoid a separate database service. Both servers and the browser load catalogue data into memory.
Embedding vectors increase catalogue transfer and memory use. Search scans compatible entries without a separate vector-index service.
There is no supported library-size or search-quality guarantee in this documentation.

Inference uses local model files, but the whole application is not automatically offline.
The map fetches OpenStreetMap tiles. Extraction can call a configured reverse-geocoding service.
Review [network and trust boundaries](ARCHITECTURE.md#network-and-trust) before choosing a deployment.

Extraction can log failures and still exit zero. Existing artifacts can mask incomplete inference.
The Node image uses `npm install` despite the pnpm lockfile, so image dependencies are not fully locked.
The Go cutover and real-model quality checks remain incomplete. See [verification gates](ARCHITECTURE.md#verification-gates).

Collections, an MCP gallery server, caption generation, and a plugin dashboard are **proposed or deferred**, not current React features.
[Specifications](specs/index.md) describe intent. Some problem statements describe a different source snapshot.
Check implementation links before treating any spec claim as current behavior.

## License and attribution

Reveries is distributed under **GPL-3.0-only**. See [LICENSE](LICENSE) for the GNU General Public License, version 3.
Reveries builds on [HomeGallery](https://github.com/xemle/home-gallery), created and maintained by Sebastian Felis ([xemle](https://github.com/xemle)).
The upstream copyright and MIT permission notice remain in [licenses/homegallery-MIT.txt](licenses/homegallery-MIT.txt).
Existing upstream package declarations and file notices retain their source licenses.
Diagram sources and screenshot media credits appear in [NOTICE](NOTICE).
The `@home-gallery/*` package names and file-format identities remain part of this checkout.
The installation examples set the browser title to Reveries. Some hardcoded loader labels still use the upstream name.

## How to read this

- [INSTALL.md](INSTALL.md) explains how to configure, populate, serve, and check an instance.
- [ARCHITECTURE.md](ARCHITECTURE.md) explains runtime boundaries, formats, query execution, plugins, and verification gates.
- [Architecture diagram](docs/architecture.html) shows the current processes and data paths in a standalone HTML file.
- [Screens](SCREENS.md) documents every React route, overlay, control, and important state.
- [Flows](FLOWS.md) follows visitor and operator tasks through persistence and failure outcomes.
- [Queries](QUERIES.md) defines executable search fields, operators, functions, ordering, plugins, and errors.
- [Inference API](inference-api/README.md) defines model services, requests, responses, and local development.
- [Embedding migration](docs/MIGRATION.md) explains how to add SigLIP data without deleting legacy similarity data.
- [Webapp development](packages/webapp/README.md) covers Vite, proxy configuration, and browser state.
- [Specs](specs/index.md), [BUGS.md](BUGS.md), and [USELESS.md](USELESS.md) contain design proposals, recorded defects, and the case against further investment.
