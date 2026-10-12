# Reveries user and operator flows

These flows connect user intent to routes, requests, durable writes, and
failure outcomes. Use [screens](SCREENS.md) for individual controls,
[architecture](ARCHITECTURE.md) for formats and boundaries, and the
[query language](QUERIES.md) for executable filters.

## Open and browse a library

**Story:** A visitor wants to browse photos without knowing their filenames.

1. Open the gallery URL.
2. Wait for browser plugin initialization.
3. Scroll the media stream or use its date scrollbar.
4. Select a thumbnail to open the viewer.
5. Use arrows or swipes to move through the current results.
6. Return with Escape, X, or the grid control.

The server injects initial visible entries into the HTML. React then syncs the
catalogue and events. The browser tries IndexedDB trees first and falls back to
paged database JSON. The list returns to the last viewed entry when that entry
remains available. Sources: [bootstrap](packages/webapp/src/AppContext.tsx),
[database loading](packages/webapp/src/init/useLoadDatabase.ts),
[list](packages/webapp/src/list/FluentList.tsx), and
[viewer](packages/webapp/src/single/MediaView.tsx).

**Success:** The preview decodes and navigation stays inside the current list.

**Persistence:** Viewer preferences persist locally. The last position stays in
memory. Browsing does not write gallery files.

**Failure:** A loader error reports plugin initialization failure. A missing
preview has no separate recovery screen. Check `/files/` and server logs.

## Find media by date, tag, or type

**Story:** A visitor wants one year, videos, or media with a known tag.

1. Choose Years, Tags, or Videos from navigation.
2. Choose a year or tag when the overview requires it.
3. Submit a structured term to narrow the list.
4. Open a result and inspect its details.

Years and Tags aggregate loaded entries. `/years/:year?q=...` combines the year
constraint with the extra query. Examples include `type:video`, `tag:holiday`,
and `year:2024`. Sources: [years](packages/webapp/src/year/Years.tsx),
[tags](packages/webapp/src/tags/Tags.tsx), and
[query binding](packages/webapp/src/init/useSearchFilter.ts).

**Success:** Each result satisfies the known filter.

**Persistence:** The URL carries route filters. Local storage keeps search
context.

**Failure:** A syntax or semantic error clears the list and appears beside the
search field. A valid browser expression with an unsupported key logs the
skipped clause. The native API rejects an unknown comparison.

## Search by meaning

**Story:** A visitor remembers the scene but not a filename or tag.

1. Enter a phrase such as `sunset at beach`.
2. Submit with Enter or the search button.
3. Inspect the ranked previews.
4. Add explicit metadata filters when useful.

The browser converts bare text to one semantic comparison. It sends the text
to the gallery `/text-embed` route. The Go server forwards the JSON request to
the configured embeddings profile. Python returns a SigLIP vector. The browser
compares the vector with compatible image vectors already in the catalogue.
It does not send every image to inference for each search. Sources:
[browser semantic plugin](packages/plugin/src/query/semanticQueryPlugin.ts),
[Go proxy](go/internal/server/text_embed.go), and
[Python route](inference-api/routes.py).

**Success:** Results rank by similarity inside the compatible subset. A match
does not prove that an image contains a fact or identity.

**Persistence:** A 32-entry memory cache reuses text embeddings. Search state
persists locally. Search writes no gallery files.

**Failure:** Missing inference, proxy failure, or invalid vectors produce a
visible search alert and an empty list. The browser removes failed requests
from its cache, so a later retry can succeed. A library with no compatible
vectors can return no results even when inference works.

The native database API accepts an explicit semantic term:

```sh
curl --fail --get \
  --data-urlencode 'q=semantic:"sunset at beach"' \
  http://127.0.0.1:49179/api/database.json
```

Bare API text searches flattened metadata. Browser bare text is semantic.
Image and text vectors compare only when model identity, version identity, and
dimensions match. The native SigLIP version includes its checkpoint revision.

## Find similar images or faces

**Story:** A visitor finds one useful image and wants related media.

1. Open the seed image.
2. Choose Similar images when the control is available.
3. Show annotations and select a face rectangle for face search.
4. Open a match or add a `?q=` filter.

Image similarity uses compatible semantic vectors. It can fall back to paired
legacy `similarityHash` values. Face similarity uses the seed face index and
matching descriptor model. Both comparisons run over loaded browser entries
without a new image inference request. Sources:
[similar plugin](packages/webapp/src/plugin/similarQueryPlugin.ts),
[face plugin](packages/webapp/src/plugin/faceQueryPlugin.ts), and
[annotations](packages/webapp/src/single/MediaAnnotations.tsx).

