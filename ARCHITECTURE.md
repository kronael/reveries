# Reveries architecture

Reveries stores a gallery as files and serves a React application over HTTP.
The Node pipeline builds those files. The main Go executable serves a subset of the Node server's HTTP surface.
Python owns model inference.

Go is the product server. Node runs batch jobs and supplies the TypeScript behavior reference for migration checks.
The Node server's capabilities below describe the parity target, not an alternative product deployment.

This document describes the main checkout at `3f964db2cbc353d2b92387340afb271804cbcad1`, reviewed on 2026-10-11.
The `.port-go` worktree at `02579a6` and concurrent Go cutover work are outside this baseline.
Internal Go packages and parity fixtures do not prove that `go/cmd/gallery` wires those features into its process.
The [diagram](docs/architecture.html), [screens](SCREENS.md), [flows](FLOWS.md),
and [query language](QUERIES.md) complement this reference.

## Processes and ownership

| Component | Current responsibility | Source |
| --- | --- | --- |
| Node CLI | Configuration, indexing, extraction, database creation, import watching, exports, storage tools, plugin commands | [CLI entry](packages/cli/src/index.js) |
| Node reference server | Express API oracle for queries, authentication, browser state, database watching, and import behavior | [server startup](packages/server/src/index.js), [routes](packages/server/src/app.js) |
| Go gallery | `serve`, startup database load, previews, event files, SSE, static browser bundle | [main](go/cmd/gallery/main.go), [events](go/cmd/gallery/events.go) |
| Go port libraries | CLI/config, storage, events, query, extractor leaf operations, server helpers, plugin registry | [Go Makefile](go/Makefile), [internal packages](go/internal) |
| React app | Client routes, metadata queries, vector comparisons, selection, tags, maps, IndexedDB cache | [Main](packages/webapp/src/Main.tsx), [routes](packages/webapp/src/AppRoutes.tsx) |
| Embeddings service | SigLIP image and text vectors | [service definitions](inference-api/services.py), [adapter](inference-api/siglip.py) |
| Vision service | DETR objects and YuNet/SFace faces | [objects](inference-api/objects.py), [faces](inference-api/faces.py) |

The [root Dockerfile](Dockerfile) bundles the Node CLI, server, native media tools, and webapp.
[Dockerfile.gallery](Dockerfile.gallery) copies a static Go binary and the Node image's browser output into a distroless image.
It contains no Node runtime or media extraction tools. The Node image remains necessary for the pipeline and the Go image build.
The [inference image](inference-api/Dockerfile) includes all model assets. Its selected ASGI app determines which models enter memory.

## Data pipeline

1. `index` walks a source directory and creates or updates its file index.
2. `extract` reads configured indices and writes content-addressed artifacts to storage.
3. `database create` groups media and sidecars, maps extracted fields, and writes the compressed catalogue.
4. A server reads the catalogue and serves its previews and the browser bundle.
5. Tag edits append events. The browser replays those events over catalogue entries.

[Index creation](packages/index/src/create.ts), [extraction](packages/extractor/src), and [database construction](packages/database/src/build.js) own the stages.
The standalone `index` command takes `--directory` and `--index`. It does not load the gallery's source list.
[Import orchestration](packages/cli/src/tasks/import-sources.js) runs the stages for configured sources.
[Node server startup](packages/server/src/index.js) can launch `run import --initial --update --watch`.
The Go executable has no import loop.

Source media remain separate from derived storage. A preview is not an original-file backup.
`files[]` records the source references for a catalogue entry. Sidecar groups describe related source files, not curated albums.
See [grouping](packages/database/src/stream/group-sidecar-files.js) and [entry mapping](packages/database/src/stream/map-slim-entry.js).

## Durable formats

