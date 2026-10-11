# Reveries user and operator flows

These flows describe the main checkout at `3f964db2cbc353d2b92387340afb271804cbcad1`, reviewed on 2026-10-11.
They connect user intent to routes, requests, durable writes, and failure outcomes.
Use [screens](SCREENS.md) for individual controls and [architecture](ARCHITECTURE.md) for formats and API differences.
Use the [query language](QUERIES.md) for executable filters and their error behavior.

## Open and browse a library

**Story:** A visitor wants to browse existing photos without knowing their filenames.

1. Open the gallery URL.
2. Wait for browser plugin initialization.
3. Scroll the media stream or use its date scrollbar.
4. Tap a thumbnail to open the viewer.
5. Use arrows or swipes to move through the current results.
6. Return with Escape, X, or the grid control.

The server injects initial entries into HTML. React then loads catalogue data and events independently.
The browser first tries IndexedDB trees. It falls back to paged database JSON when tree sync fails.
The list returns to the last viewed entry when that entry remains available.
Sources: [bootstrap](packages/webapp/src/AppContext.tsx), [database loading](packages/webapp/src/init/useLoadDatabase.ts),
[list](packages/webapp/src/list/FluentList.tsx), [viewer](packages/webapp/src/single/MediaView.tsx).

**Success:** The selected preview decodes and navigation stays within the current result list.
**Persistence:** The server files remain unchanged. Viewer preferences persist locally, while the last viewer position stays in memory.
**Failure:** A loader error indicates plugin initialization failure. An empty list can also reflect failed data loading without a visible error.
A missing image does not create a separate recovery screen. Check the relevant `/files/` response and server logs.

## Find media by date, tag, or type

**Story:** A visitor wants photos from one year, videos, or media with a known tag.

1. Choose Years, Tags, or Videos from navigation.
2. Choose a year or tag when the overview requires it.
3. Submit a structured term to narrow the result list.
4. Open a result and inspect its details.

Years and Tags aggregate all loaded entries. Map and result lists use the active result set.
`/years/:year?q=...` combines the year constraint with the extra query.
Examples include `type:video`, `tag:holiday`, and `year:2024`.
Sources: [years](packages/webapp/src/year/Years.tsx), [tags](packages/webapp/src/tags/Tags.tsx),
[query binding](packages/webapp/src/init/useSearchFilter.ts).

**Success:** Every result satisfies the intended known filter.
**Persistence:** The URL carries route filters. Local storage also retains search context.
**Failure:** A valid unsupported expression becomes a match-all clause. A blank list has no dedicated no-results message.
The main Go API ignores `q=` even when the browser can filter its downloaded metadata.

## Search by meaning

**Story:** A visitor remembers the scene but not a filename or tag.

1. Enter a phrase such as `sunset at beach`.
2. Submit with Enter or the search button.
3. Inspect the ranked previews.
4. Refine with explicit metadata filters if needed.

The browser converts bare text to a semantic comparison.
It POSTs the text to the gallery's `/text-embed` route. The Node reference forwards that request to the configured inference URL.
Python returns a SigLIP vector. The browser compares it with compatible image vectors already loaded from the catalogue.
The browser does not send all images to inference during each search.
Sources: [semantic plugin](packages/plugin/src/query/semanticQueryPlugin.ts), [proxy](packages/server/src/api/text-embed.js), [Python route](inference-api/routes.py).

**Success:** Results rank by computed similarity within the compatible subset of the library.
A match is not proof that the image contains a named fact or identity.
**Persistence:** A bounded in-memory cache reuses text embeddings. Search state persists locally. The query writes no gallery files.
**Failure:** Missing inference, proxy failure, or invalid vectors produce a search alert and clear results.
No compatible image vectors can produce an empty list even when text inference works.
The main Go server has no `/text-embed` handler, so this path is unavailable through that server.

For parity development against a separately running Node reference, an API client must use an explicit semantic term:

```sh
curl --fail --get --data-urlencode 'q=semantic:"sunset at beach"' \
  http://127.0.0.1:3000/api/database.json
```

That example targets the Node reference, not the Go product server. Bare reference API text uses metadata matching.
Do not compare browser and API free-text results as though they run the same query.
The current SigLIP wire version does not encode the checkpoint revision. Keep image and text model revisions aligned operationally.

