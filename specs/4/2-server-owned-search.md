---
status: partial
---

# Server-owned search

## Implementation status

The three JSON routes, search-only query transforms, compiled similar and
face plugins, thin HTML bootstrap, and MCP entry integration are implemented.
The browser renders the search, suggestion and entry routes. Each loaded generation
contains immutable query, thin-item, and suggestion metadata. Reloads derive
that metadata before swapping the generation under the existing RW lock.
Requests retain one generation through query execution and projection.
There is no page cache or query-result cache.

The 100,000-entry fixture uses 366.4 MiB of live Go heap. Fifty requests per
case through the real route tree give these p95 values without race
instrumentation on 2026-10-13:

| Request | Measured p95 | Bound |
| --- | --- | --- |
| Empty search | 32.876 ms | 50 ms |
| Tag search | 17.328 ms | 50 ms |
| Year search | 5.037 ms | 50 ms |
| Around search | 27.220 ms | 50 ms |
| Suggestions | 43.028 ms | 50 ms |
| Suggestions with text | 56.799 ms | 50 ms |
| Suggestions with query | 17.293 ms | 50 ms |
| Warm semantic search | 27.815 ms | 200 ms |
| Similar search | 111.787 ms | 200 ms |

`make -C go test-latency` runs this gate. The root
`make test-all` invokes it. Normal tests skip it. The fixture covers the
nine requests above. Eight cases pass. Prefix suggestions exceed 50 ms
and remain open as RV169; the owner authorizes the redesign to continue.
The stub embedding service receives one warm request.
The heap measurement does not prove peak resident memory under 512 MiB.

The browser size gate passes at 2210 handwritten lines and 449154 JavaScript
bytes. Tree routes, static export and duplicate bootstrap entries are removed.
Remaining work includes deployed smoke measurements. Directory queries inherit
the path case defect recorded as RV93. Suggestions return a visible error
when the query grammar cannot represent a stored name without changing it.
No claim of complete route compatibility applies to those gaps.

The owner requires the thin item's video length field to be `seconds`,
which replaces `duration` in the thin projection only.

## Approval items

The owner approved every item below on 2026-10-12.

- The browser packages `packages/{events,logger,plugin,query,types}` and
  their `@home-gallery/*` package ids go, which changes the `CLAUDE.md`
  topology and compatibility rules. The React frontend stays in this step.
- `export static` leaves the supported surface in spec 3/1 and its rows leave
  `tests/fixtures/contracts/commands.json`. It builds a server-free gallery,
  which has no search route. `reveries fetch` with a local `reveries serve`
  covers the use.
- Year lists order descending, as every list does.
- `GET api/database/tree/:hash` and the `server.api.tree` config leave the
  HTTP and config surface.
- Spec 3/1, QUERIES.md, and ARCHITECTURE.md describe the browser as a
  renderer of the three routes.

On 2026-10-13 the owner approved deriving Go metadata once per gallery
generation. Entries, event projections, and derived fields form one immutable
snapshot. Database and event reloads build the complete snapshot before
publication. No separate cache layer or SQLite store is approved. Queries and
user filters still run per request through the shared executor. If plain
precomputation misses the latency bound, record the measurements as an RV and
continue the redesign without further optimization in this step.

## Problem

The browser is the search engine. On load it downloads every entry, through
the IndexedDB tree sync at `/api/database/tree/:hash` or the paged
`/api/database.json`, replays the event log onto the entries, and runs every
query through the `@home-gallery/query` parser and the browser query plugins.
A 100k-entry gallery puts 100k entries on a phone before the first search. The
webapp is 8,112 lines of hand-written TypeScript plus 2,380 lines in the five
browser packages, and ships 747 KB of JavaScript.

Two query runtimes have different rules. Bare text is semantic in the browser
and a metadata text match on the server. An unknown key is a logged match-all
in the browser and HTTP 400 on the server. Similar-image and face search exist
only in the browser. The Go server owns the parser, the executor, the user
filters, semantic preparation, and offset paging on `/api/database.json`.

