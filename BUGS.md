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

## RV31 — ✅ FIXED 2026-08-05 The gallery entry point cannot start (2026-08-05, open)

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
- **Status:** resolved-not-yet-removed
- **Fix:** 256af8a. `node gallery.js --help` prints usage again.
  `@home-gallery/types` is not needed at runtime: no built `dist` file imports
  it, only JSDoc type annotations name it, so it stays a dev dependency.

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

## RV35 — ✅ FIXED 2026-09-28 A server-side semantic query returns the whole library (2026-08-05, open)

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
- **Status:** resolved-not-yet-removed
- **Fix:** 274929d. The plugin moved to
  `packages/plugin/src/query/semanticQueryPlugin.ts` and both bootstraps
  register that one module: `AppContext` as before, and `startServer` through
  `createPluginManager`'s new built-in plugin list. The server reads text
  embeddings from `extractor.apiServer` rather than proxying through its own
  route, and fails the request when that is unconfigured. Against the sixteen
  photo fixture gallery, `GET /api/database.json?q=semantic:dog` returns one
  entry and `q=bogus:dog` still returns all sixteen. The narrower registration
  fix only; the unknown key question is RV40 and the free text question is
  RV41.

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

## RV39 — ✅ FIXED 2026-09-28 The semantic search threshold rejects every result (2026-08-05, open)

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
- **Status:** resolved-not-yet-removed
- **Fix:** 660ae2c. `MIN_SIMILARITY` is 0.05, derived rather than assumed.
  Eight hand-labelled queries against the sixteen fixture photos, real
  `siglip-base-patch16-256` weights through the running ml-api, give 128
  (query, photo) pairs: 8 relevant, 120 irrelevant. Top-1 accuracy 8 of 8.
  Relevant similarities span 0.0363 to 0.1316 and irrelevant reach 0.0956, so
  the distributions overlap and no cutoff separates them cleanly. Every cutoff
  in (0.0467, 0.0659] yields the same maximal F1 of 0.8235 (precision 0.778,
  recall 0.875, tp 7, fp 2, fn 1); 0.05 sits inside that interval. The old 0.5
  scores tp 0, fp 0, fn 8 — it rejected all eight correct matches. Spec 3/3's
  evidence gate rederives this on its own ~30 photo fixture set; sixteen photos
  and eight queries are what exists today, not the final answer, and the
  cutoff is not yet recorded beside the model identity.

## RV40 — An unknown comparison key matches every entry (2026-09-28, decided)

`cmpFilter` sets `ast.filter = () => true` when no entry in its `cmpFilters`
table matches the key, and reports the miss only through `queryErrorHandler` —
which defaults to `ignoreUnknownExpressions` and, server-side, is a plain
`log.info` that never fails the request. Observed against the fixture gallery
after RV35 was fixed: `GET /api/database.json?q=bogus:dog` answers 200 with all
sixteen entries while `q=semantic:dog` answers with one, and the server logs
`Query error occured: undefined`.

A key written with an explicit comparison operator is a scope the caller chose.
Silently ignoring it turns a typo, a disabled feature or a plugin that failed to
load into a result that looks correct — the same failure shape RV35 had, for
every key other than `semantic`. The fail-closed instinct of spec 3/1's
persistence contract argues for a hard query error.

The blast radius is every mistyped key, and the behaviour is a pinned parity
fixture: `go/parity/query_table.test.mjs`'s "an unusable comparison matches
everything" asserts `[true, true, true]` against the real oracle filter. The
decision (D5) leaves the oracle and the browser as they are and fails closed on
the Go server only.

- **Severity:** high
- **Scope:** query API
- **Affected:** every query naming a key no plugin handles
- **Source:** packages/query/src/query/cmp-filter.js:115, packages/server/src/api/database/queryContext.js:16
- **Status:** decided
- **Fix:** on the Go server a `cmp` no table row or plugin serves, and a
  `keyValue` no rule rewrites, ends the query with `Unknown cmp mapping.
  key=<key>, op=<op>` (`op` is `:` for a `keyValue`), which `GET
  /api/database.json?q=` answers as a 400 with `Failed to filter database with
  query '<q>': Error: <message>`. `go/parity/query_run.test.mjs` pins the
  divergence (the oracle answers every entry) and `search.spec.js` checks the
  body over HTTP. Every other query error keeps the oracle's behaviour: logged,
  not fatal.

## RV41 — Free text means different things in the browser and the API (2026-09-28, decided)

`SemanticQueryPlugin`'s query-level transform rewrites bare words into
`semantic:<text>` and orders the result by similarity. Registering it
server-side unchanged would have turned `GET /api/database.json?q=dog` from the
`stringifyEntry` bag of words match it is today into a semantic search, and tied
every text query to ml-api being reachable. That is a contract change to a
working route with a blast radius past `semantic:`, so RV35's fix applies the
rewrite only in a `browserContext`; the server answers an explicit `semantic:`
term and leaves free text alone.

The product question stays open. The webapp's search box is semantic-first, and
an MCP agent (spec 3/4) searching "dog" would plausibly want the same ranking.
Agreeing the two means moving the rewrite into both registrations and deciding
at the same time what a text query does when ml-api is down.

- **Severity:** medium
- **Scope:** query API, semantic search
- **Affected:** free text queries made outside the browser
- **Source:** packages/plugin/src/query/semanticQueryPlugin.ts
- **Status:** decided
- **Fix:** free text on the API stays the bag of words match, and `semantic:`
  is the explicit term (D6). The Go server's semantic plugin
  (`go/internal/server/semantic.go`) rewrites no free text, so a text query
  needs no inference service. An MCP `search` tool takes a separate `semantic`
  argument and folds it into `semantic:"<text>"`.

## RV42 — The server package does not declare its body parser (2026-09-28, fixed)

`packages/server/src/app.js` imports `body-parser` by name while
`packages/server/package.json` listed only `express`. pnpm links a package's
declared dependencies and nothing else, so `body-parser` sat in the store as a
transitive dependency of express and never appeared in
`packages/server/node_modules`. `node gallery.js server` exited before listening
with `ERR_MODULE_NOT_FOUND: Cannot find package 'body-parser' imported from
packages/server/dist/app.js`.

This is RV31 one layer down. RV31's gate, `node gallery.js --help`, never
reaches `app.js`, so the entry point was runnable and the server still was not.
The Docker image hides it because `scripts/bundle.js` resolves imports at build
time.

