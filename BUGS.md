## RV48 — The extraction boundary is named three different ways (2026-09-28, proposed)

The same HTTP boundary is `extractor.apiServer` in configuration, "ML API" in
the CLI help and in the server's error bodies, and "the inference service" in
every document after the 2026-09-28 naming sweep. `apiServer` says nothing about
what is on the other end — every plugin service is an API server — and "ML"
is the word the owner has retired.

The rename is one decision across three surfaces that a user or a test depends
on, which is why it is recorded instead of applied:

- `extractor.apiServer` is a user-facing config key. Renaming it breaks every
  existing `reveries.config.yml` unless the old key is accepted as an alias, and
  an alias is a second path through `go/internal/cli/defaults.go`.
- `--api-server`'s describe strings live in `go/internal/cli/commands.go`.
- The server's error bodies are asserted verbatim by
  `go/internal/server/semantic_test.go` and
  `go/cmd/reveries/text_embed_test.go`.

The directory, the spec file and every document were renamed to inference
vocabulary on 2026-09-28. These four are what was deliberately left behind.

- **Severity:** low
- **Scope:** configuration, CLI help, server error bodies
- **Affected:** anyone reading the config or an error message after the docs
- **Source:** `go/internal/cli/defaults.go`, `go/internal/cli/commands.go`, `go/internal/server/text_embed.go`, `go/internal/server/semantic.go`, `go/internal/server/search_query.go`
- **Status:** proposed
- **Fix:** Keep the configuration key, CLI flag and error strings. Change only the
  flag help text from “ML API” to “inference service” and update its help fixture.

## RV111 — All entry metadata is held until extraction ends (2026-10-12, open)

The pipeline keeps every entry's result, `Meta` included, until the end, and
`UpdateEntryFilesCache` reads `Meta` when it writes the cache. Observed: about
11 KiB is retained per entry. Under the 512 MiB gallery limit that matters for
large galleries. The video transcode no longer buffers its output.

- **Severity:** medium
- **Scope:** extractor memory
- **Affected:** large galleries
- **Source:** the result collection in `RunPipeline` (`go/internal/extractor/pipeline.go`)
- **Status:** open
- **Fix:** Group jobs by cache filename and process one bucket at a time with the
  existing workers. Publish each bucket once, in index order, then release its
  metadata. Verify cache compatibility and measure peak RSS on a large index.

## RV167 — Image and build provenance gaps (2026-10-12, open)

The base images are pinned by tag
(`node:22.23.2-bookworm-slim`, `golang:1.27.2-bookworm`,
`debian:bookworm-slim`, `python:3.13.5-slim-bookworm`), not by digest, and the
apt packages are unpinned.

- **Severity:** low
- **Scope:** images, CI
- **Affected:** every image build
- **Source:** `Dockerfile`, `inference-api/Dockerfile`, `.github/workflows/build-docker-images.yml`, `.github/workflows/build-inference-image.yml`
- **Measured:** no test — ops
- **Status:** open
- **Fix:** Pin each base to a verified multi-platform manifest digest. Pin apt
  packages against a dated Debian snapshot and build both supported architectures.

## RV233 — The CLI and About report different versions (2026-12-22, open)

`reveries --version` prints the constant `defaultVersion` (1.20.0), while About
prints `buildVersion`, which a tagged image build sets from the tag. A build
stamped 1.21.0 shows 1.21.0 in About and 1.20.0 from the CLI.

- **Severity:** low
- **Scope:** CLI, About
- **Affected:** tagged builds
- **Source:** `go/cmd/reveries/cli.go:24`, `go/cmd/reveries/about.go:9`
- **Measured:** Sol review 2026-12-22, a binary built with the Dockerfile linker flags
- **Status:** open, owner decision: whether `--version` keeps the HomeGallery-compatible constant
- **Fix:** one version source for both, or keep the CLI constant and label About's value as the build tag