The owner's direction: every search runs on the server, nothing runs on the
device, so the view is dumb and fast. The browser code is minimal and trivial.

## Approach

### One engine, three JSON routes

Three GET routes answer the browser. They sit behind the same Basic-auth
middleware and the same `UserFilter` query plugin as every route that queries,
so a user filter stays a server boundary and the browser cannot see around it.
The browser renders what the routes return and computes nothing about entries.
Spec 6/1 renders HTML fragments from the same three projections.

| Route | Parameters | Returns |
| --- | --- | --- |
| `/api/search.json` | `q`, `offset`, `limit`, `around` | One page of thin items for one query |
| `/api/suggest.json` | `text`, `limit`, `q` | Counts for the search box and the tag cards |
| `/api/entry/{id}` | the id, or its first 12 characters | One full entry without vector payloads |

Both `/api/search.json` and `/api/database.json` call the one `gallery.query`
executor. The search route adds two transform rules and a projection. The
database route keeps its documented behavior because `fetch`, `cast`, the MCP
`search` tool, and CLI users read it.

### Search page

```json
{
  "total": 24381,
  "offset": 400,
  "limit": 200,
  "months": [{"month": "2026-09", "offset": 0}, {"month": "2026-08", "offset": 143}],
  "items": [
    {
      "id": "e268dbb03b404267f39cec9de368d0d5700e8075",
      "type": "image",
      "date": "2026-08-05T19:37:14.313Z",
      "width": 4032,
      "height": 3024,
      "previews": ["e2/68/dbb03b404267f39cec9de368d0d5700e8075-image-preview-128.jpg"],
      "color": "#3a5f7d",
      "tags": ["beach"],
      "lat": 40.12,
      "lng": 18.03
    }
  ]
}
```

An item carries only what a tile, the scrubber, the Tag panel, the Places
panel, and the viewer need:

| Field | Use | Omitted when |
| --- | --- | --- |
| `id` | Viewer URL, selection, `around`, `/api/entry/{id}` | Never |
| `type` | Video badge, viewer component | Never |
| `date` | Scrubber label, viewer order | Never |
| `width`, `height` | Justified row layout | Never |
| `previews` | Tile and viewer sources, ascending by size; video previews included | Never |
| `color` | Tile placeholder: the second vibrant color | The entry has none |
| `tags` | Tag panel chips for the selection and the viewer | Empty |
| `seconds` | Video badge | Not a video |
| `lat`, `lng` | Places markers | Zero or absent |

Paging is by offset. `limit` is 1 to 1000, default 200. `offset` is 0 or more.
`around` names an entry by id prefix; the server answers the page that holds
it, page-aligned, so `offset` is a multiple of `limit`, and 404 when the entry
is not in the result. Every request runs the whole query and slices the
result. The server keeps no per-query result state. A cursor needs server
state or an encoded sort key and buys nothing here, because the latency gate
bounds the cost of a page.

`months` is present when the result is in date order: the default order, or
an explicit `order by date`. Each row is the first offset of a month. The
scrubber reads its labels and its jump targets from it. Other orders omit the
field and the scrubber shows position only.

The index HTML carries `window.__homeGallery.searchPage` and `searchQuery`.
The page has the route's shape with limit 200, and `searchQuery` identifies
its query. `/view/:id?q=...` carries that query's page around the addressed
entry. `/share/:id` carries only its one visible entry or an empty page.
Other paths carry the page for their `q` parameter, empty by default. The
browser must fetch when its route query differs from `searchQuery`.
The bootstrap omits `entries` and browser plugin configuration.

### Query rules on the search route

The syntax is [QUERIES.md](../../QUERIES.md). Two transform rules apply on
`/api/search.json` only, because spec 4/1 defines them for every list:

- Bare text becomes one `semantic:` comparison. `red boat tag:harbor` embeds
  `red boat` and keeps the tag filter.
- A query without an order clause gets `order by date desc`. Year routes
  order the same way as every list.

