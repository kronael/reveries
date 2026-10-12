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