- **Severity:** critical
- **Scope:** repository packaging
- **Affected:** every local run of `gallery server`
- **Source:** packages/server/src/app.js:5, packages/server/package.json
- **Status:** fixed
- **Fix:** 3291595, declaring `body-parser` at the range express resolves.

## RV43 — ✅ FIXED 2026-10-04 The bundle test imports an undeclared tar-stream (2026-09-28, open)

`packages/bundle/src/index.test.ts` imports `extract` from `tar-stream`, but
`packages/bundle/package.json` declares only `tar-fs`. `pnpm test` fails the
bundle package with `Cannot find package 'tar-stream' imported from
packages/bundle/src/index.test.ts`, and because `pnpm -r` bails on the first
failure the package suites after it never run at all — the repository's own
`make test` reports one failure and silently skips most of the tree.

- **Severity:** medium
- **Scope:** repository packaging, test suite
- **Affected:** `make test`, every package after bundle in a bailing run
- **Source:** packages/bundle/src/index.test.ts:6, packages/bundle/package.json:43
- **Status:** resolved-not-yet-removed
- **Fix:** 57b8264 declares `tar-stream@^3.1.7` as a dev dependency of the
  bundle package and refreshes its lockfile importer. `pnpm -r
  --workspace-concurrency=1 test` runs all 16 packages and passes.

## RV44 — ✅ FIXED 2026-10-04 Parity cannot run once the server package has been built (2026-09-28, open)

`go/parity/webapp_oracle.mjs` installs its own `index.html` into
`packages/server/dist/public` and throws `refusing to overwrite existing ...`
when one is already there. `make -C go parity` depends on the `oracle` target,
which runs `pnpm --filter @home-gallery/server build`, whose `postbuild` copies
`../webapp/dist/**` into exactly that directory. All three webapp parity tests
therefore fail in any tree where the webapp has been built, which `make build`
does.

Removing `packages/server/dist/public/index.html` and rerunning the same file
passes. The guard is right to refuse to clobber a real build; the oracle should
not be serving out of the built directory in the first place.

- **Severity:** medium
- **Scope:** parity harness
- **Affected:** `make -C go parity` after any `make build`
- **Source:** go/parity/webapp_oracle.mjs:32, packages/server/package.json (postbuild)
- **Status:** resolved-not-yet-removed
- **Fix:** 9079daa. The oracle runs a byte copy of the compiled
  `packages/server/dist/webapp.js` from a temporary directory inside
  `packages/server/dist`, with its own `public/index.html`, and removes both
  by name afterwards. `make -C go parity` passes in a tree whose
  `packages/webapp/dist` exists, with `dist/public/index.html` installed by
  the server postbuild; the 57 registered fixtures are unchanged.

## RV45 — A video that cannot be probed extracts without an error (2026-09-28, open)

`ffprobe`'s task catches every failure from the spawn and from the JSON parse
and only logs a warning, so a missing, unreadable or non-executable `ffprobe`
leaves the entry with no `ffprobe.json` and reports success. Observed on this
host: the vendored `@ffprobe-installer/linux-x64` binary had lost its executable
bit, and the parity oracle returned `{"data":null,"error":null}` — no data and
no error, so four parity tests failed with a null dereference instead of a
diagnosis.

This is RV32 in the video stage: the pipeline exits 0 with a gallery missing the
data it claims to have extracted.

- **Severity:** high
- **Scope:** extraction, video metadata
- **Affected:** every video whose probe fails
- **Source:** packages/extractor/src/extract/meta/ffprobe.js:34
- **Status:** open
- **Fix:** let the stage fail and record the entry in the failure manifest spec
  3/1 defines, rather than logging and continuing.

## RV46 — Three browser query plugins are all named "default" (2026-09-28, open)

`DefaultQueryPlugin`, `SimilarQueryPlugin` and `FaceQueryPlugin` each declare
`name: 'default'`; only their query extensions carry distinct names. The browser
loader pushes plugins without checking, so the collision is invisible today, but
`pluginManager.disabled: ['default']` disables all three at once and the plugin
name is the only handle a configuration has.

It stops being invisible the moment any of them follows `SemanticQueryPlugin`
into the server. `PluginLoader.addPlugin` throws `Duplicate plugin name default`
on the second one, so registering two of these in the same
`createPluginManager` call fails the plugin manager at startup. That is the
obvious next step for a server-side query surface — spec 3/4's MCP tools need
the same plugins the browser has.

- **Severity:** medium
- **Scope:** browser query plugins
- **Affected:** disabling a plugin by name; any server-side registration of two of them
- **Source:** packages/webapp/src/plugin/defaultQueryPlugin.ts:48, packages/webapp/src/plugin/similarQueryPlugin.ts:4, packages/webapp/src/plugin/faceQueryPlugin.ts:4
- **Status:** open
- **Fix:** name each plugin after what it is, as `semantic` already does.

## RV47 — INSTALL.md deploys the image the product replaced (2026-09-28, open)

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

## RV48 — The extraction boundary is named three different ways (2026-09-28, proposed)

The same HTTP boundary is `extractor.apiServer` in configuration, "ML API" in
the CLI help and in the server's error bodies, and "the inference service" in
every document after the 2026-09-28 naming sweep. `apiServer` says nothing about
what is on the other end — every plugin service is an API server — and "ML"
is the word the owner has retired.

The rename is one decision across three surfaces that a user or a test depends
on, which is why it is recorded instead of applied:

- `extractor.apiServer` is a user-facing config key. Renaming it breaks every
  existing `gallery.config.yml` unless the old key is accepted as an alias, and
  an alias is a second path through `expand-defaults.js`.
- `--api-server`'s describe strings are compared by the parity harness against
  `go/internal/cli/commands.go`, so both sides change together or `make -C go
  parity` fails.
- The server's error bodies are asserted verbatim by
  `packages/webapp/src/init/useSearchFilter.test.js` and
  `packages/server/src/api/text-embed.test.js`.

The directory, the spec file and every document were renamed to inference
vocabulary on 2026-09-28. These four are what was deliberately left behind.

- **Severity:** low
- **Scope:** configuration, CLI help, server error bodies
- **Affected:** anyone reading the config or an error message after the docs
- **Source:** packages/cli/src/config/expand-defaults.js:75, packages/cli/src/server.js:147, packages/server/src/api/text-embed.js:11, packages/plugin/src/query/semanticQueryPlugin.ts:248
- **Status:** proposed
- **Fix:** rename to `extractor.inference` with the old key accepted for one
  release, and move the CLI and error prose in the same change.