| Data | Representation and purpose | Authority |
| --- | --- | --- |
| Source index, commonly `.idx` | Gzipped JSON with `type: home-gallery/fileindex@1.0`, `created`, `base`, and sorted `data` | [writer](packages/index/src/write.ts), [entry types](packages/index/src/types.ts) |
| Gallery database, commonly `.db` | Gzipped JSON object with `type`, `created`, and `data[]`. It is not SQLite or NDJSON | [stream writer](packages/database/src/database/write-database-stream.js), [migrations](packages/database/src/database/migrate.js) |
| Event log, commonly `events.db` | Uncompressed NDJSON. First line is a `home-gallery/events@1.0` header. Later lines are events | [header](packages/events/src/header.ts), [append](packages/events/src/append-event.ts) |
| Storage artifacts | SHA-1 path split into two directory pairs, then the remaining hash and artifact suffix | [path layout](packages/storage/src/storage-path.js), [plugin storage](packages/plugin/src/extractor/storage.ts) |
| Plugin failures | `<plugin-name>-failures.ndjson` under storage, with date, entry SHA-1, capability, stage, and error | [failure manifest](packages/plugin/src/manager/remote/manifest.ts) |

For SHA-1 `aabb…`, storage uses `aa/bb/…-<suffix>`.
Common suffixes include `image-preview-<size>.jpg`, `semantic-embeddings.json`, `similarity-embeddings.json`, `objects.json`, and `faces.json`.
JSON artifact responses retain model identity and the hash of the submitted preview where the endpoint supplies them.

Database entries contain identity, type, date, dimensions, previews, source files, and mapped metadata.
Optional fields include tags, camera settings, location, objects, faces, `similarityHash`, `semanticEmbedding`, and `plugin` namespaces.
The [media mappers](packages/database/src/media/map-media.js) define the actual output.
Do not infer a field from an installed service alone. The service must produce an artifact and the database must be rebuilt.

A semantic vector is stored as `{schema: 1, model, version, dimensions, encoding: "float32", data}`.
`data` is a JSON numeric array, not packed binary float data.
[Similarity mapping](packages/database/src/media/similarity.js) also preserves the legacy compact `similarityHash`.
[Face mapping](packages/database/src/media/faces.js) normalizes rectangles and records `descriptorModel`.
Missing face model identity means `face-api` for legacy data.

The Node database reader can migrate compatible database formats.
The Go process directly decodes gzip JSON at startup. Its entry point does not invoke the internal migration package.
Do not assume that an older database accepted by one process is accepted or interpreted identically by the other.

## HTTP boundaries

Paths below are relative to the gallery base. Node supports a configured route prefix.
The main Go entry point does not wire prefix, TLS, authentication, or user-filter settings into its server.

| Request | Node server | Main Go executable |
| --- | --- | --- |
| `GET /` and browser routes | Static app with injected config, first entries, browser plugin URLs, and downloadable sources | Static app with title, first 50 entries, empty disabled flags, empty plugin list, and empty sources |
| `GET /api/database.json` | Event-applied catalogue, optional `q`, `offset`, and `limit` | Startup catalogue with `offset` and `limit` only. Ignores `q` |
| `GET /api/database/tree/:hash` | Content-addressed trees for browser cache. Optional `.json` suffix, including `root.json` | Not registered |
| `GET /files/<artifact>` | Files below storage | Files below storage |
| `GET /api/sources` and `/api/sources/<index>/<path>` | Lists enabled downloadable sources and serves originals | Not registered |
| `POST /text-embed` | Proxies JSON to `extractor.apiServer.url` | Not registered |
| `GET /api/plugins.json` | Package/service descriptors and service readiness | Not registered |
| `GET /api/events.json` | Event log as JSON | Event log as JSON |
| `POST /api/events` | Validates basic shape, fills missing ID/date, appends, emits, returns 201 | Requires ID and targets, appends under a process mutex, publishes, returns submitted JSON with 201 |
| `GET /api/events/stream` | Unnamed SSE `data:` events, including `pong` and database reload events | Named `hello` and `event` SSE events, with keepalive comments |
| `POST /api/debug/console` | Conditional remote-console handler | Not registered |
| `/health`, `/ready` | No dedicated handlers in the app router | Health returns 200. Readiness returns 503 for an empty catalogue and 200 for a nonempty one |

