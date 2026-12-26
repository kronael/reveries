## Open

### RV256 — A name with both quote marks breaks a page of rows (2026-12-25)

A trip or folder whose name holds both `"` and `'` cannot be written as a
query. Albums, and Stories with such a trip tag, answer 500 for the whole page
of rows that holds it. The end card of a story leaves such a story out.

- **Severity:** low
- **Affected:** hand-made `journey/trip/` tags and folders with both marks
- **Source:** `go/cmd/reveries/browse_stories.go`, `go/cmd/reveries/browse_groups.go`, `suggestionQuery`
- **Status:** open
- **Fix:** let the query language escape a quote mark inside a quoted word.

### RV257 — A change of category asks for rows of the old one (2026-12-25)

Choosing Stories from Albums first sends up to three row requests with the
section keys of Albums. They answer 404 and nothing shows.

- **Severity:** low
- **Affected:** every change between Years, Albums, Stories and Users
- **Source:** `packages/webapp/src/browse/useBrowse.ts`, which clears its data one render late
- **Status:** open
- **Fix:** drop the old rows in the render that changes the category.

### RV258 — A query that is no valid text drops the connection (2026-12-25)

`q=%ff%fe` on any query route panics in the lexer. The server goes on, but the
request ends without an answer.

- **Severity:** low
- **Affected:** hand-made addresses with broken UTF-8
- **Source:** `go/internal/query/lexer.go:139`
- **Status:** open
- **Fix:** answer 400 to a query that is not valid UTF-8, before parsing.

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
and YuNet with SFace (`faces.py`) through about 500 lines of FastAPI adapters,
and spec 2/3 adds Whisper. Stock model servers (Triton, TorchServe, BentoML,
Infinity) serve several models from one configured server. Whether one of them
runs all four models, on CPU, inside the 3 GiB limit, with less to maintain
than the adapters, is not checked.

- **Status:** deferred, long-term technical debt. The owner keeps
  the custom service for now and makes it one app with mounted sub-apps.
- **Options:** (a) keep the custom service; (b) move the models to one stock
  server and keep only thin Go-side clients; (c) mix, stock server for SigLIP
  and Whisper, custom code for faces.
- **Default if nothing is decided:** (a).
- **Fix:** Keep the mounted FastAPI app. Test one CPU server with the pinned
  gallery models and proposed Whisper adapter against the current HTTP fixtures
  and 3 GiB RSS budget before proposing any migration.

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
- **RV251:** video previews made before 2026-12-24 keep their location tag. Only signed-in members can load them; making a photo link removes the tag.
- **RV252:** each Similar lane scans the catalogue. No slow lane has been measured.
- **RV253:** a page of text that takes over 15 seconds is read in part. The limit keeps one document from holding the queue.
- **RV254:** filling old photos rebuilds the catalogue once per batch of 100. It runs once after an upgrade, beside normal use.
- **RV255:** results can shift while the inference service recovers during paging. The next search is right.