## RV169 — Large-gallery requests can exceed the latency bound (2026-10-13, open)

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
- **Status:** open at low severity for cold requests, as the owner accepted in question 6 of the redesign.
- **Fix:** Add a cold benchmark that uses distinct queries with the existing
  100,000-entry fixture and reports around-search and suggestion p95 separately.
  Keep the existing repeated-request bounds.

## RV170 — Inference runs on a custom service where a stock model server may do (2026-10-17, open)

`inference-api` serves SigLIP (`siglip.py`), object detection (`objects.py`)
and YuNet with SFace (`faces.py`) through about 500 lines of FastAPI adapters,
and spec 2/3 adds Whisper. Stock model servers (Triton, TorchServe, BentoML,
Infinity) serve several models from one configured server. Whether one of them
runs all four models, on CPU, inside the 3 GiB limit, with less to maintain
than the adapters, is not checked.

- **Status:** owner decision; investigate before phase 2 ships. The owner keeps
  the custom service for now and makes it one app with mounted sub-apps.
- **Options:** (a) keep the custom service; (b) move the models to one stock
  server and keep only thin Go-side clients; (c) mix, stock server for SigLIP
  and Whisper, custom code for faces.
- **Default if nothing is decided:** (a).
- **Fix:** Keep the mounted FastAPI app. Test one CPU server with the pinned
  gallery models and proposed Whisper adapter against the current HTTP fixtures
  and 3 GiB RSS budget before proposing any migration.

## RV227 — A full guess table answers 429 to correct passwords (2026-12-22, decision)

The guess limiter reserves an attempt before it checks a password. When an
attacker fills the shared table (4,096 username and address pairs), a new pair
gets 429 even with the correct password, until entries expire.

- **Severity:** low
- **Scope:** password sign-in under a guessing attack
- **Source:** `go/internal/server/auth.go:335`
- **Status:** decision — needs the owner
- **Fix:** keep failing closed (current), or admit a correct password for an untracked pair when the table is full.

## RV230 — The schema accepts an index-only online source (2026-12-22, open)

`schema/cli.schema.json` accepts a source with `index` and no `dir` when it is
not offline; `serve` then rejects the config.

- **Severity:** low
- **Scope:** config validation
- **Source:** `schema/cli.schema.json:24`
- **Status:** open
- **Fix:** require `dir` unless `offline` is true.

## RV231 — An allOf constraint can hide a required property in the example YAML (2026-12-22, open)

A later `allOf` branch that only adds a constraint replaces the property's type
and default, so the renderer omits it. No current schema has such a branch.

- **Severity:** low
- **Scope:** generated example config
- **Source:** `packages/dev-tools/src/schema/schema-to-yaml.js:75`
- **Status:** open
- **Fix:** merge branch keywords instead of replacing the property.

## RV234 — A Go test writes a log file into the source tree (2026-12-24, open)

`go test ./cmd/reveries` leaves `go/cmd/reveries/undefined/.config/reveries/reveries.log`.
A test runtime without `HOME` resolves the default log path `{env.HOME}/...`
to `undefined/...` (`go/internal/cli/resolve.go:74`), relative to the package
directory.

- **Severity:** low
- **Scope:** Go tests
- **Measured:** no test — the leaked file after the suite is the evidence
- **Status:** open
- **Fix:** give the shared test runtime a `HOME` under `t.TempDir()`.

## RV236 — A pending Retry sits under another photo's thumbnail (2026-12-24, needs sign-off)

After a failed “Winter” edit, moving to another photo shows “Retry Winter”
under “This photo” beside the new thumbnail. The retry still targets the
original photo. Home can show “0 photos selected” beside a retry for 177.

- **Severity:** medium
- **Scope:** viewer Edit tags, Home Tag changes
- **Source:** `packages/webapp/src/panels/TagPanel.tsx:35-37`, `packages/webapp/src/panels/TagPanel.tsx:53-59`
- **Status:** needs sign-off
- **Options:** (a) keep; (b) group pending changes under their own heading and name the action and target count in each button, “Retry adding Winter to 1 photo”; (c) as (b), plus each event's first target thumbnail.
- **Default if nothing is decided:** (a).
- **Fix:** (b), in `TagPanel.tsx` only.