Sources: [Node router](packages/server/src/app.js), [database API](packages/server/src/api/database/index.js),
[trees](packages/server/src/api/database/tree/index.js), [sources](packages/server/src/api/sources.js),
[Node events](packages/server/src/api/events/index.js), [Go routes](go/cmd/gallery/main.go), [Go events](go/cmd/gallery/events.go).

Missing API paths can return the HTML application through the catch-all handler.
A 200 status alone does not prove that an API exists. Check content type and response structure.
Database pagination keeps the minimum limit at ten entries, bounded by catalogue size. This is recorded as RV20 in [BUGS.md](BUGS.md).

The Go server does not apply events to its in-memory catalogue and does not watch database replacements.
Restart it after rebuilding. Browser event replay can make manual tags visible despite a stale API response.
Cross-browser live tags have another source-level limit: the browser listens for unnamed SSE `message` events, while Go emits named events.
See [browser event client](packages/webapp/src/api/api.ts). A successful event POST is not proof of live synchronization.

## Query paths

### Browser search

The browser downloads entries, then calls the [plugin query executor](packages/plugin/src/query/queryExecutor.ts).
[useSearchFilter](packages/webapp/src/init/useSearchFilter.ts) passes the route's search state into that executor.
Year, similar-image, and face routes add query context. Normal results default to descending date order.
Year results default to ascending date order. See [default browser query plugins](packages/webapp/src/plugin/defaultQueryPlugin.ts).

[SemanticQueryPlugin](packages/plugin/src/query/semanticQueryPlugin.ts) rewrites browser bare text into a semantic comparison.
It POSTs `{text}` to the gallery's `/text-embed`, validates the returned vector, then computes cosine similarity over loaded entries.
The plugin caches up to 32 text requests by lowercase text. Failed requests leave the cache.
It keeps scores at least `0.05` and defaults semantic results to descending score.
This threshold is an implementation constant, not a documented accuracy guarantee.

Structured filters such as `tag:holiday`, `type:video`, and `year:2024` use the query engine over loaded metadata.
The [query reference](QUERIES.md) lists fields, operators, functions, quoting, ordering, and plugin-only keys.
An unsupported but valid expression becomes a match-all clause in the shipped browser and Node contexts.
The browser logs that it skipped the clause. The Node reference logs a query error and continues.
Use known fields and inspect results. See [filter construction](packages/query/src/query/factory.js) and RV40 in [BUGS.md](BUGS.md).
A query error sets an alert and empties results. The source has no separate search-progress screen.

### Node API search

`GET /api/database.json?q=...` awaits the same semantic plugin's preparation phase through the server plugin manager.
An explicit `semantic:"sunset at beach"` term calls the configured inference URL directly from Node.
Bare `sunset` uses the metadata text matcher. It does not imply a semantic request on the API.
The browser and API therefore differ for free text. The main Go API evaluates neither form.
See [server registration](packages/server/src/index.js), [query context](packages/server/src/api/database/queryContext.js), and [semantic plugin](packages/plugin/src/query/semanticQueryPlugin.ts).

Browser similar-image and face routes use browser-specific plugins. Their registration does not establish equivalent server query support.
[Similar-image search](packages/webapp/src/plugin/similarQueryPlugin.ts) uses compatible SigLIP vectors, then falls back to paired legacy hashes.
It rejects nonfinite scores and scores below `0.5`.
[Face search](packages/webapp/src/plugin/faceQueryPlugin.ts) compares only matching descriptor-model names and accepts Euclidean distance below `0.55`.
Its distance helper uses the shorter vector length. Equal dimensions are not independently enforced there.

### Compatibility limits

The project rule requires matching model, revision, and dimensions before comparing embeddings.
The query code checks `model`, `version`, and vector length. The current SigLIP adapter derives `version` from the model name's last path segment.
It does **not** include `SIGLIP_REVISION` in that wire identity.
Operators must keep checkpoint revisions aligned. The current fields alone cannot detect different revisions under the same model name.
Sources: [project rules](CLAUDE.md), [SigLIP adapter](inference-api/siglip.py), [semantic validation](packages/plugin/src/query/semanticQueryPlugin.ts).

