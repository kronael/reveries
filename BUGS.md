## Open

### RV278 — The database holds every face twice (2026-12-30)

`faces` has each face with its descriptor, and `plugin.inferenceVision.faces.data`
has the same faces as the vision service found them. Nothing in the gallery reads
the second list. It costs about 1 KiB of memory and 2.5 KB of file per face.
Proposal: drop the `data` field of the faces capability in
`inference-api/services.py`. That changes what `database.db` and
`/api/database.json` hold, so the owner decides.

- **Severity:** low
- **Status:** open

### RV277 — A copy of a photo in a second folder shows that folder's name to a guest (2026-12-29)

A guest with `path:20240518_our-trip` gets a photo with all its files. When a
copy lies in another folder, the name and date of that folder show in Albums,
suggestions, Details, `GET /api/database.json` and a ZIP. The other photos of
that folder stay hidden. Proposal: give a user with a filter only the files that
pass it, before the album rows are made.

- **Severity:** low
- **Status:** open

### RV275 — Move offers a linked folder and then refuses it (2026-12-29)

The list of folders comes from the photos, so it holds linked folders. Move into
one answers `trip is not a folder` and changes nothing
(`handleFolders` and `checkFolder` in `go/cmd/reveries/move.go`).

- **Severity:** low
- **Status:** open

### RV274 — An invite can look used where a filter shuts its photos out (2026-12-28)

`addsPhotos` in `go/cmd/reveries/invites.go` finds an invite's filter in the
member's by its text. A filter written by hand such as
`index=a not ((tag:c) or (tag:d))` holds `(tag:c) or (`, so an invite for
`tag:c` opens the photo list and adds nothing. No use is spent.

- **Severity:** low
- **Status:** open. An admin edits the user's filter.

### RV272 — Turning a phone at the end of the list leaves the last photos below (2026-12-27)

The first visible photo stays in view. At 390x844 turned to 844x390 the list
then stops 689 px before its end. Press End or scroll on.

- **Severity:** low
- **Status:** open
- **Source:** `packages/webapp/src/list/VirtualScroll.tsx`

### RV271 — Move and Trash wait for every name and tag still being written (2026-12-27)

`gallery.waitSidecars()` in `go/cmd/reveries/move.go` waits for the whole queue
of sidecar files, not only for those of the photos that move. An unrelated photo
sent to Trash right after a rename of 214 photos took 24.3 s. A proxy may give
up first. Proposal: wait only while a chosen photo is still in the queue.

- **Severity:** low
- **Status:** open

### RV270 — Every tag, name or merge decodes again each photo that an event touches (2026-12-27)

`ProjectEvents` in `go/internal/query/event_state.go` decodes and encodes every
photo that any event names, and `projectLocked` runs it up to three times per
change, so a change grows with the number of photos ever tagged or named. With
whole people named that is nearly every photo. Measured: one tag on one photo
took 0.8 to 1.4 s with 307 photos and 1.9 to 17.5 s with 589, and 0.07 s with
51, on a 24-thread machine. A Raspberry Pi takes longer. Proposal: keep the
decoded photos that the new event does not name. It needs a cache that knows
which events shaped each photo, which is more than a small change.

- **Severity:** medium
- **Status:** open

### RV269 — A viewer can see a name that only hidden photos carry (2026-12-27)

`projectLocked` in `go/cmd/reveries/state.go` names face groups from the tags
of every photo, also those a viewer's filter hides, and gives the name to the
group's other photos. A viewer who may see one of those reads the name on it
and on their People card.

- **Severity:** low
- **Status:** open: naming per viewer needs a projection per user.

### RV268 — A merge of two named people without a found face keeps an old name (2026-12-27)

A stored merge finds a part whose name has changed by the face boxes that it
recorded (`resolvePerson` in `go/cmd/reveries/person_merge.go`). A person who is
a tag only has none, so after a new name the merged card keeps the old one in
its title. Its photos stay right. Found by reading the code.

- **Severity:** low
- **Status:** open

### RV267 — A person's page inside a searched People cannot be renamed (2026-12-27)

After a search, a named card's list is the search and the name together, and
`setListPerson` in `go/cmd/reveries/person_list.go` reads only a list of one
term. The title is then plain text. The same person opened from People
without a search has the naming title.

- **Severity:** low
- **Status:** open

### RV266 — An unmounted disk inside a source drops its photos (2026-12-27)

The guard of an unmounted source (`unmounted` in `go/internal/index/index.go`)
keeps the photos only when the whole source folder holds nothing. A disk mounted
on a folder inside a source leaves that folder empty when it is away, and a
source mount folder with any stray file is not empty either. The next import
takes their photos out of the gallery; it adds them again when the disk is back.
Telling such a folder from an emptied one needs the list of mount points to be
kept between starts.

