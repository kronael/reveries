# Reveries architecture

Reveries stores a gallery as files. One native Go executable owns the CLI,
pipeline, server, and in-process MCP endpoint. A React application provides the
browser interface. Python provides local model inference through HTTP.

The [diagram](docs/architecture.html), [screens](SCREENS.md),
[flows](FLOWS.md), [visual design](DESIGN.md), and [query language](QUERIES.md)
complement this reference.

## Runtime ownership

| Component | Responsibility | Source |
| --- | --- | --- |
| Go executable | Configuration, CLI dispatch, indexing, extraction, database creation, imports, source watching, exports, fetch, cast, server, and MCP | [CLI dispatch](go/cmd/reveries/cli.go), [server](go/cmd/reveries/main.go) |
| Go internal packages | File formats, native media pipeline, queries, events, exports, extensions, and HTTP contracts | [packages](go/internal) |
| React application | Routes, lists, viewer, search, tags, maps, durable collections, and browser caches | [routes](packages/webapp/src/AppRoutes.tsx), [application context](packages/webapp/src/AppContext.tsx) |
| Browser support packages | `@home-gallery/events`, `@home-gallery/logger`, `@home-gallery/plugin`, `@home-gallery/query`, and `@home-gallery/types` | [workspace packages](packages) |
| Python inference | SigLIP image and text vectors, object detection, and face descriptors | [application profiles](inference-api/main.py), [service definitions](inference-api/services.py) |

Node and pnpm build and test the React application and its browser packages.
They are not product runtime processes. The [runtime image](Dockerfile) contains
the Go executable, built browser files, native media tools, schemas, examples,
and license notices.

The Python codebase produces two deployment profiles. `embeddings_app` loads
SigLIP. `vision_app` loads the object and face adapters. The
[Compose file](docker-compose.yml) starts them as separate processes so the
gallery can keep text search available without loading the vision models.

## Planned serving model

The [page view cache contract](specs/3/5-page-view-cache.md) defines the
accepted serving design. Python owns ML orchestration. Go owns HTTP,
authentication, media serving, query semantics, and cache synchronization.
The frontend supplies input and renders the resulting pages.

One local SQLite file per gallery stores parsed records and calculated view
blocks. A cache hit reads the saved page through a short transaction. Views
provide affected-scope detection and calculation through one shared
interface. They do not own separate scanners or caches.

Directory and date nodes are logical scopes within that file. Dirty scopes
receive partial updates. A restart serves the last valid cache while source
verification runs in the background. Directory mtimes do not detect edits to
existing file contents, so the background sweep checks file stamps too.

The runtime currently serves loaded catalogue generations. SQLite serving
and the thin frontend are planned work. The CLI and source file formats keep
their declared contracts.

## Native data pipeline

The pipeline is index → extract → database → server.

1. `index` walks source directories and creates or updates source indices.
2. `extract` reads indices and writes content-addressed previews and metadata.
3. `database create` groups media with sidecars and writes the catalogue.
4. `serve` reads the catalogue, projects events, and serves the browser.

[`reveries run import`](go/cmd/reveries/cli_import.go) runs the first three
stages for configured sources. The server can run the import on startup and
watch source directories when `server.importSources` and
`server.watchSources` enable those actions. The
[source watcher](go/internal/pipeline/import.go) polls a stable source
fingerprint, waits for a quiet period, keeps changes that occur during an
import, and retries a failed import.

The extractor uses ExifTool, FFmpeg, FFprobe, ImageMagick, libvips, and native
Go image operations. It can also call registered HTTP services. The
[pipeline](go/internal/extractor/pipeline.go) publishes cache updates only for
successful entries and returns a nonzero command result when a stage fails.

Source media remain separate from derived storage. A preview is not an
original-file backup. `files[]` records each source reference. Sidecars group
related source files. Durable albums and slideshows use collection events and
do not change sidecar grouping.

## Persisted contracts

Reveries keeps the HomeGallery formats that existing libraries and browsers
read.

