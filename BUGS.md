## RV16 — Query plugins of equal order are reversed (2026-08-02, open)

The query executor sorts plugins with `aOrder <= bOrder ? -1 : 1`, which claims
that a comes before b even when the two are equal. The comparator is therefore
inconsistent, and the sort reverses every run of plugins that share an order
rather than keeping them in registration order. Plugins that do not declare an
order all default to one, so any two of them are affected. The Go port
reproduces the reversal and pins it with a fixture; making the comparator
consistent changes the order query plugins run in.

- **Severity:** low
- **Scope:** plugin query executor
- **Affected:** order of query text functions, transform rules, and preparers
- **Source:** `go/internal/plugins/query_executor.go` `AddQueryPlugins`
- **Status:** open
- **Fix:**

## RV19 — Exif dates are rendered in a timezone inferred from the coordinates (2026-08-02, needs sign-off)

HomeGallery's exif reader infers a timezone from the file's coordinates and
renders the date in it, so a photo taken at 48.12/11.5 reports
`2026-01-02T03:04:05+01:00` where the binary prints `2026:01:02 03:04:05`.
Reveries does not infer a zone. `firstExifDate`
(`go/internal/database/build.go:923`) tries `GPSDateTime`, which is UTC,
first. Otherwise it reads exiftool's printed local time and stores it as UTC.
For a geotagged photo without `GPSDateTime`, the stored date differs from
HomeGallery's by the inferred offset, and the stored date is a persisted
format.

- **Severity:** medium
- **Scope:** go extractor exif reading
- **Affected:** the stored capture date of a photo with coordinates and no `GPSDateTime`
- **Source:** `go/internal/database/build.go:923`, `go/internal/extractor/exiftool.go:34`
- **Status:** needs sign-off.
- **Options:** (a) keep the Go behaviour, state in ARCHITECTURE.md that the
  stored date of such a photo differs from HomeGallery's by the inferred
  offset, and delete the unused `ExifDateTags` at
  `go/internal/extractor/exiftool.go:34`; (b) port the coordinate to zone
  inference, which is not recommended.
- **Default if nothing is decided:** (a), with nothing changed until then.
- no test — design.

## RV20 — A database page cannot be smaller than ten entries (2026-08-02, needs sign-off)

The database route sanitises its limit with `sanitizeInt(limit, Math.min(10,
length), length, length)`, where the second argument is a lower bound. A
requested limit below the smaller of ten and the database length is therefore
raised to it, so `?limit=2` returns ten entries on any database with at least
ten. The offset is bounded the same way but its floor is zero, so only the
limit is affected. The Go port reproduces the floor and pins it with a fixture
and with `tests/e2e/specs/api.spec.js:37`; removing it changes what every
paginated client receives, and `/api/database.json` is a JSON contract.

- **Severity:** low
- **Scope:** server database route
- **Affected:** paginated database requests
- **Source:** `go/internal/server/sanitize.go:102` (`math.Min(10, length)`)
- **Status:** needs sign-off.
- **Options:** (a) floor the limit at 1 instead of `min(10, length)`, then
  flip the Go fixture and `tests/e2e/specs/api.spec.js:37-46`; (b) keep the
  floor of ten.
- **Default if nothing is decided:** (b).
- no test — design.

## RV40 — Unknown comparisons must fail closed (2026-09-28, decided)

An explicit key defines the caller's scope. Ignoring a misspelled key can
return plausible results outside that scope. Decision D5 requires a hard
error for an unsupported comparison.

Go serves browser search, suggestions, and database queries. A `cmp` no table
or plugin serves, a `keyValue` no rule rewrites, or a list, exists or count
expression nothing serves, returns HTTP 400.

- **Severity:** high
- **Scope:** query API
- **Affected:** every query naming a key no plugin handles
- **Source:** `go/internal/query/context.go` `UnknownKeyError`, `go/internal/server/query_context.go`
- **Status:** decided
- **Fix:** unknown comparisons fail with `Unknown cmp mapping. key=<key>, op=<op>`.
  The database route wraps this in `Failed to filter database with query`.
  `go/cmd/reveries/query_test.go` and `tests/e2e/specs/search.spec.js` pin the
  error contract; `go/cmd/reveries/search_test.go` covers the page route.

## RV41 — Search text and database text have distinct contracts (2026-09-28, decided)