## RV49 — `gallery plugin list --json` prints the plugin object where its name belongs (2026-09-28, open)

`listPluginsJson` builds `{name: plugin, version: plugin.version, ...}` — the
whole plugin object, including its `initialize` function, lands under `name`.
`JSON.stringify` drops the function and emits the remaining fields as a nested
object, so the JSON listing carries `"name":{"name":"...","version":"..."}`
while the human listing beside it prints the name correctly.

The JSON form is the one a script reads.

- **Severity:** medium
- **Scope:** CLI plugin listing
- **Affected:** every consumer of `gallery plugin list --json`
- **Source:** packages/cli/src/plugin.js:266
- **Status:** open
- **Fix:** `name: plugin.name`.

## RV50 — Regenerating the config schema strips its trailing newline (2026-09-28, open)

`pnpm build:config` writes `gallery.config.schema.json` and
`gallery.config-example.yml` without a final newline, so a regeneration that
changes nothing else still produces a two-line diff and a "\ No newline at end
of file" marker. Both committed files have the newline, so every regeneration
either adds noise or is hand-corrected afterwards.

`packages/extractor/extractor.schema.json` loses its newline the same way, and
the webapp's generated `packages/webapp/src/config/AppConfig.ts` comes back
re-wrapped onto one line, so three generated files in the tree do not reproduce
themselves.

Found while adding the plugin-service URL form to `pluginManager.plugins` on
2026-09-28; the trailing newline was restored by hand and the two unrelated
files were reverted.

Recurred on 2026-09-30 in RV56 and RV57. The trailing newline was restored by
hand again on all three files; `AppConfig.ts` could not be reverted this time,
because that regeneration is part of the change, so its `FeatureFlags` rewrap
is now committed.

- **Severity:** low
- **Scope:** config schema and type generation
- **Affected:** every regeneration of the root config files, the extractor
  schema and the webapp config types
- **Source:** package.json:80 (`schema:merge:root`, `schema:to-yaml`)
- **Status:** open
- **Fix:** write a trailing newline in the `dev-cli schema` writers.

## RV51 — Plugin state has no view in the webapp (2026-09-28, proposed)

`GET /api/plugins.json` reports every registered plugin, each service's live
`/ready` result, the entry fields each capability writes, and every configured
URL that failed to register. Nothing in the webapp renders it, so the
demonstration that spec 3/2 describes is visible only to someone with `curl` or
the CLI.

A read-only panel listing plugin, kind, state and contributed fields is the
whole ask; it needs a route, a navbar entry and translations, which is more than
the API route cost and is why it is recorded rather than bundled into the
contract work.

- **Severity:** low
- **Scope:** webapp
- **Affected:** anyone judging whether the plugin design works without a terminal
- **Source:** packages/server/src/api/plugins.js:57
- **Status:** proposed
- **Fix:** one page over `/api/plugins.json`, no new process.

## RV52 — A failed plugin creation prints `foobar` (2026-09-28, open)

`gallery plugin create`'s error path logs the literal string `foobar` before the
real log line. A debug print reaches the user on the failure path, on stdout,
ahead of the diagnosis.

- **Severity:** low
- **Scope:** CLI plugin creation
- **Affected:** every failed `gallery plugin create`
- **Source:** packages/cli/src/plugin.js:108
- **Status:** open
- **Fix:** delete the line.

## RV53 — An unmet plugin dependency is skipped, not failed (2026-09-28, proposed)

`resolveValid` catches the resolve error, logs a warning, drops the plugin and
retries with the rest. A plugin whose dependency is missing therefore
disappears: nothing it registered is present, no command fails, and the
extraction or database stage it owned simply does not run. This is the silent
skip that spec 3/2 forbids for plugin services, still in force for the
dependency check that precedes registration.

It is not fixed here because the function is a pinned parity fixture —
`go/parity/plugins.test.mjs` runs `resolveValid` against
`go/internal/plugins/resolve.go` — so the oracle, the Go port and the fixture
would have to change together, and the blast radius is every plugin with a
`requires` entry, not just services.

`GET /api/plugins.json` covers the service case: a descriptor that never
registered keeps an entry with its reason. A compiled plugin dropped this way
still vanishes.

- **Severity:** medium
- **Scope:** plugin dependency resolution
- **Affected:** any plugin with an unsatisfied `requires`
- **Source:** packages/plugin/src/manager/load/resolve.ts:74
- **Status:** proposed
- **Fix:** fail the manager startup, in the oracle and the Go port together.

## RV54 — A plugin service that is down at startup has no stage to fail (2026-09-28, open)

The failure manifest of spec 3/2 records an entry a plugin could not process,
and it works for a plugin that goes DOWN during a run: killing
`inferenceVision` mid-extract on 2026-09-28 left 40 of 85 entries with
`objects.json` and put the other 45 in `inferenceVision-failures.ndjson`, with
no overlap.

A service that is already unreachable when the command starts behaves
differently. `GET /plugin.json` fails, so the gallery never learns the
capabilities, never registers the extraction stage, and there is no stage to
record a per-entry failure from. The registration failure is logged at error
level and `GET /api/plugins.json` keeps the entry with its reason, so it is not
invisible — but per entry it is exactly the "nothing to do here" the spec
forbids, and a full run against a dead plugin produces an empty manifest.

The same gap costs data at database-build time: with `inferenceVision`
unreachable, `gallery database` produced 85 entries and no
`plugin.inferenceVision` block at all, although 40 of them had `objects.json`
sitting in storage. Restarting the service and rebuilding recovered all 40. The
field paths live only in the descriptor, so an unreachable plugin means already
extracted data is silently left out of the database.

- **Severity:** high
- **Scope:** plugin service registration, database build
- **Affected:** any run started while a configured plugin service is down
- **Source:** packages/plugin/src/manager/load/loader.ts:82, packages/plugin/src/manager/manager.ts:97
- **Status:** open
- **Fix:** cache the last successful descriptor per URL beside the failure
  manifest and register from the cache when the fetch fails, so the stages
  exist, the field paths survive, and every skipped entry is recorded.

## RV55 — Extraction exits 0 with a full failure manifest (2026-09-28, open)

The mid-run stop above wrote 92 lines to `inferenceVision-failures.ndjson` and
`gallery extract` still exited 0 and logged "Extract all meta data and
calculated all preview files from 85 entries". Spec 3/1's extraction exit-status
rule says a durable per-plugin failure manifest fails the command; the manifest
now exists and nothing reads it.

