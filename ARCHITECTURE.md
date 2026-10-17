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
| React application | Routes, loaded pages, viewer, search and tag panels, and maps | [routes](packages/webapp/src/AppRoutes.tsx), [application context](packages/webapp/src/AppContext.tsx) |
| Python inference | SigLIP image and text vectors, object detection, and face descriptors | [application](inference-api/main.py), [service definitions](inference-api/services.py) |

Node and pnpm build and test the React application.
They are not product runtime processes. The [runtime image](Dockerfile) contains
the Go executable, built browser files, native media tools, schemas, examples,
and license notices.

The Python codebase builds one app (`main:app`) that mounts sub-apps by name.
The `embeddings` sub-app, at `/embeddings`, loads SigLIP. The `vision`
sub-app, at `/vision`, loads the object and face adapters. The
[Compose file](docker-compose.yml) starts one `inference` service on port 49180.
`INFERENCE_APPS` lists the sub-apps to mount (default `embeddings,vision`). A
sub-app that is not listed is not mounted and its prefix answers 404, and its
models are not loaded. The root serves `/health` and `/ready`. Each sub-app
also serves its own `/health`, `/ready`, and plugin routes below its prefix.
Adapters load at application start. One lock per adapter protects model state
while worker threads keep the event loop free, so `/health` stays responsive.
A route outside a sub-app's capabilities returns 503 `capability_not_served`.

## Serving generations

Go prepares each catalogue generation with event projections, validated vector
metadata, thin items, and suggestion names. Reloads build the complete snapshot
before publishing it under the existing RW lock. Each request keeps one
snapshot through query execution and response projection.

The shared Go executor applies the query and user filter per request. Search
returns a page, suggestions aggregate the matching entries, and the entry route
returns metadata for one visible ID. HTML injects the first thin page and its
query. React handles rendering, page requests, selection, and gestures.

There is no separate page cache, query-result cache, or SQLite store in this
serving path. The semantic service client caches text embeddings.
The planned [SQLite view cache](specs/1/6-page-view-cache.md) is separate future
work. [Spec 1/7](specs/1/7-server-owned-search.md) records the serving contract,
performance evidence, and outstanding acceptance gaps.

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
related source files. Tags group entries independently of sidecar grouping.
`export meta` writes XMP sidecars. `fetch` can copy a gallery for a local
`serve` process; browsing requires a server.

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
model means `face-api` to the query executor. See the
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
Semantic and similar-image comparisons require equal model, version, optional
revision, and dimensions. Two absent revision fields match. A stored embedding
with a different identity fails the query with an error naming the entry and
both identities; an entry without an embedding does not match. A failed
embedding service fails the query, never returning the unranked library, and
the legacy `similarityHash` is never compared with a SigLIP vector. See the
[SigLIP identity](inference-api/siglip.py),
[vector compatibility](go/internal/query/vectors.go), and
[media queries](go/internal/server/media_query.go).

Reveries uses SHA-1 where the persisted HomeGallery contract requires it. It
does not use that hash as a security primitive. The
[compatibility hash](go/internal/common/hash.go) also preserves Node string
byte behavior. The database builder preserves stable entry ordering, field
omission, and hashes. CLI contract fixtures pin output, exit codes, filenames,
and side effects in [commands.json](tests/fixtures/contracts/commands.json).
Every row asserts the exact exit status of the built executable; help output
or a signal exit does not satisfy a command contract. The
[fixtures](tests/fixtures/contracts/fixtures.json) pin bytes, database IDs,
filenames and provenance without running Node. JavaScript exception strings,
malformed-input coercion, help wrapping and V8 internals outside persisted order
are oracle quirks, not format contracts.

Configuration, event append, database replacement, extraction and plugin output
fail closed. A failed operation keeps the last complete readable data or returns
a visible error, and a health response is not proof that batch work completed.

## HTTP server

Paths in this table are relative to `server.prefix`. The native server mounts
health checks outside the authentication gate and mounts application routes
behind one Basic-auth middleware.

