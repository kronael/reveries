## RV1 — ✅ FIXED 2026-08-01 Semantic filters cannot run through the synchronous query engine (2026-07-30, proposed)

The semantic plugin installs an async predicate, but the query executor passes it
to synchronous `Array.filter`. Every Promise is truthy, so queries retain the
entire library before scoring finishes. Semantic ordering also captures empty
score state. Supporting remote query preparation requires an explicit async
query contract rather than an async predicate hidden in the existing contract.

- **Severity:** high
- **Scope:** webapp query execution
- **Affected:** semantic search and semantic ordering
- **Source:** packages/webapp/src/plugin/semanticQueryPlugin.ts:94
- **Status:** resolved-not-yet-removed
- **Fix:** ce5293a

## RV2 — ✅ FIXED 2026-08-01 Database discards the vectors semantic search needs (2026-07-30, proposed)

The database exports only the lossy MobileNet-oriented `similarityHash`, while
the semantic plugin expects raw SigLIP embeddings. The fallback decoder reads
base64 characters as bytes and cannot reconstruct the signed, downsampled
vector, so its dimension does not match the text vector and every score is zero.
A versioned browser embedding representation needs sign-off as a data-contract
change.

- **Severity:** high
- **Scope:** extractor/database/webapp embedding contract
- **Affected:** all semantic image scoring
- **Source:** packages/database/src/media/similarity.js:5
- **Status:** resolved-not-yet-removed
- **Fix:** ce5293a

## RV3 — ✅ FIXED 2026-08-01 Browser cannot reach the text embedding endpoint (2026-07-30, proposed)

The browser posts to same-origin `/text-embed`, but only the separate ML API
defines that route. The gallery server does not proxy it and the current
container topology exposes only gallery. The endpoint must be deliberately
funnelled through the authenticated gallery boundary or given a configured
cross-origin contract.

- **Severity:** high
- **Scope:** gallery server / ML API boundary
- **Affected:** every semantic text query
- **Source:** packages/webapp/src/plugin/semanticQueryPlugin.ts:40
- **Status:** resolved-not-yet-removed
- **Fix:** ce5293a

## RV4 — ✅ FIXED 2026-08-01 SigLIP text inference uses the wrong padding contract (2026-07-30, open)

The tokenizer uses `padding: true`, but SigLIP requires max-length padding.
Single-query token shapes therefore differ from the expected 64-token input and
can produce semantically incorrect embeddings. The current test checks only
vector length, not retrieval behavior.

- **Severity:** high
- **Scope:** ML API inference
- **Affected:** text embeddings and retrieval quality
- **Source:** packages/api-server/src/tensorflow/models/clip.js:74
- **Status:** resolved-not-yet-removed
- **Fix:** c9f0b00

## RV5 — ✅ FIXED 2026-08-01 Migration deletes embeddings before an unusable recovery path (2026-07-30, open)

The migration script deletes every `similarity-embeddings.json` before proving a
replacement can be generated. It then tells users to run nonexistent
`extract --force-similarity` and `build` commands, and absolute storage paths
are incorrectly prefixed with the home directory.

- **Severity:** high
- **Scope:** migration
- **Affected:** existing galleries upgrading from MobileNet
- **Source:** scripts/migrate-to-siglip.sh:17
- **Status:** resolved-not-yet-removed
- **Fix:** 6129143

## RV6 — Local Docker packaging is not deployment-proven (2026-07-30, open)

Compose references upstream HomeGallery images, so none of the local SigLIP
changes are present. The API image can also succeed after a failed model
download, and the repository has no `make image` target required by Morha.
Both services default to port 3000, which conflicts under Morha host networking.

- **Severity:** high
- **Scope:** Docker and Morha deployment
- **Affected:** image builds and hel1v5 deployment
- **Source:** docker-compose.yml:3
- **Status:** open
- **Fix:** Local-image wiring exists in 08b1838; clean image builds, pinned
  install reproducibility, UID/GID setup, and target startup remain unverified.

## RV7 — hel1v5 lacks safe capacity for the ML image (2026-07-30, open)

On 2026-08-02 the host had about 23 GB free disk, 1.7 GB available RAM, and
2.6 GB of 5 GB swap in use. A production Uvicorn process was already using
about 3 GB RSS, and a prior ML test caused a kernel OOM kill. Building or
starting the model image here is unsafe until capacity is freed or inference is
moved.