This is RV32 with the evidence the manifest provides: RV32 recorded that the
stage disables itself after repeated failures and still reports success. The
manifest makes the non-zero exit cheap to implement — the count of lines written
during the run is the condition — and changes the exit code of `extract`, which
is a pinned CLI behaviour, so it needs the same sign-off RV32 is waiting on.

- **Severity:** high
- **Scope:** extraction exit status
- **Affected:** any automated pipeline that trusts `gallery extract`'s status
- **Source:** packages/plugin/src/manager/remote/manifest.ts:26, packages/cli/src/extractor.js:158
- **Status:** open
- **Fix:** fail the command when the run appended to any failure manifest,
  together with RV32.

## RV56 — ✅ FIXED 2026-09-30 Config failed open on an unknown or mistyped key (2026-09-30, open)

`gallery.config.schema.json` was 853 lines of draft-2020-12 with zero
`required` and zero `additionalProperties: false`, and no validator ever ran
it — its only consumer was `json-schema-to-typescript` in
`packages/dev-tools`, which generates types. `expandConfigDefaults` spreads
whatever it was given, so `database: {filee: ...}` kept the typo, added the
`database.file` default beside it, and the run continued on the default. Spec
3/1's fail-closed persistence contract names this first.

`additionalProperties: false` shipped; `required` did not, because the example
generator turns a required key's whole branch on and that breaks
`gallery run init` — RV61 has the evidence and the fix.

The check rejects three things that previously passed silently and are not
fixed here: a root key that only holds a YAML anchor (`defaults: &d`, as in
`go/parity/cli_read.test.mjs:119`), the CLI-argument sections `export`,
`exportMeta`, `remote`, `createPlugin`, `fileIndex`, `storage.dryRun` and
`database.updated` when written into the config file rather than supplied by
`mapArgs` after the load, and `database.supportedTypes` as an array — see
RV59.

- **Severity:** high
- **Scope:** configuration load
- **Affected:** every mistyped configuration key
- **Source:** packages/cli/src/config/expand-defaults.js:24, gallery.config.schema.json
- **Status:** resolved-not-yet-removed
- **Fix:** 6384392, 3b065a9

## RV57 — ✅ FIXED 2026-09-30 The generated config schema was not a valid draft-2020-12 document (2026-09-30, open)

`insertSchema` takes the insertion path from each sub-schema's `$id` fragment
— `#extractor.apiServer` means `properties.extractor.apiServer` — and then
inserts the sub-schema with that `$id` still on it. Draft 2019-09 and later
forbid a non-empty fragment in `$id`, so Ajv 8 refused the whole file with
fifteen `$id must match pattern "^[^#]*#?$"` errors and no validator could
load it. `json-schema-to-typescript` ignores `$id`, which is why the only
consumer never noticed.

- **Severity:** high
- **Scope:** config schema generation
- **Affected:** every merged schema — the root and all four package aggregates
- **Source:** packages/dev-tools/src/schema/schema-merge.js:116
- **Status:** resolved-not-yet-removed
- **Fix:** 027a0e3

## RV58 — Four config settings are read under a misspelled key (2026-09-30, open)

Four documented settings have never had any effect, because the reader spells
the key differently from the schema that documents it:

- `sources[].maxFileSize` is read as `source.maxFilesize`
  (`packages/cli/src/tasks/import-sources.js:22,23`).
- `extractor.image.previewQuality` is read as
  `config?.extrator?.image?.previewQuality`
  (`packages/extractor/src/extract/image/image-resizer.js:152`), so the
  quality is always the literal 80 even though `expand-defaults.js:62` and
  `go/internal/cli/defaults.go:51` both set the key.
- `server.api.tree.ignoreRecentYears` is read as
  `treeConfig.irgnoreRecentYears`
  (`packages/server/src/api/database/tree/index.js:17`).
- `--remote-console-token` writes `server.removeConsoleToken`
  (`packages/cli/src/server.js:44`) while
  `packages/server/src/api/debug/index.js:9` and
  `packages/server/src/webapp-middleware.js:32` read
  `server.remoteConsoleToken`. `go/internal/cli/arg_mappings.go:125` carries
  the misspelling deliberately, with a comment, for parity.

RV56's fail-closed check makes the first one visible from the outside: a
configuration that spells `maxFilesize` the way the code reads it is now
rejected, and the spelling the schema documents is still ignored.

Fixing any of them changes behaviour for configurations that already set the
working spelling, and the fourth is a pinned parity mapping, so all four need
the oracle and the Go port changed together.

- **Severity:** medium
- **Scope:** configuration keys
- **Affected:** `maxFileSize`, `previewQuality`, `ignoreRecentYears` and
  `--remote-console-token`
- **Source:** packages/cli/src/tasks/import-sources.js:22, packages/extractor/src/extract/image/image-resizer.js:152, packages/server/src/api/database/tree/index.js:17, packages/cli/src/server.js:44
- **Status:** open
- **Fix:** correct each reader and its Go counterpart in one change, with a
  parity fixture per key.

## RV59 — Seven schema defaults disagree with the defaults the code assigns (2026-09-30, open)

The schema documents one default and the code assigns another. In every case
both `expand-defaults.js` and `go/internal/cli/defaults.go` agree with each
other and only the schema differs, so the schema is the outlier rather than
the authority:

| Path | schema | code |
|---|---|---|
| `extractor.apiServer.concurrent` | 30 | 5 (`expand-defaults.js:78`, `defaults.go:64`) |
| `extractor.geoReverse.addressLanguage` | `["en", "de"]` | `"en"` (`expand-defaults.js:72`, `defaults.go:59`) |
| `extractor.video.maxVideoBitRate` | 30 | 4000 (`video-utils.js:52`) |
| `server.api.tree.monthGroupSize` | 4 | 3 (`tree/index.js:17`) |
| `server.importSources` | `true` | never set, so falsy (`expand-defaults.js:93-100`) |
| `webapp.format.date` | `%d.%m.%Y` | `%d.%m.%y` (`Details.tsx:19`) |
| `database.supportedTypes` | a scalar `enum` | an array (`packages/cli/src/database.js:6`, `command_defaults.go:10`) |

`maxVideoBitRate: 30` sits directly below `frameRate: 30` in
`Video.schema.json` and looks copied from it.

RV56 widened `addressLanguage` to accept the string the code assigns, because
`getAcceptLanguageValue` splits a string on commas, but left the declared
default alone. `database.supportedTypes` is the one that now rejects
something: a user who writes the array the code itself assigns fails the enum.