Bare text on the search and suggestion routes means semantic search. Go
prepares that text query and defaults these routes to descending date order.
Bare text on `/api/database.json` means flattened metadata search and needs no
inference request. Explicit `semantic:` selects semantic search there.

Decision D6 preserves the database contract for API consumers, fetch, cast,
and MCP. The browser renders the search route; it has no separate query engine.

- **Severity:** medium
- **Scope:** query API, semantic search
- **Affected:** callers choosing between search and database routes
- **Source:** `go/internal/server/search_query.go`, `go/internal/server/semantic.go`, `go/cmd/reveries/mcp.go`
- **Status:** decided
- **Fix:** search-mode bare text becomes semantic. Database bare text remains
  metadata search. `go/internal/server/search_query_test.go` pins both modes.
  MCP `search` forwards the query unchanged to the database route, so semantic
  requests use `semantic:"<text>"` explicitly.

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
- **Fix:** rename to `extractor.inference` with the old key accepted for one
  release, and move the CLI and error prose in the same change.

## RV51 — Plugin state has no view in the webapp (2026-09-28, proposed)

`GET /api/plugins.json` reports every registered plugin, each service's live
`/ready` result, the entry fields each capability writes, and every configured
URL that failed to register. Nothing in the webapp renders it, so the
status is visible only to someone with `curl` or the CLI.

A read-only panel listing plugin, kind, state and contributed fields is the
whole ask; it needs a route, a navbar entry and translations, which is more than
the API route cost and is why it is recorded rather than bundled into the
contract work.

- **Severity:** low
- **Scope:** webapp
- **Affected:** anyone judging whether the plugin design works without a terminal
- **Source:** `go/cmd/reveries/plugins_http.go`
- **Status:** proposed
- **Fix:** one page over `/api/plugins.json`, no new process.

## RV53 — An unmet plugin dependency is skipped, not failed (2026-09-28, proposed)

`resolveValid` catches the resolve error, logs a warning, drops the plugin and
retries with the rest. A plugin whose dependency is missing therefore
disappears: nothing it registered is present, no command fails, and the
extraction or database stage it owned simply does not run. This is the silent
skip that ARCHITECTURE.md (Extension model) forbids for plugin services, still
in force for the dependency check that precedes registration.

It is not fixed here because the blast radius is every plugin with a
`requires` entry, not just services.

`GET /api/plugins.json` covers the service case: a descriptor that never
registered keeps an entry with its reason. A compiled plugin dropped this way
still vanishes.

- **Severity:** medium
- **Scope:** plugin dependency resolution
- **Affected:** any plugin with an unsatisfied `requires`
- **Source:** `go/internal/plugins/resolve.go` `ResolveValid`
- **Status:** proposed
- **Fix:** fail the registry startup.

## RV61 — A required key uncomments its whole branch in the example config (2026-09-30, proposed)

`schema-to-yaml` renders a required property uncommented and propagates that
up the ancestor chain: `YamlNode`'s constructor calls `setRequired()`, which
walks to the parent. `schema-to-yaml.test.js:73` pins it — an optional `foo`
with a required `foo.baz` renders `foo:` and `baz: 0` both active — so it is
deliberate, not an accident.

It has never run against this schema, because the schema had no `required` at
all until RV56. Adding it broke `gallery run init`. Every key that `required`
can be justified for sits inside an optional branch whose example values are
placeholders, so uncommenting the branch activates them. With
`required: ["dir"]` on the `sources` object, `required: ["type"]` on
`logger[]`, `required: ["url"]` on `pluginManager.plugins[]` and the
`server.auth` pairs, `gallery run init` produced a config with 17 active lines
instead of 2: a second source pointing at `/home/me/Photos`, a `guest` user
with the example password, `allow: all`, `deny: all` and `type: allow` rules
all at once, `plugins: [{url: ""}]`, and a `logger` block. It then failed to
load on the placeholder source directory.

RV56 therefore shipped `additionalProperties: false` without `required`. An
unknown key is still a hard error; a missing one is not. The gap is real —
`sources: [{offline: true}]` with no `dir`, `logger: [{level: info}]` with no
`type`, and `pluginManager.plugins: [{}]` with no `url` are all accepted, and
each one reaches a reader that does not guard against it.