- **Severity:** high
- **Scope:** hel1v5 capacity
- **Affected:** Reveries image build and SigLIP runtime
- **Source:** host metrics and kernel OOM behavior observed 2026-08-02
- **Status:** open
- **Fix:**

## RV8 — Concurrent extractor tasks cannot propagate async errors (2026-08-02, proposed)

The parallel extractor transform acknowledges input before asynchronous work
finishes and its task callback accepts no error. Invalid ML responses can be
kept out of storage, but the extraction pipeline cannot reject without a
redesign of the concurrent queue and flush contract.

- **Severity:** high
- **Scope:** stream/extractor error propagation
- **Affected:** visible semantic inference and validation failures
- **Source:** packages/stream/src/parallel.ts:51
- **Status:** proposed
- **Fix:**

## RV9 — Go plugin validation prints multi-key objects in sorted order (2026-08-02, open)

Yup renders an invalid value with `JSON.stringify`, which keeps the property
insertion order of the decoded object. The Go port holds decoded objects in a
map, so a validation message that prints an object with more than one property
orders its keys alphabetically. Reaching the difference requires a plugin to
pass a multi-property object where a string, number, or array is expected;
single-key and empty objects print identically. Closing it needs an
insertion-ordered object value in the plugins package.

- **Severity:** low
- **Scope:** go/internal/plugins schema messages
- **Affected:** validation text for pathological extension definitions
- **Source:** go/internal/plugins/value.go:117
- **Status:** open
- **Fix:**

## RV10 — Scoped plugin dependencies can never resolve (2026-08-02, open)

The dependency resolver splits `name@version` on `@`, so a scoped dependency
such as `@scope/plugin` parses as an empty name with required version
`scope/plugin`. The empty name never matches a loaded plugin, so the dependent
plugin is always reported as missing its dependency and `resolveValid` drops
it. An empty dependency string is falsy and is silently treated as satisfied.
Both behaviors are reproduced by the Go port and pinned by parity fixtures;
fixing them changes the loader contract and needs sign-off.

- **Severity:** medium
- **Scope:** plugin dependency resolution
- **Affected:** any plugin that requires a scoped package
- **Source:** packages/plugin/src/manager/load/resolve.ts:26
- **Status:** open
- **Fix:**

## RV11 — ✅ FIXED 2026-08-02 make right fails since the API client reaches net/http (2026-08-02, open)

`make right` runs govulncheck, which now reports 12 reachable Go standard
library vulnerabilities. The pre-existing package set reports none; the
reachability comes from `extractor.APIServerEntry.fetch` calling
`http.Client.Do` and from the httptest server in the parity component, which
pull in crypto/tls. The toolchain is go1.25.5 and the reported fixes land in
go1.25.7, so the resolution is a toolchain bump rather than a code change. This
host has no network access to fetch it.

`go vet` and staticcheck pass across every package; only the govulncheck step
of `make right` fails.

- **Severity:** medium
- **Scope:** go build gate
- **Affected:** `make right`, release gating
- **Source:** go/internal/extractor/api_client.go:215
- **Status:** resolved-not-yet-removed
- **Fix:** go.mod pins toolchain go1.25.12; the binding fix was
  crypto/tls@go1.25.12, not go1.25.7 as first recorded

## RV12 — Share preview selection never picks the largest preview (2026-08-02, open)

The social meta tag middleware sorts image previews by
`a.match(/-preview-(\d+)\./)?.[0]`, which is the whole match such as
`-preview-800.` rather than the captured digits. Subtracting two strings yields
NaN, a NaN comparator leaves the order unchanged, and `pop()` then takes the
last preview in entry order instead of the largest. Shared links therefore
advertise an arbitrary preview size. Fixing it changes the image every existing
share link resolves to.

- **Severity:** low
- **Scope:** server social meta tags
- **Affected:** preview image of shared links
- **Source:** packages/server/src/social-meta-tags-middleware.js:52
- **Status:** open
- **Fix:**

## RV13 — Share meta tags report swapped image dimensions (2026-08-02, open)

`og:image:width` is filled with `entry.height` and `og:image:height` with
`entry.width`, so every shared link advertises transposed dimensions. The Go
port reproduces the swap and pins it with a differential fixture; correcting it
is a visible change to shared link previews.

- **Severity:** low
- **Scope:** server social meta tags
- **Affected:** link previews on social platforms
- **Source:** packages/server/src/social-meta-tags-middleware.js:65
- **Status:** open
- **Fix:**

