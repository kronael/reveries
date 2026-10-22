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

## RV59 — Two schema defaults disagree with the defaults the code assigns (2026-09-30, open)

The schema documents one default and the code assigns another:

| Path | schema | code |
|---|---|---|
| `server.importSources` | `true` | never set, so false (`go/cmd/reveries/cli.go`, `ImportSources != nil &&`) |
| `database.supportedTypes` | a scalar `enum` | an array (`command_defaults.go`, `DatabaseSupportedTypesDefault`) |

`database.supportedTypes` is the one that rejects something: a user who writes
the array the code itself assigns fails the enum.

Not fixed here: changing a code default changes runtime behaviour and needs a
fixture per value.

- **Severity:** medium
- **Scope:** config defaults and their documentation
- **Affected:** two settings
- **Source:** `reveries.config.schema.json`, `go/internal/cli/defaults.go`
- **Status:** open
- **Fix:** decide each value once, then change the schema and the Go defaults
  together.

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

## RV74 — The TypeScript server emits root-absolute URLs (2026-10-04, ruled)

`packages/server/src/webapp.js:38` keeps the shipped `<base href="/">` and
`:41` injects `<script src="/remote-console.js">`, and the webapp manifest named
`/` as its scope and every icon. Behind a proxy that strips a path prefix (the
gallery at `https://krons.cx/reveries/`) each of them resolves against the
origin and misses the prefix. The owner ruled on 2026-10-04 that every URL the
gallery emits resolves against the page, so the same build works at `/` and
under any prefix.

- **Severity:** medium
- **Scope:** index page, webapp manifest, e2e paths
- **Affected:** the TypeScript server only; it is frozen
- **Source:** `go/internal/server/webapp.go` `RelativeBase`
- **Status:** ruled
- **Fix:** none in the oracle. The Go server sends `<base href="./">` at the
  root and one `../` per further path segment, injects `remote-console.js`
  relative, and rewrites the first base tag whatever it holds. The webapp
  source carries `<base href="./">` and a manifest whose `id`, `scope` and icons
  are relative. `go/cmd/reveries/auth_test.go` pins the relative base, and
  `prefix.spec.js` runs the gallery behind a prefix-stripping proxy.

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

## RV120 — `server.importSources: false` and `watchSources: false` in the config file are ignored (2026-10-12, open)

The `import-sources` and `watch-sources` options carry `Default: true`, which
`MapArgs` writes over the configured value. With `importSources: false` the
start log still says `imported 1 files`. `go/cmd/reveries/cli_test.go`
`TestCLIServerDefaultsOverrideConfiguredSourceLifecycleFlags` pins this as
intended, so the precedence is the owner's decision; the pinned case flips
with it.

- **Severity:** medium
- **Scope:** server configuration
- **Affected:** every configuration that turns import or watch off in the file
- **Source:** `go/internal/cli/commands.go` (the two `Default: true` options)
- **Measured:** `go/cmd/reveries/cli_test.go::TestConfiguredSourceLifecycleFlagsHoldWithoutCLIFlags`
- **Status:** open — needs sign-off
- **Fix:** apply the CLI default only when the config key is absent.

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

`scripts/image.mk` labels the image with `git rev-parse HEAD` whatever the
tree holds, so a dirty tree is labelled as the commit. The base images are
pinned by tag (`node:22.23.2-bookworm-slim`, `golang:1.27.2-bookworm`,
`debian:bookworm-slim`, `python:3.13.5-slim-bookworm`), not by digest, and the
apt packages are unpinned. `.github/workflows/build-docker-images.yml` and
`build-inference-image.yml` push `:latest` on every master push.

- **Severity:** low
- **Scope:** images, CI
- **Affected:** every image build
- **Source:** `scripts/image.mk` (`SOURCE_COMMIT`), `Dockerfile`, `inference-api/Dockerfile`, `.github/workflows/build-docker-images.yml`, `.github/workflows/build-inference-image.yml`
- **Measured:** no test — ops
- **Status:** open
- **Fix:** label a dirty tree as dirty, pin the bases by digest and the apt
  packages by version, push `:latest` from tags only.

## RV169 — Large-gallery requests can exceed the latency bound (2026-10-13, open)