Not fixed here: changing a code default changes runtime behaviour in two
implementations at once and needs a parity fixture per value, and changing a
schema default rewrites the generated `gallery.config-example.yml` that
documents it.

- **Severity:** medium
- **Scope:** config defaults and their documentation
- **Affected:** seven settings, and the example config generated from them
- **Source:** gallery.config.schema.json, packages/cli/src/config/expand-defaults.js, go/internal/cli/defaults.go
- **Status:** open
- **Fix:** decide each value once, then change the schema, the oracle and the
  Go defaults together.

## RV60 — One schema is both the webapp config section and the injected AppConfig (2026-09-30, open)

`packages/webapp/webapp.schema.json` generates
`packages/webapp/src/config/AppConfig.ts` *and* supplies the `webapp` section
of the config file. The two objects are not the same: the server injects
`entries` (`packages/server/src/webapp-middleware.js:39,48`), `basePath` and
`injectRemoteConsole` (`:31-32`) into the object the browser reads as
`AppConfig`, and none of the three is in the schema.

RV56 closed the `webapp` node, which was right for the config file and
removed the `[k: string]: unknown` index signature that had been hiding the
mismatch. `packages/webapp` now reports three type errors it did not before,
on top of the 150 it already had:

```
src/config/useAppConfig.ts(10,3): 'entries' does not exist in type 'AppConfig'
src/init/useLoadDatabase.ts(21,25): Property 'entries' does not exist on type 'AppConfig'
src/list/scrollbar/index.tsx(35,106): AppConfig.FormatUtils is not assignable to utils/FormatUtils.FormatUtils
```

Declaring the injected keys in the schema would make them accepted config
file keys, which is the opposite of what RV56 is for, so the fix is to split
the injected `AppConfig` schema from the `webapp` config section. That is a
new contract for the server/webapp boundary and needs sign-off.

`make right` does not typecheck `packages/webapp`, so nothing in the declared
gate catches this either way.

- **Severity:** medium
- **Scope:** webapp config contract
- **Affected:** `AppConfig` consumers and the `webapp` config section
- **Source:** packages/webapp/webapp.schema.json, packages/server/src/webapp-middleware.js:31
- **Status:** proposed
- **Fix:** give the injected config its own schema beside the config section's,
  and declare `entries`, `basePath` and `injectRemoteConsole` there.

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

- **Severity:** medium
- **Scope:** config example generation, and `required` in the config schema
- **Affected:** `gallery run init`, and the five `required` sets RV56 could not ship
- **Source:** packages/dev-tools/src/schema/YamlNode.js:47, packages/dev-tools/src/schema/schema-to-yaml.test.js:73
- **Status:** proposed
- **Fix:** compute presence downward from the root instead of propagating
  `required` upward, then add `required` to the source schemas.

## RV62 — A missing sources marker appends instead of failing the init (2026-09-30, open)

`setData` finds the `sources:` marker with `findIndex` and then tests
`if (index)`. `findIndex` returns `-1` when the marker is absent, which is
truthy, so `lines.splice(-1, 2, ...)` inserts the source list one line from
the end of the file instead of throwing the "Source marker could not be found"
error the next branch exists to raise. `gallery.config-example.yml` comments
every line, so the marker never matches and every `gallery run init` has taken
this path: the config it writes carries its `sources` at line 504 rather than
at line 54.

The result happens to load, because YAML does not care where a top-level key
sits, which is why it went unnoticed. The dead error branch is the tell.

- **Severity:** low
- **Scope:** configuration initialization
- **Affected:** every `gallery run init`
- **Source:** packages/cli/src/config/init.js:11
- **Status:** open
- **Fix:** `if (index >= 0)`, and decide whether the example should carry an
  uncommented marker for the replace to find.

## RV63 — ✅ FIXED 2026-10-04 Pyright walks the inference venv, so `make right` cannot run (2026-09-30, open)

`inference-api/pyproject.toml:43` sets `exclude = ["tests",
"download_models.py"]` and omits `.venv`, which holds 1.2GB of torch and
transformers inside the project directory. Pyright therefore analyses the
whole virtual environment to check 10 source files. On this host, already at
11 of 16GB, the run produces no output and is killed: one attempt exited 247,
a later one was still silent after 28 minutes.

So the `right` gate is half-verified on every change. The TypeScript half
passes and the Python half never completes, which reads as "could not verify"
in report after report rather than as a fixable configuration gap. The same
capacity wall is recorded in RV7, but this instance is not a capacity problem
— it is a missing exclude.

- **Severity:** medium
- **Scope:** inference service type checking
- **Affected:** `make right`, and every claim that depends on it
- **Source:** `inference-api/pyproject.toml:43` against `inference-api/.venv`
- **Status:** resolved-not-yet-removed
- **Fix:** e3fc6fe adds `.venv` to the pyright `exclude` list and sets
  `venvPath` and `venv`. `make -C inference-api right` completes in 18s; the
  errors it now reports are RV72.

## RV64 — ✅ FIXED 2026-10-04 The Go server serves no search (2026-10-02, open)

`go/cmd/gallery` registers eight routes (`go/cmd/gallery/main.go:273-280`) and
none of them is `text-embed`. The browser's semantic plugin posts the query
text to the gallery's own `text-embed` route
(`packages/plugin/src/query/semanticQueryPlugin.ts:123`), which only the
TypeScript server answers (`packages/server/src/api/text-embed.js`). On the Go
server the request falls through to the webapp handler.

`handleDatabase` (`go/cmd/gallery/main.go:333`) reads `offset` and `limit` and
nothing else, so `GET /api/database.json?q=semantic:dog` returns the whole
library instead of the one entry the TypeScript server returns. RV35 and RV39
are fixed in the TypeScript server only. The image the README ships is the Go
one, so the product the README describes has no working search.