## Plugin services

The Node [plugin loader](packages/plugin/src/manager/load/loader.ts) accepts package/file plugins and service URLs.
A service is configured by its base URL under `pluginManager.plugins`:

```yaml
pluginManager:
  plugins:
    - url: http://inference-embeddings:3001
    - url: http://inference-vision:3001
```

The loader fetches `/plugin.json` and each declared `/extract.schema.json?capability=<name>`.
The descriptor supplies name, version, API version, dependencies, supported media types, artifact suffixes, hooks, and field mappings.
The current wire version is `1.0`. Remote hooks bind only `extractor` and `database`.
`query` and `ui` are named hook families but registration rejects them for remote services.
See [descriptor validation](packages/plugin/src/manager/remote/descriptor.ts).

The extraction adapter sends a JPEG preview to `/extract?capability=<name>` after checking `/ready`.
It validates the response before writing the artifact. Database mapping copies declared `from` paths into `to` paths under `plugin`.
Missing source fields stay omitted. A remote service does not ship executable mapper code.
See [remote adapter](packages/plugin/src/manager/remote/remotePlugin.ts) and [field folding](packages/plugin/src/manager/remote/fields.ts).

The inference descriptors use the standard semantic, object, and face artifact suffixes.
Their declared fields write plugin metadata. The built-in database mappers separately populate `semanticEmbedding`, `objects`, and `faces` from those artifacts.
Service registration alone does not select the endpoint for text queries: configure `extractor.apiServer.url` for that purpose.
[INSTALL.md](INSTALL.md#configure-inference) disables duplicate built-in extraction when using service plugins.

Registration and readiness are different states. `/api/plugins.json` checks service readiness when requested.
A failed startup descriptor fetch can leave no registered extraction stage. Per-entry failure manifests cannot report work that never entered a stage.
A registered stage records readiness, extraction, and schema failures, but the outer extractor can still exit zero.
These limits are recorded as RV54 and RV55 in [BUGS.md](BUGS.md).
The React app has no plugin-status view.

Go's compiled registry and extension helpers remain library work.
The main `serve` command does not load the Node service registry or execute plugin extraction.
The accepted target keeps deterministic compiled Go extensions and HTTP services. Runtime `.so` loading is outside the contract.
See [Go registry](go/internal/plugins/registry.go), [project rules](CLAUDE.md), and [plugin specification](specs/3/2-plugins-as-microservices.md).

## Browser state

The server injects `window.__homeGallery`. React loads query plugins before rendering routes.
It seeds entries from injected state, then tries an IndexedDB tree sync. If that fails, it fetches paged database JSON.
Events load separately and reapply to entries. Node database reload SSE triggers another sync.
Sources: [app context](packages/webapp/src/AppContext.tsx), [database loading](packages/webapp/src/init/useLoadDatabase.ts),
[event loading](packages/webapp/src/init/useLoadEvents.ts), [offline cache](packages/webapp/src/offline/index.ts).

Local storage keeps search state, edit selection, and viewer display preferences.
IndexedDB keeps catalogue trees. Neither mechanism is a durable queue for failed tag writes.
Tag edits apply optimistically in memory. The event POST client reads response text without checking `response.ok`.
An HTTP rejection can therefore close the dialog as though saving succeeded.
A network rejection leaves an unsaved in-memory edit with no retry queue. See [tag client](packages/webapp/src/api/ApiService.ts) and [HTTP client](packages/webapp/src/api/api.ts).

## Network and trust

Node can serve HTTP or HTTPS, Basic authentication, IP allow/deny rules, and per-user query filters.
The app enables Express `trust proxy`. Default auth rules bypass authentication for loopback and require it elsewhere when users exist.
No users means no Basic-auth gate. Configure proxy access and forwarded headers deliberately.
[Auth code](packages/server/src/auth/index.js), [IP rules](packages/server/src/auth/ip.js), and [user filters](packages/server/src/auth/userFilter.js) define the scope.
Query filters are not a separate object-authorization system for every file or event route.
The main Go process ignores these settings, so isolate it behind an access boundary when serving private media.

Inference receives preview bytes and query text over HTTP. Plugin URLs and package plugins are trusted configuration.
Python routes do not implement gallery authentication. Keep inference services on a private network.
Pinned model assets load locally in production, but builds download them.
The [map](packages/webapp/src/map/Map.tsx) requests OpenStreetMap tiles from the browser.
The [extractor defaults](packages/cli/src/config/expand-defaults.js) include reverse geocoding.
Local inference does not make those requests private or offline.

The file-backed design avoids a database server but requires coherent backups of indices, storage, database, and events.
One instance should own writes to its event file. The Go mutex only coordinates requests inside one process.
The Node event reader logs and skips malformed JSON lines. Do not treat a successful read as a full integrity audit.
See [event reader](packages/events/src/read-events.ts).

## Verification gates

These commands describe available gates. This documentation batch did not run builds, model loads, or expensive tests.

| Command | Actual scope | What it does not prove |
| --- | --- | --- |
| `make test` | Workspace tests, fast Python suite, migration-script test | No Go suite, image test, or real-model quality gate |
| `make test-all` | Workspace tests, all Python tests, migration-script test | No Go parity target or live browser target. Python integration adapters still use mocks |
| `make right` | Plugin type build and Python pyright | Not a whole-repository type or security check |
| `make -C go test` | Selected Go packages under race detection | No Node differential run |
| `make -C go parity` | Builds Go tools and pinned Node oracle, then runs listed differential fixtures | Does not prove every helper is reachable from `gallery serve` |
| `make -C go test-all` | Go tests and parity | Not a deployed-gallery acceptance test |
| `make -C go right` | Go vet, staticcheck, govulncheck | Requires those tools and a compatible toolchain |
| `make image` | Builds Node, Go, and inference images | Does not start them or prove readiness |
| `cd tests/e2e && GALLERY_URL=http://127.0.0.1:3000 npx playwright test` | Checks an already running gallery after the separate test project is installed | Does not provision data or services |

Sources: [root Makefile](Makefile), [Go Makefile](go/Makefile), [Python Makefile](inference-api/Makefile), [Playwright config](tests/e2e/playwright.config.js).
Use the [source-pinned Playwright setup](INSTALL.md#install-and-run-playwright) before running the browser gate.

`PARITY_URL` enables the live suite's six database paging comparisons and sampled preview comparisons.
Those comparisons do not cover auth, semantic queries, event replay, or all routes.
`EXPECT_ML=1` requires some semantic coverage. Several ML checks remain weak: face/object checks permit missing fields and embedding-space checks omit revision.
The search UI test can skip when its selector finds no input. Health tests assert status without proving a dedicated JSON handler.
See [API tests](tests/e2e/specs/api.spec.js), [parity tests](tests/e2e/specs/parity.spec.js),
[ML tests](tests/e2e/specs/ml.spec.js), and [browser tests](tests/e2e/specs/webapp.spec.js).

The [Python integration tests](inference-api/tests/integration/test_adapters.py) use mocked model objects.
Release verification still needs image startup and real-weight extraction/query checks on a fixed corpus with recorded queries and expected results.
The project rules state that image tests and the full suite exceed this host's safe capacity.
Recorded toolchain, packaging, and parity-run problems remain in [BUGS.md](BUGS.md), including RV43, RV44, RV63, RV67, and RV70.
Do not translate an old test result or a local screenshot into a claim that these gates pass now.

## Proposed work

[Product architecture](specs/3/1-product-architecture.md) proposes the complete Go cutover and stricter persistence behavior.
[Semantic search quality](specs/3/3-semantic-search-quality.md) proposes a durable real-weight evidence gate and defers captioning.
[MCP gallery server](specs/3/4-mcp-gallery-server.md) proposes a separate API client process and ordered collections.
Those are not current runtime components or React routes.
The service-plugin implementation exists in Node despite the plugin spec's planned status.
Source registration, call sites, and verification scope decide what is implemented.
