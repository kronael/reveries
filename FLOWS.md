# Reveries user and operator flows

These flows connect user actions to routes, durable writes, and failure states.
Use [screens](SCREENS.md) for controls, [architecture](ARCHITECTURE.md) for
boundaries, and [queries](QUERIES.md) for filters.

## Open and browse a library

1. Open the gallery URL.
2. Scroll the stream or open its date overview.
3. Open a tile in the viewer.
4. Use arrows or swipes to move through the query results.
5. Choose Back to return to the list.

HTML supplies the matching first page. Scrolling loads adjacent server pages.
A viewer link uses `around` to find its page and a separate entry request for
full metadata. Returning to the stream restores the loaded item's row.
Loading, empty results, and request errors have distinct visible states.
Retry search repeats a failed request.

The URL keeps the query. Viewer annotation preference persists locally.
Browsing writes no gallery files. See
[page loading](packages/webapp/src/api/usePage.ts) and
[viewer](packages/webapp/src/single/MediaView.tsx).

## Find media by date, tag, directory, or type

1. Focus desktop search or choose Search on a phone.
2. Choose a tag, folder, year, place, or Videos suggestion.
3. Open a result or submit another filter.
4. Choose Back in the viewer to return to the result and its row.

Suggestions come from the server with counts and ready query strings.
Folder chips use exact, case-sensitive paths; a parent directory does not
include its children. Years and ordinary searches default to descending date
order. Search works from ordinary stream, viewer, and map surfaces. It opens
a new result list for exactly the text shown in the field. It does not append
a hidden year, similar-image, or face context. Suggestions search the gallery
within the server's user filter. Browsing a suggestion does not select photos.
The search field or phone status strip shows the query.

From a viewer, submit a new query and open a result. Viewer Back returns to
that new list. Browser Back from the new list returns to the starting viewer.

A syntax or unsupported comparison error appears as an alert. Some stored
names cannot be expressed by the query grammar; those suggestions fail visibly.
See [SearchPanel](packages/webapp/src/panels/SearchPanel.tsx) and
[suggestion queries](go/cmd/reveries/suggest.go).

## Search by meaning

1. Enter a phrase such as `sunset at beach`.
2. Submit with Enter or Search.
3. Add metadata filters when useful.
4. Add `order by semantic desc` to order by similarity.

The search route turns bare text into a semantic term. Go requests a text
embedding from the configured Python service and compares compatible vectors
in its generation. It caches successful text embeddings. Image inference does
not run per search. Missing inference or invalid vectors produce a visible
error. A library without compatible vectors can return no matches.

The database API keeps bare text as flattened metadata search. Use an explicit
semantic term there:

```sh
curl --fail --get \
  --data-urlencode 'q=semantic:"sunset at beach"' \
  http://127.0.0.1:49179/api/database.json
```

Matching requires equal model, version, optional revision, and dimensions.
Two absent revision fields match. Search does not write gallery files.
See [search transforms](go/internal/server/search_query.go) and
[semantic preparation](go/internal/server/semantic.go).

## Find similar images or faces

1. Open the seed image.
2. Choose Menu → Find similar photos for an image query.
3. Use Details or an annotation's face action for a face query.
4. Open a match or add a `?q=` filter.

Go resolves the seed through the user's filter. Similar-image search compares
compatible semantic vectors or paired legacy hashes. Face search compares
matching descriptor models with their model-specific thresholds.
Missing or hidden seeds yield no matches; unsupported face models fail visibly.
The query creates no named-person record. See
[media queries](go/internal/server/media_query.go) and
[annotations](packages/webapp/src/single/MediaAnnotations.tsx).

## Browse a place

1. Choose Menu → Open map, or Details → Show on map in the viewer.
2. Pan or zoom to the location.
3. Open a marker or cluster.
4. Choose a preview or a coordinate/date-range link.

Map bounds and the active query go to the server. The map displays at most
1,000 items and asks for a closer zoom when more results exist. The URL keeps
`lat`, `lng`, and `zoom`. Empty results and query failures have visible states.
Thin items omit zero coordinates. OpenStreetMap tile requests leave the gallery
origin and have no gallery-specific retry screen.
See [map](packages/webapp/src/map/Map.tsx) and
[popups](packages/webapp/src/map/ClusterMarker.tsx).