| Data | Representation | Native owner |
| --- | --- | --- |
| Source index | Gzipped JSON with a `home-gallery/fileindex` type, timestamps, base path, and ordered entries | [index package](go/internal/index) |
| Gallery database | Gzipped JSON object with `type`, `created`, and `data[]` | [database builder](go/internal/database/build.go) |
| Event log | NDJSON with a `home-gallery/events@1.0` header and one event per later line | [event file](go/internal/events/file.go), [event JSON](go/internal/events/json.go) |
| Storage artifact | SHA-1 path split into two directory pairs, followed by the remaining ID and suffix | [storage path](go/internal/storage/storage_path.go) |
| Extraction failures | `extraction-failures.ndjson` under storage | [extractor pipeline](go/internal/extractor/pipeline.go) |

Database entries contain identity, type, date, dimensions, previews, source
files, and mapped metadata. Optional fields stay absent when no source value
exists. The native mapper preserves the legacy `similarityHash`, maps SigLIP
data to `semanticEmbedding`, and keeps legacy face descriptors. A missing face
model means `face-api` to the browser. See the
[database mapper](go/internal/database/build.go) and the
[face omission test](go/internal/database/faces_test.go).

A semantic vector uses this shape:

```json
{
  "schema": 1,
  "model": "siglip",
  "version": "google/siglip-base-patch16-256@<revision>",
  "dimensions": 768,
  "encoding": "float32",
  "data": []
}
```

The native SigLIP adapter includes the checkpoint revision in `version`.
Semantic and similar-image comparisons require equal model identity, equal
version identity, and equal dimensions. External services must give `version`
the same complete identity. The comparison code does not infer a revision from
a separate field. See the [SigLIP identity](inference-api/siglip.py),
[server comparison](go/internal/server/semantic.go), and
[browser comparison](packages/webapp/src/plugin/similarQueryPlugin.ts).

Reveries uses SHA-1 where the persisted HomeGallery contract requires it. It
does not use that hash as a security primitive. The
[compatibility hash](go/internal/common/hash.go) also preserves Node string
byte behavior. The database builder preserves stable entry ordering, field
omission, and hashes. CLI contract fixtures pin output, exit codes, filenames,
and side effects in [commands.json](tests/fixtures/contracts/commands.json).

## HTTP server

Paths in this table are relative to `server.prefix`. The native server mounts
health checks outside the authentication gate and mounts application routes
behind one Basic-auth middleware.

| Request | Behavior | Source |
| --- | --- | --- |
| `GET /` and browser routes | Injects browser configuration and the first visible entries, then serves the React application | [webapp handler](go/internal/server/webapp.go), [main routes](go/cmd/reveries/main.go) |
| `GET /api/database.json` | Applies user filters and `q`, then applies `offset` and `limit` | [database handler](go/cmd/reveries/main.go) |
| `GET /api/database/tree/:hash` | Serves content-addressed tree objects for browser cache sync | [tree handler](go/cmd/reveries/tree.go) |
| `GET /files/<artifact>` | Serves a regular file below storage with path checks and range support | [file handler](go/cmd/reveries/main.go), [secure file helper](go/internal/server/serve_file.go) |
| `GET /api/sources` | Lists downloadable sources and serves allowed originals | [source handler](go/cmd/reveries/sources.go) |
| `POST /text-embed` | Validates JSON and proxies the request to the configured embeddings service | [text proxy](go/internal/server/text_embed.go) |
| `GET /api/plugins.json` | Reports compiled extensions and HTTP service status | [plugin handler](go/cmd/reveries/plugins_http.go) |
| `GET /api/events.json` | Returns the event log as JSON | [event handler](go/cmd/reveries/events.go) |
| `POST /api/events` | Validates and accepts one idempotent event | [event handler](go/cmd/reveries/events.go), [acceptance](go/internal/events/accept.go) |
| `GET /api/events/stream` | Sends event and database reload messages through SSE | [event stream](go/cmd/reveries/events.go) |
| `/api/collections*` | Lists, reads, replaces, and deletes durable collections | [collection handlers](go/cmd/reveries/collections.go) |
| `POST /mcp` | Serves the stateless in-process MCP endpoint | [MCP handler](go/cmd/reveries/mcp.go) |
| `/health`, `/ready` | Reports process health and loaded-state readiness | [health handlers](go/cmd/reveries/main.go) |