The 100,000-entry route fixture exceeds the 50 ms bound in three cases.
Generation metadata is precomputed once. Requests still filter, sort, and count
entries. Fifty requests per case through the real route tree produce these p95
results without race instrumentation on 2026-10-14:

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

- **Severity:** medium
- **Scope:** server search latency
- **Affected:** search and suggestions over large result lists
- **Source:** `go/cmd/reveries/search.go`, `go/cmd/reveries/suggest.go`
- **Measured:** `go/cmd/reveries/search_latency_linux_test.go::TestSearchLatency`,
  `make -C go test-latency` at source `51d33c8e6665911401d8303a93e8772653089853`, 2026-10-14.
  Local log: `/tmp/reveries-v1-refine-latency.log`.
- **Status:** open; the owner accepts recording this gap and continuing the redesign.
- **Fix:** evaluate the page cache in spec 2/4 under owner approval. Keep the existing bounds. Spec 2/5 adds no further query mechanism.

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

## RV174 — A whitelisted address is never challenged, so it cannot sign in and sees an empty gallery (2026-10-18, needs sign-off)

`Auth.Allow` admits a request from a whitelisted address (default `127/8`) as
the anonymous user after the session and Basic checks and before any
challenge (`go/internal/server/auth.go:295`). `gallery.refuse`, which writes
the 401 sign-in page, is reached only for a non-whitelisted client
(`go/cmd/reveries/session.go:175`). With users configured and no public
filter, anonymous sees nothing, so a browser on the whitelisted address
(the host itself, or a proxy that is not in `trustedProxies`) gets 200 with an
empty gallery, never a 401, never prompts for Basic credentials, and shows
the sign-in page only at `/auth/sign-in`, which nothing links to. The gate
order (session, Basic, whitelist, 401) is the reviewed plan's.

- **Status:** needs sign-off; blocks go-live for a gallery served from a
  whitelisted address.
- **Options:** (a) an anonymous request that sees an empty gallery gets the
  401 sign-in page like any other refused client; (b) the whitelist admits
  only when a public filter exists, and otherwise `refuse` runs; (c) keep the
  order and document that a whitelisted client signs in at `/auth/sign-in`,
  linked from the empty gallery.
- **Default if nothing is decided:** (c).
- no test — design.

## RV176 — Nothing limits password guesses on Basic or on the account page (2026-10-18, needs sign-off)

`Auth.Allow` checks a Basic password with `Matches` on every request
(`go/internal/server/auth.go:289`) and `handlePasswordSave` checks the current
password with `PasswordMatches` (`go/cmd/reveries/account.go:151`). Neither
counts failures, delays an answer or blocks an address, so a client can guess
passwords at the speed of the server. The stored scheme `{SHA256-salted}` is
one fast hash.

- **Status:** needs sign-off.
- **Options:** (a) count failures per username and client address in memory,
  answer 429 after a few and clear them on restart; (b) leave the limit to the
  front proxy and say so in the deploy guide.
- **Default if nothing is decided:** (b); nothing in the gallery limits guesses.
- no test — design.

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

## RV179 — A list of ids that start with a letter parses in exponential time (2026-10-19, proposed)

`ListValues` allows an empty `_` between two values, and an id such as
`da4b9237bacccdf19c0760cab7aec4a8359010b0` lexes as an identifier followed by
a value token, so it can also be read as two list values. Each such id doubles
the parses. The parse state limit refuses the query as `query too complex`
instead of exhausting memory, but a legitimate list of ids is refused with it:
ten ids that start with a letter create 30,589 states, twenty are refused, and
a list of 100 ids of which about a third start with a letter ran past ten
minutes before the limit existed. A list of 100 ids that start with a digit
parses in 9,744 states.

It is not fixed here because a grammar without the empty separator changes
which of several parses `Parse` selects for existing queries.

- **Severity:** medium
- **Scope:** query parser, `tags in (...)`, `tags all in (...)`
- **Affected:** a list of about twenty values that lex as an identifier then a value
- **Source:** `go/internal/query/grammar.go` `ListValues`
- **Status:** proposed
- **Fix:** make `_` unambiguous between list values, or lex a hexadecimal run
  as one token, and compare every contract query result.

## RV180 — A source directory that goes missing logs one error line per poll (2026-10-19, open)