- **Severity:** high
- **Scope:** Go server, semantic and text search
- **Affected:** every deployment of `reveries-go:local`
- **Source:** `go/cmd/gallery/main.go:273-280,333`
- **Status:** resolved-not-yet-removed
- **Fix:** 06bea5c and fc64724. `POST /text-embed` proxies to
  `extractor.apiServer` as `text-embed.js` does (503 `ml_api_unconfigured` for
  `url: ''`, 502 `ml_api_unavailable`, the service's status and JSON body
  otherwise, `apiServer.timeout` applied). `server.NewQueryExecutor` always
  registers the semantic plugin (`go/internal/server/semantic.go`): `semantic:`
  becomes a comparison, a query with one and no order is ordered by similarity,
  and prepare embeds each distinct term once (32 term cache, lowercased key).
  An entry matches at cosine 0.05 or more in the same model, version and
  dimensions. Free text stays a bag of words (RV41). `semantic.test.mjs`
  compares ids and order with the oracle over synthetic embeddings (cutoff
  boundary, other version, model, dimensions, `schema: "1"`) and over the
  fixture gallery, the transformed trees, the error messages, and the route
  against Express with its JSON body parser. Two inputs differ and are pinned:
  `semantic=dog` answers every entry in the oracle and a 400 here (D5), and
  the route reads an empty JSON body as `{}` as `body-parser` 2.3 does. Against
  the dev `siglip-base-patch16-256` service, `q=semantic:dog` selects the
  retriever alone and `q=semantic:"a city skyline at night"` selects three
  entries, `city-night.jpg` first. A user filter with a semantic term embeds at
  startup (RV85) and the route reads fewer body encodings (RV86).

## RV65 — ✅ FIXED 2026-10-04 The Go server ignores `server.auth` (2026-10-02, open)

The TypeScript server mounts `getAuthMiddleware(config)` in front of every
route (`packages/server/src/app.js:63`), so `server.auth.users` and
`server.auth.rules` gate the gallery. `go/cmd/gallery` reads neither: no file
under `go/cmd/gallery` names auth, and the eight routes it registers
(`go/cmd/gallery/main.go:273-280`) answer anyone who can reach the port. A
configuration that protects the TypeScript gallery publishes the same photos
openly once the Go image replaces it. The 2026-09-26 host audit found port
49179 answering 200 without credentials on the internal network.

- **Severity:** high (security)
- **Scope:** Go server, access control
- **Affected:** every `reveries-go:local` deployment with `server.auth` set
- **Source:** `go/cmd/gallery/main.go:273-280` against `packages/server/src/app.js:63`
- **Status:** resolved-not-yet-removed
- **Fix:** fe4738e ports `getCredentials`, the three password schemes, the
  address whitelist with `trust proxy` client addresses, and the middleware
  order of `app.js` (webapp assets before the gate, `/files` and every API
  behind it, `/health` and `/ready` outside it for probes). `server.auth` fails
  closed at startup where the TypeScript server fails open: a user without a
  username or password, a rule value that is not `all`, `localhost` or an IPv4
  network, and any `filter:` (until query execution lands) refuse to start. An
  instance without `server.auth.users` stays open. `server.test.mjs` compares
  `matchesUser`, `authRequest` and `clientIp` with the oracle, `auth.spec.js`
  checks a `deny all` gallery over HTTP, and `cmd/gallery/auth_test.go` covers
  the route order. Two inputs differ and are pinned: a `Basic` header without a
  payload is a 500 in both (the body differs), and a user name that is a member
  of `Object.prototype` is a 500 in the oracle and a 401 here (RV71).

## RV66 — The Go server lacks four routes the TypeScript server serves (2026-10-02, open)

Beyond search (RV64) and auth (RV65), the TypeScript server answers
`GET /api/plugins.json`, `GET /api/database/tree/:hash`, `/api/sources` and
`POST /api/debug/console` (`packages/server/src/api/`), plus CORS and
compression middleware (`packages/server/src/app.js:58-59`). The Go server has
none of them, and the README documents `GET /api/plugins.json` as served. The
Node server cannot be retired while any of these are in use.

- **Severity:** medium
- **Scope:** Go server, HTTP parity
- **Affected:** plugin status view, tree browsing, source file access, remote console
- **Source:** `go/cmd/gallery/main.go:273-280` against `packages/server/src/app.js:58-77`
- **Status:** open
- **Fix:** port each route behind a byte-identity fixture, as `database.json`
  was; drop any route the product no longer wants by decision, not by omission.

## RV67 — ✅ FIXED 2026-10-04 The Go toolchains carry known standard library vulnerabilities (2026-10-02, open)

`make -C go right` fails at `govulncheck ./...`: five reachable standard
library vulnerabilities in go1.25.12, the floor `go/go.mod:3` sets and the
toolchain a local build selects — GO-2026-6218 (`net/url`), GO-2026-6090
(`crypto/tls`), GO-2026-6089 and GO-2026-5026 (`net/http`), and GO-2026-5972
(`encoding/asn1`), all fixed in go1.25.13. The shipped image builds with
`golang:1.27rc2-bookworm` (`Dockerfile.gallery:7`), a release candidate the
local govulncheck cannot analyse (`"ConnectionStateContextKey" is not a type`
under go1.27.1), so the binary that ships is unchecked.

`go vet` and staticcheck pass; only the vulnerability scan fails. The
`net/http` and `crypto/tls` findings sit on the server's request path.

- **Severity:** high (security)
- **Scope:** Go toolchain, shipped gallery binary
- **Affected:** `dist/gallery` built locally, and `reveries-go:local`
- **Source:** `go/go.mod:3`, `Dockerfile.gallery:7`
- **Status:** resolved-not-yet-removed
- **Fix:** adf9fbc raises the `go` line to 1.27.1 and the image base to the
  released `golang:1.27.1-bookworm`. The local build selects the same go1.27.1
  through `go.mod`. `make -C go right` builds `dist/govulncheck` (v1.5.0) and
  `dist/staticcheck` (v0.8.1) with that toolchain, and govulncheck prints `No
  vulnerabilities found.` go1.26.5 was rejected: it reports GO-2026-6218
  (`net/url`), GO-2026-6090 (`crypto/tls`), GO-2026-6089 and GO-2026-5026
  (`net/http`) and GO-2026-5972 (`encoding/asn1`), all fixed in go1.26.6. The
  host staticcheck, built with go1.27rc2, cannot read go1.27.1 export data, so
  it is built per toolchain too.

## RV68 — The Go server serves the database without its events (2026-10-04, open)

`reload` (`go/cmd/gallery/main.go:198`) reads `database.db` and nothing else.
The TypeScript server applies `events.db` to every entry when it loads the
file (`packages/server/src/api/database/read-database.js:54`) and again on
each `userAction` it receives (`packages/server/src/api/database/index.js:60`),
so a tag added through `POST /api/events` is part of what
`GET /api/database.json` answers. On the Go server the event is appended and
broadcast, and the served entry never changes: `q=tag:<name>` matches nothing
and the entry carries no `tags` for any client that does not replay
`/api/events.json` itself. The browser does replay it, which is why the gap is
invisible in the webapp and fatal for the query API and an MCP agent.