**Success:** The list contains results inside the configured threshold.

**Persistence:** Only route and search state change. The gallery creates no
named person record.

**Failure:** Missing seed data yields no matches. A hidden control can mean
absent data or a disabled viewer feature. The SFace adapter omits unmeasured
age and gender fields.

## Browse a place

**Story:** A visitor wants media near a remembered location.

1. Open Map from a result list or the viewer.
2. Pan or zoom to the place.
3. Open a marker or cluster.
4. Select a preview, date range, or coordinate-range link.

The map uses active results with nonzero coordinates. It fetches OpenStreetMap
tiles. A viewer map action centers the entry at zoom 14. Panning and zooming
replace `lat`, `lng`, and `zoom` in the URL. Sources:
[map](packages/webapp/src/map/Map.tsx),
[popups](packages/webapp/src/map/ClusterMarker.tsx), and
[URL state](packages/webapp/src/map/queryParams.ts).

**Success:** A popup leads to an entry or bounded search.

**Persistence:** The URL keeps the view. The flow does not edit locations.

**Failure:** Missing or zero coordinates omit media. Empty bounds and tile
failures have no gallery-specific recovery screen.

## Tag one image

**Story:** A visitor wants a durable label without changing the source file.

1. Open the viewer details panel.
2. Choose Edit tags.
3. Add chips with Enter or comma.
4. Remove unwanted chips with X.
5. Choose Save Tags.
6. If the save fails, read the alert and choose Retry.

The dialog compares the final names with the entry tags. It creates one
`userAction` event with the required `addTag` and `removeTag` actions. The Go
server validates and appends the event, reprojects the catalogue, and then
publishes it to open browsers. Sources:
[details submit](packages/webapp/src/single/Details.tsx),
[tag service](packages/webapp/src/api/ApiService.ts),
[event handler](go/cmd/reveries/events.go), and
[state projection](go/cmd/reveries/state.go).

**Success:** The server accepts the event. The dialog closes and another open
browser receives the tag through SSE.

**Persistence:** Manual tags live in `events.db`. Source media stay unchanged.

**Failure:** An HTTP or network failure leaves the dialog and draft visible.
The submit label becomes Retry and the alert contains the actionable error.
The browser does not dispatch the failed event to its entry store. No durable
offline queue exists.

## Tag a selection

**Story:** A visitor wants to label or unlabel a group of media.

1. Open the relevant result list.
2. Enter Edit mode.
3. Use Reset all if a saved selection is not intended.
4. Select tiles, Shift-click a range, or long-press a range endpoint.
5. Review View selected and the Edit N count.
6. Open Edit N media.
7. Add tags or finish a `-tag` removal chip with Enter or comma.
8. Submit Add Tags.

All selects the current result list. Invert changes current results without
discarding selections elsewhere. The dialog applies operations to every
selected ID, including hidden selected IDs. Select a bulk chip name to toggle
add and remove. X deletes the operation. Sources:
[selection store](packages/webapp/src/store/edit-mode-store.ts),
[navbar](packages/webapp/src/navbar/EditNavBar.tsx), and
[dialog](packages/webapp/src/dialog/tag-dialog.tsx).

**Success:** One accepted event targets the intended IDs.

**Persistence:** Selection and edit mode persist in local storage. Tag changes
persist in the event log.

**Failure:** The dialog keeps the draft and shows Retry. An empty selection can
reach the dialog, so review the count before submitting.

## Create and play a collection

**Story:** A visitor wants an ordered album or slideshow that survives reload.

1. Open Collections from navigation.
2. Choose Create collection.
3. Enter a name and choose Album or Slideshow.
4. Select media and arrange the playback order.
5. Choose Save collection.
6. Use Previous, Play, Pause, or Next in the collection player.

The editor stores full entry IDs in explicit order. Save sends `PUT
/api/collections/:id`. The server writes a `putCollection` event and returns
the projected collection. The list updates after collection SSE events.
Sources: [collection editor](packages/webapp/src/collections/CollectionEditor.tsx),
[browser API](packages/webapp/src/collections/api.ts), and
[server API](go/cmd/reveries/collections.go).

**Success:** The collection appears in the list and keeps its member order
after reload or process restart.

**Persistence:** Albums and slideshows live as collection events in
`events.db`. Editing replaces one collection. Deleting appends a
`deleteCollection` event.