`Watch` fingerprints the sources on every poll, 1 s by default. When a source
directory is missing, `sourceFingerprint` fails and `Watch` reports the error
and continues (`go/internal/pipeline/import.go:198-205`). The server callback
logs each report as `Failed to import sources` at error level
(`go/cmd/reveries/main.go:397`), so an unmounted disk writes 3,600 identical
lines an hour.

- **Severity:** low
- **Scope:** server source watch, logging
- **Affected:** a server whose source directory is unmounted or removed
- **Source:** `go/internal/pipeline/import.go:198`, `go/cmd/reveries/main.go:397`
- **Status:** open
- **Fix:** report a scan error only when its text differs from the last one
  reported, and report once when the scan works again.
- **Test:** none yet; the entry records the defect without code.

## RV181 — A directory that vanishes mid-scan still fails the index run (2026-10-19, open)

The walk skips a file that is gone at its stat, but a directory that is
removed between its listing and its read makes `WalkDir` call the callback
with the read error, and the callback returns it
(`go/internal/index/index.go:348`). The index update fails, and so does
`run import`. `sourceFingerprint` has the same return
(`go/internal/pipeline/import.go:266`). `Watch` tolerates the error only in its
poll loop, where it reports it and tries again on the next poll. At startup
(`go/internal/pipeline/import.go:170-173`) and after the startup import
(`go/internal/pipeline/import.go:181-184`) the error ends `Watch`, and the
server stops.

- **Severity:** low
- **Scope:** index walk, source fingerprint
- **Affected:** a source tree that loses a directory while an update runs
- **Source:** `go/internal/index/index.go:348`, `go/internal/pipeline/import.go:266`, `go/internal/pipeline/import.go:170`, `go/internal/pipeline/import.go:181`
- **Status:** open
- **Fix:** return `filepath.SkipDir` when `walkErr` is `fs.ErrNotExist` for a
  path other than the root, in both walks.
- **Test:** none yet; the entry records the defect without code.

## RV182 — The non-UTF-8 name warning goes to stderr, not to the server log (2026-10-19, open)

`Update` prints `Skipped N names that are not valid UTF-8` with
`fmt.Fprintf(os.Stderr, ...)` (`go/internal/index/index.go:143`). The server
runs the update in its watch loop, so the line bypasses the log level, the
JSON format and the log file that the `logger` configuration sets up.

- **Severity:** low
- **Scope:** index update, logging
- **Affected:** a server that indexes a tree with a name that is not valid UTF-8
- **Source:** `go/internal/index/index.go:143`
- **Status:** open
- **Fix:** return the skipped names in the update result, and let the caller
  log them through `gallery.logf`.
- **Test:** none yet; the entry records the defect without code.

## RV183 — `events.MergeAt` fails on a 0-byte events file (2026-10-19, open)

`Accept` treats a 0-byte events file as a missing one (`isMissingOrEmpty`,
`go/internal/events/accept.go:120`). `MergeAt` tests only for `os.ErrNotExist`
and otherwise reads the file (`go/internal/events/merge.go:21`), so a 0-byte
file fails with `No event header found`. `fetch` merges remote events through
`events.Merge` (`go/internal/fetch/fetch.go:465`), so it fails on such a file
where the server's own append succeeds.

- **Severity:** low
- **Scope:** events merge, `fetch`
- **Affected:** a gallery whose `events.db` has 0 bytes, for example after an outside tool truncated it
- **Source:** `go/internal/events/merge.go:21`
- **Status:** open
- **Fix:** test `isMissingOrEmpty(filename)` before `readUnlocked`, and write
  the source events as `Accept` does.
- **Test:** none yet; the entry records the defect without code.

## RV184 — Extractor `.failures-*` temporaries are created with mode 0600 (2026-10-19, open)

The extractor writes `extraction-failures.ndjson` through `os.CreateTemp`,
which opens the temporary with mode 0600, and renames it into place
(`go/internal/extractor/pipeline.go:1206`). The file keeps 0600 whatever the
umask, where every other storage writer uses `atomicfile.Create`, which
applies the umask and keeps the mode of an existing target.

- **Severity:** low
- **Scope:** extractor, file modes
- **Affected:** a second account that reads the storage directory, such as a backup job
- **Source:** `go/internal/extractor/pipeline.go:1206`
- **Status:** open
- **Fix:** create the temporary with `atomicfile.Create`.
- **Test:** none yet; the entry records the defect without code.