The fix is a redesign of the generator's own contract, which is why it is a
proposal: a property should render uncommented only when its parent renders
uncommented, so `required` describes the object's shape rather than switching
the example on. That changes `schema-to-yaml.test.js:73` and every generated
example, and it should land before `required` is added to the schema.

`pnpm build:config` (`dev-cli schema merge`) writes the schema and
`AppConfig.ts` only; it does not regenerate `reveries.config-example.yml`, so
a `required` set reaches the example only through a manual
`dev-cli schema to-yaml`.

- **Severity:** medium
- **Scope:** config example generation, and `required` in the config schema
- **Affected:** `gallery run init`, and the five `required` sets RV56 could not ship
- **Source:** packages/dev-tools/src/schema/YamlNode.js:47, packages/dev-tools/src/schema/schema-to-yaml.test.js:73
- **Status:** proposed
- **Fix:** compute presence downward from the root instead of propagating
  `required` upward, then add `required` to the source schemas.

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
- **Fix:** write each entry's cache record as soon as it is recorded and drop
  its metadata. The cache is read-modify-write per file, so this changes the
  write path and needs a design; propose it before building.

## RV151 — Inference identity comes from environment variables, not the loaded weights (2026-10-12, needs sign-off)

`siglip.py`, `objects.py` and `faces.py` build the reported model and version
from `SIGLIP_REVISION` and the other settings. A changed environment variable
mislabels every embedding while the weights stay the same. Shown from the
code.

- **Severity:** low
- **Scope:** inference services, model identity
- **Affected:** every deployment whose revision variable and weights disagree
- **Source:** `inference-api/siglip.py`, `inference-api/objects.py`, `inference-api/faces.py` (the version strings in each `load`)
- **Measured:** no test — design
- **Status:** needs sign-off.
- **Options:** (a) `download_models.py` writes the revision it downloaded to
  `<MODEL_DIR>/<name>/REVISION`, and each adapter's `load` compares that file
  with the configured revision and refuses to start on a mismatch, so a
  changed variable cannot relabel embeddings, with the reported identity
  format unchanged; a model directory without a `REVISION` file then either
  fails to start until it is downloaded again, or is accepted with a warning;
  (b) keep the identity from the environment variables.
- **Default if nothing is decided:** (b).

## RV167 — Image and build provenance gaps (2026-10-12, open)

The base images are pinned by tag
(`node:22.23.2-bookworm-slim`, `golang:1.27.2-bookworm`,
`debian:bookworm-slim`, `python:3.13.5-slim-bookworm`), not by digest, and the
apt packages are unpinned. `.github/workflows/build-docker-images.yml` and
`build-inference-image.yml` push `:latest` on every master push.

- **Severity:** low
- **Scope:** images, CI
- **Affected:** every image build
- **Source:** `Dockerfile`, `inference-api/Dockerfile`, `.github/workflows/build-docker-images.yml`, `.github/workflows/build-inference-image.yml`
- **Measured:** no test — ops
- **Status:** open
- **Fix:** pin the bases by digest and the apt packages by version, push
  `:latest` from tags only.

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
- **Fix:** none planned. A cold request costs what the 2026-10-25 row measured. Keep the existing bounds.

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
- **Fix:** a short evaluation per server: model support (SigLIP image and text,
  the detector, YuNet and SFace, Whisper), CPU memory measured with the real
  weights, image size, and the code it removes.

## RV177 — Anonymous requests can fill the pending provider sign-ins and block every real one (2026-10-18, needs sign-off)

`sessionStore.begin` refuses a new provider sign-in with 503 once 1000 are
pending (`go/cmd/reveries/session.go:78`), and a pending sign-in lives 10
minutes. The limit is global, and `GET /auth/<provider>` sits outside the gate
(`go/cmd/reveries/main.go:624`), so any client can start one without
credentials. About 1000 anonymous requests per 10 minutes make every real
Google or Facebook sign-in answer 503. Password sign-in is unaffected. The
limit is the chosen trade-off against unbounded memory.

- **Status:** needs sign-off.
- **Options:** (a) keep the global limit; (b) also cap pending sign-ins per
  client address, which needs the trusted-proxy client address; (c) leave the
  rate to the front proxy and say so in the deploy guide.
- **Default if nothing is decided:** (a).
- no test — design.