**Failure:** A failed load shows Retry. A failed save keeps the ordered draft
and shows an alert. Playback skips missing media but the saved ID remains.
Static exports show collections and disable create, edit, and delete controls.

## Share or download an entry

**Story:** A visitor wants to copy a link or download an original.

1. Open the details panel.
2. Choose Share media to copy the viewer URL.
3. Choose a source download when the source allows it.

Sharing copies an address. It does not create a grant or expiring token. The
recipient needs access to the server. `/share/:id` asks the server for the
visible entry and injects social metadata. Source downloads require
`sources[].downloadable: true` and an online source. Sources:
[details](packages/webapp/src/single/Details.tsx),
[share selection](go/cmd/reveries/query.go), and
[source route](go/cmd/reveries/sources.go).

**Success:** The URL opens the entry or the source route returns the original
bytes.

**Persistence:** Sharing creates no server record.

**Failure:** Clipboard failure has no in-app message. Missing, disabled, or
inaccessible originals return an HTTP error.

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

**Success:** Entries contain valid `semanticEmbedding` objects. Browser bare
text and native explicit `semantic:` queries use compatible vectors.

**Failure:** Artifact counts do not prove ranking quality. `/ready` proves that
the service loaded its models. It does not prove that the catalogue contains
their output. A checkpoint change changes the native SigLIP version identity.

### Use MCP

**Story:** An agent wants to search and organize the gallery through the
server's normal access boundary.

1. Connect a Streamable HTTP MCP client to `/mcp`.
2. Supply Basic credentials when the gallery requires them.
3. List the eight tools.
4. Search or inspect entries.
5. Use `tag` or collection tools for durable changes.

MCP calls the in-process REST routes. The same prefix, credentials, query
filters, validation, event log, and SSE publication therefore apply. Entry
results remove embedding arrays and face descriptor arrays. Source:
[MCP handler](go/cmd/reveries/mcp.go).

**Success:** The REST and browser views show accepted MCP mutations.

**Failure:** Tool errors return an MCP error result. Invalid full IDs,
collection IDs, actions, or gallery responses do not mutate state.

### Export or remove derived data

**Story:** An operator wants a static subset, XMP sidecars, or less storage.

`reveries export static` creates a browsable directory or archive. It includes
projected tags and collections. `reveries export meta` writes sidecars and
supports `--dry-run`. `reveries database remove --query ... --dry-run` previews
a catalogue rewrite. `reveries storage purge --dry-run` reports orphaned
storage. Sources: [static export](go/internal/export/static.go),
[metadata export](go/internal/export/meta.go),
[database removal](go/internal/database/filter.go), and
[storage purge](go/internal/storage/purge_orphan_files.go).

Removing a database entry does not delete the source media. Review dry-run
output and backups before a destructive run.

### Recover from a failed write or stale gallery

| Symptom | Cause to check | Recovery check |
| --- | --- | --- |
| New files do not appear | Import is disabled, watcher failed, or source is offline | Run import, inspect logs, and compare entry IDs |
| `/ready` returns 503 | Database or event reload failed | Repair the named file and wait for reload |
| A tag dialog shows Retry | The event request failed | Read the alert, check the event API, and retry |
| Another browser misses an edit | SSE disconnected or mutation failed | Check the stream, event log, and fresh API entry |
| A collection has Missing media | A saved member is outside the current catalogue | Restore the media or edit the collection |
| Semantic search errors | Missing URL, unavailable models, or invalid response | Check `/text-embed`, service `/ready`, and entry vectors |
| Semantic search returns nothing | Missing, incompatible, or below-threshold vectors | Inspect artifacts and `semanticEmbedding` identity |
| An API returns HTML | A proxy or prefix sent the request to the browser route | Check the base URL, prefix, content type, and route |
| The gallery looks incomplete | Active query, user filter, stale cache, or partial import | Compare the raw API, logs, filters, and site data |

Back up the event file before repair. Event acceptance uses a file lock and
atomic replacements where a rewrite is required. Do not edit a live event file
without controlling its writer.

### Verify a release candidate

Use the [source contract table](ARCHITECTURE.md#source-contracts-and-recorded-evidence).
Root targets cover Go, Python, React, mounted components, and four disposable
whole flows. Real model and image gates need more memory and time.

Required checks cover 16 Go packages under the race detector, 32 fast Python
tests, 32 mounted component tests, and four disposable whole flows. Real-model
gates use 176 licensed photos and require complete artifacts, compatible model
identity, and retrieval quality. `make image-test` verifies runtime behavior,
memory limits, and clean shutdown. `make smoke` checks the deployed gallery
without changing its data.