- **Severity:** low
- **Status:** open: originals and tags stay, and the photos return with the disk.

### RV263 — A photo taken near midnight can open the list of the neighbouring day (2026-12-26)

The web shows a photo's time in the zone of the browser
(`packages/webapp/src/utils/format.ts`), while the server groups days in UTC
(`dayQuery` in `go/cmd/reveries/list_name.go`). A photo of
`2024-02-12T23:30Z` reads 13 February in Prague, and its date in Details opens
`12 February 2024`. `dayQuery` answers day 12 and `en-GB` in `Europe/Prague`
prints 13 February.

A link that asks for the hours of the displayed day has to join two UTC days:
`(year:2024 month:02 day:12 hour>=23) or (year:2024 month:02 day:13 hour<23)`.
`listName` gives that list its query text as the title. Titling it needs a new
server rule that reads a local day out of such hour ranges, with `minute`
terms in half-hour zones and 23 or 25 hours at a clock change. The day lists of
Browse and Similar group by the UTC day too.

- **Severity:** low
- **Status:** open: showing UTC would shift the hour of every phone photo, and
  the hour-range link needs the new title rule.

## Long-term technical debt

Accepted costs. Pay one down when its trigger fires.

### RV169 — Large-gallery requests can exceed the latency bound (2026-10-13)

A first or newly typed request at 100,000 entries can exceed the 50 ms bound.
Generation metadata is precomputed once, and each generation answers a
repeated identical search or suggestion request from its answer map
(`go/cmd/reveries/answers.go`). A cold request still filters, sorts, and counts
entries. Fifty requests per case through the real route tree, before the
answer map, produce these p95 results without race instrumentation on
2026-10-14:

| Request | Measured p95 | Bound |
| --- | --- | --- |
| Empty search | 45.91368 ms | 50 ms |
| Tag search | 29.244163 ms | 50 ms |
| Year search | 18.511008 ms | 50 ms |
| Around search | 55.630108 ms | 50 ms |
| Suggestions | 82.085744 ms | 50 ms |
| Suggestions with text | 70.979296 ms | 50 ms |
| Suggestions with query | 34.66853 ms | 50 ms |
| Warm semantic search | 60.346449 ms | 200 ms |
| Similar search | 156.101944 ms | 200 ms |
| Browse Home | 70.989434 ms | 200 ms |
| Browse sections | 99.605232 ms | 200 ms |
| Browse groups | 94.082913 ms | 200 ms |

All three browse cases pass their 200 ms bound. With `GOMEMLIMIT=400MiB`,
the fixture measures 369.9 MiB live Go heap and 476.0 MiB peak RSS.
Peak RSS passes the 512 MiB bound. These synthetic measurements do not
establish production latency or a cache guarantee.

A search for bare words also builds the text of every entry, about 10 µs each
in a benchmark of one entry on 24 cores, so about 1 s of cold cost at 100,000
entries. The latency gate measures cached answers and does not show it.

- **Severity:** low
- **Scope:** server search latency
- **Affected:** the first or newly typed search and suggestion request over large result lists
- **Source:** `go/cmd/reveries/search.go`, `go/cmd/reveries/suggest.go`
- **Measured:** `go/cmd/reveries/search_latency_linux_test.go::TestSearchLatency`,
  `make -C go test-latency` at source `51d33c8e6665911401d8303a93e8772653089853`, 2026-10-14.
  Local log: `/tmp/reveries-v1-refine-latency.log`.
  At source `10d90e41f517c5ffb5592e48d2e6c65ec24dca4c`, 2026-10-25, load 3-4: around 58.0 ms,
  suggestions 112.4 ms and suggestions with text 79.5 ms fail 50 ms; the other cases pass.
  At source `0974eca28de7a19d97576bb050984eb11e4ab004`, 2026-11-29, load 18-23, with the answer map:
  every case passes, the largest p95 is tag search at 40.5 ms, and peak RSS is 505.8 MiB.
  The gate measures repeated requests, so it no longer shows the cold cost.
- **Status:** deferred, long-term technical debt; the owner accepted it for cold requests.
- **Fix:** Add a cold benchmark that uses distinct queries with the existing
  100,000-entry fixture and reports around-search and suggestion p95 separately.
  Keep the existing repeated-request bounds.

### RV170 — Inference runs on a custom service where a stock model server may do (2026-10-17)