## RV237 — A failed photo image leaves the viewer black (2026-12-24, needs sign-off)

With the entry loaded and its image requests blocked, the viewer shows its
tools and position over black. A small broken-image label sits behind the bar,
with no explanation and no retry.

- **Severity:** medium
- **Scope:** viewer
- **Source:** `packages/webapp/src/single/MediaViewImage.tsx:36-37`, `packages/webapp/src/single/MediaViewImage.tsx:121-133`, `packages/webapp/src/single/MediaView.tsx:87-88`
- **Status:** needs sign-off
- **Options:** (a) keep; (b) on an image `error`, show “Photo couldn't load” with Retry in the existing viewer alert, keeping position and arrows.
- **Default if nothing is decided:** (a).
- **Fix:** (b), reusing the `.viewer > [role="alert"]` style.

## RV238 — Who sees what hides user names on a phone (2026-12-24, needs sign-off)

At 390 px only “w” of “round1pitcrew” stays above its count. The sticky row
label takes about 220 of 348 px, and the user names scroll out of view going
down.

- **Severity:** low
- **Scope:** admin page
- **Source:** `go/internal/server/pages/base.html:70-74`, `go/internal/server/pages/admin.html:110-119`
- **Status:** needs sign-off
- **Options:** (a) keep; (b) let row labels wrap within a maximum width and keep the header row sticky inside the scroll wrapper; (c) on a phone, one row per user instead of one column.
- **Default if nothing is decided:** (a).
- **Fix:** (b), CSS in `base.html` only.

## RV239 — Merge people is offered with nothing to merge (2026-12-24, needs sign-off)

People offers Merge people, then asks for two people and disables the
confirmation. The only card is the “Photos with people” object group, which
opens a photo list and cannot be selected.

- **Severity:** low
- **Scope:** People
- **Source:** `packages/webapp/src/browse/Browse.tsx:277`, `packages/webapp/src/browse/Browse.tsx:357-367`, `go/cmd/reveries/browse.go:380`
- **Status:** needs sign-off
- **Options:** (a) keep; (b) the sections page reports how many face or person groups exist, and the client offers Merge people only at two or more.
- **Default if nothing is decided:** (a).
- **Fix:** (b); rails load lazily, so the count must come from the server.

## RV240 — A failed map refresh sits under the previous result (2026-12-24, needs sign-off)

After a successful load, a failed refresh renders “Failed to fetch” and the
old “No photos have a location” at the same corner. The failure reads as a
valid empty result.

- **Severity:** low
- **Scope:** map
- **Source:** `packages/webapp/src/map/Map.tsx:34-37`, `packages/webapp/src/App.css:234-237`
- **Status:** needs sign-off
- **Options:** (a) keep; (b) one status element: on error it shows the error and Retry instead of the earlier count.
- **Default if nothing is decided:** (a).
- **Fix:** (b), in `Map.tsx`.

## RV242 — Generated queries stand in for list titles (2026-12-24, needs sign-off)

A sorted folder shows `path:"cars" order by date asc` as its title. People
shows `(year:2026) (object:person)`. Similar repeats a long identifier in the
title and the filter chip.

- **Severity:** low
- **Scope:** list titles in the bar and filter chip
- **Source:** `go/cmd/reveries/list_name.go:42-45`, `go/cmd/reveries/list_name.go:64-67`, `go/cmd/reveries/list_name.go:110-111`, `packages/webapp/src/navbar/StatusStrip.tsx:11`
- **Status:** needs sign-off
- **Options:** (a) keep; (b) title a list from its query without the order clause, label `object:person` and year scopes (“Photos with people · 2026”), and keep the raw query in the input and the chip's `title`.
- **Default if nothing is decided:** (a).
- **Fix:** (b), in `list_name.go` with `list_name_test.go` cases; `SCREENS.md:41-44` already makes the title server-owned.