| Request | Behavior | Source |
| --- | --- | --- |
| `GET /` and browser routes | Injects browser configuration, `searchQuery`, and a thin `searchPage`, then serves React | [webapp handler](go/internal/server/webapp.go), [main routes](go/cmd/reveries/main.go) |
| `GET /api/database.json` | Applies user filters and `q`, then applies `offset` and `limit` | [database handler](go/cmd/reveries/main.go) |
| `GET /api/search.json` | Runs search-mode queries and returns thin items, total, offset, limit, and date-order month offsets | [search handler](go/cmd/reveries/search.go) |
| `GET /api/suggest.json` | Returns visible tag, directory, year, place, video, and recent-tag suggestions | [suggestions](go/cmd/reveries/suggest.go) |
| `GET /api/entry/{id}` | Returns one visible entry without vector payloads, with ready tag queries | [entry handler](go/cmd/reveries/search.go) |
| `GET /files/<artifact>` | Serves a regular file below storage with path checks and range support | [file handler](go/cmd/reveries/main.go), [secure file helper](go/internal/server/serve_file.go) |
| `GET /api/sources` | Lists downloadable sources and serves allowed originals | [source handler](go/cmd/reveries/sources.go) |
| `POST /text-embed` | Validates JSON and proxies the request to the configured embeddings service | [text proxy](go/internal/server/text_embed.go) |
| `GET /api/plugins.json` | Reports compiled extensions and HTTP service status | [plugin handler](go/cmd/reveries/plugins_http.go) |
| `GET /api/events.json` | Returns the event log as JSON | [event handler](go/cmd/reveries/events.go) |
| `POST /api/events` | Validates and accepts one idempotent event | [event handler](go/cmd/reveries/events.go), [acceptance](go/internal/events/accept.go) |
| `GET /api/events/stream` | Sends event and database reload messages through SSE | [event stream](go/cmd/reveries/events.go) |
| `POST /mcp` | Serves the stateless in-process MCP endpoint | [MCP handler](go/cmd/reveries/mcp.go) |
| `/health`, `/ready` | Reports process health and loaded-state readiness | [health handlers](go/cmd/reveries/main.go) |

The routes work at `/` and behind a proxy that strips `/reveries/`, and
generated browser URLs stay relative. An unknown API route returns an API
error, not the index HTML.

The server supports TLS files, route prefixes, compression, CORS, source
downloads, static browser assets, and safe byte ranges. It
watches the database and event files. A successful replacement creates one
new generation with event projections and derived metadata. SSE tells open
browsers to refresh their loaded pages. A failed replacement keeps the last valid generation and makes
`/ready` report the failure. See [reload logic](go/cmd/reveries/reload.go) and
[generation state](go/cmd/reveries/state.go).

## Authentication and access scope

The server supports Basic authentication, IPv4 allow and deny rules, a public
query filter, and per-user query filters. With no configured users, the server
allows every request. The development example is therefore an open instance.
See [authentication](go/internal/server/auth.go) and
[user filters](go/internal/server/user_filter.go).

The authentication gate covers the browser, APIs, files, source downloads,
text embedding, and MCP. Static assets, health, and readiness checks remain
open. Query filters constrain search results, suggestions, individual entries,
and similarity seeds. They are not tag or source-path access-control lists.
RV83 in [BUGS.md](BUGS.md) records the wider file and tag-write access.