- **Severity:** high
- **Scope:** Go server, events, query API
- **Affected:** every non-browser reader of the database after a tag
- **Source:** `go/cmd/gallery/main.go:198` against `packages/server/src/api/database/read-database.js:54`
- **Status:** open
- **Fix:** apply `events.Apply` at load and after each accepted event,
  re-rendering the entry with its key order kept; pin with a differential
  fixture over a tagged fixture gallery. A test is owed with the fix.

## RV69 — The Go server never reloads a rebuilt database (2026-10-04, open)

`loadGallery` calls `reload` once (`go/cmd/gallery/main.go:188`) and nothing
calls it again. The TypeScript server watches the database directory
(`packages/server/src/api/database/read-database.js:93`) and re-reads the file
when `gallery database` writes a new one. A library re-indexed and rebuilt
while the Go image serves it keeps serving the old database until the
container restarts, so the documented pipeline (`index`, `extract`,
`database`, then look at the gallery) shows nothing new.

- **Severity:** medium
- **Scope:** Go server, database lifecycle
- **Affected:** every rebuild against a running Go gallery
- **Source:** `go/cmd/gallery/main.go:188`
- **Status:** open
- **Fix:** poll the database file's mtime and size on a short interval and
  `reload` on change; a watcher needs a dependency the port does not carry.
  A test is owed with the fix.

## RV70 — The Node image installs with npm against a pnpm lockfile (2026-10-04, open)

`Dockerfile:13` runs `npm install` in a workspace whose lockfile is
`pnpm-lock.yaml`; npm ignores it, so the image resolves every dependency
afresh and two builds a week apart can differ. The image is still required:
`Dockerfile.gallery:18` takes the webapp bundle from `reveries-gallery:local`,
and the batch pipeline (`index`, `extract`, `database`) runs from it. The
image is absent on this host today, so the Go image cannot be rebuilt until
it is.

- **Severity:** medium
- **Scope:** container build, reproducibility
- **Affected:** `reveries-gallery:local` and, through it, `reveries-go:local`
- **Source:** `Dockerfile:13`, `Dockerfile.gallery:18`
- **Status:** open
- **Fix:** install with the pinned pnpm and `--frozen-lockfile` in the builder
  stage, as `make prepare` does. No test — ops.

## RV71 — A username naming an Object.prototype member crashes basic auth (2026-10-04, open)

`users2UserMap` builds a plain object (`packages/server/src/auth/user.js:30-37`)
and `matchesUser` reads `userMap[username].testPassword` (`user.js:4,7`), so a
request whose user name is `constructor`, `toString` or `__proto__` finds an
inherited member that is truthy and has no `testPassword`, and the call throws.
Express answers 500 where an unknown user gets 401 and a log line. Credentials
cost nothing to send, so anyone who can reach the port can produce the 500; no
access follows from it. The Go server keeps users in a map that knows no
inherited names and answers 401.

- **Severity:** low
- **Scope:** TypeScript server, basic auth
- **Affected:** `packages/server/dist/auth/user.js`; the frozen oracle
- **Source:** `packages/server/src/auth/user.js:4,7`
- **Status:** open
- **Fix:** read the user with `Object.hasOwn` or build the map with a null
  prototype. The oracle stays frozen unless the owner rules it a proven bug fix;
  `go/parity/server.test.mjs` pins the divergence (`matchesUser` and
  `authRequest` cases for `constructor`).

## RV72 — Pyright strict reports errors in the inference service (2026-10-04, open)

With RV63 fixed, `make -C inference-api right` completes (18s) and reports 45
errors in 6 source files, so the `right` gate now fails where it used to hang.
The first ten:

- `contract.py:192` Function "plugin_json" is not accessed
  (reportUnusedFunction); `:196` "extract_schema" and `:200` "extract" the same
- `faces.py:66` Condition will always evaluate to False, `Mat | ndarray` and
  `None` have no overlap (reportUnnecessaryComparison)
- `faces.py:68` Type of "_map_face" is partially unknown; `:68` an
  `Any | integer | floating` argument cannot be assigned to `face: ndarray`
- `faces.py:72` and `:73` Type of parameter "image" and "face" is partially
  unknown, with "Expected type arguments for generic class ndarray"
  (reportMissingTypeArgument)

The rest are unknown types from the `transformers` and `cv2` APIs in
`objects.py` and `siglip.py`, and the same classes of error in `main.py` and
`routes.py`.

- **Severity:** low
- **Scope:** inference service type checking
- **Affected:** `make right`, and `make -C inference-api right` in CI
- **Source:** `inference-api/contract.py`, `faces.py`, `main.py`, `objects.py`, `routes.py`, `siglip.py`
- **Status:** open
- **Fix:** type the ndarray parameters, narrow the model and tokenizer
  returns at the load boundary, and decide how the handlers
  `contract.py` and `main.py` register by decorator stay clear of
  `reportUnusedFunction`. No test: the check is the test.

## RV73 — A user filter that does not parse is skipped, showing that user everything (2026-10-04, open)

`createUsername2FilterAst` (`packages/server/src/auth/userFilter.js:36-46`)
logs a warning and `continue`s when `parse(user.filter)` rejects, and logs at
info and continues when the parsed query has no `value` (a filter that is only
an `order by`). The user then has no filter, so a typo in `filter: 'not
object:boat'` turns an access restriction into full access with one log line.
A filter naming a key nothing serves is not skipped but matches every entry
(RV40), which is the same exposure. The Go server refuses to start in all
three cases and names the user.

- **Severity:** high
- **Scope:** TypeScript server, per-user access control
- **Affected:** `packages/server/dist/auth/userFilter.js`; the frozen oracle
- **Source:** `packages/server/src/auth/userFilter.js:36-46`
- **Status:** open
- **Fix:** none in the oracle unless the owner rules it a proven bug fix;
  `NewUserFilter` and `NewQueryExecutor` (`go/internal/server`) fail closed and
  `TestAFilterThatCannotRunFailsStartup` pins it.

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
- **Source:** `packages/server/src/webapp.js:38,41`
- **Status:** ruled
- **Fix:** none in the oracle. The Go server sends `<base href="./">` at the
  root and one `../` per further path segment, injects `remote-console.js`
  relative, and rewrites the first base tag whatever it holds. The webapp
  source carries `<base href="./">` and a manifest whose `id`, `scope` and icons
  are relative. `go/parity/webapp.test.mjs` pins both divergences, and
  `prefix.spec.js` runs the gallery behind a prefix-stripping proxy.

## RV75 — A config section that is not a mapping is replaced by its defaults (2026-10-04, open)