## RV185 — The webapp page route ignores a bracketed `q` (2026-10-19, open)

`/api/database.json` answers 400 to `q[]=a`, `q[0]=a` and `q[x]=y`, as a
repeated `q` does. `bootstrapPage` reads only `Query()["q"]` through
`server.QueryText` (`go/cmd/reveries/bootstrap.go:11`), so the page routes,
for example `/?q[x]=y`, ignore the bracketed key and answer 200 with the
unfiltered first page.

- **Severity:** low
- **Scope:** webapp page route, query text
- **Affected:** a link with a bracketed `q`
- **Source:** `go/cmd/reveries/bootstrap.go:11`
- **Status:** open
- **Fix:** call `server.RequestQueryText(request.URL.Query())`.
- **Test:** none yet; the entry records the defect without code.

## RV186 — Auth and text-embed failure lines are logged at info level (2026-10-19, open)

`newAccess` gives `server.NewAuth` `gallery.logger`
(`go/cmd/reveries/users.go:37`), and `Auth.Allow` logs a refused credential
through it (`go/internal/server/auth.go:299`). The `/text-embed`
route gets `gallery.logf` and logs `Failed to call ML API` through it
(`go/cmd/reveries/main.go:552`, `go/internal/server/text_embed.go:100`).
Both lines are failures, but `--log-level warn` drops them.

- **Severity:** low
- **Scope:** server logging
- **Affected:** an operator who runs at `--log-level warn`
- **Source:** `go/internal/server/auth.go:299`, `go/internal/server/text_embed.go:100`, `go/cmd/reveries/users.go:37`, `go/cmd/reveries/main.go:552`
- **Status:** open
- **Fix:** give `NewAuth` an error log function next to its logger, and pass
  `gallery.errorf` to `TextEmbedHandler`.
- **Test:** none yet; the entry records the defect without code.

## RV187 — A foreign event append next to the server's own save never refreshes the streams (2026-10-20, open)

`acceptEvent` appends one event and then rebuilds the generation from the whole
events file (`go/cmd/reveries/state.go:86`), so an event that another process
appended just before the save is projected too. The watcher then sees a file
version that the generation already holds and skips the reload
(`go/cmd/reveries/reload.go:55-56`). Only the server's own event is published.
A stream client whose filter hides the targets of that event gets no message,
so it never refreshes and misses the foreign change until it reconnects. The
window is the 100 ms reload interval.

- **Severity:** low
- **Scope:** event streams, reload
- **Affected:** a gallery where `fetch` or another process appends to `events.db` while the server accepts an event
- **Source:** `go/cmd/reveries/reload.go:55`, `go/cmd/reveries/state.go:86`
- **Status:** open
- **Fix:** in `reloadEventsLocked`, publish `databaseReloadMessage` when the
  rebuilt generation holds more events than the previous generation plus the
  accepted one.
- **Test:** none yet; the entry records the defect without code.

## RV188 — Storage purge can delete the temporary file of a running video transcode (2026-10-20, open)

`removeOrphan` deletes every `.gallery-write-*` file at depth 3 without an age
check (`go/internal/storage/purge_orphan_files.go:223`). `renderTranscode`
creates its output file with that prefix
(`go/internal/extractor/pipeline.go:1112`) and runs the tool without a timeout,
so a transcode can hold the file for as long as it runs. A `storage purge` that
starts during the transcode unlinks the file, and the tool then writes into an
unlinked inode: the stat after the tool fails and the transcode is lost.

- **Severity:** low
- **Scope:** storage purge, video extraction
- **Affected:** an operator who runs `storage purge` while an extraction transcodes a video
- **Source:** `go/internal/storage/purge_orphan_files.go:223`, `go/internal/extractor/pipeline.go:1112`
- **Status:** open
- **Fix:** skip a `.gallery-write-*` file whose modification time is under an
  hour old.
- **Test:** none yet; the entry records the defect without code.

## RV189 — The events read lock and the read use two opens of `events.db` (2026-10-20, open)