The server supports TLS files, route prefixes, compression, CORS, source
downloads, static browser assets, database trees, and safe byte ranges. It
watches the database and event files. A successful replacement creates one
new generation, replays events, rebuilds collections, and tells open browsers
to reload. A failed replacement keeps the last valid generation and makes
`/ready` report the failure. See [reload logic](go/cmd/reveries/reload.go) and
[generation state](go/cmd/reveries/state.go).

## Authentication and access scope

The server supports Basic authentication, IPv4 allow and deny rules, a public
query filter, and per-user query filters. With no configured users, the server
allows every request. The development example is therefore an open instance.
See [authentication](go/internal/server/auth.go) and
[user filters](go/internal/server/user_filter.go).

The authentication gate covers the browser, APIs, files, source downloads,
text embedding, collections, and MCP. Health and readiness checks remain open.
Query filters constrain entry queries and derived trees. They are not tag or
source-path access-control lists.

Reveries does not implement OAuth, tag-path access control, or captions. Basic
authentication and query filters define the current access scope.

The browser requests OpenStreetMap tiles for maps. Optional reverse geocoding
also uses its configured network URL. Python inference has no gallery auth
layer, so operators must keep inference services on a private address.

## Events and durable collections

Tag edits and collection changes share the event log. Event acceptance uses a
file lock, validates the full event, rejects an ID with different content, and
treats an identical retry as success without a second append. The server
reprojects entries and collections before it publishes the accepted event.

Collections have an ID, name, kind, and ordered `entryIds`. The kind is
`album` or `slideshow`. A `putCollection` event replaces the named collection
without moving it in the saved collection order. A `deleteCollection` event
removes it. Projection preserves member order and permits a missing media ID
so a source removal does not rewrite the collection. See the
[collection projection](go/internal/events/collections.go).

The React collection editor selects, removes, and reorders members. Playback
skips missing entries and follows the saved order. Static exports include
collections but disable mutation. See the
[collection editor](packages/webapp/src/collections/CollectionEditor.tsx),
[player](packages/webapp/src/collections/CollectionPlayer.tsx), and
[static exporter](go/internal/export/static.go).

## In-process MCP

The Go server exposes eight MCP tools through the same authenticated and
prefixed route tree as the REST API.

| Tool | Result |
| --- | --- |
| `search` | Runs the gallery query language and removes vector payloads |
| `get_entry` | Returns one full-ID entry without vector payloads |
| `tag` | Adds or removes one tag through the durable event API |
| `put_collection` | Replaces an album or slideshow with ordered members |
| `delete_collection` | Deletes one collection |
| `list_collections` | Lists collections in saved order |
| `get_collection` | Returns one collection and ordered member IDs |
| `plugins` | Reports compiled and HTTP service status |

The MCP handler calls the internal REST routes. It therefore keeps auth,
prefix, user-filter, validation, and persistence behavior in one path. It is
stateless and returns JSON responses. See [MCP registration](go/cmd/reveries/mcp.go).

## Query paths

The browser and server share query syntax but add different plugins.

- Browser bare text becomes a semantic comparison. The browser asks the
  gallery `/text-embed` route for one text vector and ranks loaded entries.
- Native API bare text searches flattened entry metadata.
- An explicit `semantic:"text"` term makes the native API request a text
  vector and rank server-side entries.
- Similar-image and face terms are browser-only because they depend on route
  context and loaded seed entries.

The [query reference](QUERIES.md) lists fields, operators, functions, quoting,
ordering, and runtime differences. The native query path rejects unknown
comparison keys and operators with HTTP 400. The browser keeps the
`@home-gallery/query` behavior that logs an unsupported expression and uses a
match-all clause for that expression.