`inference-api` serves SigLIP (`siglip.py`), object detection (`objects.py`)
and YuNet with SFace (`faces.py`) through about 500 lines of FastAPI adapters.
Stock model servers (Triton, TorchServe, BentoML,
Infinity) serve several models from one configured server. Whether one of them
runs these models, on CPU, inside the 3 GiB limit, with less to maintain
than the adapters, is not checked.

- **Status:** deferred, long-term technical debt. The owner keeps
  the custom service for now and makes it one app with mounted sub-apps.
- **Options:** (a) keep the custom service; (b) move the models to one stock
  server and keep only thin Go-side clients; (c) mix, stock server for SigLIP,
  custom code for faces.
- **Default if nothing is decided:** (a).
- **Fix:** Keep the mounted FastAPI app. Test one CPU server with the pinned
  gallery models against the current HTTP fixtures
  and 3 GiB RSS budget before proposing any migration.

### RV259 — A very large library needs more than 512 MiB (2026-12-26)

Every photo keeps its entry, its embedding and its face vectors in memory as
64-bit numbers.

- **Severity:** low until a library nears the size
- **Scope:** server memory
- **Affected:** libraries above about 20,000 fully analysed photos; estimated from
  about 14 KiB per photo with one face, 21 KiB with three and 5 KiB without
  vectors
- **Source:** `go/internal/query/vectors.go`
- **Measured:** synthetic libraries on a desktop: 20,000 photos with one face
  load, reload and go into one answer within 406 MiB, 50,000 without vectors
  start within 512 MiB. An import on top of a loaded library that large, and a
  Raspberry Pi 5, are not measured
- **Status:** deferred, long-term technical debt. Pay it when the gallery passes
  15,000 analysed photos.
- **Fix:** Keep the vectors as 8-bit numbers in one flat file that can be made
  again from the database, about 79 MB for 100,000 photos, and read it in blocks.

### RV264 — Each import reads every unchanged photo's results again (2026-12-27)

One new or moved file rebuilds the database from everything. For every photo
`database.Build` lists the storage folder and reads every JSON artifact
(`go/internal/database/build.go`, `mapEntry`), and then reads and compares the
whole `database.db`. The pass for missing results reads `faces.json` or stats
the other results of every photo (`lacksRemoteArtifact` in
`go/internal/extractor/pipeline.go`). So one photo wakes the storage disk for
the whole library. Building only what changed needs its own way to see a result
a plugin added late, about 60 lines or more.

- **Severity:** low
- **Status:** accepted: imports happen only for a signed-in person. Pay it when
  an import is slow.

### RV167 — Image and build provenance gaps (2026-10-12)

The base images are pinned by tag
(`node:22.23.2-bookworm-slim`, `golang:1.27.2-bookworm`,
`debian:bookworm-slim`, `python:3.13.5-slim-bookworm`), not by digest, and the
apt packages are unpinned.

- **Severity:** low
- **Scope:** images, CI
- **Affected:** every image build
- **Source:** `Dockerfile`, `inference-api/Dockerfile`, `.github/workflows/build-docker-images.yml`, `.github/workflows/build-inference-image.yml`
- **Measured:** no test — ops
- **Status:** deferred, long-term technical debt
- **Fix:** Pin each base to a verified multi-platform manifest digest. Pin apt
  packages against a dated Debian snapshot and build both supported architectures.

## Ruled not a defect

- **RV48:** `extractor.apiServer` keeps its name. It is a configuration key people have in their files.
- **RV111:** metadata is held until extraction ends. An import extracts at most 200 files at a time, so the memory is bounded.
- **RV230, RV231:** the schema accepts an index-only online source, and the example YAML can miss a required property. Neither stops a working configuration.
- **RV239:** Merge people shows with fewer than two people. Such a gallery has no people to browse either.
- **RV246:** a late plugin service registers after the ones that answered first. Order matters only when two services claim one field, and registration refuses that.
- **RV249:** Actions can open empty when the map is disabled, the list is empty and no change waits. Nobody runs that.
- **RV260:** two of the three people of the demo set have no People card. Their four portraits lie further apart than portraits of different people, and a mixed card is worse than none. A person tag or Merge people names them.
- **RV251:** video previews made before 2026-12-24 keep their location tag. Only signed-in members can load them; making a photo link removes the tag.
- **RV252:** each Similar lane scans the catalogue. No slow lane has been measured.
- **RV253:** a page of text that takes over 15 seconds is read in part. The limit keeps one document from holding the queue.
- **RV254:** filling old photos rebuilds the catalogue once per batch of 100. It runs once after an upgrade, beside normal use.
- **RV255:** results can shift while the inference service recovers during paging. The next search is right.
