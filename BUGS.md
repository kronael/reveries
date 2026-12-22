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

## RV216 — The gallery never retries plugin discovery (2026-12-20, open)

The server discovers each plugin service once, at start
(`go/internal/plugins/service.go:144-157`). A service that is down then, with
no cached descriptor, is recorded as failed and skipped, and `/ready` still
answers 200. A gallery started while the inference service loads its models
therefore runs without embeddings, objects and faces until the next restart.

- **Severity:** medium
- **Scope:** plugin discovery at server start
- **Affected:** a host that starts the gallery and inference together, such as after a reboot
- **Source:** `go/internal/plugins/service.go` service loading
- **Status:** open
- **Fix:** Keep readiness at HTTP 503 while a configured URL has no descriptor.
  Retry only those URLs with the existing loader and publish a complete registry
  before switching readiness to HTTP 200.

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

## RV232 — The video viewer offers an unusable account picture (2026-12-22, open)

The video toolbar offers “Use as my picture,” but Account can only propose
images with a 128 px preview. The link opens Account without a proposal.

- **Severity:** low
- **Scope:** viewer and Account
- **Source:** `packages/webapp/src/single/Tools.tsx`,
  `go/cmd/reveries/account.go`
- **Measured:** no test — design
- **Status:** open
- **Fix:** show the action only for entries eligible for the account picker.