## RV244 — Choose picture discards a name being typed (2026-12-24, needs sign-off)

Typing “Jamie” as the name, then Choose picture, reloads the page with the
saved name. The shared “Name and picture” heading makes the two read as one
edit.

- **Severity:** low
- **Scope:** account page
- **Source:** `go/internal/server/pages/account.html:22-27`, `go/internal/server/pages/account.html:46-51`
- **Status:** needs sign-off
- **Options:** (a) keep; (b) split Name and Picture into two sections and label the name button “Save name”.
- **Default if nothing is decided:** (a).
- **Fix:** (b), template only, with an `account_test.go` assertion on the label.

## RV245 — The V1 contract says one cover; the gallery ships the plan-08 mosaic (2026-12-24, needs sign-off)

`DESIGN.md:11-12` and `SCREENS.md:13` and `SCREENS.md:32-35` give each V1
group one cover. Plan-08 deliberately shipped the later target's mosaic
(`SCREENS.md:90-93`, commit `e66b3a07eae713137aacef86da95099b3e9a5ac3`), along
with the WebGL transitions that `SCREENS.md:37` and `DESIGN.md:12-14` still
exclude. The ux3 review finds four half-width crops hard to compare at phone
size.

- **Severity:** low
- **Scope:** Home, Years and Albums cards; SCREENS and DESIGN V1 text
- **Source:** `packages/webapp/src/browse/Browse.tsx:243-248`, `packages/webapp/src/App.css:298-302`
- **Status:** needs sign-off
- **Options:** (a) keep the mosaic and move the shipped plan-08 graphics into the V1 sections of SCREENS and DESIGN; (b) render one cover and keep the mosaic in the later target, replacing `browse.browser.test.tsx` `shows group mosaics in fixed cells`.
- **Default if nothing is decided:** the code keeps the mosaic and the V1 text stays as written.
- **Fix:** (a) is a documentation step; (b) is about 3 TS lines and the CSS grid rules.

## RV246 — A late plugin service registers after the services that answered first (2026-12-24, open)

Plugin discovery retries a service that is down at start and appends it to the
registry when it answers (`go/internal/plugins/registry.go:182`). When two
configured services claim the same capability, the one that answered first
keeps the claim, while `ARCHITECTURE.md:877` promises configuration order. No
shipped pair of services claims one capability.

- **Severity:** low
- **Scope:** plugin discovery retry
- **Source:** `go/internal/plugins/registry.go`, `go/internal/plugins/service.go` `Retry`
- **Measured:** Sol review 2026-12-24, by reading the registration path
- **Status:** open
- **Fix:** after a retry, order the registered services by their configured URL order before dependency resolution.

## RV247 — An unreachable inference service holds the source import (2026-12-24, needs sign-off)

`README.md:278` says the native pipeline works without inference, but a
configured service with no descriptor holds the import until it answers
(`go/cmd/reveries/main.go:343`). The default configuration names
`http://127.0.0.1:3001` (`go/internal/cli/defaults.go:60`), so a gallery with
no inference service imports nothing and a fresh one never builds a database.
Before the retry existed, the same gallery disabled import for its lifetime.

- **Severity:** medium
- **Scope:** source import without inference
- **Source:** `go/cmd/reveries/main.go` `discoverPlugins`, `go/cmd/reveries/cli_import.go:107`
- **Measured:** Sol review 2026-12-24
- **Status:** needs sign-off
- **Options:** (a) keep: import waits for every configured service; (b) import at once with the services that answered and extract the missing fields when a late service arrives; (c) leave the default inference URL empty so only a configured service holds the import.
- **Default if nothing is decided:** (a).
- **Fix:** (c) is a defaults and docs change; (b) needs a re-extraction trigger.

## RV249 — Actions can open an empty panel (2026-12-24, open)