## RV14 — ✅ FIXED 2026-08-02 Source file route joins request segments without containment (2026-08-02, open)

The sources route splits the request path, decodes each segment, and passes
them straight to `path.resolve(dir, ...parts)`. Nothing checks that the result
stays inside the source directory, so a request carrying parent segments
resolves outside it and the route sends whatever it finds. The download route
is reachable by any client the address whitelist admits, and the sources it
serves are configured as downloadable, so this widens a configured directory
share to the whole filesystem the server can read. The Go port reproduces the
resolution and pins it with a fixture; closing it means rejecting resolved
paths outside the source directory, which is a route contract change.

- **Severity:** high
- **Scope:** server sources route
- **Affected:** original file downloads
- **Source:** packages/server/src/api/sources.js:62
- **Status:** resolved-not-yet-removed
- **Fix:** oracle and Go both refuse a resolved path outside the source
  directory with the existing not found message

## RV15 — Geo parse failure message quotes the runtime SyntaxError (2026-08-02, open)

The geo reverse extractor logs a JSON parse failure as
`... by URL <url>: ${err}`, where the error is the runtime's own
`SyntaxError`. V8 renders it as `SyntaxError: Unexpected token 'o', "not json"
is not valid JSON`, which no Go implementation reproduces without porting V8's
JSON error text. The port emits its own parse error and the differential
fixture compares the message only up to that suffix, which is recorded here so
the ignore is visible rather than silent. Every other part of the message,
including the entry, the position, and the url, is compared exactly.

- **Severity:** low
- **Scope:** go/internal/extractor geo reverse logging
- **Affected:** one log message on an unparsable geo response
- **Source:** packages/extractor/src/extract/meta/geo-reverse.js:98
- **Status:** open
- **Fix:**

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
- **Source:** packages/plugin/src/query/queryExecutor.ts:8
- **Status:** open
- **Fix:**

## RV17 — ✅ FIXED 2026-08-02 Yaml configurations cannot be read by the Go port (2026-08-02, open)

The gallery reads its configuration from yaml or json, and yaml is the default
a fresh install writes. The Go port has no dependencies and the standard
library has no yaml parser, so `ReadConfig` recognises a yaml file and refuses
it rather than mis-parsing it. Reading yaml needs the port's first third party
dependency, which is a project decision: which parser, and whether its
behaviour on anchors, merge keys, and multiple documents has to match the
`yaml` package the oracle uses.

- **Severity:** high
- **Scope:** go cli configuration
- **Affected:** every command started from a yaml configuration
- **Source:** go/internal/cli/read_config.go:45
- **Status:** resolved-not-yet-removed
- **Fix:** gopkg.in/yaml.v3 is the port's first dependency; the document is
  decoded node by node so a merge key is kept rather than folded, matching the
  reader the oracle uses

## RV18 — Command argument tables were unreachable for parity (2026-08-02, approved)

Every command built its `argvMapping` inside its handler closure, so the table
could not be read without executing the handler and the work it does. Porting
the tables would have been transcription rather than a gated port. The tables
are now hoisted to module level and exported from `database`, `export`,
`fetch`, `plugin`, `storage`, and `server`; each handler reads the exported
constant, so behaviour is unchanged and the full parity suite passed before and
after. The extractor table still lives in its handler because it depends on
helpers defined there.

- **Severity:** low
- **Scope:** cli command argument tables
- **Affected:** ability to gate the tables against the oracle
- **Source:** packages/cli/src/database.js:5
- **Status:** resolved-not-yet-removed
- **Fix:** tables exported and pinned by parity/cli_arg_mappings.test.mjs

## RV19 — Exif dates are rendered in a timezone inferred from the coordinates (2026-08-02, open)

The reader the oracle uses does not return the date the binary prints. It
infers a timezone from the file's coordinates and renders the date in it, so a
photo taken at 48.12/11.5 reports `2026-01-02T03:04:05+01:00` where the binary
prints `2026:01:02 03:04:05`. Reproducing that means porting the reader's
timezone inference, including its coordinate to zone lookup, rather than the
gallery's own behaviour. The date tags are therefore read but not compared, and
every other tag the pipeline consumes is compared exactly.