## RV214 — A list of slash words parses in exponential time (2026-12-06, open)

`ListValues` allows an empty `_` between two values, and a word such as `a/b`
lexes as an identifier, a slash and a word, so it can also be read as several
list values. Each such word multiplies the parses. `tags in (a/b a/b a/b a/b
a/b a/b a/b a/b a/b a/b)`, ten words, is refused as `query too complex`.

- **Severity:** low
- **Scope:** query parser, `tags in (...)`, `tags all in (...)`
- **Affected:** a list of about ten words that hold a slash
- **Source:** `go/internal/query/grammar.go` `ListValues`
- **Status:** open
- **Fix:** make `_` unambiguous between list values, or lex a word as one
  value up to a delimiter, and compare every contract query result.

## RV190 — The gallery image health check ignores a port set only in the configuration file (2026-10-20, open)

The check probes `127.0.0.1:${REVERIES_PORT:-49179}` (`Dockerfile:72`). A
container whose port comes only from `server.port` in the configuration file
serves on that port, while the check probes 49179, so Docker reports the
container as unhealthy.

- **Severity:** low
- **Scope:** gallery image, health check
- **Affected:** an operator who sets the port in the configuration file and not in `REVERIES_PORT`
- **Source:** `Dockerfile:72`
- **Status:** open
- **Fix:** replace the `curl` check with a `reveries` subcommand that reads the
  configuration and probes its port.
- **Test:** none — ops.

## RV196 — The phone search-selection flow can wait two minutes on a detaching button (2026-10-22, open)

In one full `make e2e-local` run at 442a9a6cf355d5ec41204369e7aabf6c32ef3a7c, `local-flow.spec.js:420`
clicked Select photos on `/search/tag:phone-trip`, and Playwright reported
"element was detached from the DOM, retrying" until the 120 s test limit.
The test passed alone in 3.4 s and the next full run passed 25/25 in 51 s.
Something re-renders the search caption repeatedly in that state.

- **Severity:** low
- **Scope:** Home search caption, e2e flow
- **Affected:** `tests/e2e/specs/local-flow.spec.js:420`, `packages/webapp/src/browse/Browse.tsx` search caption
- **Source:** `tmp/p06final/e2e.log` in the work tree
- **Status:** open

## RV198 — The demo's Buzz Aldrin photos have no listed People group (2026-10-23, open)

The real-weights demo has four Buzz Aldrin portraits, but People lists no
Buzz Aldrin card. The largest eligible seed matches two photos, below the
three-photo minimum. The first portrait's face search matches three photos,
but that face does not seed a group. The four portraits' pairwise SFace
distances are 1.057753, 1.335175, 1.355720, 1.334555, 1.351275 and 1.428445;
the search cutoff is 1.128.

- **Severity:** medium
- **Scope:** demo fixture and automatic People acceptance
- **Source:** `tests/fixtures/demo/manifest.json` `people_cases`, `go/cmd/reveries/people.go` `groupFaces`
- **Measured:** `inference-api/tests/models/test_demo.py::test_demo_import_models_queries_and_artifacts`
  fails with `No automatic People card for buzz-aldrin` after a real-weights
  import of 51 files into 50 entries. Armstrong's largest card covers 2/4
  portraits. Logs: `tmp/p07-8-models-final.log`, `tmp/p07-8-distances.log`.
- **Status:** open; the gate requires no mixed group and at least one listed
  person, so this recall limit does not block it. Grouping keeps the face-search
  distance (precision first).
- **Options:** (a) fixture photos that form a listed group for every person;
  (b) a looser grouping distance, measured against cross-person joins.

## RV201 — A fetched copy stores derived person and journey tags in its database (2026-11-29, decision)

`GET /api/database.json` serves the projected entries with derived tags
(`go/cmd/reveries/main.go:448-490`), and `reveries fetch` merges them into
the local `database.db` (`go/internal/fetch/fetch.go:67-99`). Derived tags
reach neither the events file, `GET /api/events.json` nor XMP sidecars, but
a fetched copy holds them as stored tags. The owner's rule is that meta tags
stay in the photo and its container, with no external storage.

- **Severity:** low
- **Scope:** `reveries fetch`, derived tags
- **Affected:** a gallery fetched from another gallery
- **Source:** `go/cmd/reveries/main.go`, `go/internal/fetch/fetch.go`
- **Status:** owner decision. Recommendation: keep it. The copy's own server derives the same tags again from the same dates, coordinates and faces.