An empty list with Map disabled and no pending tag writes opens an Actions
panel with no item (`packages/webapp/src/navbar/Menu.tsx:56`).

- **Severity:** low
- **Scope:** Actions menu
- **Measured:** Sol review 2026-12-24, in Chromium
- **Status:** open
- **Fix:** hide Actions when it has no item.

## RV250 — An album link replaces a member's own session (2026-12-24, open)

A signed-in member who opens an album link becomes the read-only album user and
has to sign in again for their tags, comments and account.

- **Severity:** medium
- **Scope:** `GET /auth/share/<token>`
- **Source:** `go/cmd/reveries/session.go:236`
- **Status:** open
- **Fix:** keep the member's session when their filter already shows the album; otherwise ask before replacing it.

## RV251 — Video previews made before 2026-12-24 keep their location tag (2026-12-24, open)

A gallery user who downloads such a preview reads where a phone filmed it. The
gallery shows that place to the same user in Details. A photo link cleans the
preview first, so the public page does not leak it.

- **Severity:** low
- **Scope:** stored `video-preview-*` files, album links included
- **Source:** `go/internal/extractor/pipeline.go`, `extractVideo`
- **Status:** open
- **Fix:** delete the stored video previews once and import again.

## RV252 — Each Similar lane scans the catalogue again (2026-12-24, open)

A Similar page asks for its lane list and then for each lane as it scrolls into
view. Every request counts the albums of all visible photos and sorts the whole
moment before it takes 24 cards.

- **Severity:** low
- **Scope:** `GET /api/suggest.json?browse=similar:<id>&section=<id>`
- **Source:** `go/cmd/reveries/browse_similar.go`, `similarLanes`
- **Measured:** 2026-12-24, 100,000 photos, first request, gate memory limit, on the build VM: lane list 300 to 450 ms, one lane 140 to 170 ms. Not measured on arm64.
- **Status:** open
- **Fix:** measure on the live host first; then keep the album sizes per generation and user filter.

## RV253 — A page of text that takes over 15 seconds is read only in part (2026-12-24, deliberate limit)

Text recognition stops after 15 s, keeps the lines read so far and stores them as
the photo's text, because the gallery allows 30 s for one request. Words further
down such a page are not found.

- **Severity:** low
- **Scope:** `inference-api/text.py`, `MAX_READ_SECONDS`
- **Measured:** 2026-12-24, 17 labelled photos, 0.46 s per photo with text on the build VM. Not measured on arm64.
- **Status:** open
- **Fix:** measure the slowest page on the live host; raise both limits when it needs more than 15 s.

## RV254 — Text recognition edge cases after an upgrade (2026-12-24, open)

An inference service that first answers more than five minutes after the gallery
starts keeps its cached descriptor, so a new capability stays unused until the
gallery restarts. A gallery configured with only previews above 1920 px can send
one above the 8 MiB limit, and that photo's error stops the import batch, as the
2 MiB limit did before. Filling 10,000 old photos rebuilds the catalogue 101 times.

- **Severity:** low
- **Scope:** plugin discovery, extraction, import
- **Source:** `go/cmd/reveries/main.go` `discoverPlugins`, `inference-api/config.py`, `go/internal/pipeline/import.go`
- **Measured:** Sol review 2026-12-24
- **Status:** open
- **Fix:** refresh a cached descriptor when the health probe first succeeds; skip a preview above the service's limit; widen the batches after measuring on the live host.

## RV255 — Results can shift while the inference service recovers during paging (2026-12-24, open)

When only some words of an `or` search get their description back between two
pages, the list keeps the same notice and appends the shifted page, which can
repeat or skip photos. Pictures that match two words of an `or` rank by the word
that matched first.

- **Severity:** low
- **Scope:** `or` searches of plain words during an inference outage
- **Source:** `packages/webapp/src/api/usePage.ts`, `go/internal/server/semantic.go`
- **Measured:** Sol review 2026-12-24, by reading the code
- **Status:** open
- **Fix:** answer every page of one search from the same scope.