- **Severity:** medium
- **Scope:** go extractor exif reading
- **Affected:** the stored capture date of a photo with coordinates
- **Source:** go/internal/extractor/exiftool.go:26
- **Status:** open
- **Fix:**

## RV20 — A database page cannot be smaller than ten entries (2026-08-02, open)

The database route sanitises its limit with `sanitizeInt(limit, Math.min(10,
length), length, length)`, where the second argument is a lower bound. A
requested limit below the smaller of ten and the database length is therefore
raised to it, so `?limit=2` returns ten entries on any database with at least
ten. The offset is bounded the same way but its floor is zero, so only the
limit is affected. The Go port reproduces the floor and pins it with a fixture;
removing it changes what every paginated client receives.

- **Severity:** low
- **Scope:** server database route
- **Affected:** paginated database requests
- **Source:** packages/server/src/api/database/index.js:48
- **Status:** open
- **Fix:**

## RV21 — The first entries cache can never be hit (2026-08-02, open)

The database context caches the entries a share page renders under a key built
as `firstEntries:${username}:${count}` plus `Date.now()`. The moment is part of
the key, so no two calls ever share one: the lookup always misses, the whole
database is filtered again on every request, and the cache only grows. The Go
port reproduces the key and pins its uniqueness with a test. Removing the
timestamp makes the cache work, which is a behaviour change on a hot path and
needs sign off.

- **Severity:** medium
- **Scope:** server database context
- **Affected:** every share page render
- **Source:** packages/server/src/api/database/index.js:102
- **Status:** open
- **Fix:**

## RV22 — A non list tags value crashes a tag query (2026-08-02, open)

The list filter tests `v.tags?.length` and then calls `v.tags.find(...)`. A
string has a length but no find, so an entry whose tags are a string throws a
TypeError and the whole query fails rather than that entry not matching. The
database writes tags as a list, so this needs malformed data to reach, but a
hand edited database or a plugin that sets the field would do it. The Go port
keeps a guard and treats such an entry as not matching, which is a deliberate
divergence on input that cannot legitimately occur.

- **Severity:** low
- **Scope:** query list filter
- **Affected:** any query for a tag against a malformed entry
- **Source:** packages/query/src/query/in-list-filter.js:5
- **Status:** open
- **Fix:**

## RV24 — The loose comparison throws on a numeric field (2026-08-02, open)

The comparison for the `~` operator reads `value?.includes(right)`. A number
has no includes, so a query such as `width~100` throws a TypeError and the
whole query fails rather than that entry not matching. The optional chain
guards only against a null value, not against one of the wrong type. The Go
port returns no match for the operator on a number, which is a deliberate
divergence on input the query grammar allows but the filter cannot serve.

- **Severity:** medium
- **Scope:** query comparison filter
- **Affected:** any loose comparison against a numeric field
- **Source:** packages/query/src/query/cmp-filter.js:133
- **Status:** open
- **Fix:**

## RV25 — The parity oracle skipped five packages (2026-08-02, fixed)

The `oracle` target rebuilt `@home-gallery/cli`, `database`, `extractor`,
`query` and `server` through a `build:js` script none of them define. pnpm
skips a filtered package without the requested script and reports success, so
those five were never rebuilt and every fixture importing them compared the Go
port against whatever `dist` happened to be lying there. A source edit could
sit in the tree for a whole session without reaching the oracle, which makes a
green differential run prove nothing about the edited package.

- **Severity:** high
- **Scope:** differential parity harness
- **Affected:** every fixture importing the five packages
- **Source:** go/Makefile:16
- **Status:** fixed
- **Fix:** build those five through `build`, which they do define, and leave
  `build:js` to the five that define it.

## RV26 — The argument writer ignored its transformations (2026-08-02, fixed)

The Go argument writer carried a transformation on each mapping and never
applied one, so the server command wrote its `--user` and IP whitelist
arguments as raw strings instead of objects, the extractor never clamped its
api server bounds, and its list options were stored unsplit. No fixture drove
a table with a transformation, so nothing caught it.

- **Severity:** high
- **Scope:** Go command line argument mapping
- **Affected:** server authentication, extractor api server and list options
- **Source:** go/internal/cli/map_config.go
- **Status:** fixed
- **Fix:** apply the transformation the mapping names, and drive every command
  table through `parity/cli_transform.test.mjs`.

## RV27 — A parity fixture was never run (2026-08-02, fixed)