Two compiled query plugins register in `NewQueryExecutor` for every route,
beside the semantic plugin. `similar:<id prefix>` keeps entries with
similarity 0.5 or more, the browser's threshold, on embeddings in the same
space, or on paired legacy `similarityHash` values. Embedding model, version,
optional revision, and dimensions must match. Both absent revisions match.
`face:<id
prefix>.<index>` keeps faces with an equal `descriptorModel` and a distance
below that model's threshold: 0.55 for `face-api`, the browser's value, and
1.128 for `opencv/face_recognition_sface`, OpenCV's published value, keyed
without the `@` revision. A seed with another model is HTTP 400 (spec 5/4).
The seed comes from the request's generation by id prefix through the same
executor and user filter. Hidden and missing seeds both yield no matches.
Configured user filters cannot contain similar or face seeds because seed
visibility cannot depend on another seed lookup. Configuration fails visibly.
Parsed vectors and their norms belong to the immutable generation. Scores
exist only within the request. The MCP `search`
tool gains the two keys without a change of its own.

A parse error or an unknown key is HTTP 400, as the native executor already
answers. The browser shows the message with `role="alert"`.

The browser builds `q` by string concatenation only. The route context comes
first and the user's text last, so a trailing `order by` stays last. Chips and
cards submit the `query` string the server gave them, so the browser quotes
nothing.

| Screen | `q` |
| --- | --- |
| `/` | empty |
| `/search/:term` | the term |
| `/years/:year` with `?q=` | `year:<year> <q>` |
| `/similar/:id` with `?q=` | `similar:<id> <q>` |
| `/faces/:id/:n` with `?q=` | `face:<id>.<n> <q>` |
| Videos chip | `type:video` |
| Standalone `/map` | `latitude in [s:n] longitude in [w:e] <q>` with `limit=1000`, again on every map move |
| Tag card, directory card, year chip, place chip | the row's `query` |

### Suggestions

```json
{
  "tags": [{"name": "beach", "count": 24, "cover": "e2/68/...-image-preview-128.jpg", "query": "tag:beach"}],
  "directories": [{"path": "2024/holiday", "count": 61, "cover": "...", "query": "path:\"2024/holiday\""}],
  "years": [{"year": 2026, "count": 172, "query": "year:2026"}],
  "places": [{"name": "Porto Cesareo", "count": 9, "query": "city:\"Porto Cesareo\""}],
  "videos": {"count": 3, "query": "type:video"},
  "recent": ["holiday", "alps"]
}
```

- `text` narrows tags, directories, and places by case-insensitive prefix. A
  directory matches on its last segment or on its full path.
- `limit` caps each list, default 12 and at most 1000. The Tag panel's All
  tags grid asks for 1000.
- `q` restricts every count to the entries that match the query, with the
  rules of the search route. A row with no match leaves out. The person view
  of spec 5/4 reads a person's journeys this way.
- Counts cover the user's visible entries and are computed per request in one
  pass. Names, query strings, paths, previews, and dates derive once per
  generation. The latency gate bounds the request pass.
- `cover` is the smallest preview of the newest entry in the group.
- `recent` is the last ten distinct `addTag` values in the generation's events,
  newest first, with exact targets visible to the request. The Tag panel's
  Recent chips read it.
- Directories are the implicit tags of spec 4/3. Their `query` uses the
  existing `path` field.

### Entry

`/api/entry/{id}` resolves the id through the executor's `id:` comparison, so
the user filter applies and an excluded entry is 404. The body is the stored
entry through the vector-free projection the MCP `get_entry` tool uses
(`mcpEntry`). The tool reads this route in process. The viewer requests it
when it opens; the Info panel, the annotations, and the download links render
from it. The media itself renders from the item's `previews`.

The entry route adds `tagQueries` rows with `name` and `query`, preserving
the stored `tags`. If the grammar cannot represent a tag, its row has an
`error` and omits `query`; the full entry remains readable.

### The browser

The browser code does four things: it fetches JSON from the three routes and
`/api/events/stream`, it renders tiles, panels, and the viewer, it pages on
scroll, and it refreshes on an SSE message.