Reveries does not implement OAuth, tag-path access control, or captions. Basic
authentication and query filters define the current access scope. Facebook
sign-in ([spec 1/2](specs/1/2-facebook-sign-in.md)) and user filters as the
boundary for files and tag writes ([spec 1/1](specs/1/1-user-access.md), with
RV83's fix) are drafts.

Captioning stays out of scope while semantic retrieval clears its gate: held-out mean
Recall@5 above three times chance, with chance `min(5, corpus size) / corpus
size` per query, measured with real weights in
[the SigLIP model test](inference-api/tests/models/test_siglip.py).

The browser requests OpenStreetMap tiles for maps. Optional reverse geocoding
also uses its configured network URL. Python inference has no gallery auth
layer, so operators must keep inference services on a private address.

## Events and tags

Tag acceptance uses a file lock, validates the full event, rejects an ID with
different content, and accepts an identical retry without a second append.
The server reprojects entries before it publishes the accepted event through
SSE. Tags remain in `events.db`; source media stay unchanged.

The write boundary accepts only `addTag` and `removeTag`. Historical collection
records remain readable and retain their raw JSON on read and append.
Collection-only events do not stamp a photo with a colliding target ID.
Valid tags in mixed records still apply after unknown object-valued actions.
See [event acceptance](go/internal/events/accept.go),
[event JSON](go/internal/events/json.go), and
[history coverage](go/internal/events/history_test.go).

Source directories provide implicit groups through exact, case-sensitive
`path:` queries. They are derived from `files[].filename`, do not appear in
`tags`, and cannot be removed by a tag event. Query order defines the order
within a group. There is no separate collection model; renaming a tag means
retagging its members, and collection REST paths return 404.
The ordered-items player remains a tested module for the draft slideshow
contract in [spec 1/8](specs/1/8-slideshow.md); it has no current gallery route.

## In-process MCP

The Go server exposes four MCP tools through the same authenticated and
prefixed route tree as the REST API.

| Tool | Result |
| --- | --- |
| `search` | Runs the gallery query language and removes vector payloads |
| `get_entry` | Returns one full-ID entry without vector payloads |
| `tag` | Adds or removes one tag through the durable event API |
| `plugins` | Reports compiled and HTTP service status |

The MCP handler calls the internal REST routes. It therefore keeps auth,
prefix, user-filter, validation, and persistence behavior in one path. It is
stateless and returns JSON responses. It exposes tools only, and no source
configuration, original-file deletion, arbitrary event actions or filesystem
paths. See [MCP registration](go/cmd/reveries/mcp.go).

## Query paths

All gallery searches run in Go. Search and suggestion routes convert bare text
to a semantic comparison and default to descending date order. The database
API keeps bare text as flattened metadata search and preserves catalogue order
unless a query or plugin sets an order. MCP search uses that database contract.
An explicit `semantic:` term works on both paths.

Compiled similar-image and face plugins resolve their seeds inside the same
user-filtered generation. Hidden and missing seeds both yield no matches.
Unknown comparison keys and operators return HTTP 400. Other unsupported
constructs retain the limits recorded in [BUGS.md](BUGS.md).

The [query reference](QUERIES.md) defines syntax, ordering, vector identity,
model thresholds, and errors. See [search transforms](go/internal/server/search_query.go),
[query composition](go/internal/server/query_executor.go), and
[ordering](go/internal/query/order_by.go).

`GET /api/suggest.json?browse=home|<category>` pages the category strip, the
year sections (`offset`, `limit`, `around`) and the group rails (`section`).
Every row carries a distinct entry count and a complete ready `query`, scope,
section and group included, which the browser submits unchanged. A cover is at
most one visible still-image sample per row. Requests without `browse` keep the
suggestion response. See [browse projection](go/cmd/reveries/suggest.go).

## Extension model

Go extensions are compiled packages. They register extractor, database, or
query behavior in deterministic dependency and order sequence. The process
does not load runtime `.so` files or backend JavaScript modules. See the
[compiled registry](go/internal/plugins/compiled.go) and
[dependency resolver](go/internal/plugins/resolve.go).

An HTTP plugin is configured by base URL. Reveries fetches `GET /plugin.json`
and each declared extraction schema. The descriptor declares capabilities,
artifact suffixes, media types, hooks, dependencies, and destination field
paths. A service does not ship a mapper module. Remote descriptors bind only
the `extractor` and `database` hooks; `query` and `ui` hooks fail registration,
as do duplicate names or capabilities and the artifact suffixes the gallery
keeps for itself ([reserved suffixes](go/internal/plugins/artifacts.go)). A
configured service that fails to register stays visible in
`GET /api/plugins.json`, and a failed extraction leaves a failure manifest;
neither is skipped silently. See the
[service loader](go/internal/plugins/service.go).

Extraction sends a JPEG preview to `/extract?capability=<name>`. Reveries
validates the JSON response before it writes the artifact. Database mapping
copies only declared source fields to declared destinations. Missing source
fields remain absent. `GET /api/plugins.json` and `reveries plugin list` read
the same registry catalogue.

## Browser state

The URL owns the query. Matching `window.__homeGallery.searchQuery` and
`searchPage` values seed the first render. React keeps one contiguous loaded
window, appends or prepends pages on scroll, and uses `around` for viewer links.
The full entry request is separate from thin page items.

SSE refreshes the stream at its first visible offset and the viewer around its
current ID. Request cancellation and sequence checks prevent stale responses
from replacing current results. Selection lives in memory and covers only the
loaded window. Closing the Tag panel clears it; a reset drops absent IDs.

The editor and Details share one panel slot: a 400 px side panel on desktop and
a sheet on a phone. A shared viewer shows one visible entry and has no Home,
search, adjacent movement or query-expanding link.

Pending and failed tag events live in application memory across panel changes.
A retry sends the same event ID and targets. The server response clears a
successful request, and SSE refreshes projected tags. There is no durable
write queue. Local storage keeps only the annotation preference under
`gallery-single-view`. There is no browser catalogue, event replay, IndexedDB,
service worker, or offline mode.

See [application context](packages/webapp/src/AppContext.tsx),
[page loading](packages/webapp/src/api/usePage.ts), and
[tag writes](packages/webapp/src/panels/useTagWrites.ts).

## Source contracts and recorded evidence

Source contracts define behavior. Tests record evidence for one revision and
environment. A passing test does not state that an image is deployed or that a
release has final acceptance.

| Command | Source-defined scope |
| --- | --- |
| `make test` | Harness units, race-enabled Go units, browser utility units, model-free Python units, and migration tests |
| `make test-components` | Mounted React component tests |
| `make e2e-local` | Three disposable whole flows with fresh imports, auth, prefix, source watch, tags, MCP, restart, and browser checks |
| `make test-all` | Build, fast tests, server latency, component tests, disposable whole flows, real-model tests, and the model pipeline |
| `make right` | Go vet, staticcheck, vulnerability scan, React type, build, and browser size checks, and Python type checks |
| `make image-test` | Runtime and inference image checks through the image harness |

[Spec 1/7](specs/1/7-server-owned-search.md) records redesign measurements and
remaining gaps. Model, image, and deployed smoke gates remain release
requirements; local browser acceptance does not establish those results.
Go test and analysis commands use `./...`, so a new package enters the gate
without a Makefile edit. Expected IDs, bytes, selections and status codes come
from reviewed fixtures or product rules, never from Node or the function under
test. Acceptance requires a fresh frontend build, fresh and incremental imports,
clean images, a complete real-model data cycle, and browser flows with no
required skip.

See the [root Makefile](Makefile), [whole-flow runner](tests/e2e/run-local.sh),
[local flow cases](tests/e2e/specs/local-flow.spec.js), and
[image targets](scripts/image.mk). Runtime image checks enforce 512 MiB for
the gallery and 3 GiB for the inference app. The
[Ansible role](deploy/ansible/README.md) manages the development deployment.

## Architectural decisions

### Files remain the durable store

The catalogue, indices, artifacts, and events remain portable
files. This avoids a database service. Operators must back up the related files
as one coherent set.

### One process owns product behavior

The Go executable owns the CLI, pipeline, server, and MCP endpoint. This keeps
configuration, query behavior, event acceptance, and shutdown in one native
runtime.

### Model work stays behind HTTP

Python owns the model libraries and weights. The HTTP boundary keeps those
dependencies out of the gallery process. A deployment mounts only the
sub-apps it names, so it loads only their models.

### Extensions stay explicit

Compiled Go extensions provide trusted in-process behavior. URL-only services
provide isolated extraction. Reveries rejects executable mapper modules from
remote services.