`Read` takes the shared lock on one open file (`go/internal/events/lock.go:40-52`)
and `readUnlocked` then opens the name again (`go/internal/events/file.go:78`).
A writer that replaces the file by rename between the two opens leaves the read
on the new file without a lock, so it can see a partial append. Also, an
`events.db` of 0 bytes counts as empty, and the writer replaces it by rename
(`go/internal/events/file.go:95`). A symlink or a bind mount at that name is
replaced by a regular file, or the rename fails with `EBUSY`.

- **Severity:** low
- **Scope:** events file
- **Affected:** a reader that overlaps a rename, and a gallery whose `events.db` is an empty symlink or bind mount
- **Source:** `go/internal/events/lock.go:40`, `go/internal/events/file.go:78`, `go/internal/events/file.go:95`
- **Status:** open
- **Fix:** read through the file that holds the lock, and write an empty
  `events.db` in place instead of by rename.
- **Test:** none yet; the entry records the defect without code.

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

## RV191 — The face detector builds a crop and a descriptor for every box above score 0.1 (2026-10-20, open)

The YuNet detector has no `top_k` and a score threshold of 0.1
(`inference-api/faces.py:43-49`), so every surviving box gets a crop and an
SFace descriptor. The database build drops a face with a score under 0.7
(`go/internal/database/build.go:758`). The extra boxes cost inference time and
memory on a group photo and never reach the gallery.

- **Severity:** low
- **Scope:** inference vision, face extraction
- **Affected:** extraction of photos with many faces or many weak boxes
- **Source:** `inference-api/faces.py:43`, `go/internal/database/build.go:758`
- **Status:** open
- **Fix:** keep only the boxes with a score of 0.7 or more before `_map_face`
  in `detect`.
- **Test:** none — perf.

## RV192 — The webapp page sends no Content-Security-Policy or security headers (2026-10-21, proposed)

The server-rendered sign-in, account and admin pages send a strict
`Content-Security-Policy`. The webapp page at `/` sends none, and no route
sends `Referrer-Policy`, `Cross-Origin-Opener-Policy` or `Permissions-Policy`.
An injected script or a compromised dependency therefore runs with the full
page and session. The page also carries an inline
`<script>window.__homeGallery=...</script>`, so `script-src 'self'` would
block it. The plainest fix moves that data into
`<script type="application/json" id="gallery">` (which CSP does not run) and
has the webapp read it, so the header can be `script-src 'self'` without a
nonce. Then the server sends the header set from the `tsx` skill's
`security.md` on every route. Leaflet tiles and inlined `data:` images need
`img-src` entries; the e2e suite must run under the header.

- **Severity:** medium
- **Scope:** HTTP server headers, webapp bootstrap data
- **Affected:** every webapp route
- **Source:** `go/internal/server/webapp.go` (inline `__homeGallery`), `go/internal/server/pages/pages.go` `render` (the existing CSP)
- **Status:** proposed
- **Fix:**


## RV193 — The image test hides why the inference check failed (2026-10-22, open)

`docker_timed` runs every Docker command under `timeout
${IMAGE_TEST_TIMEOUT_SECONDS}s`, 120 by default (`scripts/image-test.sh:53`).
When the limit ends `docker exec ... test_image.py`, `timeout` prints nothing
and the script reports a bare failure (`scripts/image-test.sh:169`). The
failure branch then runs `docker container logs`
(`scripts/image-test.sh:173`), which fails with "configured logging driver
does not support reading" on a host whose daemon sets `log-driver: none`. The
operator sees neither the step that timed out nor the container output.

`test_image.py` also fixes a 120 s `urlopen` timeout on every request
(`inference-api/tests/integration/test_image.py:40`). On a starved host, 2 CPUs
at load 20, the faces request exceeds it. Observed 2026-10-22 at `dac82b16`.
The inference code has not changed since `d046a44a`, whose image passed on
2026-10-20.

- **Severity:** low
- **Scope:** image test script, inference image check
- **Affected:** a release check on a host with `log-driver: none` or a heavy CPU load
- **Source:** `scripts/image-test.sh:53`, `scripts/image-test.sh:173`, `inference-api/tests/integration/test_image.py:40`
- **Status:** open
- **Fix:** start the test containers with `--log-driver json-file`, so
  `docker container logs` works on every host. Print the name of the step that
  `timeout` ended, and take the `urlopen` timeout from
  `IMAGE_TEST_TIMEOUT_SECONDS`.
- **Test:** none — ops.