## RV215 — Six wrong passwords reveal which usernames exist (2026-12-06, open)

`Auth.Allow` counts a failed password only for a configured username
(`go/internal/server/auth.go:307-316`), so after five wrong passwords a known
username answers 429 while an unknown one keeps answering 401.

- **Severity:** low
- **Scope:** password sign-in, username enumeration
- **Affected:** any client that can send six requests per username
- **Source:** `go/internal/server/auth.go` `Allow`
- **Status:** open
- **Fix:** count failures for every username text, with a bounded table, and
  answer 429 for known and unknown names alike.
- no test — design.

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
- **Fix:** retry discovery of failed services in the background until they answer.

## RV217 — Two tests assume the ExifTool 12 and disk filesystem of the release image (2026-12-20, open)

On a host with ExifTool 13 or a tmpfs `/tmp`, `make test` fails while the
product works. `native_media_test.go:108` expects `File:FileType` `WEBP`, but
ExifTool 13.15 and later print `WEBP (lossless)`. The journal replay test
adds a file to a directory and expects no directory change, but tmpfs grows a
directory's size with each entry, so the size matcher reports the directory.

- **Severity:** low
- **Scope:** `make test` on development hosts
- **Affected:** Debian forky hosts and any host with `/tmp` on tmpfs
- **Source:** `go/internal/extractor/native_media_test.go:108`, `go/internal/index/index.go:648` (matcher), the journal replay test
- **Status:** open
- **Fix:** check whether native WebP detection reads `FileType` and accept the suffix there and in the test; build the journal fixture where a directory's size does not change, or ignore directory size in that assertion.

## RV218 — A password user cannot sign out (2026-12-20, decision)

Password sign-in uses HTTP Basic credentials that the browser keeps until it
closes, so the Account page has no Sign out for them, while a share-link
session can sign out. A usability walkthrough found both password users
looking for Sign out and unable to end access from the app.

- **Severity:** medium
- **Scope:** password sign-in, Account page
- **Affected:** every password user on a shared device
- **Source:** `go/internal/server/auth.go`, `go/internal/server/pages/account.html`
- **Status:** decision — needs the owner
- **Fix:** proposal: a password sign-in form that issues the same revocable session cookie as a share link, and Sign out on the Account page.

## RV219 — People groups animal faces and offers no photos of people (2026-12-20, decision)

On the 176-photo corpus the only People group, "Unnamed person · 3 photos",
holds a horse, an owl and a cat, and searching `people` finds nothing, while
`object:person` finds 27 photos with people. A novice choosing People to find
people does not reach them.

- **Severity:** medium
- **Scope:** People view, face grouping
- **Affected:** galleries with animal photos
- **Source:** `packages/webapp/src/browse/Browse.tsx`, face descriptors from the vision service
- **Status:** decision — needs the owner
- **Fix:** proposal: a "Photos with people" entry backed by `object:person` beside the face groups, and a face score floor that drops animal faces from grouping.

## RV220 — An unreadable config file is reported as missing (2026-12-21, open)

`ReadConfig` (`go/internal/cli/read_config.go:52-56`) answers every `os.ReadFile`
error with "Configuration file … does not exist". A file the gallery's uid
cannot read, such as one owned by another user with mode 0600, therefore
looks absent, and the owner on the Pi looked for a file that was there.

- **Severity:** low
- **Scope:** configuration loading
- **Affected:** a host where the config belongs to a different uid than the container user
- **Source:** `go/internal/cli/read_config.go` `ReadConfig`
- **Status:** open
- **Fix:** say "does not exist" only for `fs.ErrNotExist` and print the real error otherwise; the message is part of the CLI contract, so the change needs sign-off.

## RV221 — The webapp check passes when ripgrep is missing (2026-12-20, open)

`make right` succeeds without scanning for banned browser APIs when `rg` is
missing. The scan treats every nonzero exit status as an empty result.

- **Severity:** low
- **Scope:** webapp build checks
- **Affected:** development hosts without `rg` on `PATH`
- **Source:** `scripts/webapp-size.sh:20`
- **Status:** open
- **Fix:** fail the check when the scan returns a status other than 0 or 1.