Its state is the current query, which is the URL, one contiguous window of
loaded items (`start`, `items`, `total`, `months`), the in-memory selection of
spec 4/1, and the viewer position. There is no entry store, no event store, no
search store, no plugin manager, no web worker, no IndexedDB, no service
worker, and no offline mode. Local storage keeps `gallery-single-view` only.

The window has three operations. `reset(offset)` replaces the window with the
page at that offset. `more()` appends the next page when the last row nears
the viewport. `before()` prepends the previous page when the first row nears
the viewport and `start` is above zero, and keeps the scroll position. The
scrubber calls `reset` at a month offset. A deep link `/view/:id` calls
`reset` with `around`. An SSE message, `userAction` or `databaseReloaded`,
calls `reset` at the first visible item's offset in the stream. In the viewer,
refresh uses `around` with the current ID, so deletions before it cannot lose
the viewer position. One mechanism serves a jump
and a refresh, which is why the refresh has no state of its own. The browser
uses one `limit` for every request, so `around` pages align with scrolled
pages.

The viewer moves inside the window and calls `more` or `before` at its edges.
A tag chip sends one `POST api/events`; the browser shows a failed POST on the
chip and otherwise waits for the SSE echo, which refreshes the window. There
is no unsaved-event set and no local projection of events.

### Size gate

The size gate is `webapp-size.sh` under `scripts/`. It runs in `make
right-webapp` after the build and fails over budget:

| Measure | Budget | Today |
| --- | --- | --- |
| Hand-written lines: `packages/webapp/src/**/*.ts` and `*.tsx`, without `*.test.*`, `src/test/`, and the generated schema types | 3,500 | 8,112 in the webapp, 2,380 in the packages |
| Shipped JavaScript: bytes of `packages/webapp/dist/**/*.js` | 450 KB | 747 KB |
| Matches of `Worker`, `indexedDB`, `serviceWorker`, and `localStorage` outside `single-view-store.ts` | 0 | 4 modules |

The optional `public/remote-console.js` is a plain script loaded by the server.
Its bytes count toward the shipped JavaScript budget and its source is scanned
for banned APIs. The line cap measures TS/TSX only.

React, `react-dom`, `react-router-dom`, and Leaflet are about 380 KB of the
budget. The gallery's own code is the rest.

### Deleted

Browser code:

- `packages/webapp/src/offline/` — the IndexedDB tree sync.
- `packages/webapp/src/plugin/` — the plugin manager, loader, and the
  default, similar, and face query plugins.
- `packages/webapp/src/init/useLoadDatabase.ts`, `useOnEntries.ts`,
  `useSearchFilter.ts`, `useLoadEvents.ts`, `LoadDatabaseAndEvents.tsx` and
  their tests — the full-database load and the browser query run.
- `packages/webapp/src/store/entry-store.ts`, `event-store.ts`,
  `search-store.ts` — the stores of what the server holds.
- `packages/webapp/src/api/UnsavedEventHandler.ts`, `EventBus.ts` — the
  local event projection; the SSE listener is one `EventSource` handler.
- `packages/webapp/src/utils/to-worker.ts`, `fetch-json-worker.ts`,
  `findAllEntriesByIdPrefix.ts` and their tests.
- `packages/webapp/vite/pwa-conditional-plugin.ts`,
  `packages/webapp/vite/browser-dependency-guard.ts`, and the `VitePWA` block
  in `packages/webapp/vite.config.ts`.
- `packages/query`, `packages/plugin`, `packages/events`,
  `packages/logger`, `packages/types`, their `build:browser` steps, and
  their `@home-gallery/*` imports. The dependencies `zustand`, `swr`, and
  `vite-plugin-pwa` leave `package.json`.
- The `database`, `offlineDatabase`, `worker`, `pwa`, and `events` feature
  flags in `packages/webapp/webapp.schema.json`. `serverEvents` and `edit`
  stay.

Server code:

- `go/cmd/reveries/tree.go`, `tree_test.go`, `go/internal/server/tree.go`,
  `tree_test.go` — the tree route.