`parity/command_defaults.test.mjs` was written but never listed in the `parity`
target, so `make parity` had never run it. The fixture that exists to prove the
database and storage defaults match the oracle therefore proved nothing from
the day it was added, and nothing reported a gap because a target only runs
what it names. The argument transformation fixture was listed twice in the same
target, which hid the count.

- **Severity:** high
- **Scope:** differential parity harness
- **Affected:** the command defaults fixture
- **Source:** go/Makefile:34
- **Status:** fixed
- **Fix:** list every fixture once; the suite now runs all 56.

## RV28 — The extractor migration writes through a missing object (2026-08-02, open)

`migrateExtractorConfig` moves a configured `extractor.geoAddressLanguage` into
`extractor.geoReverse.addressLanguage` without creating `geoReverse`. A
configuration that carries the old key and no geo reverse settings — exactly
what an upgrade from v1.4.1 produces when the geo server was left at its
default — throws a TypeError and the extractor never starts. The Go port
reports the configuration as unmigratable instead, which is a deliberate
divergence on input the oracle cannot serve.

- **Severity:** medium
- **Scope:** extractor configuration migration
- **Affected:** an upgrade carrying geoAddressLanguage without geoReverse
- **Source:** packages/cli/src/extractor.js:48
- **Status:** open
- **Fix:**

## RV29 — Creating a plugin reads through a missing object (2026-08-02, open)

`setCreatePluginDefaults` reads `config.createPlugin.baseDir` without checking
that `createPlugin` exists, so running the plugin create command against a
configuration that has no `createPlugin` section throws rather than filling in
the defaults it exists to fill in. The Go port reports it.

- **Severity:** low
- **Scope:** plugin creation defaults
- **Affected:** plugin create without a createPlugin section
- **Source:** packages/cli/src/plugin.js:19
- **Status:** open
- **Fix:**

## RV30 — The raw preview exif failure path throws (2026-08-02, open)

`rawPreviewExif`'s task catches a failed exif read, logs a warning and then
calls `cb()`, which is not defined in that scope. The catch handler therefore
raises a ReferenceError instead of continuing, so an entry whose raw preview
cannot be read fails the stage rather than being skipped with a warning.
Confirmed by driving the real stage with a failing reader: the oracle returns a
ReferenceError, writes nothing and still releases the local copy.

The Go port reports the read failure instead. `parity/raw_preview_exif.test.mjs`
pins the oracle's behaviour so the divergence is revisited if it is fixed.

- **Severity:** medium
- **Scope:** raw preview metadata extraction
- **Affected:** any raw image whose extracted preview cannot be read by exiftool
- **Source:** packages/extractor/src/extract/meta/raw-preview-exif.js:26
- **Status:** open
- **Fix:**

## RV31 — The gallery entry point cannot start (2026-08-05, open)

`gallery.js` imports `@home-gallery/logger` as its first statement, but the
root `package.json` does not depend on it. Nineteen of the twenty workspace
packages are listed; `logger` and `types` are not. After the project's own
documented setup (`make prepare`, which runs `pnpm install`), the package is
absent from the root `node_modules/@home-gallery/` and the entry point exits
before printing usage.

Reproduced: `node gallery.js --help` fails with
`ERR_MODULE_NOT_FOUND: Cannot find package '@home-gallery/logger'`. Nothing
downstream — index, extract, database, server — is reachable. The defect is in
the tracked manifest, so it affects the main tree as well. The Docker image
bundles through `scripts/bundle.js` and was not verified against this.

- **Severity:** critical
- **Scope:** repository packaging
- **Affected:** every local run of the gallery CLI
- **Source:** package.json (root dependencies), gallery.js:14
- **Status:** open
- **Fix:** add `@home-gallery/logger` to the root dependencies and regenerate
  the lockfile. Check whether `@home-gallery/types` is needed at runtime too.

## RV32 — Extraction reports success when every ML call fails (2026-08-05, open)

The api server stage stops calling the ML service after five consecutive
failures and logs one warning, and the extract command catches every error and
logs it without setting an exit status. Running `extract` against an
unreachable or misconfigured ML service therefore completes with exit code 0
and a gallery that looks fully built but carries no semantic, object or face
data. Nothing tells the user which entries were skipped or that the stage
disabled itself.

This contradicts the project's own rule that an error on a user-facing path
must surface to the user rather than only being logged.