Normal browser lists default to descending date order. Year lists default to
ascending date order. Known native order keys and count orders default to
descending order. Equal values use the entry date as the compatible tie
breaker. See [native ordering](go/internal/query/order_by.go) and
[browser defaults](packages/webapp/src/plugin/defaultQueryPlugin.ts).

## Extension model

Go extensions are compiled packages. They register extractor, database, or
query behavior in deterministic dependency and order sequence. The process
does not load runtime `.so` files or backend JavaScript modules. See the
[compiled registry](go/internal/plugins/compiled.go) and
[dependency resolver](go/internal/plugins/resolve.go).

An HTTP plugin is configured by base URL. Reveries fetches `GET /plugin.json`
and each declared extraction schema. The descriptor declares capabilities,
artifact suffixes, media types, hooks, dependencies, and destination field
paths. A service does not ship a mapper module. See the
[service loader](go/internal/plugins/service.go).

Extraction sends a JPEG preview to `/extract?capability=<name>`. Reveries
validates the JSON response before it writes the artifact. Database mapping
copies only declared source fields to declared destinations. Missing source
fields remain absent. `GET /api/plugins.json` and `reveries plugin list` read
the same registry catalogue.

## Browser state

The server injects `window.__homeGallery`. React seeds the first entries, then
tries an IndexedDB tree sync. The browser falls back to paged database JSON if
tree sync fails. Events load separately and the SSE stream applies later
events or triggers database reload. See [database loading](packages/webapp/src/init/useLoadDatabase.ts),
[event loading](packages/webapp/src/init/useLoadEvents.ts), and
[offline cache](packages/webapp/src/offline/index.ts).

Local storage keeps search context, edit selection, and viewer preferences.
IndexedDB keeps catalogue trees. Tag dialogs and collection editors keep
unsaved drafts in component memory. Failed saves stay visible and offer a
retry. Neither browser store is a durable write queue.

## Source contracts and recorded evidence

Source contracts define behavior. Tests record evidence for one revision and
environment. A passing test does not state that an image is deployed or that a
release has final acceptance.

| Command | Source-defined scope |
| --- | --- |
| `make test` | Harness units, race-enabled Go units, browser-package units, model-free Python units, and migration tests |
| `make test-components` | Mounted React component tests |
| `make e2e-local` | Four disposable whole flows with a fresh import, auth, prefix, source watch, static exports, collections, MCP, restart, and browser checks |
| `make test-all` | Build, fast tests, component tests, disposable whole flows, real-model tests, and the model pipeline |
| `make right` | Go vet, staticcheck, vulnerability scan, React type and build checks, and Python type checks |
| `make image-test` | Runtime and inference image checks through the image harness |

The current recorded evidence is 16 race-tested Go packages, 32 fast Python
tests, 32 mounted component tests, and all 4 disposable whole flows passing.
These counts describe test results for this source state. They do not expand
the source-defined scope above.

See the [root Makefile](Makefile), [whole-flow runner](tests/e2e/run-local.sh),
[four flow cases](tests/e2e/specs/local-flow.spec.js), and
[image targets](scripts/image.mk). Runtime image checks enforce 512 MiB for
the gallery and 2 GiB for each inference profile. The
[Ansible role](deploy/ansible/README.md) manages the development deployment.

## Architectural decisions

### Files remain the durable store

The catalogue, indices, artifacts, events, and collections remain portable
files. This avoids a database service. Operators must back up the related files
as one coherent set.

### One process owns product behavior

The Go executable owns the CLI, pipeline, server, and MCP endpoint. This keeps
configuration, query behavior, event acceptance, and shutdown in one native
runtime.

### Model work stays behind HTTP

Python owns the model libraries and weights. The HTTP boundary keeps those
dependencies out of the gallery process and lets embeddings and vision use
different memory profiles.

### Extensions stay explicit

Compiled Go extensions provide trusted in-process behavior. URL-only services
provide isolated extraction. Reveries rejects executable mapper modules from
remote services.