## Find similar images or faces

**Story:** A visitor finds one useful image and wants related media.

1. Open the seed image.
2. Choose Similar images when the control is available.
3. To search faces, show annotations and click a face rectangle.
4. Open a match or add a `?q=` filter through the search input.

Image similarity uses compatible semantic vectors or paired legacy hashes.
Face similarity uses the seed's zero-based face index and matching descriptor-model identity.
Both comparisons run over loaded browser entries. These actions do not need a new image-inference request.
Sources: [similar plugin](packages/webapp/src/plugin/similarQueryPlugin.ts), [face plugin](packages/webapp/src/plugin/faceQueryPlugin.ts),
[annotations](packages/webapp/src/single/MediaAnnotations.tsx).

**Success:** A ranked result list appears within the configured comparison threshold.
**Persistence:** Only route/search state changes. The gallery creates no named people or albums.
**Failure:** Missing seed data yields no matches. A hidden control can mean absent data or a disabled viewer feature.
Age-zero and unknown-gender labels from the current Python adapter are compatibility fields, not demographic estimates.

## Browse a place

**Story:** A visitor wants media near a remembered location.

1. Open Map from a result list or the viewer.
2. Pan or zoom to the place.
3. Open a marker or cluster.
4. Select a preview, date range, or coordinate-range link.

The map uses active results with truthy coordinates. It fetches OpenStreetMap tiles externally.
A viewer map action sets the entry's coordinates and zoom 14.
Panning and zooming replace `lat`, `lng`, and `zoom` in the URL.
Sources: [map](packages/webapp/src/map/Map.tsx), [popups](packages/webapp/src/map/ClusterMarker.tsx), [URL state](packages/webapp/src/map/queryParams.ts).

**Success:** A popup leads to the entry or a bounded search.
**Persistence:** The URL retains the view. No location edit occurs.
**Failure:** Missing coordinates omit media. Zero-coordinate entries are also omitted by the current truthiness test.
Empty bounds and tile failures have no dedicated gallery recovery screen.

## Tag one image

**Story:** A visitor wants a durable label on one entry without changing the original file.

1. Open the viewer details panel.
2. Choose Edit tags.
3. Add chips with Enter or comma.
4. Remove unwanted chips with X.
5. Choose Save Tags.
6. Reload and verify the result before treating an important edit as durable.

The dialog compares its final names with the entry's original names.
It creates one event containing the required `addTag` and `removeTag` actions.
The browser applies the event before posting it. The server appends the accepted event to `events.db`.
Sources: [details submit](packages/webapp/src/single/Details.tsx), [tag service](packages/webapp/src/api/ApiService.ts),
[Node events](packages/server/src/api/events/index.js), [Go events](go/cmd/gallery/events.go).

**Success:** The event is durable and a fresh load replays the tag.
**Persistence:** Manual tags live in the event log. Original images stay unchanged.
**Failure:** HTTP errors are not checked by the browser POST helper. The dialog can close despite a rejected write.
Network errors leave optimistic edits in memory without durable retry or rollback.
There is no save-error banner. Inspect `/api/events.json` or verify after a fresh load.

Node applies accepted events to its catalogue response and emits unnamed SSE messages.
Go appends the event but does not update its catalogue response.
Go also emits named SSE events that the current browser's `message` listener does not consume.
A second open browser is therefore not a reliable live-update check for the Go server.

## Tag a selection

**Story:** A visitor wants to label or unlabel a group of photos.

1. Open the relevant result list.
2. Enter Edit mode.
3. Use Reset all if a saved selection is not intended.
4. Select tiles, Shift-click a range, or long-press a range endpoint.
5. Review View selected and the Edit N count.
6. Open Edit N media.
7. Add tags or finish a `-tag` removal chip with Enter or comma.
8. Submit Add Tags and verify persistence.

All selects the current result list. Invert changes current results without discarding selections elsewhere.
The dialog applies operations to every selected ID, including IDs outside the visible filter.
Click a bulk chip's name to toggle add/remove. X deletes the operation from the draft.
Sources: [selection store](packages/webapp/src/store/edit-mode-store.ts), [navbar](packages/webapp/src/navbar/EditNavBar.tsx), [dialog](packages/webapp/src/dialog/tag-dialog.tsx).