- **Severity:** high
- **Scope:** extraction, ML boundary
- **Affected:** any extraction run while the ML service is down or misconfigured
- **Source:** packages/cli/src/extractor.js:167, packages/extractor/src/extract/image/api-server.js:11
- **Status:** open
- **Fix:**

## RV33 — Every face is labelled "unknown ~0y" (2026-08-05, open)

The face adapter returns hardcoded `gender: "unknown"`, `genderProbability: 0`
and `age: 0`, because SFace and YuNet do not estimate them — the legacy
face-api model did. The browser renders those fields unconditionally beside
every detected face, so each face box in the product permanently displays a
placeholder as though it were a measurement.

- **Severity:** medium
- **Scope:** face annotation UI
- **Affected:** every detected face
- **Source:** ml-api/faces.py:99, packages/webapp/src/single/MediaAnnotations.tsx:50
- **Status:** open
- **Fix:** stop returning fields the model cannot produce, and render the label
  only when the descriptor model supplies them.

## RV34 — The ML integration tests load no models (2026-08-05, open)

`ml-api/tests/integration/test_adapters.py` replaces the model and processor
with mocks, so it exercises no SigLIP, detection or face weights. Nothing in
the repository loads a real model in any test, which means the semantic search
path has never been observed producing a correct ranking — the claim rests on
code review alone. The name asserts a coverage level the file does not provide.

- **Severity:** high
- **Scope:** ML test coverage
- **Affected:** confidence in every AI feature
- **Source:** ml-api/tests/integration/test_adapters.py
- **Status:** open
- **Fix:** name the file for what it is, and add a gated test that loads real
  weights and asserts a sane ranking for a known image and query.

## RV35 — A server-side semantic query returns the whole library (2026-08-05, open)

`semanticQueryPlugin` is registered only in the browser's plugin manager
(`packages/webapp/src/AppContext.tsx:10`). The server builds its own plugin
manager (`packages/server/src/index.js:81`) and never loads it, and
`packages/query` has no handling for a `semantic` key. A query made directly
against the HTTP API — `GET /api/database.json?q=semantic:dog` — therefore
reaches the comparison table with an unknown key.

An unsupported comparison matches everything, which is verified behaviour
rather than inference: `go/parity/query_table.test.mjs` asserts it against the
real oracle filter. So the request does not fail and does not return nothing;
it returns the entire library, unranked, indistinguishable from a successful
search. Only the browser gets real semantic scoring, because only the browser
loads the plugin.

This blocks any non-browser client of the query API, which is precisely what an
MCP agent surface would be.

- **Severity:** high
- **Scope:** query API, semantic search
- **Affected:** every semantic query not issued by the webapp
- **Source:** packages/webapp/src/AppContext.tsx:10, packages/server/src/index.js:81
- **Status:** open
- **Fix:** register one shared semantic query plugin in both the browser and
  server plugin managers, or reject an unknown comparison key instead of
  matching everything.

## RV36 — The gallery image referenced a base tag that does not exist (2026-08-05, fixed)

Both stages of the Dockerfile pinned `node:22.23.2-alpine3.22`. That tag is not
published; `docker manifest inspect` reports `manifest unknown`, and a build
fails on the first instruction. The image had therefore never been buildable
from this Dockerfile, which is consistent with README's note that the
production path has not been exercised.

- **Severity:** critical
- **Scope:** container build
- **Affected:** every attempt to build the gallery image
- **Source:** Dockerfile:2, Dockerfile:21
- **Status:** fixed
- **Fix:** pin `node:22.23.2-alpine`, which publishes the same Node version.

## RV37 — Config paths resolve against the config file, undocumented (2026-08-05, open)

A relative path in the configuration resolves against the directory holding the
configuration file, not the working directory. A config at `data/gallery.config.yml`
naming `./data/photos` resolves to `data/data/photos` and the run fails with
"Source directory does not exist". The behavior is defensible but is documented
nowhere, and the error names the doubled path without explaining why, so the
natural fix a user attempts is the wrong one.

Compounding it, that failure exits 0 (see RV32), so a scripted run reports
success having indexed nothing.

- **Severity:** low
- **Scope:** configuration
- **Affected:** any relative path in a configuration file
- **Source:** packages/cli/src/config/resolve-config.js
- **Status:** open
- **Fix:** document it, and name the config directory in the error message.

## RV38 — The ML service could never start (2026-08-05, fixed)

Starting `reveries-ml-api` failed during application startup, before serving a
single request, on three separate missing dependencies discovered one after the
other:

1. `SiglipTokenizer requires the SentencePiece library`. SentencePiece
   publishes no wheel for Python 3.13 at any version, so it cannot simply be
   added — it would have to be compiled, and the slim image carries no
   toolchain.
2. `SiglipImageProcessorFast requires the Torchvision library`, hit while
   working around the first.
3. `DetrConvEncoder requires the timm library`, needed by object detection.

Every model adapter test mocks the model and processor (RV34), so nothing in
the suite ever loaded a real checkpoint and nothing caught this. The service
had never run, which is consistent with the README's note that the production
ML image had not been exercised.

- **Severity:** critical
- **Scope:** ML service
- **Affected:** semantic search, object detection, face descriptors — every AI
  feature
- **Source:** ml-api/pyproject.toml, ml-api/siglip.py:29
- **Status:** fixed
- **Fix:** load the checkpoint's `tokenizer.json` through the generic fast
  tokenizer rather than SigLIP's SentencePiece-backed class, keep the slow
  image processor, and add `timm`. A real-weights startup test is still owed,
  since a mocked suite cannot catch a missing backend.

## RV39 — The semantic search threshold rejects every result (2026-08-05, open)

`semanticQueryPlugin.ts:34` sets `MIN_SIMILARITY = 0.5` and `scoreEntry`
returns `similarity >= MIN_SIMILARITY`, so an entry only matches when the
cosine similarity between the query text embedding and the stored image
embedding reaches 0.5.

Measured against the real model for the first time (SigLIP
`google/siglip-base-patch16-256`, 16 photos, eight hand-labelled queries), the
similarity of a *correct* match lies between 0.04 and 0.14:

```
a dog                    -> golden-retriever.jpg   0.0912
a field of sunflowers    -> sunflower-field.jpg    0.1333
a city skyline at night  -> city-night.jpg         0.0978
sand dunes in a desert   -> desert-dunes.jpg       0.1142
a cat                    -> cat-window.jpg         0.1059
a lake in the mountains  -> mountain-lake.jpg      0.0913
a beach at sunset        -> beach-sunset.jpg       0.0601
```

Every one of these is an order of magnitude below the threshold, so the filter
rejects them all. Semantic search in the browser returns nothing, for every
query, always. SigLIP scores a text–image pair through a learned logit scale
and bias rather than raw cosine, so a threshold borrowed from a different
similarity scale cannot work here.

The ranking itself is sound: top-1 accuracy was 7/8 on the same run, the miss
scoring 0.0041. The retrieval works; only the cutoff is wrong.

This was undiscoverable before now because the service could not start (RV38)
and no test loads real weights (RV34).

- **Severity:** critical
- **Scope:** semantic search
- **Affected:** every semantic query made from the browser
- **Source:** packages/webapp/src/plugin/semanticQueryPlugin.ts:34
- **Status:** open
- **Fix:** derive the cutoff from measured scores on a labelled fixture set
  rather than assuming a scale, and record it beside the model identity so a
  model change re-derives it. Consider ranking without a cutoff and limiting by
  count instead.

## RV40 — INSTALL.md deploys the image the product replaced (2026-09-28, open)

`make image` builds three images (`Makefile:26-28`): the Node gallery
`reveries-gallery:local`, the Go gallery `reveries-go:local`, and
`reveries-ml-api:local`. INSTALL.md:25-26 names two of them and omits the Go
image entirely, then tells the reader to serve from `reveries-gallery:local`
with `command: ["run", "server"]` (INSTALL.md:78). The root
`docker-compose.yml:26` and README both serve from `reveries-go:local`.

A reader who follows INSTALL.md end to end gets the 560MB Node server the Go
port replaced, not the 14.7MB distroless binary the project ships, and a
compose file that disagrees with the one in the repository root. The pipeline
commands at INSTALL.md:106 are correct as they stand — index, extract and
database build are still the TypeScript CLI — so only the serving half is
wrong.

- **Severity:** medium
- **Scope:** deployment documentation
- **Affected:** any instance installed by following INSTALL.md
- **Source:** INSTALL.md:25-26,78 against Makefile:27 and docker-compose.yml:26
- **Status:** open
- **Fix:** point the "Build the image", "Run it" and "Adding the ML service"
  sections at `reveries-go:local`, and reconcile the embedded compose file
  with the root one rather than keeping a second copy of it.