`withDefaults` (`go/internal/cli/defaults.go`) drops a configured value that is
not an object, so `database: [a]` or `storage: text` loads as the default
database and storage with no error. Node spreads it (`...config.database`),
which turns a list or string into numeric keys that `gallery.config.schema.json`
rejects (`additionalProperties: false`). The Go server's typed config (D8)
sees only the expanded result, so it cannot catch this.

- **Severity:** low
- **Scope:** configuration
- **Affected:** `database`, `storage`, `events`, `server`, `extractor.*` given a scalar or list
- **Source:** `go/internal/cli/defaults.go` `withDefaults`
- **Status:** open
- **Fix:** make `withDefaults` report a non-object so `ReadConfig` fails and
  names the section; pin it with a `cli` unit test.

## RV78 — Go lowercases text differently from JavaScript for two letters (2026-10-04, open)

`query.ToLower` calls `strings.ToLower`, which maps each rune on its own.
`String.prototype.toLowerCase` applies Unicode special casing: `İ` (U+0130)
becomes `i` plus U+0307 where Go gives `i`, and a capital sigma at the end of a
word becomes `ς` where Go gives `σ`. A bare word is lowercased on both sides of
a match (`StringifyEntry`'s text and the needle), so a query still matches its
own text in Go; a query for `σ` matches `ΟΔΟΣ` in Go and not in the oracle.
Found while writing `go/parity/query_run.test.mjs`, whose entries therefore
carry no such letters.

- **Severity:** low
- **Scope:** query matching, non-Latin and Turkish text
- **Affected:** every comparison that lowercases (`ToLower` in `go/internal/query/filter_utils.go`)
- **Source:** `go/internal/query/filter_utils.go` `ToLower`
- **Status:** open
- **Fix:** a `common.JSToLower` with the two rules (U+0130 expansion and the
  Final_Sigma context), used by `ToLower`; pin it against Node with a parity
  case that carries both letters.

## RV83 — A filtered user can fetch the files of an entry the filter hides (2026-10-04, open)

`user filter` rewrites queries, so it holds for `database.json`, the index page
and the share pages. `/files/<path>` serves any file under the storage
directory to anyone the auth gate lets through (`handleFiles`; Node's
`api/files` is the same), so a user whose filter hides an entry still gets its
previews and originals by URL. A path is a content hash, so it has to be known
first; the events routes do not run a query either and carry entry ids.

- **Severity:** medium
- **Scope:** Go and TypeScript servers, per-user access control
- **Affected:** `/files/*`, `/api/events.json`, `/api/events/stream`, and every
  other route that does not run a query
- **Source:** `go/cmd/gallery/main.go` `handleFiles`, `packages/server/src/api/storage`
- **Status:** open
- **Fix:** the tag ACL step's server-side enforcement on every surface: resolve
  a storage path to its owning entry and run it through the user's query
  before serving.

## RV84 — The Go server reads `q` and a share id more simply than Express (2026-10-04, open)

Express parses the query string with `qs`, so `q[]=a`, `q[0]=a` and `q[x]=y`
make `req.query.q` an array or an object, and `parse` then fails with `text?.trim
is not a function`; Go's `url.Query` treats `q[x]` as another key, so the same
request answers every entry (filtered for the user). Only a repeated `q=a&q=b`
is mirrored (`server.QueryText`). A malformed percent escape in a share id
(`/view/%zz`) is a 400 from Express's param decoding; Go renders the page with no
entry. Neither reveals an entry a user may not see.

- **Severity:** low
- **Scope:** Go server, request parsing
- **Affected:** `GET /api/database.json?q[...]=`, `/view/<bad escape>`
- **Source:** `go/cmd/gallery/main.go` `handleDatabase`, `go/internal/server/social_meta_tags.go` `SharePath`
- **Status:** open
- **Fix:** read the bracket forms in `QueryText`'s caller and answer the same
  400; answer 400 for an id that does not decode. Pin both in
  `go/cmd/gallery/query_test.go`.

## RV85 — A user filter with a semantic term calls the inference service at startup (2026-10-04, open)

`server.NewQueryExecutor` runs each user's filter once against no entries, so
a filter naming a key nothing serves fails at startup. The semantic plugin is
registered there, so a filter such as `semantic:dog` is prepared by that run
and asks `extractor.apiServer` for an embedding before the server listens: a
service that is down refuses to start the gallery, and every start spends a
request. A filter of this shape also embeds on every query of that user.

- **Severity:** low
- **Scope:** Go server, per-user filters
- **Affected:** a `server.auth` user or public filter containing `semantic:`
- **Source:** `go/internal/server/query_executor.go` `NewQueryExecutor`
- **Status:** open
- **Fix:** refuse a `semantic:` term in a user filter with an error naming the
  user, or run the startup check without the semantic plugin's prepare phase.

## RV86 — The Go text-embed route reads fewer body encodings than body-parser (2026-10-04, open)

`bodyParser.json` answers 415 for a charset other than `utf-*` and inflates a
`gzip`, `deflate` or `br` request body. `server.TextEmbedHandler` reads every
JSON body as UTF-8 and does not inflate: a compressed body is a 400 (it is not
JSON), and a body in another charset is forwarded as it came. The browser sends
neither.

- **Severity:** low
- **Scope:** Go server, `POST /text-embed`
- **Affected:** clients that compress or re-encode the request body
- **Source:** `go/internal/server/text_embed.go` `readJSONBody`
- **Status:** open
- **Fix:** answer 415 for a charset that is not `utf-*` and for a
  `Content-Encoding` other than identity, or inflate the three encodings; pin
  the choice in `go/parity/semantic.test.mjs`.

## RV87 — The dev ML container is OOM-killed during a full extract (2026-10-04, open)

During the 176-photo extract on the dev instance, the kernel killed
`reveries_dev-ml-api-1` twice at its 5 GB limit. The extract then stopped with
"Too many errors" and still exited 0. The photo-set worker reported that the
container's memory grows until the kill; nobody has measured the growth or
found its cause. The host also had full swap at the time, so host pressure may
be part of it.

- **Severity:** medium
- **Scope:** `inference-api` under a long extract; `gallery extract` exit code
- **Affected:** any full extract of more than a few dozen photos on this host
- **Source:** photo-set worker report, 2026-10-04 (not reproduced here)
- **Status:** open
- **Fix:** measure the container's RSS over one extract to confirm growth, then
  find what it keeps per request. Separately, decide whether extract must exit
  non-zero when it gives up.