**Success:** The event targets the intended IDs and persists the requested operations.
**Persistence:** Selection and edit mode persist in local storage. Back does not clear them.
**Failure:** The same optimistic-save limits apply as single-entry tagging.
An empty selection can reach the dialog. Do not infer server acceptance from dialog closure.

## Share or download an entry

**Story:** A visitor wants to give another person a link or obtain a source file.

1. Open the details panel.
2. Choose Share media to copy the viewer URL.
3. For originals, choose the download link on an enabled source file.

Sharing copies an address. It does not create a public grant or an expiring token.
The recipient needs access to the same server and a catalogue state that can resolve the entry.
The viewer searches its current loaded results and does not fetch an entry by ID.
A saved restrictive search can interfere with a direct share URL.

Original downloads require `sources[].downloadable: true`, an online source, and the Node source API.
They expose the original file rather than a rendered preview.
The Go server injects no downloadable sources and has no source API.
Sources: [details](packages/webapp/src/single/Details.tsx), [Node source route](packages/server/src/api/sources.js), [viewer lookup](packages/webapp/src/single/MediaView.tsx).

**Success:** The URL opens for the recipient or the source file request returns the intended bytes.
**Persistence:** Sharing creates no server record.
**Failure:** Clipboard failure has no in-app feedback. Missing or inaccessible originals return an HTTP failure.
Node social-preview metadata has known selection/dimension defects, RV12 and RV13 in [BUGS.md](BUGS.md).

## Operator flows

### Import source media

**Story:** An operator wants new source files to appear with previews and useful metadata.

