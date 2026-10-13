## RV10 — Scoped plugin dependencies can never resolve (2026-08-02, open)

The dependency resolver splits `name@version` on `@`, so a scoped dependency
such as `@scope/plugin` parses as an empty name with required version
`scope/plugin`. The empty name never matches a loaded plugin, so the dependent
plugin is always reported as missing its dependency and `resolveValid` drops
it. An empty dependency string is falsy and is silently treated as satisfied.
Both behaviors are reproduced by the Go port; fixing them changes the loader
contract and needs sign-off.

- **Severity:** medium
- **Scope:** plugin dependency resolution
- **Affected:** any plugin that requires a scoped package
- **Source:** `go/internal/plugins/resolve.go` `Resolve`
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
- **Source:** `go/internal/server/social_meta_tags.go` `lastImagePreview`
- **Status:** open
- **Fix:**

## RV13 — Share meta tags report swapped image dimensions (2026-08-02, open)

`og:image:width` is filled with `entry.height` and `og:image:height` with
`entry.width`, so every shared link advertises transposed dimensions. The Go
port reproduces the swap and pins it in `go/internal/server/server_test.go`;
correcting it is a visible change to shared link previews.

- **Severity:** low
- **Scope:** server social meta tags
- **Affected:** link previews on social platforms
- **Source:** `go/internal/server/social_meta_tags.go` `SocialMetaTags`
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
- **Source:** `go/internal/extractor/geo.go`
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
- **Source:** `go/internal/plugins/query_executor.go` `AddQueryPlugins`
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
- **Source:** `go/internal/server/sanitize.go` (`math.Min(10, length)`)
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
- **Source:** `go/internal/server/database_route.go` (the `firstEntries:` key)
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
- **Source:** `go/internal/query/filters.go` `InListFilter`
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
- **Source:** `go/internal/query/compare.go` (the `~` case)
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

The migration never runs: `runExtractCLI` (`go/cmd/reveries/cli_extract.go`)
validates the configuration against the schema before `PrepareCommand` calls
`MigrateExtractorConfig`, and the schema has no `extractor.geoAddressLanguage`,
so the old key is rejected as an unknown property first.

- **Severity:** medium
- **Scope:** extractor configuration migration
- **Affected:** an upgrade carrying geoAddressLanguage without geoReverse
- **Source:** `go/internal/cli/command_defaults.go` `MigrateExtractorConfig`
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
- **Source:** `go/internal/cli/command_defaults.go` `SetCreatePluginDefaults`
- **Status:** open
- **Fix:**

## RV30 — The raw preview exif failure path throws (2026-08-02, open)

`rawPreviewExif`'s task catches a failed exif read, logs a warning and then
calls `cb()`, which is not defined in that scope. The catch handler therefore
raises a ReferenceError instead of continuing, so an entry whose raw preview
cannot be read fails the stage rather than being skipped with a warning.
Confirmed by driving the real stage with a failing reader: the oracle returns a
ReferenceError, writes nothing and still releases the local copy.

The Go port reports the read failure instead.

- **Severity:** medium
- **Scope:** raw preview metadata extraction
- **Affected:** any raw image whose extracted preview cannot be read by exiftool
- **Source:** `go/internal/extractor/raw_preview_exif.go`
- **Status:** open
- **Fix:**

## RV37 — Config paths resolve against the config file, undocumented (2026-08-05, open)

A relative path in the configuration resolves against the directory holding the
configuration file, not the working directory. A config at `data/reveries.config.yml`
naming `./data/photos` resolves to `data/data/photos` and the run fails with
"Source directory does not exist". The behavior is defensible but is documented
nowhere, and the error names the doubled path without explaining why, so the
natural fix a user attempts is the wrong one.

Compounding it, that failure exits 0 (see RV32), so a scripted run reports
success having indexed nothing.

- **Severity:** low
- **Scope:** configuration
- **Affected:** any relative path in a configuration file
- **Source:** `go/internal/cli/resolve.go` `ResolveConfig`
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

The blast radius is every mistyped key. The decision (D5) leaves the browser
as it is and fails closed on the Go server only.

- **Severity:** high
- **Scope:** query API
- **Affected:** every query naming a key no plugin handles
- **Source:** `go/internal/query/context.go` `UnknownKeyError`, `go/internal/server/query_executor.go`
- **Status:** decided
- **Fix:** on the Go server a `cmp` no table row or plugin serves, and a
  `keyValue` no rule rewrites, ends the query with `Unknown cmp mapping.
  key=<key>, op=<op>` (`op` is `:` for a `keyValue`), which `GET
  /api/database.json?q=` answers as a 400 with `Failed to filter database with
  query '<q>': Error: <message>`. `go/cmd/reveries/query_test.go` pins the
  message and `search.spec.js` checks the body over HTTP. Every other query
  error is logged, not fatal.

## RV41 — Free text means different things in the browser and the API (2026-09-28, decided)

`SemanticQueryPlugin`'s query-level transform rewrites bare words into
`semantic:<text>` and orders the result by similarity. Registering it
server-side unchanged would have turned `GET /api/database.json?q=dog` from the
`stringifyEntry` bag of words match it is today into a semantic search, and tied
every text query to the inference service being reachable. That is a contract change to a
working route with a blast radius past `semantic:`, so RV35's fix applies the
rewrite only in a `browserContext`; the server answers an explicit `semantic:`
term and leaves free text alone.

The product question stays open. The webapp's search box is semantic-first, and
an MCP agent (spec 3/4) searching "dog" would plausibly want the same ranking.
Agreeing the two means moving the rewrite into both registrations and deciding
at the same time what a text query does when the inference service is down.

- **Severity:** medium
- **Scope:** query API, semantic search
- **Affected:** free text queries made outside the browser
- **Source:** `packages/plugin/src/query/semanticQueryPlugin.ts`, `go/internal/server/semantic.go`
- **Status:** decided
- **Fix:** free text on the API stays the bag of words match, and `semantic:`
  is the explicit term (D6). The Go server's semantic plugin
  (`go/internal/server/semantic.go`) rewrites no free text, so a text query
  needs no inference service. The MCP `search` tool takes the query text as it
  is; a semantic search writes `semantic:"<text>"` in it (`go/cmd/reveries/mcp.go`).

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
  existing `reveries.config.yml` unless the old key is accepted as an alias, and
  an alias is a second path through `go/internal/cli/defaults.go`.
- `--api-server`'s describe strings live in `go/internal/cli/commands.go`.
- The server's error bodies are asserted verbatim by
  `packages/webapp/src/init/useSearchFilter.test.js` and
  `go/cmd/reveries/text_embed_test.go`.

The directory, the spec file and every document were renamed to inference
vocabulary on 2026-09-28. These four are what was deliberately left behind.

- **Severity:** low
- **Scope:** configuration, CLI help, server error bodies
- **Affected:** anyone reading the config or an error message after the docs
- **Source:** `go/internal/cli/defaults.go`, `go/internal/cli/commands.go`, `go/internal/server/text_embed.go`, `go/internal/server/semantic.go`, `packages/plugin/src/query/semanticQueryPlugin.ts`
- **Status:** proposed
- **Fix:** rename to `extractor.inference` with the old key accepted for one
  release, and move the CLI and error prose in the same change.

## RV50 — Regenerating the config schema strips its trailing newline (2026-09-28, open)

`pnpm build:config` writes `reveries.config.schema.json` and
`reveries.config-example.yml` without a final newline, so a regeneration that
changes nothing else still produces a two-line diff and a "\ No newline at end
of file" marker. Both committed files have the newline, so every regeneration
either adds noise or is hand-corrected afterwards.

`schema/extractor.schema.json` loses its newline the same way, and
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
- **Source:** `package.json` (`build:config`), `packages/dev-tools/src/schema/`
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
- **Source:** `go/cmd/reveries/plugins_http.go`
- **Status:** proposed
- **Fix:** one page over `/api/plugins.json`, no new process.

## RV53 — An unmet plugin dependency is skipped, not failed (2026-09-28, proposed)

`resolveValid` catches the resolve error, logs a warning, drops the plugin and
retries with the rest. A plugin whose dependency is missing therefore
disappears: nothing it registered is present, no command fails, and the
extraction or database stage it owned simply does not run. This is the silent
skip that spec 3/2 forbids for plugin services, still in force for the
dependency check that precedes registration.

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
  `server.remoteConsoleToken`. `go/internal/cli/arg_mappings.go` maps
  `remoteConsoleToken` to `server.removeConsoleToken`.

RV56's fail-closed check makes the first one visible from the outside: a
configuration that spells `maxFilesize` the way the code reads it is now
rejected, and the spelling the schema documents is still ignored.

Fixing any of them changes behaviour for configurations that already set the
working spelling.

- **Severity:** medium
- **Scope:** configuration keys
- **Affected:** `maxFileSize`, `previewQuality`, `ignoreRecentYears` and
  `--remote-console-token`
- **Source:** `go/cmd/reveries/cli_index.go`, `go/cmd/reveries/cli_extract.go`, `go/cmd/reveries/tree.go`, `go/internal/cli/arg_mappings.go`
- **Status:** open
- **Fix:** correct each reader in one change, with a test per key.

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
schema default rewrites the generated `reveries.config-example.yml` that
documents it.

- **Severity:** medium
- **Scope:** config defaults and their documentation
- **Affected:** seven settings, and the example config generated from them
- **Source:** `reveries.config.schema.json`, `go/internal/cli/defaults.go`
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

## RV62 — A missing sources marker appends instead of failing the init (2026-09-30, open)

`setData` finds the `sources:` marker with `findIndex` and then tests
`if (index)`. `findIndex` returns `-1` when the marker is absent, which is
truthy, so `lines.splice(-1, 2, ...)` inserts the source list one line from
the end of the file instead of throwing the "Source marker could not be found"
error the next branch exists to raise. `reveries.config-example.yml` comments
every line, so the marker never matches and every `gallery run init` has taken
this path: the config it writes carries its `sources` at line 504 rather than
at line 54.

The result happens to load, because YAML does not care where a top-level key
sits, which is why it went unnoticed. The dead error branch is the tell.

The current `reveries.config-example.yml` starts with an uncommented
`sources:` marker, so the splice finds it; the dead error branch stays.