## Tag one image or a selection

1. In the viewer, choose Menu → Edit tags. In the stream, choose Menu → Select photos.
2. For a batch, select photos, review the count, and choose Edit tags.
3. Enter a tag and choose Add. Enter and comma also commit; Recent chips add tags.
4. Check the saved action and target count. A tag's remove control targets only photos that have it.
5. Choose Done to exit. If a request fails, read its alert and choose Retry.

Each committed name sends one event with a fixed ID and target list. The server
validates and appends it, projects the generation, and then sends SSE.
A successful response clears the request chip and shows the saved action.
SSE refreshes the stream and open entry. Manual tags persist in `events.db`; source files stay unchanged.

Shift-click selects a loaded range. Touch long press starts selection.
Done and route changes clear selection. A page reset drops IDs absent from the new
window. Pending and failed events remain in application memory across panel
changes. Menu → Tag changes reopens those requests. Retry sends the exact same
event; reloading the page discards pending request state. There is no offline
write queue.
See [tag panel](packages/webapp/src/panels/TagPanel.tsx),
[tag writes](packages/webapp/src/panels/useTagWrites.ts), and
[event acceptance](go/internal/events/accept.go).

## Share or download an entry

1. Open Menu in the viewer.
2. Choose Copy link or an available original download.
3. Use Show details for full source filenames and metadata.

Copy link produces `/share/:id` under the configured base path. It grants no
new permission or expiring token. The recipient needs server access. The share
viewer shows Single photo and exposes no global search or links to other results.
Its details, tags, and allowed original remain available. Clipboard success
names the access requirement; failures appear as alerts. Original downloads
require a downloadable source and an accessible file; failures return an HTTP error.
See [viewer](packages/webapp/src/single/MediaView.tsx),
[bootstrap](go/cmd/reveries/bootstrap.go), and
[source route](go/cmd/reveries/sources.go).

## Operator flows

### Import source media

**Story:** An operator wants new files to appear with previews and metadata.

```sh
reveries run import --config reveries.config.yml
```

The command reads configured sources and runs index, extract, and database in
order. `--initial` processes progressively larger files. `--watch` keeps the
source fingerprint under observation. The server can own the same lifecycle
through `server.importSources` and `server.watchSources`. Sources:
[import command](go/cmd/reveries/cli_import.go),
[orchestrator](go/internal/pipeline/import.go), and
[server lifecycle](go/cmd/reveries/main.go).

**Output:** The command updates indices and storage, then atomically publishes
the compressed catalogue. It applies each source journal after the database
publication succeeds.

**Check:** Inspect the command result, representative previews, expected
artifacts, and catalogue fields. A failed extraction stage returns a nonzero
result and records the failure.

### Watch source changes

**Story:** An operator wants adds, changes, and removals to reach open browsers.

1. Enable `server.importSources` and `server.watchSources`.
2. Start `reveries serve`.
3. Add, replace, or remove a source file.
4. Wait for the configured quiet period.
5. Confirm the browser receives the database reload event.

The watcher fingerprints file path, size, and modification time in sorted
order. It runs an import after the quiet delay or maximum delay. The server
file watcher loads the new database as one generation. Sources:
[source fingerprint](go/internal/pipeline/import.go) and
[database watcher](go/cmd/reveries/reload.go).

**Failure:** A source import failure stops the server lifecycle when the server
owns the watcher. A corrupt database replacement keeps the last valid
generation and makes readiness fail.

### Register and inspect a service plugin

**Story:** An operator wants optional extraction without adding its runtime to
the gallery executable.

1. Start the service on a private reachable URL.
2. Check `/plugin.json`, `/ready`, and its extraction schemas.
3. Add the base URL to `pluginManager.plugins`.
4. Run `reveries plugin list --long`.
5. Run extraction and rebuild the database.
6. Inspect artifacts, failures, and mapped fields.

Reveries fetches the descriptor and schemas from the base URL. The service
declares artifact suffixes and field paths. It never supplies executable mapper
code. Compiled Go extensions register in process and follow deterministic
dependency order. Sources: [service loader](go/internal/plugins/service.go),
[compiled extensions](go/internal/plugins/compiled.go), and
[catalog command](go/cmd/reveries/cli_plugin.go).