- The `server.api.tree` block in `schema/server.schema.json`. The `api`
  object has `additionalProperties: false`, so a config that still names the
  key fails validation and names it.
- `tests/e2e/specs/tree.spec.js`.

### Latency gate

`go/cmd/reveries/` gains `search_latency_test.go`. It builds one synthetic
generation of 100,000 entries: deterministic ids, dates over twenty years,
zero to three tags from fifty names, two hundred directories, coordinates on
one entry in ten, and a 768-dimension embedding plus one face descriptor on
10,000 of them. It serves the real route tree with a stub embedding service
and measures p95 over fifty requests each:

| Request | p95 |
| --- | --- |
| `/api/search.json` with `limit=200` for the empty query, `tag:`, `year:`, and `around` | 50 ms |
| `/api/suggest.json` with and without `text`, and with `q=tag:` | 50 ms |
| `/api/search.json` for `semantic:` and `similar:` with the embedding cached | 200 ms |

The test runs when `REVERIES_LATENCY=1` is set and `make test-all` sets it.
`make test` stays under five seconds without it. The generation stays inside
the 512 MiB gallery limit: 10,000 embeddings are about 61 MB.

`tests/e2e/specs/smoke.spec.js` gains one check against the deployed
176-photo gallery: twenty requests each to `/api/search.json?limit=200` and
`/api/suggest.json` have p95 at or below 250 ms end to end. The bound includes
the network.

## Risks

- Every page runs the whole query. A cold `semantic:` page waits for the
  embedding service once; the cache in `semantic.go` serves the next pages.
  The gate measures the warm path.
- An entry added between two page requests shifts offsets, so a tile can
  repeat or skip at one page boundary until the SSE message resets the
  window. Every change publishes that message.
- The standalone map shows at most 1,000 markers per view. A wide view over a
  large gallery shows a subset until the user zooms in. The map says so when
  `total` exceeds the item count.
- Semantic search over 100,000 embeddings exceeds the 512 MiB gallery limit.
  This spec does not move that limit.
- `tests/e2e/specs/webapp.spec.js` pins the injected first-render state, and
  the component tests mock the database routes. They change with the code.
- `go/internal/export/static.go` and its tests go with the `export static`
  command if the owner approves that item.

## Code pointers

- `go/cmd/reveries/main.go` — the route tree and `handleDatabase`, the paging
  reference the search route mirrors.
- `go/cmd/reveries/query.go` — `gallery.query`, the shared executor call.
- `go/cmd/reveries/bootstrap.go` — the injected first search page.
- `go/internal/query/vectors.go` — generation vector metadata and cosine scores.
- `go/internal/server/media_query.go` — similar and face plugins with filtered seeds.
- `go/internal/server/query_executor.go` — plugin composition; the similar
  and face plugins register here.
- `go/internal/server/semantic.go` — the semantic plugin and its embedding
  cache; the pattern for the similar and face plugins.
- `go/internal/server/user_filter.go` — the user filter plugin every route
  inherits.
- `go/internal/server/database_route.go` — the paging helpers.
- `go/cmd/reveries/events.go` — the SSE stream, the refresh signal.
- `go/cmd/reveries/mcp.go` — `mcpEntry`, the vector-free projection that
  `/api/entry/{id}` reuses.
- `go/internal/query/cmp_table.go` — the `path` comparison on a file's
  directory that directory suggestions query.
- `packages/webapp/src/list/FluentList.tsx`, `fluent.ts`,
  `VirtualScroll.tsx` — tile rendering and row virtualization over items.
- `packages/webapp/src/list/scrollbar/` — the scrubber; reads `total` and
  `months`.
- `packages/webapp/src/single/MediaView.tsx`, `Details.tsx` — the viewer
  and the Info panel; `Details` renders `/api/entry/{id}`.
- `packages/webapp/src/api/api.ts` — the fetch helpers; three GETs and one
  POST.
- `Makefile` — `right-webapp` runs the size script; `test-all` sets
  `REVERIES_LATENCY`.
- `tests/e2e/specs/search.spec.js`, `smoke.spec.js` — the route and latency
  checks.