Follow the exact instance commands in [INSTALL.md](INSTALL.md#populate-the-catalogue).
Run `index` for each source, then `extract`, then `database create`.
The index command takes explicit paths. The other stages read configuration.
Model services must be ready and reachable from the extraction process before model artifacts can be produced.

**Output:** Source indices, derived storage artifacts, and a replaced compressed catalogue.
**Check:** Inspect logs, preview counts, representative artifacts, and catalogue fields.
Do not use extraction exit zero as the sole acceptance condition.
Database creation exits nonzero on build errors. Its unchanged result does not mean new model data was generated.
Sources: [index CLI](packages/cli/src/file-index/create-update.js), [extract CLI](packages/cli/src/extractor.js), [database CLI](packages/cli/src/database.js).

Node can orchestrate imports with `run import --initial --update` or `--watch`.
[Run commands](packages/cli/src/run.js) expose watch delay, maximum delay, and polling options.
The Go executable cannot run this pipeline. Restart Go after the Node pipeline replaces its database.

### Register and inspect a service plugin

**Story:** An operator wants an optional extractor service without installing that service's runtime into the gallery.

1. Start the service on a reachable private URL.
2. Check `/plugin.json`, `/ready`, and the capability's extraction schema.
3. Add the base URL to `pluginManager.plugins`.
4. Run a new Node batch process to load the configuration.
5. Inspect registration with `sudo docker compose run --rm --no-deps cli plugin list --long` from the instance directory.
6. Run extraction and inspect artifacts plus failure manifests.
7. Rebuild the catalogue and verify mapped fields.

Check each service's `/ready` directly. The CLI listing does not certify inference readiness or successful extraction.
The loader validates descriptor version, hooks, suffixes, and schema support.
A service's `fields` maps response paths under the entry's `plugin` namespace.
The current remote implementation binds extractor and database hooks, not remote query or UI code.
Source: [loader](packages/plugin/src/manager/load/loader.ts), [descriptor](packages/plugin/src/manager/remote/descriptor.ts), [adapter](packages/plugin/src/manager/remote/remotePlugin.ts).

**Success:** The service reports registered and ready, and produced fields appear in rebuilt entries.
**Failure:** Registration failure and live unready state are distinct.
A service unavailable at registration can leave no stage and no per-entry manifest.
Registered extraction failures append `<plugin-name>-failures.ndjson`, but do not guarantee a failing CLI exit.
There is no plugin dashboard in React. `/api/plugins.json` exists in the Node reference, not the main Go executable.

### Add or replace semantic artifacts

**Story:** An operator wants semantic search over an existing HomeGallery library.

Run the read-only [migration helper](scripts/migrate-to-siglip.sh), then follow [MIGRATION.md](docs/MIGRATION.md).
Preserve `similarity-embeddings.json` and legacy face descriptors.
Missing semantic artifacts can be generated by a rerun. Existing artifact suffixes suppress extraction.
Validate model identity and dimensions before treating mixed libraries as searchable.

**Success:** Rebuilt entries include compatible semantic vectors. A Node reference can verify text-query parity during development.
The current Go product server still requires its missing text-query route.
**Failure:** Artifact counts alone do not prove vector validity or ranking quality.
A successful `/ready` says models loaded, not that the library contains their output.
Revision changes require an explicit compatibility check because the current SigLIP wire version omits revision identity.

### Export or remove derived data

**Story:** An operator wants a static subset, sidecar metadata, or reclaimed storage.

The [Node export command](packages/cli/src/export.js) provides `export static` and `export meta`.
Static export takes a query, output directory, or archive destination and creates a browsable export.
It is a separate output, not a new React collection or an automatically synchronized share.
Metadata export writes XMP sidecars and can use `--dry-run` to inspect work before writes.

`database remove --query <query> --dry-run` inspects a catalogue rewrite.
Removing a database entry does not itself delete the source photograph.
`storage purge --dry-run` identifies orphaned storage using the configured catalogue and optional indices.
Review those results and preserve backups before invoking either command without `--dry-run`.
Sources: [database removal](packages/cli/src/database.js), [storage purge](packages/cli/src/storage.js).
Do not use purge as an inference-retry mechanism. Originals, indices, event files, and generated previews serve different purposes.

### Recover from a failed write or stale gallery

**Story:** An operator wants to recover without silently losing manual tags or replacing valid data with partial output.

| Symptom | Source-level cause to check | Recovery check |
| --- | --- | --- |
| New files do not appear on Go | Database loads once at startup | Rebuild with Node, restart Go, compare entry IDs |
| Tags appear until reload | Optimistic browser state without an accepted event | Inspect event file/API and POST response status |
| Other browser does not update on Go | Named SSE event mismatch | Reload events. Do not assume live replay |
| Semantic search errors | Missing proxy, wrong URL, unavailable models, invalid response | Check the serving runtime's routes, service `/ready`, and catalogue vectors |
| Semantic search returns nothing | Missing, incompatible, or below-threshold vectors | Inspect artifacts and rebuilt `semanticEmbedding` fields |
| Extraction exits zero but inference is absent | Built-in logged failures, skipped artifacts, or unregistered services | Inspect logs, plugin state, and manifests before rerunning |
| API returns HTML | Request reached catch-all webapp route | Verify runtime and route registration |
| Empty or incomplete gallery | Read failure, stale cache, incomplete import, active filter/selection | Compare raw API entries, logs, browser filter, and site data |

[API clients](packages/webapp/src/api/api.ts), [Go handlers](go/cmd/gallery/main.go),
[Node database loading](packages/server/src/api/database/read-database.js), and [extraction](packages/extractor/src/extract/image/api-server.js) define these paths.
Back up the event file before repair. The Node event reader can skip malformed lines while returning other events.
A successful reader result is not proof that all edits survived.

### Verify a release or Go cutover

**Story:** A maintainer wants evidence that a runtime replacement preserves the gallery contract.

Use the separate [verification gates](ARCHITECTURE.md#verification-gates).
Root `make test-all` does not run Go parity or the deployed Playwright suite.
Go parity exercises a listed set of differential fixtures. Helpers can pass while the public executable omits their routes.
Live byte comparisons cover only their listed database pages and sampled previews.

A cutover needs observable agreement on queries, authentication, events, source files, browser configuration, reloads, and import outcomes.
Real-weight verification needs actual image/text inference and recorded ranking expectations.
The Python integration directory currently uses mocks. A fixture's name does not prove real model loading.
Do not promote `.port-go` or concurrent cutover work to current documentation until its code reaches the main checkout and its gates are checked.