- **Severity:** low
- **Scope:** configuration initialization
- **Affected:** every `gallery run init`
- **Source:** `go/cmd/reveries/cli_init.go` `setInitialSources` (reports an absent marker)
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
- **Source:** `go/internal/server/webapp.go` `RelativeBase`
- **Status:** ruled
- **Fix:** none in the oracle. The Go server sends `<base href="./">` at the
  root and one `../` per further path segment, injects `remote-console.js`
  relative, and rewrites the first base tag whatever it holds. The webapp
  source carries `<base href="./">` and a manifest whose `id`, `scope` and icons
  are relative. `go/cmd/reveries/auth_test.go` pins the relative base, and
  `prefix.spec.js` runs the gallery behind a prefix-stripping proxy.

## RV78 — Go lowercases text differently from JavaScript for two letters (2026-10-04, open)

`query.ToLower` calls `strings.ToLower`, which maps each rune on its own.
`String.prototype.toLowerCase` applies Unicode special casing: `İ` (U+0130)
becomes `i` plus U+0307 where Go gives `i`, and a capital sigma at the end of a
word becomes `ς` where Go gives `σ`. A bare word is lowercased on both sides of
a match (`StringifyEntry`'s text and the needle), so a query still matches its
own text in Go; a query for `σ` matches `ΟΔΟΣ` in Go and not in the oracle.
The query fixtures carry no such letters.

- **Severity:** low
- **Scope:** query matching, non-Latin and Turkish text
- **Affected:** every comparison that lowercases (`ToLower` in `go/internal/query/filter_utils.go`)
- **Source:** `go/internal/query/filter_utils.go` `ToLower`
- **Status:** open
- **Fix:** a `common.JSToLower` with the two rules (U+0130 expansion and the
  Final_Sigma context), used by `ToLower`; pin it with a case that carries
  both letters.

## RV83 — A filtered user can fetch the files of an entry the filter hides (2026-10-04, open)

`user filter` rewrites queries, so it holds for `database.json`, the index page
and the share pages. `/files/<path>` serves any file under the storage
directory to anyone the auth gate lets through (`handleFiles`), so a user
whose filter hides an entry still gets its
previews and originals by URL. A path is a content hash, so it has to be known
first; the events routes do not run a query either and carry entry ids.
`handlePushEvent` (`go/cmd/reveries/events.go`) and the MCP `tag` tool accept
target ids the user's filter hides, because neither runs a query, so the gap
is on the write side too, and `/api/collections*` lists hidden entry ids.

- **Severity:** medium
- **Scope:** Go server, per-user access control
- **Affected:** `/files/*`, `/api/events.json`, `/api/events/stream`, and every
  other route that does not run a query
- **Source:** `go/cmd/reveries/main.go` `handleFiles`
- **Measured:** `go/cmd/reveries/events_test.go::TestAFilteredUserCannotTagAHiddenEntry`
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
- **Source:** `go/cmd/reveries/main.go` `handleDatabase`, `go/internal/server/social_meta_tags.go` `SharePath`
- **Status:** open
- **Fix:** read the bracket forms in `QueryText`'s caller and answer the same
  400; answer 400 for an id that does not decode. Pin both in
  `go/cmd/reveries/query_test.go`.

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
  the choice in `go/cmd/reveries/text_embed_test.go`.

## RV88 — Face search uses the face-api threshold for SFace descriptors (2026-10-12, open)

`faceQueryPlugin.ts` keeps faces with a Euclidean distance below 0.55 for
every descriptor model. SFace descriptors from `inference-api/faces.py` are
unit vectors, so 0.55 means a cosine similarity above 0.85; OpenCV's
`face_detect.py` sample uses 1.128 (cosine 0.363) for the same person. On the
deployed 176-photo corpus the 14 SFace faces have no pair from two entries
closer than 1.111, so `/faces/:id/:faceIndex` returns the seed photo only.

- **Severity:** medium
- **Scope:** face search in the browser
- **Affected:** every gallery extracted with the SFace faces service
- **Source:** packages/webapp/src/plugin/faceQueryPlugin.ts `handleFaceCmp`
- **Status:** open
- **Fix:** a threshold per descriptor model, `face-api` 0.55 and SFace 1.128;
  specs 4/2 and 5/4 put the table in the server face plugin.




## RV89 — A spoofed X-Forwarded-For header bypasses authentication (2026-10-12, open)

`ClientIP` takes the leftmost `X-Forwarded-For` entry from any peer, and the
middleware checks the allow rules against it. With users and the default rules
(`allow 127/8`, `deny all`), any remote client that sends
`X-Forwarded-For: 127.0.0.1` gets full read and write access. This also holds
behind nginx, which appends the real address (`127.0.0.1, <real ip>`).
Observed: peer 203.0.113.9 with that header gets `/api/database.json` 200 with
16 entries and `/files/<preview>` 200. `go/cmd/reveries/auth_test.go`
`TestAuthGatesEverythingButAssetsAndProbes` pins the pass as intended ("a
spoofed forwarded address passes under the default rules"), which copies the
TypeScript server's `app.enable('trust proxy')`. The trust model is the owner's
decision; the pinned case flips with it.

- **Severity:** critical
- **Scope:** Go server, authentication
- **Affected:** every gallery that relies on the IP allow rules
- **Source:** `go/internal/server/auth.go` `ClientIP`, `Middleware`
- **Measured:** `go/cmd/reveries/auth_test.go::TestASpoofedForwardedForDoesNotOpenTheGate`
- **Status:** open — needs sign-off
- **Fix:** trust `X-Forwarded-For` only when the peer is a configured trusted
  proxy, then take the rightmost address that is not a trusted proxy;
  otherwise use `RemoteAddr`.

## RV90 — A short repeated query exhausts memory and CPU (2026-10-12, open)

The Earley parser runs over an ambiguous `Terms` grammar, so a query of
repeated words grows super-linearly. Measured through `GET
/api/database.json?q=a+a+a+…`: 800 bytes take 0.5 s and allocate 134 MiB,
1600 bytes take 7.8 s and 859 MiB, 2200 bytes reach a live heap of 2 GiB, and a
3200-byte parse kills the test process. The gallery runs under 512 MiB, so one
request from any client the gate lets through kills the server. The MCP
`search` tool accepts up to 1 MiB of query, and `a/a/a…` at 1600 bytes takes
2.9 s.

- **Severity:** high
- **Scope:** query parser, `GET /api/database.json`, MCP `search`
- **Affected:** every gallery that is reachable by a client
- **Source:** `go/internal/query/parser.go` `feed`, `process`; reached from `go/cmd/reveries/main.go` `handleDatabase`
- **Measured:** `go/cmd/reveries/http_routes_test.go::TestALongQueryIsBoundedInTimeAndMemory`
- **Status:** open
- **Fix:** cap the query length and the Earley states per column and answer
  400 "query too complex"; the root fix makes `Terms`, `_` and `__`
  unambiguous.

## RV91 — CORS allows every origin and the changing routes have no cross-site check (2026-10-12, open)

`server.CORS` sets `Access-Control-Allow-Origin: *` and answers every preflight
with every method and any requested header before auth runs. The REST routes
under `protected` have no cross-origin protection, while `/mcp` has
`http.NewCrossOriginProtection`, and `handlePushEvent` does not check the
Content-Type. A page on another site, opened in a browser on a whitelisted
address (loopback by default) or against an open gallery, reads the whole
database (ACAO `*`, no credentials needed), PUTs or DELETEs collections (the
preflight is approved) and posts tag events as a simple `text/plain` request.
Observed: the preflight answers 204 with `GET,HEAD,PUT,PATCH,POST,DELETE`; a
cross-site PUT of a collection gets 200; a cross-site `text/plain` POST to
`/api/events` gets 201; a cross-site GET of the database gets 200 with ACAO
`*`. Whether browsers attach cached Basic credentials to these requests was not
checked. Which origins to allow, if any, is the owner's decision.

- **Severity:** high
- **Scope:** Go server, every REST route
- **Affected:** collections, events and the database of a whitelisted or open gallery
- **Source:** `go/internal/server/http_middleware.go` `CORS`, `go/cmd/reveries/main.go` `routes`, `go/cmd/reveries/events.go` `handlePushEvent`
- **Measured:** `go/cmd/reveries/auth_test.go::TestACrossSiteRequestCannotReadOrMutate`
- **Status:** open — needs sign-off
- **Fix:** wrap `protected` in `http.NewCrossOriginProtection()`, drop ACAO
  `*` or limit it to configured origins, and require `application/json` on
  `/api/events`.

## RV92 — An unsupported list or function expression matches every entry where it deletes or controls access (2026-10-12, open)

`Filter`'s `HandleError` and `NewQueryContext` return `(false, nil)` for every
node type except `cmp` and `keyValue`, and `query/assemble.go` has already set
the node's filter to match all; the server one only logs `Query error occured:
…`. The startup check in `NewQueryExecutor` therefore passes. So `tag in (x)`
(only `tags` supports lists), `exists(tag)` and `count(face) > 0` match every
entry: `database remove --query 'tag in (holiday)'` empties the database
(`entries 6 -> 0`), exits 0 and prints no warning; a user filter or
`auth.public.filter` written this way shows that user every entry (`guest sees
6`, expected 1, with `Query error occured: Unknown inList compare mapping.
key=tag is unknown` in the log). RV40's decision D5 made `cmp` and `keyValue`
fail closed on the server; these node types stayed open.

- **Severity:** high
- **Scope:** `database remove`, per-user filters
- **Affected:** every list, exists or count expression no plugin serves
- **Source:** `go/internal/database/filter.go` `Filter`, `go/internal/server/query_context.go` `NewQueryContext`
- **Measured:** `go/internal/database/filter_test.go::TestFilterFailsOnAnExpressionItCannotServe`, `go/internal/server/user_filter_test.go::TestNewQueryExecutorRefusesAFilterWithAnExpressionNothingServes`
- **Status:** open
- **Fix:** both handlers return an error for every node type no plugin
  serves.

## RV93 — Go lowercases the file fields on `=` and `!=` (2026-10-12, open)

`compareFileField` lowercases the entry's `index`, `filename`, dirname and
basename for every operator while the query value stays as typed. The browser
(`packages/query/src/query/cmp-filter.js`) compares the raw value, and
QUERIES.md says equality is case-sensitive. A value with an uppercase letter
never matches, including the documented example `file:vacation/sunset.JPG`,
and `!=` and `not` then match everything. Observed on a synthetic database:
`file:Vacation/Sunset.JPG` JS 1, Go 0; `index:Photos` JS 1, Go 0;
`file != Vacation/Sunset.JPG` JS 5, Go 6. A guest with
`filter: "not path:Vacation"` still sees `Vacation/Sunset.JPG`, and
`database remove --query 'not index:Photos'` removes 6 of 6 where JS selects 5.

- **Severity:** high
- **Scope:** query matching, `index`, `file`, `path`, `filename`
- **Affected:** every equality on a file field with an uppercase letter, and every `!=` or `not` around one
- **Source:** `go/internal/query/cmp_table.go` `compareFileField`
- **Measured:** `go/internal/query/cmp_table_test.go::TestCompareEntryFileFieldsKeepTheirCase`
- **Status:** open
- **Fix:** compare the raw values for `=` and `!=`; lowercase only for `~`
  and `ext`.

## RV94 — `server --user` and `--ip-whitelist-rule` always fail (2026-10-12, open)

`splitPairs` returns `common.JSObject` values, and the schema validator rejects
them: `reveries server --user owner:pw` fails with `at '/server/auth/users/0':
invalid jsonType common.JSObject`. An exported `REVERIES_USER=owner:pw`, as
`tests/e2e/README.md` shows, stops `reveries server` from starting.

- **Severity:** high
- **Scope:** CLI server options
- **Affected:** `--user`, `--ip-whitelist-rule`, `REVERIES_USER`
- **Source:** `go/internal/cli/map_config.go` `splitPairs`, `go/cmd/reveries/config.go` `validateGallerySchema`
- **Measured:** `go/cmd/reveries/cli_test.go::TestCLIServerUserAndRuleFlagsReachThePreparedLaunch`
- **Status:** open
- **Fix:** return `map[string]any`.

## RV95 — A symlinked source directory is indexed as empty and the command exits 0 (2026-10-12, open)

`filepath.WalkDir(base)` does not follow a symlinked root, and the watch scan
(`sourceFingerprint`) walks the same way. A `sources[].dir` of
`/srv/photos -> /mnt/disk/photos` indexes 0 entries: `run import` prints
`imported 0 files, extracted 0, database 0 entries` and exits 0. If the index
already held entries, every one is recorded as a remove, the next database
drops them, and `storage purge` can then delete their previews.

- **Severity:** high
- **Scope:** file index, watch scan
- **Affected:** every source whose directory is a symlink
- **Source:** `go/internal/index/index.go` (the `filepath.WalkDir(base)` walk), `go/internal/pipeline/import.go` `sourceFingerprint`
- **Measured:** `go/internal/index/rv_bugs_test.go::TestSymlinkedSourceRootIndexesItsTargetFiles`
- **Status:** open
- **Fix:** walk `filepath.EvalSymlinks(base)` and keep `Base` as the
  configured path; the same in `sourceFingerprint`.

## RV96 — A file that vanishes during a scan fails the index run, and the server exits on it (2026-10-12, open)

`index.Update` fails at `item.Info()` and at the checksum open on a file
removed between readdir and lstat, and `sourceFingerprint` fails the same way.
The watch callback in `go/cmd/reveries/main.go` calls `cancel(runErr)` on any
import or scan error, so with `server.importSources: true` the server exits
when a sync tool or a camera upload creates and renames a temp file, and on one
corrupt image; under a supervisor it crash-loops. Observed with 3000 files plus
a churn of `.part-*` files: the server is gone after 149500 churns with exit 1
and `Failed: watch sources: scan source …/photos: lstat …/photos/.part-183: no
such file or directory`; `index.Update` under the same churn fails 20 of 50
runs. The index half is pinned through the `Options.Now` callback, which runs
once per listed entry and once before the checksum loop; `sourceFingerprint`
has no such seam, so that half has no test — timing.

- **Severity:** high
- **Scope:** file index, watch scan, server lifecycle
- **Affected:** every source with files that are created and removed while it is scanned
- **Source:** `go/internal/index/index.go` (the walk's `item.Info()` and the checksum open), `go/internal/pipeline/import.go` `sourceFingerprint`, `go/cmd/reveries/main.go` (the watch callback)
- **Measured:** `go/internal/index/rv_bugs_test.go::TestUpdateSkipsAFileRemovedBetweenListingAndStat`, `go/internal/index/rv_bugs_test.go::TestUpdateSkipsAFileRemovedBetweenWalkAndChecksum`
- **Status:** open
- **Fix:** skip entries that return ENOENT during the walk and the checksum;
  in server mode log a failed import and retry it instead of cancelling the
  server.

## RV97 — A 0-byte events.db stops the server from starting and `Accept` cannot repair it (2026-10-12, open)

`go/internal/events/file.go` opens the file with `O_CREATE` before the first
write, so a kill or a power loss in between leaves 0 bytes. `readUnlocked`
returns `No event header found` before `appendUnlocked`, which handles size 0,
runs, and a failed events read aborts the load in `go/cmd/reveries/state.go`
and `main.go`. Observed: `: > config/events.db` then `Failed: read events
…/events.db: No event header found`, exit 1; `AcceptOne` on the empty file
fails while `AppendOne` on it succeeds. The `Read` error on an empty file is
the Node contract and stays.

- **Severity:** high
- **Scope:** events store, server start
- **Affected:** every gallery after a crash between the create and the first event write
- **Source:** `go/internal/events/file.go` (the `O_CREATE` open), `go/internal/events/accept.go` `readUnlocked`
- **Measured:** `go/internal/events/rv_bugs_test.go::TestAcceptOneRecoversAnEmptyEventsFile`
- **Status:** open
- **Fix:** write the first append through a temp file, fsync and link so an
  empty file cannot exist; let `Accept` treat a size-0 file like a missing
  one.

## RV98 — Every ffmpeg run, video transcodes included, is capped at 30 s (2026-10-12, open)

`runTool` applies `ToolTimeout` to every tool, `renderFile` runs the video
transcode through it, and nothing sets `ToolTimeout` (`cli_extract.go` does
not pass it), so the 30 s default holds and no setting changes it. A 90 s
1080p clip fails with `ffmpeg exceeded 30s: context deadline exceeded` on every
retry and blocks the import, and through RV96 the server.

- **Severity:** high
- **Scope:** video extraction
- **Affected:** every video whose transcode takes longer than 30 s
- **Source:** `go/internal/extractor/pipeline.go` `runTool`, `renderFile`
- **Measured:** `go/internal/extractor/rv_bugs_test.go::TestVideoTranscodeIsNotCappedByTheDefaultToolTimeout`
- **Status:** open
- **Fix:** no cap, or a configurable one, for transcodes; keep the short
  timeout for probes.

## RV99 — Service plugins receive the 128 px thumbnail, not the 800 px preview (2026-10-12, open)

`firstPreview` walks `entry.Files` from the end and takes the first preview it
meets. Previews are written 1920→128, so a fresh run sends the 128 px
thumbnail to every service plugin and to the compiled extractors. On a resumed
run `ReadEntryFiles` lists the storage directory unsorted and the pick becomes
320 px. The Node extractor kept the sizes ≤ 800 and took the largest. The model
gate (`tests/models/conftest.py` `load_jpeg`) feeds 800 px itself, which is why
it never caught this. Observed with a fake service that decodes the JPEG it
receives: fresh `[128]`, resumed `[320]`, want `[800]`. With real DETR weights
on the repo fixtures: dog at 800 px `dog 1.0 + frisbee 0.95`, at 128 px
`cat 0.89`; boat `boat 0.99 + boat 0.79` against `train 0.68`; sunflowers
`potted plant 0.84` against `traffic light 0.92`. SigLIP and YuNet get the
same input.

- **Severity:** high
- **Scope:** extraction input for every plugin service and compiled extractor
- **Affected:** every embedding, object and face artifact extracted by the Go pipeline
- **Source:** `go/internal/extractor/pipeline.go` `firstPreview`, `go/internal/storage/read_entry_files.go` (unsorted `Readdirnames`)
- **Measured:** `go/internal/extractor/rv_bugs_test.go::TestRemoteServiceReceivesThe800PreviewOnFreshAndResumedRuns`
- **Status:** open
- **Fix:** choose by suffix, the largest `image-preview-N.jpg` with N ≤ 800,
  and sort `readDirectoryNames`; leave `extractVibrant` on its own selection.

## RV100 — `/faces` runs YuNet at full resolution, so one legal request uses 3 GB (2026-10-12, open)

`Faces.detect` calls `setInputSize((image.width, image.height))`. A 6000×6000
JPEG is 36 MP and about 600 KB, inside `MAX_BYTES` (2 MiB) and `MAX_PIXELS`
(40 M). Measured with real YuNet: peak `VmHWM 3000344 kB` in 6.7 s; 3000×3000
peaks at 847 MB. That exceeds the 2 GiB profile and the compose `mem_limit:
3g` once DETR is loaded too, and the vision service has `restart: "no"`. Any
local client can send it; the services bind 127.0.0.1.

- **Severity:** high
- **Scope:** inference vision service, `/faces`
- **Affected:** the vision service and every extraction that waits on it
- **Source:** `inference-api/faces.py` `Faces.detect`
- **Measured:** `inference-api/tests/test_adapters.py::test_face_detection_bounds_the_input_size_handed_to_yunet` (a fake detector; the memory figure needs the real weights)
- **Status:** open
- **Fix:** shrink to about 1280 px on the long side before detection and scale
  the boxes and landmarks back.

## RV101 — A `%` in a search blanks the whole app (2026-10-12, open)

`list/Search.tsx` decodes a router param that is already decoded,
`navbar/SearchInput.tsx` builds the URL without encoding, and there is no error
boundary. Typing `100%` ends at `/search/100%` with an empty `#app` and
`URIError: URI malformed`, and reloading the URL keeps it blank. Observed on
the deployed gallery.

- **Severity:** high
- **Scope:** webapp search
- **Affected:** every search term with a `%`
- **Source:** `packages/webapp/src/list/Search.tsx`, `packages/webapp/src/navbar/SearchInput.tsx`
- **Measured:** `packages/webapp/src/list/search-urls.browser.test.tsx::"RV101: searching for 100% does not crash the app"` (and the `50% off` case)
- **Status:** open
- **Fix:** encode the URL once in a helper, drop the second decode, and add a
  top-level error boundary.

## RV102 — `/view/:id` and `/share/:id` show nothing when the last saved search excludes the entry (2026-10-12, open)

`MediaView.tsx` looks for the entry only in the filtered list, and
`store/search-store.ts` persists the query. With `gallery-search` =
`type:video` in local storage, a bookmarked image `/view/8d0728033e8a` shows no
image, and its `/share/` page is empty. Observed on the deployed gallery.

- **Severity:** high
- **Scope:** webapp single view, share pages
- **Affected:** every direct link opened after a search that does not match it
- **Source:** `packages/webapp/src/single/MediaView.tsx`, `packages/webapp/src/store/search-store.ts`
- **Measured:** `packages/webapp/src/single/media-view.browser.test.tsx::"RV102: /view/:id shows the entry even when the persisted query does not match it"`
- **Status:** open
- **Fix:** find `current` through `id2Entries`; use the filtered list only for
  previous and next.

## RV103 — Viewer hotkeys fire behind the open tag dialog (2026-10-12, open)

`MediaView.tsx` keeps its hotkeys enabled while the dialog is open, and the
"Most used tags" chips in `dialog/used-tags.tsx` are non-focusable spans.
Clicking a chip moves focus to `<body>`; typing `c` then navigates to `/` and
the edit is lost; `s`, `i`, Backspace and Esc also act.

- **Severity:** high
- **Scope:** webapp single view, tag dialog
- **Affected:** every tag edit that starts from a suggested tag chip
- **Source:** `packages/webapp/src/single/MediaView.tsx`, `packages/webapp/src/dialog/used-tags.tsx`
- **Measured:** `packages/webapp/src/single/media-view.browser.test.tsx::"RV103: typing after clicking a suggested tag chip does not trigger viewer shortcuts"`
- **Status:** open
- **Fix:** `enabled: !dialogVisible` on the hotkeys, or trap focus in the
  dialog.

## RV104 — An unverified Basic user name escapes the public filter (2026-10-12, open)

`WithUser` names the user from the `Authorization` header before any check, a
whitelisted client passes the middleware without the name being checked, and
the query (`go/cmd/reveries/query.go`) uses that name. With no users and a
`server.auth.public.filter`, any client that sends `Authorization: Basic
anyone:x` sees everything; with users, a whitelisted client that names an
unfiltered user with a wrong password escapes the public filter and any user
filter. Observed: anonymous sees 1 entry, the fake name 16. The TypeScript
server (`auth/index.js`) behaves the same, and specs/3/1 says filters "do not
form an access boundary", while the schema example (`year >= 2024
tag:public`) presents the filter as a restriction.

- **Severity:** medium
- **Scope:** Go server, per-user filters
- **Affected:** every public filter, and every user filter on a whitelisted address
- **Source:** `go/internal/server/auth.go` `WithUser`, `Middleware`
- **Measured:** `go/cmd/reveries/auth_test.go::TestAnUnverifiedUserNameDoesNotEscapeThePublicFilter`
- **Status:** open
- **Fix:** carry a user name only after `auth.Matches` succeeds; otherwise
  the request is anonymous.

## RV105 — `/api/sources` serves any file under a source as active content (2026-10-12, open)

The sources route opens any regular file under a downloadable source by name,
excluded or never indexed, and sends HTML and SVG as `text/html` and
`image/svg+xml` with no `nosniff`, CSP or `Content-Disposition`. A file dropped
into a synced source folder runs script on the gallery's origin. Observed:
`.git/config` (excluded) 200 with its content; `page.html` 200 `text/html`;
`evil.svg` 200 `image/svg+xml`. Whether the TypeScript server's `sendFile`
does the same was not checked.

- **Severity:** medium
- **Scope:** Go server, `GET /api/sources/<index>/<path>`
- **Affected:** every downloadable source
- **Source:** `go/cmd/reveries/sources.go`
- **Measured:** `go/cmd/reveries/server_sources_test.go::TestSourcesServeOnlyInertIndexedFiles`
- **Status:** open
- **Fix:** serve only files that belong to an indexed entry the user can see,
  with `X-Content-Type-Options: nosniff` and `Content-Security-Policy:
  sandbox` or `Content-Disposition: attachment`.

## RV106 — No Host check, so DNS rebinding reaches a loopback gallery (2026-10-12, open)

Nothing in `routes()` checks the `Host` header, and `/mcp` sets
`DisableLocalhostProtection: true`. A rebinding page reaches a gallery on
127.0.0.1 as same-origin and inherits the loopback whitelist, MCP included.
Observed: `Host: rebind.evil.example` from loopback answers 200 with 16
entries. The allowed-host list (from `publicUrl`, the bind address or a config
list) is a new config surface, which is the owner's decision.

- **Severity:** medium
- **Scope:** Go server, every route
- **Affected:** every gallery that relies on the loopback whitelist
- **Source:** `go/cmd/reveries/main.go` `routes`, `go/cmd/reveries/mcp.go` (`DisableLocalhostProtection`)
- **Measured:** `go/cmd/reveries/auth_test.go::TestAForeignHostIsRefused`
- **Status:** open — needs sign-off
- **Fix:** refuse a host outside the allowed list with 421 or 403.

## RV107 — `run import` skips config validation; two sources with one index name publish a corrupt database (2026-10-12, open)

`runImportCLI` never calls `ValidateConfig`; `server` and `extract` do. The
default index name `{basename(dir)}.idx` collides for `a/photos` and
`b/photos`, and `Import` publishes the database before it commits the index
journals. Observed: `Failed: commit index …/photos.idx: journal base
…/b/photos does not match index base …/a/photos`, exit 1, while `database.db`
is already replaced: `1 ['two.jpg', 'two.jpg']` — source a's photo is gone
and b's file appears twice; `photos.idx` is left empty and a stray journal
remains.

- **Severity:** medium
- **Scope:** `run import`, import pipeline
- **Affected:** every configuration with two sources whose directories share a base name
- **Source:** `go/cmd/reveries/cli_import.go` `runImportCLI`, `go/internal/cli/defaults.go` (the default index name), `go/internal/pipeline/import.go` `Import`
- **Measured:** `go/internal/pipeline/rv_bugs_test.go::TestImportRejectsSourcesSharingAnIndexBeforePublishing`
- **Status:** open
- **Fix:** `ValidateConfig` in `runImportCLI`; reject duplicate `IndexFile`
  values in `Import` before any write.

## RV108 — Storage files are world-writable and the catalogue files are owner-only (2026-10-12, open)

`go/internal/storage/json_gzip.go` chmods to 0666, which ignores the umask, so
previews and `exif.json` that the server serves and merges into the database
can be overwritten by any local user. `os.CreateTemp` without a chmod leaves
0600 in `go/internal/database/build.go`, `go/internal/index/index.go` (index
and journals), `go/internal/export/meta.go` (which replaces the user's `.xmp`
sidecars with 0600 copies) and the fetch-created `events.db`
(`go/internal/fetch/fetch.go`), so a server that runs as another user or in a
container cannot read them. Observed under umask 022: `photos.idx
-rw-------`, `database.db -rw-------`, `…-exif.json -rw-rw-rw-`.

- **Severity:** medium
- **Scope:** every file the pipeline writes
- **Affected:** multi-user hosts and containers that run the server as another user
- **Source:** `go/internal/storage/json_gzip.go`, `go/internal/database/build.go`, `go/internal/index/index.go`, `go/internal/export/meta.go`, `go/internal/fetch/fetch.go`
- **Measured:** `go/internal/index/rv_bugs_test.go::TestIndexFilePermissionsFollowUmask`, `go/internal/storage/rv_bugs_test.go::TestWriteStorageFileArtifactIsNotWorldWritable`
- **Status:** open
- **Fix:** one atomic-write helper that keeps the existing file's mode or
  uses `0o666 &^ umask` for a new one.

## RV109 — Extractor and database `excludes` use `path.Match` (2026-10-12, open)

`eligibleItem` and the database build match excludes with `path.Match` and
drop its error, so `*.png` misses `d/x.png`, and `!` and `dir/` do nothing.
This is a second matcher next to the gitignore one in
`go/internal/index/gitignore.go`, and `schema/cli.schema.json` documents
gitignore semantics for excludes. Observed: `2024/clip.mp4 extracted=true`
under `*.*`; `a/thumbs/x.jpg extracted=true` under `thumbs/`. A `*.svg`
pattern cannot show it because `.svg` is a text type and is rejected before
the pattern runs.

- **Severity:** medium
- **Scope:** extractor and database excludes
- **Affected:** every exclude pattern on a nested file or a directory
- **Source:** `go/internal/extractor/pipeline.go` `eligibleItem`, `go/internal/database/build.go` (the excludes match)
- **Measured:** `go/internal/extractor/rv_bugs_test.go::TestExtractorExcludesMatchNestedFiles`
- **Status:** open
- **Fix:** export the index's gitignore matcher and use it in both places.

## RV110 — Each tag edit makes the server reload the whole database and tells every browser to reload (2026-10-12, open)

The watcher sees the server's own append to `events.db` and calls `reload()`,
which re-reads the full database and broadcasts `databaseReloaded`, although
`acceptEvent` has already re-projected the events. Observed on the SSE stream
after one `POST /api/events`: the event message, then
`{"type":"server","action":"databaseReloaded"}` about 100 ms later. Every
browser re-fetches the database for every tag edit, and event POSTs wait on
`refreshMutex` during the reload.

- **Severity:** medium
- **Scope:** Go server, event handling
- **Affected:** every tag edit and every connected browser
- **Source:** `go/cmd/reveries/reload.go` `watchFiles`, `go/cmd/reveries/state.go` `acceptEvent`
- **Measured:** `go/cmd/reveries/reload_test.go::TestAnAcceptedEventDoesNotReloadTheDatabase`
- **Status:** open
- **Fix:** when only the events file changed, take the `reloadEventsLocked`
  path without the broadcast, or record the file version after the server's
  own accept.

## RV111 — A whole video preview is read into memory, and all entry metadata is held until extraction ends (2026-10-12, open)

`renderFile` reads the rendered output into one byte slice, and the pipeline
keeps every entry's result until the end. Observed: a 300 MiB fake output
grows the heap by 299 MiB, and about 11 KiB is retained per entry. Under the
512 MiB gallery limit that matters.

- **Severity:** medium
- **Scope:** extractor memory
- **Affected:** large videos and large galleries
- **Source:** `go/internal/extractor/pipeline.go` `renderFile`, `renderOutputFile`, and the result collection in `RunPipeline`
- **Measured:** `go/internal/extractor/rv_bugs_test.go::TestRenderFileDoesNotBufferTheWholeOutput`
- **Status:** open
- **Fix:** stream the output file into storage; release each entry's metadata
  once its result is recorded.

## RV112 — The 20-object cap keeps the first 20 DETR queries, not the 20 best (2026-10-12, open)

`map_object_detections` returns `detections[:20]`, and `transformers`
`post_process_object_detection` returns the results in query order, unsorted.
The database keeps only scores > 0.6 (`go/internal/database/build.go`).
Observed with real DETR on a 5×5 sheet of cat, dog and boat tiles: 47 raw
detections, 25 above 0.6; 20 are returned and only 12 of them are above 0.6; a
0.998 detection is dropped.

- **Severity:** medium
- **Scope:** inference vision service, `/objects`
- **Affected:** every photo with more than 20 candidate detections
- **Source:** `inference-api/model_utils.py` `map_object_detections`, `inference-api/objects.py`
- **Measured:** `inference-api/tests/test_objects.py::test_object_cap_keeps_the_highest_scores`
- **Status:** open
- **Fix:** sort by score, descending, before the cap.

## RV113 — YuNet `top_k=10` caps group photos (2026-10-12, open)

`Faces.load` creates the detector with `top_k=10`. OpenCV documents the
setting as "keep top K bboxes before NMS". With `score_threshold=0.1` each face
produces several overlapping candidates, so 10 candidates cover a few faces:
`cv2.dnn.NMSBoxes` on 3 faces × 5 candidates with `top_k=10` keeps 2 of 3. Not
run on real faces; the only face corpus is under `/srv/data`.

- **Severity:** medium
- **Scope:** inference vision service, `/faces`
- **Affected:** every group photo
- **Source:** `inference-api/faces.py` `Faces.load`
- **Measured:** `inference-api/tests/test_adapters.py::test_face_load_keeps_every_yunet_candidate_for_nms`
- **Status:** open
- **Fix:** keep the default `top_k` (5000); cap after NMS if a cap is wanted.

## RV114 — JPEG decode blocks the inference event loop (2026-10-12, open)

`read_image` runs `Image.open` and `convert("RGB")` synchronously inside the
async handler, against spec 1/1 ("worker threads keep the event loop
available"). Observed with real uvicorn and a fake model: while one 39.6 MP
request is handled, `/health` takes up to 1.004 s; N queued large requests
stall `/health` and `/ready` for about N seconds, and the Docker healthcheck
times out at 5 s.

- **Severity:** medium
- **Scope:** inference services, every image route
- **Affected:** readiness and health probes under load
- **Source:** `inference-api/routes.py` `read_image`
- **Measured:** `inference-api/tests/test_api.py::test_decoding_does_not_block_the_event_loop`
- **Status:** open
- **Fix:** decode inside `run_in_threadpool`.

## RV115 — Every queued inference request holds its decoded image (2026-10-12, open)

`routes.py` has no admission limit. Each request decodes about 113 MiB of RGB
for a 39.6 MP JPEG and then waits on the model lock while holding it.
Observed: 8 concurrent 39.6 MP requests against a slow fake model grow RSS by
919 MiB; about 17 exceed 2 GiB.

- **Severity:** medium
- **Scope:** inference services, every image route
- **Affected:** the service under concurrent large requests
- **Source:** `inference-api/routes.py` (the route handlers and the adapter locks)
- **Measured:** `inference-api/tests/test_api.py::test_queued_requests_do_not_each_hold_a_decoded_image`
- **Status:** open
- **Fix:** a semaphore sized to the adapter's concurrency, acquired before
  decode, or a much lower `MAX_PIXELS`.

## RV116 — The relative base is computed from the decoded path (2026-10-12, open)

`handleWebapp` calls `RelativeBase(request.URL.Path)`, and `RelativeBase`
counts the slashes of the decoded path, while the webapp produces `%2F` from
folder crumbs (`MediaView.tsx`). Under a prefix, `…/reveries/search/a%2Fb`
gets `<base href="../../">`, which resolves to `https://krons.cx/`; the JS and
CSS 404 and the page stays on "Reveries is loading". Without a prefix,
`/view/a%2Fb%2Fc` gets `../../../`. Observed on the deployed gallery.

- **Severity:** medium
- **Scope:** index page under a prefix
- **Affected:** every reload of a URL that carries `%2F`
- **Source:** `go/cmd/reveries/main.go` `handleWebapp`, `go/internal/server/webapp.go` `RelativeBase`
- **Measured:** `go/cmd/reveries/auth_test.go::TestTheBaseFollowsTheEscapedPath`
- **Status:** open
- **Fix:** `RelativeBase(request.URL.EscapedPath())`.

## RV117 — Search terms and tags containing `/`, `#`, `?` or `&` are mangled or dropped (2026-10-12, open)

`navbar/SearchInput.tsx`, `tags/Tags.tsx` and `map/Map.tsx` build
`/search/${term}` without encoding. `a/b` redirects to `/`, `c#sharp` searches
`c`, and `what?x=1` searches `what`. Observed on the deployed gallery.

- **Severity:** medium
- **Scope:** webapp search and tag links
- **Affected:** every term or tag with a URL delimiter
- **Source:** `packages/webapp/src/navbar/SearchInput.tsx`, `packages/webapp/src/tags/Tags.tsx`, `packages/webapp/src/map/Map.tsx`
- **Measured:** `packages/webapp/src/list/search-urls.browser.test.tsx::"RV117: a term containing a slash stays a search"`, `::"RV117: a term containing # or ? is searched whole: …"`, `::"RV117: the Tags page can open a tag containing a slash"`
- **Status:** open
- **Fix:** one `searchUrl()` helper that encodes the segment.

## RV118 — Console level `warn` or `error` silences every server failure (2026-10-12, open)

`configureServerLogger` drops the whole writer when `logsInfo(level)` is
false, and `gallery.logf` has no severity; JSON lines are always
`"level":"info"`. `--log-level warn` prints nothing, while `--log-level info`
shows `plugin service … failed` and `Database reload failed`.

- **Severity:** medium
- **Scope:** server logging
- **Affected:** every deployment that logs above `info`
- **Source:** `go/cmd/reveries/cli.go` `configureServerLogger`, `logsInfo`, `go/cmd/reveries/main.go` `logf`
- **Measured:** `go/cmd/reveries/cli_test.go::TestWarnConsoleStillShowsFailures`
- **Status:** open
- **Fix:** give the log calls a severity (an `errorf` for failures) and filter
  by it.

## RV119 — A global option given before the command loses to its environment variable (2026-10-12, open)

`parseCLIEnv` re-applies the environment for `GlobalOptions` after the
arguments before the command were parsed, so the environment wins there; yargs
gives the command line precedence. `REVERIES_LOG_FILE=env.log reveries
--log-file cli.log server …` writes `env.log`; with the flag after `server` it
writes `cli.log`.

- **Severity:** medium
- **Scope:** CLI option precedence
- **Affected:** every global option given before the command with its variable set
- **Source:** `go/cmd/reveries/cli.go` `parseCLIEnv`
- **Measured:** `go/cmd/reveries/cli_test.go::TestGlobalOptionBeforeTheCommandBeatsItsEnvironment`
- **Status:** open
- **Fix:** apply the environment only to keys not already set.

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

## RV121 — The documented first run starts two importers on the same files (2026-10-12, open)

INSTALL.md starts the `reveries` service, whose server imports on start
(RV120 keeps `importSources` on), and then runs `docker compose --profile
extraction run --rm extract`, which is `run import` on the same sources. No
lock exists between them: `run import` fails with `journal is for index …
current index was created …`.

- **Severity:** medium
- **Scope:** installation, compose
- **Affected:** every first run that follows INSTALL.md
- **Source:** `INSTALL.md` (the import and run section), `docker-compose.yml` (the `reveries` and `extract` services)
- **Measured:** no test — ops
- **Status:** open
- **Fix:** an advisory lock, or `--no-import-sources` for the service in
  INSTALL.md.

## RV122 — The inference services get 3 GiB, not 2 GiB, and no limit caps swap (2026-10-12, open)

`docker-compose.yml` sets `mem_limit: 3g` on both inference services, while
`scripts/image-test.sh` checks the profiles with `--memory 2g` and CLAUDE.md
states the 2 GiB limit. No service sets `memswap_limit`, and Docker lets a
container with only `memory` set use as much swap again; this part comes from
Docker's documentation, not from a run.

- **Severity:** medium
- **Scope:** compose memory limits
- **Affected:** both inference services
- **Source:** `docker-compose.yml` (`mem_limit` of `inference-embeddings` and `inference-vision`)
- **Measured:** no test — config
- **Status:** open
- **Fix:** `mem_limit: 2g`, and `memswap_limit` equal to each `mem_limit`.

## RV123 — The browser search box returns an empty result for embeddings from another model version (2026-10-12, open)

The Go server fails such a query, as spec 3/3 decides. The browser
`SemanticQueryPlugin` still skips the entries silently, and
`semanticQueryPlugin.test.ts:86` pins the skip; QUERIES.md says it "keeps
compatible entries". After a model revision change the search box shows "no
results", the failure shape the server-side change removed. Whether the browser
follows the server or the divergence is decided is the owner's call.

- **Severity:** medium
- **Scope:** browser semantic search
- **Affected:** every gallery extracted with more than one model revision
- **Source:** `packages/plugin/src/query/semanticQueryPlugin.ts` (the compatibility skip), `go/internal/server/semantic.go`
- **Measured:** `packages/plugin/src/query/semanticQueryPlugin.test.ts::"RV123: fails a query when an entry stores another embedding space"` (tap `todo` on its two assertions, which run every time)
- **Status:** open — needs sign-off
- **Fix:** throw the same "Semantic search failed: entry … stores embedding …"
  error in the browser, or record the divergence as decided.

## RV124 — Tag text left in the input is saved without normalisation (2026-10-12, open)

`dialog/tag-dialog.tsx` submits the pending input text as it is. `-removeTag`
is saved as a literal tag named `-removeTag`, and `  holiday  ` keeps its
spaces.

- **Severity:** medium
- **Scope:** webapp tag dialog
- **Affected:** every tag typed without pressing Enter
- **Source:** `packages/webapp/src/dialog/tag-dialog.tsx`
- **Measured:** `packages/webapp/src/dialog/tag-dialog.browser.test.tsx::"RV124: the help example \"-removeTag\" saved with the button removes removeTag"`, `::"RV124: pending input is trimmed like a committed tag"`
- **Status:** open
- **Fix:** run pending input through the same normalisation as Enter.

## RV125 — Pasting `a,b,c` makes the tags `a` and `b,c` (2026-10-12, open)

`dialog/tag-input.tsx` splits the input at the first comma only.

- **Severity:** medium
- **Scope:** webapp tag dialog
- **Affected:** every pasted tag list
- **Source:** `packages/webapp/src/dialog/tag-input.tsx`
- **Measured:** `packages/webapp/src/dialog/tag-dialog.browser.test.tsx::"RV125: pasting \"a,b,c\" creates three tags"`
- **Status:** open
- **Fix:** split on every comma.

## RV126 — The single-photo tag dialog ignores the remove flag (2026-10-12, open)

`single/Details.tsx` sends `-summer` as nothing and `-fresh` as `addTag
fresh`.

- **Severity:** medium
- **Scope:** webapp single view
- **Affected:** every tag removal typed in the single-photo dialog
- **Source:** `packages/webapp/src/single/Details.tsx`
- **Measured:** `packages/webapp/src/single/details.browser.test.tsx::"RV126: \"-summer\" removes summer when saved"`, `::"RV126: \"-fresh\" never adds a tag called fresh"`
- **Status:** open
- **Fix:** map the remove flag to `removeTag` as the multi dialog does.

## RV127 — A search typed on Tags, Years or Map goes to the last list's route (2026-10-12, open)

`navbar/SearchInput.tsx` reuses the query type the last list stored. Open
`/years/2026`, go to Tags and search `car`: the app lands on
`/years/2026?q=car`. Observed on the deployed gallery.

- **Severity:** medium
- **Scope:** webapp search
- **Affected:** every search started from a page that sets no query
- **Source:** `packages/webapp/src/navbar/SearchInput.tsx`
- **Measured:** `packages/webapp/src/navbar/search-input.browser.test.tsx::"RV127: a search typed on the Tags page searches the whole library, whatever list was open before"`
- **Status:** open
- **Fix:** search the whole library from a page that sets no query.

## RV128 — Face and object boxes lose `top` and `height` when the big preview loads first (2026-10-12, open)

`single/MediaAnnotations.tsx` reads `naturalWidth` of the small preview before
it is decoded. Observed on the deployed gallery in 2 of 3 loads.

- **Severity:** medium
- **Scope:** webapp annotations
- **Affected:** every single view whose large preview arrives first
- **Source:** `packages/webapp/src/single/MediaAnnotations.tsx`
- **Measured:** `packages/webapp/src/single/media-annotations.browser.test.tsx::"RV128: boxes are placed from the loaded preview size when the large preview arrives first"`
- **Status:** open
- **Fix:** depend on the small image's `load` event.

## RV129 — The service worker precaches the server-rendered `index.html` (2026-10-12, open)

The `vite-plugin-pwa` setup in `packages/webapp/vite.config.ts` keeps the
default workbox precache, which includes `index.html`, so the per-request
`window.__homeGallery` state (disabled flags, user-filtered entries) goes stale
on a home navigation. The precache is observed on the deployed gallery; the
staleness follows from the mechanism and was not observed.

- **Severity:** medium
- **Scope:** webapp service worker
- **Affected:** every gallery with per-user state in the index page
- **Source:** `packages/webapp/vite.config.ts` (the `workbox` options)
- **Measured:** `tests/e2e/specs/service-worker.spec.js::"RV129: a second navigation to the index page is not served by the service worker"` (Playwright `test.fixme`; seen failing once against a local gallery with the service worker registered by hand)
- **Status:** open
- **Fix:** exclude `index.html` from the precache, or serve it network-first.

## RV130 — Authenticated media is marked `Cache-Control: public` (2026-10-12, open)

`handleFiles` and the sources route send `public`, which lets a shared cache
(front proxy or CDN) store a response to a request that carried
`Authorization` and serve it to unauthenticated clients. Observed: `/files`
answers `public, max-age=172800, immutable`.

- **Severity:** low
- **Scope:** Go server, `/files`, `/api/sources`
- **Affected:** every gallery with users behind a shared cache
- **Source:** `go/cmd/reveries/main.go` `handleFiles`, `go/cmd/reveries/sources.go`
- **Measured:** `go/cmd/reveries/auth_test.go::TestAuthenticatedMediaIsNotPubliclyCacheable`
- **Status:** open
- **Fix:** `private` whenever auth is configured.

## RV131 — The unauthenticated `/ready` probe reveals absolute paths and parse errors (2026-10-12, open)

`handleReady` writes the reload error text. After the database is corrupted,
`/ready` answers 503 with `{"error":"read database /tmp/…/database.db:
unexpected EOF",…}` to anyone.

- **Severity:** low
- **Scope:** Go server, `/ready`
- **Affected:** every gallery reachable by an unauthenticated client
- **Source:** `go/cmd/reveries/main.go` `handleReady`
- **Measured:** `go/cmd/reveries/http_routes_test.go::TestReadyDoesNotRevealPaths`
- **Status:** open
- **Fix:** log the error and answer only `{"status":"reload failed"}`.

## RV132 — A password containing `:` can never log in (2026-10-12, open)

`Credentials` splits the decoded userinfo with `strings.Split(…, ":")` and
keeps only `fields[1]`; RFC 7617 allows a colon in the password. Password
`{PLAIN}pa:ss` with credentials `alice:pa:ss` answers 401.

- **Severity:** low
- **Scope:** Go server, Basic authentication
- **Affected:** every password with a colon
- **Source:** `go/internal/server/auth.go` `Credentials`
- **Measured:** `go/cmd/reveries/auth_test.go::TestAPasswordMayContainAColon`
- **Status:** open
- **Fix:** `strings.Cut(decoded, ":")`.

## RV133 — An unauthenticated client can forge log lines (2026-10-12, open)

The middleware logs the decoded user name with `'%s'`, and `handleDatabase`
logs `q` the same way. One refused request writes a forged line `invalid
credentials … Block client with ip 1.2.3.4 …` followed by a second line.

- **Severity:** low
- **Scope:** server logging
- **Affected:** every log reader
- **Source:** `go/internal/server/auth.go` `Middleware`, `go/cmd/reveries/main.go` `handleDatabase`
- **Measured:** `go/internal/server/auth_test.go::TestAUserNameCannotForgeALogLine`
- **Status:** open
- **Fix:** log with `%q`.

## RV134 — A wrong method on the collection routes answers 404 instead of 405 (2026-10-12, open)

`registerCollections` registers method-scoped patterns, so another method
falls through to the `/api/` catch-all and gets "Unknown API route"; every
other route answers a JSON 405.

- **Severity:** low
- **Scope:** Go server, `/api/collections*`
- **Affected:** every client that probes the collection routes with another method
- **Source:** `go/cmd/reveries/collections.go` `registerCollections`
- **Measured:** `go/cmd/reveries/collections_test.go::TestCollectionRoutesAnswer405ForAnotherMethod`
- **Status:** open
- **Fix:** register the paths through `methods()`, or add method-less
  patterns that answer 405.

## RV135 — The path-cleaning redirect drops the prefix (2026-10-12, open)

ServeMux builds its 307 `Location` from the path after `mountPrefix` stripped
the prefix. With `prefix: /reveries`, `/reveries/files//x.jpg` answers
`Location: /files/x.jpg`; behind the external stripping proxy this is
root-absolute, against the RV74 ruling.

- **Severity:** low
- **Scope:** Go server under a prefix
- **Affected:** every unclean path behind a prefix
- **Source:** `go/cmd/reveries/main.go` `routes`, `go/cmd/reveries/middleware.go` `rejectUnsafePath`
- **Measured:** `go/cmd/reveries/http_routes_test.go::TestACleaningRedirectKeepsThePrefix`
- **Status:** open
- **Fix:** answer 404 for a path that is not clean in `rejectUnsafePath`, or
  emit a relative Location.

## RV136 — `Range: bytes=-0` gets a malformed 206 (2026-10-12, open)

`isByteRangeSpec` passes the range through, and net/http answers `206
Content-Range: bytes 3230-3229/3230`; Express's range-parser answers 416.

- **Severity:** low
- **Scope:** Go server, file ranges
- **Affected:** every client that sends a zero suffix range
- **Source:** `go/internal/server/serve_file.go` `isByteRangeSpec`
- **Measured:** `go/cmd/reveries/http_routes_test.go::TestAZeroSuffixRangeIsUnsatisfiable`
- **Status:** open
- **Fix:** treat a zero suffix length as unsatisfiable and answer 416 with
  `bytes */size`.

## RV137 — Idle keep-alive connections never time out (2026-10-12, open)

`serveWithContext` sets only `ReadHeaderTimeout`; with `IdleTimeout` and
`ReadTimeout` both zero, net/http never closes an idle keep-alive connection.
An unauthenticated client can hit `/health` and hold many sockets open, and a
logged-in client can stall a POST body forever. Shown from the code and
net/http's documented behaviour, not run.

- **Severity:** low
- **Scope:** Go server, connection lifecycle
- **Affected:** every gallery reachable by a client that holds connections
- **Source:** `go/cmd/reveries/main.go` `serveWithContext`
- **Measured:** no test — resource; the `http.Server` is built inline in `serveWithContext`, so a test needs that construction extracted first
- **Status:** open
- **Fix:** `IdleTimeout` (for example 120 s) and a body `ReadTimeout`; SSE is
  unaffected.

## RV138 — Every failed or interrupted import leaves a `.journal` behind (2026-10-12, open)

`Import` writes the journal before extraction and removes only its own on
success, so each failed attempt keeps one; watch mode leaves one per retry.
Observed: 5 journals after 6 s of failed watch retries, 3 after 3 failed CLI
runs.

- **Severity:** low
- **Scope:** import pipeline
- **Affected:** every failed import
- **Source:** `go/internal/pipeline/import.go` `Import`
- **Measured:** `go/internal/pipeline/rv_bugs_test.go::TestFailedImportsLeaveNoJournalsAfterASuccessfulImport`
- **Status:** open
- **Fix:** remove the journal of a failed attempt, or reuse one journal name.

## RV139 — `Watch` quits on a failed startup import but retries later failures (2026-10-12, open)

`Watch` returns the startup import's error although it retries later failures
and its doc comment says it retries. Observed: rc=1 after the first failure.

- **Severity:** low
- **Scope:** import pipeline, watch mode
- **Affected:** every watch whose first import fails
- **Source:** `go/internal/pipeline/import.go` `Watch`
- **Measured:** `go/internal/pipeline/rv_bugs_test.go::TestWatchRetriesAFailedStartupImport`
- **Status:** open
- **Fix:** treat the startup import like every later one.

## RV140 — A filename that is not valid UTF-8 is re-added and removed on every update (2026-10-12, open)

The index stores the name as U+FFFD, so the next update reads `bad\xff.jpg`
from disk and `bad�.jpg` from the index and reports
`adds="bad\xff.jpg" removes="bad�.jpg"` every time.

- **Severity:** low
- **Scope:** file index
- **Affected:** every file whose name is not valid UTF-8
- **Source:** `go/internal/index/index.go` (the JSON encode of `Filename`)
- **Measured:** `go/internal/index/rv_bugs_test.go::TestInvalidUTF8FilenameIsStableAcrossUpdates`
- **Status:** open
- **Fix:** compare names in the stored form, or refuse the file once with a
  warning.

## RV141 — `maxFilesize` is applied to directories (2026-10-12, open)

The size check in the walk runs on directory entries too, so a 4 KiB
directory under a `1K` limit is skipped with its whole subtree: `a 1-byte
file was dropped under a 1K limit: 0 entries`. The test needs a filesystem
whose directory entries are larger than the limit, such as ext4.

- **Severity:** low
- **Scope:** file index
- **Affected:** every `maxFilesize` below the directory entry size
- **Source:** `go/internal/index/index.go` (the `maximum` check in the walk)
- **Measured:** `go/internal/index/rv_bugs_test.go::TestMaxFileSizeDoesNotPruneDirectories`
- **Status:** open
- **Fix:** check the size of files only.

## RV142 — Reading events needs write access to the directory (2026-10-12, open)

The read lock creates `events.db.lock`, so a read from a read-only directory
fails with `open event lock: … permission denied`.

- **Severity:** low
- **Scope:** events store
- **Affected:** every read-only mount of a gallery
- **Source:** `go/internal/events/lock.go`
- **Measured:** `go/internal/events/rv_bugs_test.go::TestReadSucceedsFromAReadOnlyDirectory`
- **Status:** open
- **Fix:** lock the events file itself for reading, or read without a lock
  when the directory is not writable.

## RV143 — A fetch with no remote events leaves a lock file each time (2026-10-12, open)

`mergeEventsAtomic` writes the empty database through a temporary whose lock
file is never removed, so each fetch leaves `.fetch-events-empty-*.lock` next
to `events.db`: `[.fetch-events-empty-4023055106.lock events.db]`.

- **Severity:** low
- **Scope:** fetch
- **Affected:** every fetch from a remote without events
- **Source:** `go/internal/fetch/fetch.go` `mergeEventsAtomic`, `go/internal/events/lock.go`
- **Measured:** `go/internal/fetch/rv_bugs_test.go::TestEmptyEventsMergeLeavesOnlyTheEventsFile`
- **Status:** open
- **Fix:** remove the temporary's lock with the temporary.

## RV144 — A symlink's birthtime is its target's (2026-10-12, open)

`birthtime_linux_amd64.go` calls statx with flags 0, which follows links, so
the link's birthtime predates its own ctime.

- **Severity:** low
- **Scope:** file index
- **Affected:** every symlink entry
- **Source:** `go/internal/index/birthtime_linux_amd64.go`
- **Measured:** `go/internal/index/rv_bugs_test.go::TestSymlinkBirthtimeIsTheLinksOwn`
- **Status:** open
- **Fix:** `AT_SYMLINK_NOFOLLOW`.

## RV145 — `storage purge` never removes temp files left by a crash (2026-10-12, open)

`PurgeOrphanFiles` only considers names that match the storage filename
pattern, so `.gallery-write-*` and `/tmp/.gallery-media-*` survive every
purge.

- **Severity:** low
- **Scope:** storage purge
- **Affected:** every storage directory after a crash mid-write
- **Source:** `go/internal/storage/purge_orphan_files.go`
- **Measured:** `go/internal/storage/rv_bugs_test.go::TestPurgeRemovesLeftoverWriteTemporaries`
- **Status:** open
- **Fix:** remove the write temporaries during purge.

## RV146 — YAML merge keys are rejected as an unknown property (2026-10-12, open)

`ParseConfig` does not expand `<<: *x`, so schema validation rejects `<<` as
an additional property: `additional properties '<<' not allowed`. It fails
loudly; that js-yaml expands merge keys for the TypeScript CLI is an
inference, not a run.

- **Severity:** low
- **Scope:** configuration parsing
- **Affected:** every configuration that uses YAML anchors with merge keys
- **Source:** `go/internal/cli/read_config.go` `decodeYAMLNode`
- **Measured:** `go/internal/cli/rv_bugs_test.go::TestParseConfigExpandsYAMLMergeKeys`
- **Status:** open
- **Fix:** expand `<<` in `decodeYAMLNode`.

## RV147 — The reserved-suffix check is bypassed by camelCase spelling (2026-10-12, open)

`go/internal/plugins/service.go` compares the literal `entrySuffix` against
the reserved suffixes and between services, while the database reads
`storage.GetMetaKeyName(sha + "-" + suffix)`, which camelCases.
`geoReverse.json`, `similarityEmbeddings.json` and `rawPreviewExif.json`
register and land on the reserved keys `geoReverse`, `similarityEmbeddings`
and `rawPreviewExif`; `semanticEmbeddings.json` would land on the embeddings
service's key.

- **Severity:** low
- **Scope:** plugin service registration
- **Affected:** every service descriptor with a camelCase suffix
- **Source:** `go/internal/plugins/service.go` (the reserved and owned suffix checks)
- **Measured:** `go/internal/plugins/service_test.go::TestServiceRegistryRefusesACamelCaseSpellingOfAReservedSuffix`
- **Status:** open
- **Fix:** compare the derived meta keys.

## RV148 — Multi-picture JPEGs are rejected with 400 (2026-10-12, open)

`read_image` requires `image.format == "JPEG"`; Pillow reports `MPO` for
camera, Ultra HDR and gain-map JPEGs, which get `400 invalid_image`. The
gallery cannot hit this, because its previews come from ffmpeg, vips or
convert.

- **Severity:** low
- **Scope:** inference services, every image route
- **Affected:** direct clients that send camera JPEGs
- **Source:** `inference-api/routes.py` `read_image`
- **Measured:** `inference-api/tests/test_api.py::test_multi_picture_jpeg_is_accepted`
- **Status:** open
- **Fix:** accept `{"JPEG", "MPO"}`.

## RV149 — Error contract gaps in the inference API (2026-10-12, open)

`main.py` has no `StarletteHTTPException` handler, so 404 and 405 answer
`{'detail': …}` with no `error.code`. `read_image` compares the media type
literally, so `Image/JPEG` and `image/jpeg ; foo=bar` get 415 although media
types are case-insensitive.

- **Severity:** low
- **Scope:** inference services, error bodies
- **Affected:** every client that reads `error.code`
- **Source:** `inference-api/main.py` `create_app`, `inference-api/routes.py` `read_image`
- **Measured:** `inference-api/tests/test_api.py::test_routing_errors_use_the_error_contract`, `inference-api/tests/test_api.py::test_media_type_spellings_are_accepted`
- **Status:** open
- **Fix:** a handler that maps those errors to `{"error":{code,message}}`;
  parse the media type with `.strip().lower()`.

## RV150 — `apiServer.timeout: 0` makes every semantic search fail at once (2026-10-12, open)

`SemanticQuery.post` and `textEmbed.forward` pass the configured timeout
straight to `context.WithTimeout`, while the plugin client (`serviceDefaults`)
treats ≤ 0 as 30 s. `NewSemanticQuery(url, 0).post("dog")` fails with
`context deadline exceeded`, and `TextEmbedHandler(url, 0, …)` answers 502
`ml_api_unavailable`.

- **Severity:** low
- **Scope:** Go server, semantic search and `/api/text-embed`
- **Affected:** every configuration with `extractor.apiServer.timeout: 0`
- **Source:** `go/internal/server/semantic.go` `post`, `go/internal/server/text_embed.go` `forward`
- **Measured:** `go/internal/server/semantic_test.go::TestAZeroAPIServerTimeoutIsTheDefaultNotNoTime`
- **Status:** open
- **Fix:** apply the plugin client's default in both places.

## RV151 — Inference identity comes from environment variables, not the loaded weights (2026-10-12, open)

`siglip.py`, `objects.py` and `faces.py` build the reported model and version
from `SIGLIP_REVISION` and the other settings. A changed environment variable
mislabels every embedding while the weights stay the same. Shown from the
code.

- **Severity:** low
- **Scope:** inference services, model identity
- **Affected:** every deployment whose revision variable and weights disagree
- **Source:** `inference-api/siglip.py`, `inference-api/objects.py`, `inference-api/faces.py` (the version strings)
- **Measured:** no test — design
- **Status:** open
- **Fix:** read the commit from `.cache/huggingface/download/*.metadata`.

## RV153 — `/similar/<id>` throws a raw TypeError for an id after the last entry (2026-10-12, open)

`utils/findAllEntriesByIdPrefix.ts` reads `entries[entries.length]` when the
prefix sorts after every id.

- **Severity:** low
- **Scope:** webapp similar route
- **Affected:** every id prefix that sorts after the last entry
- **Source:** `packages/webapp/src/utils/findAllEntriesByIdPrefix.ts`
- **Measured:** `packages/webapp/src/utils/findAllEntriesByIdPrefix.browser.test.tsx::"RV153: returns [] for an absent prefix sorting after every id: …"` (four prefixes and the one-entry case)
- **Status:** open
- **Fix:** bound the index.

## RV154 — Shutdown waits exactly Docker's 10 s grace period (2026-10-12, open)

`shutdownTimeout` is 10 s, the same as Docker's default stop grace, and
neither the compose file nor a unit sets `stop_grace_period` or
`TimeoutStopSec`. With a slow download in flight the stop returns `context
deadline exceeded` after 10.0 s and exits 1, at the moment the container is
killed.

- **Severity:** low
- **Scope:** server shutdown
- **Affected:** every container stop with a download in flight
- **Source:** `go/cmd/reveries/main.go` `shutdownTimeout`, `serveWithContext`
- **Measured:** `go/cmd/reveries/server_sources_test.go::TestServeStopsWithinTheContainerGraceWhenADownloadIsInFlight`
- **Status:** open
- **Fix:** a shutdown timeout shorter than the grace period, or a configured
  grace.

## RV155 — Tree settings the route refuses load fine, then every tree request is a 500 (2026-10-12, open)

`handleTree` refuses `monthGroupSize` outside 1–12 or fractional and
`ignoreRecentYears` outside 0–9999 with a 500 on every request, while the
schema declares them as bare numbers and `readGalleryConfig` accepts them.

- **Severity:** low
- **Scope:** server configuration, `/api/database/tree`
- **Affected:** every configuration with such a value
- **Source:** `go/cmd/reveries/tree.go` `handleTree`, `go/cmd/reveries/config.go` `readGalleryConfig`
- **Measured:** `go/cmd/reveries/config_test.go::TestReadGalleryConfigRejectsTreeValuesTheTreeRouteRefuses`
- **Status:** open
- **Fix:** validate the values in the config read.

## RV156 — `!=` on a missing numeric field: Go matches nothing, the browser matches (2026-10-12, open)

`CompareNumericField` returns false when the field is absent, before the
operator is looked at. `iso != 200` answers JS 5, Go 0; `latitude != 40.25`
JS 5, Go 1.

- **Severity:** low
- **Scope:** query matching, numeric fields
- **Affected:** every `!=` on `iso`, `width`, `height`, `latitude`, `longitude`, `duration`
- **Source:** `go/internal/query/cmp_table.go` (the `CompareNumericField` case)
- **Measured:** `go/internal/query/cmp_table_test.go::TestCompareEntryNotEqualMatchesAMissingNumber`
- **Status:** open
- **Fix:** `!=` matches an entry without the field.

## RV157 — Subcommand `--help` lists no options (2026-10-12, open)

`writeCLIHelp` prints only the usage line for a command although 158 option
descriptions exist; `reveries storage` and `reveries run` without a subcommand
say `command "storage" is not available`. RV48's wording assumes users see
those descriptions.

- **Severity:** low
- **Scope:** CLI help
- **Affected:** every `reveries <command> --help`
- **Source:** `go/cmd/reveries/cli.go` `writeCLIHelp`
- **Measured:** `go/cmd/reveries/cli_test.go::TestSubcommandHelpListsItsOptions`
- **Status:** open
- **Fix:** print the command's options with their descriptions.

## RV158 — QUERIES.md documents inclusive date ranges and ratio shortcuts that do not hold (2026-10-12, open)

`date in [2024:2025]` drops all of 2025, because the upper bound is a string
compare against `2025`, against "`key in [low:high]` includes both limits".
The ratio shortcuts (`landscape` and the rest) work only with `=` and `:`;
`!=` and `<` answer 400. Browser and Go agree on both.

- **Severity:** low
- **Scope:** query documentation
- **Affected:** every reader of QUERIES.md
- **Source:** `QUERIES.md` (the range and ratio sections)
- **Measured:** no test — docs
- **Status:** open
- **Fix:** document the string compare and the ratio operators, or change the
  behaviour on both sides.

## RV159 — Three schema keys and one flag are read by nothing (2026-10-12, open)

`database.maxMemory`, `server.openBrowser` and `extractor.stream.printEntry`
are decoded (`go/cmd/reveries/config.go`, `cli_extract.go`) and mapped
(`go/internal/cli/arg_mappings.go`, `defaults.go`), and `--print-entry` is
accepted, but no code reads the values.

- **Severity:** low
- **Scope:** configuration schema, CLI options
- **Affected:** every user who sets one of them
- **Source:** `schema/cli.schema.json`, `schema/server.schema.json`, `schema/extractor.schema.json`, `go/internal/cli/commands.go`
- **Measured:** no test — config
- **Status:** open
- **Fix:** implement them or remove them from the schema and the CLI.

## RV161 — The health checks are coupled to one port (2026-10-12, open)

`Dockerfile` hard-codes `http://127.0.0.1:49179/ready` in `HEALTHCHECK` while
the server's default port is 3000 (`go/internal/cli/defaults.go`), and
`inference-api/Dockerfile` reads `PORT` for the health check only: its `CMD`
passes `--port 49180` to uvicorn directly, so a changed `PORT` makes the check
probe the wrong port.

- **Severity:** low
- **Scope:** container health checks
- **Affected:** every image run on another port
- **Source:** `Dockerfile` (`HEALTHCHECK`), `inference-api/Dockerfile` (`PORT`, `HEALTHCHECK`, `CMD`)
- **Measured:** no test — ops
- **Status:** open
- **Fix:** derive both checks from the port the process is given.

## RV162 — VirtualScroll renders no new rows when the window grows (2026-10-12, open)

The visible range memo in `list/VirtualScroll.tsx` depends on `items` and
`scrollTop` but not on the height, so a taller window renders no new rows
until the user scrolls.

- **Severity:** low
- **Scope:** webapp list
- **Affected:** every window resize
- **Source:** `packages/webapp/src/list/VirtualScroll.tsx`
- **Measured:** `packages/webapp/src/list/virtual-scroll.browser.test.tsx::"RV162: renders more rows after the window gets taller"`
- **Status:** open
- **Fix:** recompute the visible rows on resize.

## RV163 — An SSE remove that arrives before `events.json` loads leaves the tag in place (2026-10-12, open)

`applyEvents` applies events in the order they arrive and skips only ids it
has applied, so a stream `removeTag` applied before the stored events are
loaded is undone when the load applies the earlier `addTag`.

- **Severity:** low
- **Scope:** webapp event replay
- **Affected:** every tag removed while another browser loads
- **Source:** `packages/events/src/apply-events.ts` `applyEvents`, `packages/webapp/src/store/event-store.ts`
- **Measured:** `packages/webapp/src/store/event-store.browser.test.tsx::"RV163: a remove pushed by the server before events.json loads still removes the tag"`
- **Status:** open
- **Fix:** order the replay by event date, or buffer stream events until the
  load finishes.

## RV164 — Shift-click is a no-op when the anchor is gone after a new search (2026-10-12, open)

`store/edit-mode-store.ts` `toggleRange` finds no anchor in the new result
list and selects nothing.

- **Severity:** low
- **Scope:** webapp edit mode
- **Affected:** every range selection after a search
- **Source:** `packages/webapp/src/store/edit-mode-store.ts`
- **Measured:** `packages/webapp/src/store/edit-mode-store.browser.test.tsx::"RV164: a shift-click range works when the anchor is no longer in the result list"`
- **Status:** open
- **Fix:** select the clicked entry when the anchor is absent.

## RV165 — The edit mode is persisted, so the app reopens in edit mode (2026-10-12, open)

`store/edit-mode-store.ts` persists `viewMode`, so the next visit starts in
edit mode.

- **Severity:** low
- **Scope:** webapp edit mode
- **Affected:** every visit after an edit session
- **Source:** `packages/webapp/src/store/edit-mode-store.ts`
- **Measured:** `packages/webapp/src/store/edit-mode-store.browser.test.tsx::"RV165: the view mode is not persisted, so the app reopens in browse mode"`
- **Status:** open
- **Fix:** leave `viewMode` out of the persisted state.

## RV166 — `/map?lat=abc&lng=16.6` blanks the app (2026-10-12, open)

`map/FitBounds.ts` converts `lat` and `lng` with a unary plus and hands the
result to `L.latLng`, which throws `Invalid LatLng object: (NaN, 16.6)`;
nothing catches it, so the app blanks. With `lat` alone the view falls back
to the entry bounds, so both parameters have to be present.

- **Severity:** low
- **Scope:** webapp map
- **Affected:** every map URL with a malformed `lat` or `lng`
- **Source:** `packages/webapp/src/map/FitBounds.ts`
- **Measured:** `packages/webapp/src/map/map.browser.test.tsx::"RV166: /map?lat=abc&lng=16.6 does not blank the app"`
- **Status:** open
- **Fix:** validate the parameters and fall back to the default view.

## RV167 — Image and build provenance gaps (2026-10-12, open)

`scripts/image.mk` labels the image with `git rev-parse HEAD` whatever the
tree holds, so a dirty tree is labelled as the commit. The base images are
pinned by tag (`node:22.23.2-bookworm-slim`, `golang:1.27.2-bookworm`,
`debian:bookworm-slim`, `python:3.13.5-slim-bookworm`), not by digest, and the
apt packages are unpinned. `.github/workflows/build-docker-images.yml` and
`build-inference-image.yml` push `:latest` on every master push. `.npmrc`
spells `workpace-concurrency`, which pnpm ignores.

- **Severity:** low
- **Scope:** images, CI, pnpm settings
- **Affected:** every image build and the pnpm workspace
- **Source:** `scripts/image.mk` (`SOURCE_COMMIT`), `Dockerfile`, `inference-api/Dockerfile`, `.github/workflows/build-docker-images.yml`, `.github/workflows/build-inference-image.yml`, `.npmrc`
- **Measured:** no test — ops
- **Status:** open
- **Fix:** label a dirty tree as dirty, pin the bases by digest and the apt
  packages by version, push `:latest` from tags only, spell the pnpm key.

## RV168 — The details view hides the geo section for an entry at latitude 0 (2026-10-12, open)

`single/Details.tsx` tests `entry.latitude || entry.longitute`. The misspelled
key is always undefined, so an entry at latitude 0 with a longitude has no geo
section or map link.

- **Severity:** low
- **Scope:** webapp single view
- **Affected:** every entry on the equator
- **Source:** `packages/webapp/src/single/Details.tsx` `hasGeo`
- **Measured:** `packages/webapp/src/single/details.browser.test.tsx::"RV168: an entry on the equator keeps its map link"`
- **Status:** open
- **Fix:** spell `longitude`.

## RV169 — Prefix suggestions can exceed the latency bound (2026-10-13, open)

The 100,000-entry route fixture measures 56.799 ms p95 for
`/api/suggest.json?text=tag0` against the 50 ms bound. Generation metadata
is precomputed once. The request still filters, sorts, and counts entries.

- **Severity:** medium
- **Scope:** server search latency
- **Affected:** prefix suggestions over large result lists
- **Source:** `go/cmd/reveries/suggest.go`
- **Measured:** `go/cmd/reveries/search_latency_test.go::TestSearchLatency/suggest-text`, `make -C go test-latency`, 2026-10-13
- **Status:** open; the owner accepts recording this gap and continuing the redesign.
- **Fix:** evaluate the page cache in spec 3/5; do not add more mechanism in spec 4/2.