**Success:** The registry reports the service ready. Extraction writes valid
artifacts and database mapping writes the declared fields.

**Failure:** Registration and live readiness are distinct. Cached descriptors
can keep metadata available while readiness is false. Extraction fails when a
required service cannot run.

### Add semantic artifacts

**Story:** An operator wants semantic search over an existing library.

Run the [migration helper](scripts/migrate-to-siglip.sh), then follow
[MIGRATION.md](docs/MIGRATION.md). Preserve legacy
`similarity-embeddings.json` and face descriptors. Run import or extraction,
then rebuild the catalogue.

**Success:** Entries contain valid `semanticEmbedding` objects. Search-route bare
text and database-route explicit `semantic:` queries use compatible vectors.

**Failure:** Artifact counts do not prove ranking quality. `/ready` proves that
the service loaded its models. It does not prove that the catalogue contains
their output. A checkpoint change changes the native SigLIP version identity.

### Use MCP

**Story:** An agent wants to search and organize the gallery through the
server's normal access boundary.

1. Connect a Streamable HTTP MCP client to `/mcp`.
2. Supply Basic credentials when the gallery requires them.
3. List the four tools: `search`, `get_entry`, `tag`, and `plugins`.
4. Search or inspect entries.
5. Use `tag` for durable changes.

MCP calls the in-process REST routes. The same prefix, credentials, query
filters, validation, event log, and SSE publication therefore apply. Entry
results remove embedding arrays and face descriptor arrays. Source:
[MCP handler](go/cmd/reveries/mcp.go).

**Success:** The REST and browser views show accepted MCP mutations.

**Failure:** Tool errors return an MCP error result. Invalid full IDs,
actions, or gallery responses do not mutate state.

### Export or remove derived data

**Story:** An operator wants XMP sidecars, a local gallery copy, or less storage.

`reveries export meta` writes sidecars and supports `--dry-run`.
`reveries fetch` copies a remote gallery for a local `reveries serve` process.
`reveries database remove --query ... --dry-run` previews a catalogue rewrite.
`reveries storage purge --dry-run` reports orphaned storage.
Sources: [metadata export](go/internal/export/meta.go),
[fetch](go/cmd/reveries/cli_fetch.go),
[database removal](go/internal/database/filter.go), and
[storage purge](go/internal/storage/purge_orphan_files.go).

Removing a database entry does not delete the source media. Review dry-run
output and backups before a destructive run.

### Recover from a failed write or stale gallery

| Symptom | Cause to check | Recovery check |
| --- | --- | --- |
| New files do not appear | Import is disabled, watcher failed, or source is offline | Run import, inspect logs, and compare entry IDs |
| `/ready` returns 503 | Database or event reload failed | Repair the named file and wait for reload |
| A tag chip shows Retry | The event request failed | Read the alert, check the event API, and retry |
| Another browser misses an edit | SSE disconnected or mutation failed | Check the stream, event log, and fresh API entry |
| Semantic search errors | Missing URL, unavailable models, or invalid response | Check `/text-embed`, service `/ready`, and entry vectors |
| Semantic search returns nothing | Missing, incompatible, or below-threshold vectors | Inspect artifacts and `semanticEmbedding` identity |
| An API returns HTML | A proxy or prefix sent the request to the browser route | Check the base URL, prefix, content type, and route |
| The gallery looks incomplete | Active query, user filter, failed page refresh, or partial import | Compare the raw API, logs, filters, and site data |

Back up the event file before repair. Event acceptance uses a file lock and
atomic replacements where a rewrite is required. Do not edit a live event file
without controlling its writer.

### Verify a release candidate

Use the [source contract table](ARCHITECTURE.md#source-contracts-and-recorded-evidence).
Root targets cover Go, Python, React, mounted components, and three disposable
whole flows. Real model and image gates need more memory and time.

Required checks cover Go packages under the race detector, model-free Python
tests, mounted component tests, and disposable whole flows. Real-model gates
use 176 licensed photos and require complete artifacts, compatible model
identity, and retrieval quality. `make image-test` verifies runtime behavior,
memory limits, and clean shutdown. `make smoke` checks the deployed gallery
without changing its data. Local redesign evidence and its remaining gaps live
in [spec 4/2](specs/4/2-server-owned-search.md).
