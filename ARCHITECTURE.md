# Reveries architecture

Reveries stores a gallery as files. One native Go executable owns the CLI,
pipeline, server, and in-process MCP endpoint. A React application provides the
browser interface. Python provides local model inference through HTTP.

The [screens](SCREENS.md), [flows](FLOWS.md), [visual design](DESIGN.md), and
[query language](QUERIES.md) complement this reference.

## Runtime ownership

| Component | Responsibility | Source |
| --- | --- | --- |
| Go executable | Configuration, CLI dispatch, indexing, extraction, database creation, imports, source watching, exports, server, and MCP | [CLI dispatch](go/cmd/reveries/cli.go), [server](go/cmd/reveries/serve.go) |
| Go internal packages | File formats, native media pipeline, queries, events, exports, extensions, and HTTP contracts | [packages](go/internal) |
| React application | Routes, loaded pages, viewer, search and tag panels, and maps | [routes](packages/webapp/src/AppRoutes.tsx), [application context](packages/webapp/src/AppContext.tsx) |
| Python inference | SigLIP image and text vectors, object detection, and face descriptors | [application](inference-api/main.py), [service definitions](inference-api/services.py) |

Node and pnpm build and test the React application.
They are not product runtime processes. The [runtime image](Dockerfile) contains
the Go executable, built browser files, native media tools, schemas, examples,
and license notices.

The Python codebase builds one app (`main:app`) that mounts sub-apps by name.
The `embeddings` sub-app, at `/embeddings`, loads SigLIP. The `vision`
sub-app, at `/vision`, loads the object and face adapters. The
[Compose file](docker-compose.yml) starts one `inference` service on port 49180.
The root serves `/health` and `/ready`. Each sub-app
also serves its own `/health`, `/ready`, and plugin routes below its prefix.
Adapters load at application start. One lock per adapter protects model state
while worker threads keep the event loop free, so `/health` stays responsive.
A route outside a sub-app's capabilities returns 503 `capability_not_served`.

The [face adapter](inference-api/faces.py) runs YuNet twice on a picture, with
the long side at 1600 (scaled up when smaller) and at 600 (never scaled up). It
keeps faces that score 0.75 or more and joins the two runs by non-maximum
suppression at overlap 0.3. The faces capability asks for the 1280 px preview.
On 500 event pictures of the public WIDER FACE validation set this finds 68.4%
of the faces, against 55.2% for the 800 px detector `detector/2`, at the same
precision of 95.6%. On 359 pictures of animals, statues and other scenes from
Open Images both raise 84 false alarms.

## Serving generations

Go prepares each catalogue generation with event projections, validated vector
metadata, thin items, and suggestion names. Reloads build the complete snapshot
before publishing it under the existing RW lock. Each request keeps one
snapshot through query execution and response projection.

The shared Go executor applies the query and user filter per request. Search
returns a page, suggestions aggregate the matching entries, and the entry route
returns metadata for one visible ID. HTML injects the first thin page and its
query. React handles rendering, page requests, selection, and gestures.

Each generation keeps one answer map
([answers.go](go/cmd/reveries/answers.go)) for `GET /api/search.json` and
`GET /api/suggest.json`, browse included. A repeated identical request is a
lookup instead of a filter, sort, count and page. The key is the access state
the request was admitted under, the username, the method, the path and the raw
query. The access state carries every filter, the follows and the user list,
and a follow toggle or an admin edit replaces it, so those edits miss the map
without a new generation. Only 200 answers are kept, as JSON bodies. The map
dies with its generation, so a reload or an accepted event needs no
invalidation, and it is cleared when its bodies reach 16 MiB. A first or newly
typed request computes in full. There is no query-result cache or SQLite
store beside it. The semantic service client caches text embeddings. RV169 in
[BUGS.md](BUGS.md) records the cold-request latency at 100,000 entries.

Two page requests can see two generations, so offset pages can shift until SSE
refreshes the browser's window.

## Native data pipeline

The pipeline is index → extract → database → server.

1. `index` walks source directories and creates or updates source indices.
2. `extract` reads indices and writes previews and metadata under each source file's ID.
3. `database create` groups media with sidecars and writes the catalogue.
4. `serve` reads the catalogue, projects events, and serves the browser.

[`reveries run import`](go/cmd/reveries/cli_import.go), server startup, and
source watches use the same [import pipeline](go/internal/pipeline/import.go).
It takes new files in growing batches and publishes the catalogue after each
batch. The server reloads each catalogue it sees. The `server.importSources`
and `server.watchSources` settings default to true. The source watcher polls
a stable source fingerprint, waits for a quiet period, keeps changes that
occur during an import, and retries a failed import. A move in the gallery and a
plugin service that answers late ask for an import without the quiet period.

When no new files are left, an import adds the artifacts that known photos lack, 100
photos at a time, from stored previews. A library imported before a capability existed
gets its field this way. A failure is logged and does not fail the import.

The same batches repeat old face results once `inferenceVision` reports version
1.3 or later: a `runtimeVersion` that starts with `detector/2:`, and an empty
result whose version does not start with `detector/`. A result without a
`runtimeVersion`, as HomeGallery writes it, stays.

The extractor uses ExifTool, FFmpeg, FFprobe, ImageMagick, and native Go
image operations. It can also call registered HTTP services. The
[pipeline](go/internal/extractor/pipeline.go) publishes cache updates only for
successful entries and returns a nonzero command result when a stage fails.

Source media remain separate from derived storage. A preview is not an
original-file backup. `files[]` records each source reference. Sidecars group
related source files. Tags group entries independently of sidecar grouping.
`export meta` writes XMP sidecars: tags in `dc:subject`, comments in
`dc:description`. Browsing requires a server.

A source directory can be a symlink. The index and the source watcher walk the
resolved target, and the index keeps the configured directory as `base` and in
the checksum paths, so entry names do not change.

The writers of the index and its journals, the database, a new event log,
storage artifacts and XMP sidecars use
[`atomicfile.Create`](go/internal/atomicfile/atomicfile.go). It opens a
temporary in the directory of the target with mode 0666, so the umask decides
the mode, and the caller renames the temporary over the target. A rewrite keeps
the mode of an existing target, with the world-write bit cleared. `users.yml` stays mode 0600.

## Persisted contracts

Reveries keeps the HomeGallery formats that existing libraries and browsers
read.

| Data | Representation | Native owner |
| --- | --- | --- |
| Source index | Gzipped JSON with a `home-gallery/fileindex` type, timestamps, base path, and ordered entries | [index package](go/internal/index) |
| Gallery database | Gzipped JSON object with `type`, `created`, and `data[]` | [database builder](go/internal/database/build.go) |
| Event log | NDJSON with a `home-gallery/events@1.0` header and one event per later line | [event file](go/internal/events/file.go), [event JSON](go/internal/events/json.go) |
| Storage artifact | SHA-1 path split into two directory pairs, followed by the remaining ID and suffix | [storage path](go/internal/storage/storage_path.go) |
| Extraction failures | `extraction-failures.ndjson` under storage | [extractor pipeline](go/internal/extractor/pipeline.go) |

Database entries contain identity, type, date, dimensions, previews, source
files, and mapped metadata. Optional fields stay absent when no source value
exists. The native mapper preserves the legacy `similarityHash`, maps SigLIP
data to `semanticEmbedding`, and keeps legacy face descriptors. A missing face
model means `face-api` to the query executor. The mapper reads old
`*-similarity-embeddings.json` files for that hash. See the
[database mapper](go/internal/database/build.go) and the
[face omission test](go/internal/database/faces_test.go).

Each database file record stores its indexed `mtimeMs`, including epoch
zero, and `ctimeMs` when the index supplies it. Both use fractional Unix
milliseconds. Sidecars and duplicates keep their own times. The primary file
is `files[0]`. Modification time tracks content changes. Status change time
also tracks metadata changes such as chmod. Legacy file records with absent
timestamps remain readable, and a rebuild fills the fields from the index.

A semantic vector uses this shape:

```json
{
  "schema": 1,
  "model": "siglip",
  "version": "google/siglip-base-patch16-256@<revision>",
  "dimensions": 768,
  "encoding": "float32",
  "data": []
}
```

Inference adapters derive their reported identities from configured revisions.
Deployments must keep those revisions aligned with the loaded weights. The
native SigLIP adapter includes the configured checkpoint revision in `version`.
Embedding comparisons require equal model, version, optional revision, and
dimensions. Two absent revision fields match. For semantic queries, a stored
embedding with a different identity fails the query with an error naming the entry and
both identities; an entry without an embedding does not match. Similar-image
queries fall back to paired legacy hashes when embeddings are absent or incompatible. A failed
embedding service fails the query, never returning the unranked library, and
the legacy `similarityHash` is never compared with a SigLIP vector. See the
[SigLIP identity](inference-api/siglip.py),
[vector compatibility](go/internal/query/vectors.go), and
[media queries](go/internal/server/media_query.go).

Reveries uses SHA-1 where the persisted HomeGallery contract requires it. It
does not use that hash as a security primitive. The
[compatibility hash](go/internal/common/hash.go) also preserves Node string
byte behavior. The database builder preserves stable entry ordering, field
omission, and hashes. CLI contract fixtures pin output, exit codes, filenames,
and side effects in [commands.json](tests/fixtures/contracts/commands.json).
Every row asserts the exact exit status of the built executable; help output
or a signal exit does not satisfy a command contract. The
[fixtures](tests/fixtures/contracts/fixtures.json) pin bytes, database IDs,
filenames and provenance without running Node. JavaScript exception strings,
malformed-input coercion, help wrapping and V8 internals outside persisted order
are oracle quirks, not format contracts.

Configuration, event append, database replacement, extraction and plugin output
fail closed. A failed operation keeps the last complete readable data or returns
a visible error, and a health response is not proof that batch work completed.

## HTTP server

Paths in this table are relative to `server.prefix`. The native server mounts
health checks, static assets, public policies and sign-in routes outside the authentication
gate and every other route behind it. A gallery without users has no gate.

| Request | Behavior | Source |
| --- | --- | --- |
| `GET /` and browser routes | Injects browser configuration, `searchQuery`, a thin `searchPage` and, for a signed-in user, `user`, then serves React | [webapp handler](go/cmd/reveries/webapp.go), [routes](go/cmd/reveries/routes.go) |
| `GET /play?q=` | Serves React like any browser route; the slideshow reads `GET /api/search.json` pages of `q` | [routes](go/cmd/reveries/routes.go), [slideshow](packages/webapp/src/slideshow/Slideshow.tsx) |
| `GET /api/database.json` | Applies user filters and `q`, then applies `offset` and `limit`. The minimum limit is ten or the filtered result count, whichever is smaller | [database handler](go/cmd/reveries/database.go) |
| `GET /api/search.json` | Runs search-mode queries and returns thin items with `play` seconds, total, offset, limit, and date-order month offsets, a `title` for the list and `nameable` when it holds a face search. An `around` that names a missing or hidden entry selects the page at `offset`. `slideshow=1` adds `slideshow: true` and each item's `transition`. A query for one story adds [`story`](#stories-are-cut-from-dates-trips-and-folders-when-they-are-asked-for) | [search handler](go/cmd/reveries/search.go) |
| `GET /api/suggest.json` | Returns visible tag, directory, year, place, video, and recent-tag suggestions; browse People cards include unnamed face groups and face crops | [suggestions](go/cmd/reveries/suggest.go) |
| `GET /api/suggest.json?browse=stories`, `browse=after` | [Story rows](#stories-are-cut-from-dates-trips-and-folders-when-they-are-asked-for), and the related stories at the end of one; `section` pages the pictures of a row | [Stories browse](go/cmd/reveries/browse_stories.go) |
| `GET /api/suggest.json?browse=users` | Users rows with their tag cards; 400 without a signed-in user | [Users browse](go/cmd/reveries/browse_users.go) |
| `GET /api/entry/{id}` | Returns one visible entry without vector payloads, with ready tag queries, and its `dayQuery` when it has a date. `{id}` is the ID or its first 4 characters or more, when they fit one entry; a photo in Trash needs the full ID | [entry handler](go/cmd/reveries/entry.go) |
| `GET /files/<artifact>` | Serves a regular file below storage with path checks and range support | [file handler](go/cmd/reveries/files.go), [secure file helper](go/internal/server/serve_file.go) |
| `GET /api/sources/<index>/<file>` | Serves an allowed original of a downloadable source | [source handler](go/cmd/reveries/sources.go) |
| `POST /api/zip` | Streams the visible query results or selected photos as a password-protected zip of downloadable originals | [zip handler](go/cmd/reveries/zip.go) |
| `GET /api/move`, `POST /api/move` | List the folders of the writable sources, or move the photos `id` into `folder`; 403 unless the user is an admin and a source is writable, 409 with the reason when the move is refused | [move handler](go/cmd/reveries/move.go) |
| `GET /api/plugins.json` | Reports compiled extensions and HTTP service status | [plugin handler](go/cmd/reveries/plugins_http.go) |
| `GET /api/events.json` | Returns the events whose targets the user sees | [event handler](go/cmd/reveries/events.go) |
| `POST /api/events` | Validates and accepts one idempotent `application/json` event; 403 for a share user, another user's personal tag, another user's comment removal, or a target the user cannot see | [event handler](go/cmd/reveries/events.go), [acceptance](go/internal/events/accept.go) |
| `GET /api/events/stream` | Sends event and database reload messages through SSE | [event stream](go/cmd/reveries/events.go) |
| `POST /mcp` | Serves the stateless in-process MCP endpoint | [MCP handler](go/cmd/reveries/mcp.go) |
| `GET /about` | Public version, commit and build date | [About][about] |
| `GET /privacy`, `GET /terms` | Public gallery policies | [server pages](go/internal/server/pages) |
| `GET /auth/sign-in`, `POST /auth/sign-in` | Show the sign-in page or start a password session, outside the gate | [session routes](go/cmd/reveries/session.go) |
| `GET /auth/share/<token>` | Signs in as the token's read-only user and opens its album, outside the gate | [session routes](go/cmd/reveries/session.go) |
| `GET /auth/google`, `GET /auth/facebook`, `GET /auth/oidc` and each `/callback` | Start and finish a provider sign-in, outside the gate; 404 for a provider that is not configured | [provider flow](go/cmd/reveries/oauth.go) |
| `POST /auth/passkey`, `POST /auth/new-passkey` and each `/finish`, `GET /auth/passkey.js` | Sign in with a passkey or make one, outside the gate | [passkeys](go/cmd/reveries/passkey.go) |
| `GET /auth/`, `POST /auth/account`, `POST /auth/password` | The signed-in user's account page and its two saves | [account routes](go/cmd/reveries/account.go) |
| `POST /auth/logout` | Ends the session and clears the cookie; a share session may call it | [session routes](go/cmd/reveries/session.go) |
| `POST /auth/follow` | Adds or removes one user from the requester's `follows` | [account routes](go/cmd/reveries/account.go) |
| `GET /s/<name>`, `GET /s/<name>/photo`, `GET /s/<name>/video` | One shared photo, its largest preview and its video, outside the gate; 404 for a name that is unknown, stopped or expired | [photo links](go/cmd/reveries/photo_links.go) |
| `POST /api/links`, `DELETE /api/links/{name}` | Create or stop the signed-in user's photo link; 409 for a photo that already has one. A chosen name ends in eight random characters | [photo links](go/cmd/reveries/photo_links.go) |
| `GET /share/<id>` | Redirects to `/view/<id>` | [routes](go/cmd/reveries/routes.go) |
| `GET /admin/links`, `GET /admin/links/{name}`, `POST /admin/links/{name}/stop` | List, show or stop every photo link | [admin routes](go/cmd/reveries/admin.go) |
| `GET /join/<name>` | Redirects to the sign-in page of an invite, outside the gate | [invites](go/cmd/reveries/invites.go) |
| `GET /admin/invites`, `GET /admin/invites/{token}`, `GET /admin/create-invite`, `POST /admin/invites`, `POST /admin/invites/{token}/revoke` | List, show, create or revoke account grants | [admin routes](go/cmd/reveries/admin.go) |
| `GET /admin/`, `GET /admin/users/{name}`, `GET /admin/create-user`, `GET /admin/access`, `POST /admin/users` and `POST /admin/users/{name}/delete`, `share`, `cancel-share`, `sign-in-link`, `unlink/{provider}` | The user list, a user, the create form, the access table and the user edits; 403 unless the user is an admin | [admin routes](go/cmd/reveries/admin.go) |
| `/health`, `/ready` | Reports process health and loaded-state readiness | [health handlers](go/cmd/reveries/serve.go) |

[about]: go/cmd/reveries/about.go

A search page holds 200 items unless `limit` names 1 to 1,000. A thin item
carries the ID, type, date, dimensions and previews sorted by size, and when
known a placeholder colour, the tags, the coordinates and a video's `seconds`,
which is 0 for a duration that cannot be read. A zero coordinate is left out.

Suggestions count the visible matching entries. `text` narrows tags, folders and
places by the start of the name in any case, a folder also by its last segment
and a personal, person or trip tag also by its name.
Each list holds 12 rows unless `limit` names 1 to 1,000. Years come newest first.
Recent tags are the last ten distinct added tags with a target the user sees. A
name the query language cannot express fails the suggestions, while the entry
route reports it for that tag alone in `tagQueries`. A user filter cannot hold
`similar:` or `face:`, because it would then depend on the visibility of a seed.

Search sorts the visible filtered result before paging. The photo order keys
are `date` (stored photo date), `filename` (case-insensitive primary basename),
`mtime` and `ctime` (indexed primary file times in milliseconds). Each accepts
`asc` and `desc`. The default direction is ascending for filename and
descending for the other three. Missing values sort last. Ties use the
lowercased basename, source index, primary filename and entry ID in ascending
order so paging, viewer navigation and slideshows see the same order within
a generation. Photo dates use supported EXIF timestamps with indexed mtime
as the fallback.

Search JSON and HTML bootstrap pages describe explicit ordering with
`orderBy.start`, the zero-based UTF-16 offset of the clause in the query.
For a photo order key, the object also contains `key` and the resolved
`direction`. Implicit order and single-photo share bootstrap pages omit
the object. The Sort by control updates the URL on Photos and Search results
for regular gallery sessions.

The routes work at `/` and behind a proxy that strips `/reveries/`, and
generated browser URLs stay relative. An unknown API route returns an API
error, not the index HTML. A path that is not clean, such as `//` or `..`
segments, answers 404 and is never redirected.

The server closes a connection that is idle for 120 s or whose request takes
longer than 60 s to arrive. A stop waits 5 s for open responses, then closes
them and exits 0. A zero suffix range (`bytes=-0`) answers 416 with
`Content-Range: bytes */<size>`.

The server supports TLS files, route prefixes, compression, source downloads,
static browser assets, and safe byte ranges. It sends no CORS headers. It
watches the database and event files. A successful replacement creates one
new generation with event projections and derived metadata. SSE tells open
browsers to refresh their loaded pages. A failed replacement keeps the last
valid generation and makes `/ready` answer 503 `{"status":"reload failed"}`
and log the error. See [reload logic](go/cmd/reveries/reload.go) and
[generation state](go/cmd/reveries/state.go).

## Authentication and access scope

A gallery without users has no gate and allows every request. The development
example is therefore an open instance. With users, from `server.auth.users` or
the users file, the gate covers the browser, APIs, files, source downloads,
text embedding, MCP, and the account and admin pages. Static assets, health and
readiness checks, the policies and the sign-in routes stay open. Password and
provider sign-in start sessions. API clients can also send Basic credentials. See [the gate](go/internal/server/auth.go),
[user filters](go/internal/server/user_filter.go), and
[the users file](go/cmd/reveries/users.go).

### Sign-in is the gate for requests with any Host

The server answers requests with any Host header. The sign-in gate applies
independently of the Host, in this order:

```text
┌────────────────┐
│ session cookie ├── live session, listed user ─────► the user
└───────┬────────┘
        │ none
        ▼
┌────────────────┐
│ Basic header   ├── matches a listed user ─────────► the user
└───────┬────────┘
        │ none or wrong
        ▼
┌────────────────┐
│ address rules  ├── address allowed ───────────────► anonymous
└───────┬────────┘
        │ address denied
        ▼
Sign-in page for browsers, Basic challenge for API clients
```

An album link signs its opener in as one read-only user filtered to an album.
It reuses the user's filter and session to keep one visibility mechanism.
`GET /auth/share/<token>` starts a session for the user that holds the token
without a password or provider sign-in. It returns 303 to
`photos?q=<URL-encoded filter>` under the public base. An unknown token returns
404 with "This share link is not valid" and sets no session cookie.
The token has no expiry. Opening a valid link starts a fresh session.
A share user's event writes return 403 with "A share link cannot change tags".
Account routes also return 403. Its browser page state omits `user` and sets
`shareSession`, which hides Account and Use as my picture and disables editing.

- A session names its user only while that user is still listed. A Basic
  header names a user only when the password matches, so a wrong name from an
  allowed address stays anonymous when the gallery has a public view. A
  malformed Authorization header is 500 unless a session names the user.
- `server.auth.rules` are the address rules. The first matching rule decides,
  and an address that no rule names is allowed. The default is `allow 127/8`
  then `deny all`. `deny: all` challenges every client.
- A request from an allowed address without credentials is anonymous only when
  the gallery has a public view: `server.auth.public.filter`, or an inline user
  `anonymous` with a filter. Without one it is challenged like any other
  client.
- On a private gallery the anonymous home page answers 200 with the app name,
  the password form, links to configured providers, and links to the policies.
  An unauthorized browser navigation shows sign-in without a Basic challenge.
  API clients can send Basic credentials directly. `GET /auth/sign-in`
  accepts a local return path. A valid invite shows only the configured providers.

### Trusted proxies decide whose X-Forwarded-For is read

`server.auth.trustedProxies` lists IPv4 networks or `localhost`, and refuses
`all` at load. Without the key, or from a peer outside the list, the peer
address is the client and the header is ignored. From a listed peer the client
is the rightmost `X-Forwarded-For` address that is not listed, or the leftmost
when all are listed. An entry that is not an IPv4 address is not listed. A
proxy on the gallery's own host peers from loopback, which the default rules
allow: without `trustedProxies` or `deny: all`, every visitor passes as
anonymous when the gallery has a public view.

### Anonymous sees nothing unless a public filter says otherwise

Anonymous is a request with no verified user. Its filter is
`server.auth.public.filter`. With users and no public filter, the server gives
anonymous the filter `id:0 and not id:0`, false for every entry. A public
filter without users filters every request as anonymous.

### The user's filter is the permission on every route

A user's access is the `filter` on the user record. The server ANDs it onto every query
of that user, so one line names what the user sees: `tag:family` for a tag, `path =
"2024/holiday"` for one folder, `path = holiday or path ~ holiday/` for a folder and its
subfolders, `index = family` for a source, and `and`, `not` and parentheses combine
them. `~` means contains, so `path ~ holiday/` also matches `archive/holiday/day1`. A
user without a filter sees everything; only an admin sees hidden photos. The invite
grant supplies the initial filter for each account it creates.

A photo with the tag `hidden`, in any spelling of upper and lower case, is for admins only. The server ANDs
`not tag = hidden` onto the filter of every other user, of album links and of the public view
([user_filter.go](go/internal/server/user_filter.go)). A gallery without users and without a public filter hides nothing. A public
photo link shows no hidden photo either: hiding the photo closes the link, and a new link is refused.

| Route | A hidden entry |
| --- | --- |
| `/api/search.json`, `/api/database.json`, `/api/suggest.json` | Absent from items, totals and counts |
| `/api/entry/{id}`, MCP `get_entry` | 404, MCP error |
| `/files/<name>` | 404; the entry id comes from the storage name, and a name of another shape names no entry |
| `/api/sources/<index>/<file>` | 404 |
| `/api/zip` | Left out of the archive |
| `GET /api/events.json`, `GET /api/events/stream` | An event with any hidden target is left out |
| `POST /api/events`, MCP `tag` | 403 for a share user, another user's `@` tag or another user's comment removal; otherwise 403 unless every target is visible; an id that names no entry is hidden too |
| `POST /auth/account` with `picture` | 400 |

A photo whose files all lie in the gallery's own Trash is a hidden entry for
every user. An admin gets it from `/api/search.json` for the query
`path:"Trash"`, which answers `inTrash: true`, and from `/api/entry/{id}` and `/files/<name>`
([trash.go](go/cmd/reveries/trash.go), [Move](#move-renames-originals-inside-one-source)).

An id that names no entry is hidden from every user. With users configured,
storage downloads use `Cache-Control: private, no-cache` and an ETag from file
size and nanosecond modification time. Without users, they use `public, no-cache`.
Original downloads at `/api/sources/<index>/<file>` use `private, max-age=7200`
with users, plus `X-Content-Type-Options: nosniff` and `Content-Disposition: attachment`.
Vite's hashed files under `/assets/` use `public, max-age=31536000, immutable`.

### Album downloads stream originals under the user's filter

`POST /api/zip` takes a `password` with a query `q` or selected photos `id`,
and applies the requester's filter. The password stays out of addresses and logs.
Without one of at least 7 characters the answer is 400, so no archive leaves the
gallery unlocked. The gallery stores no password.
Any signed-in user can use it, including a share user.
The complete result supplies members in query order. Each member is a file
from a downloadable source, named `<index>/<filename>`, with its original bytes
and modification time. Characters that Windows refuses in a name become `_`,
and a folder or file name loses its trailing dots and spaces.
Sources without downloads contribute no members. There is no preview fallback.

The [zip handler](go/cmd/reveries/zip.go) opens and closes every member through
`server.OpenRegularFileInRoot` before sending success headers or zip bytes.
No members returns 404 with "No downloadable photos". A missing original is left
out and named in `Missing photos.txt` inside the archive; when every original is
missing the answer is 500.

The response uses `Content-Type: application/zip`,
a file name from the list title (`photos.zip` for a selection), a
`Content-Length` below 4 GiB and
`Cache-Control: <cacheScope>, no-store` for the requester.
The archive streams directly to the response without a copy on disk.
Members use `zip.Store` without compression because JPEG, HEIC and MP4 do not shrink.
The [cipher](go/cmd/reveries/zip_cipher.go) is the classic ZIP encryption, which
more built-in unzip tools open than AES. It stops a person who finds the file, not
an expert. Microsoft names 7-Zip for encrypted archives on Windows 11 24H2. File names stay readable in the archive.
A read error during streaming logs through `gallery.errorf` and aborts the
connection, so the browser reports a failed download.

On a photo list or search with results and a downloadable source, Actions offers
Download as ZIP, and the selection bar offers Download. Both open the
[Download panel](packages/webapp/src/panels/ZipPanel.tsx), which makes a new
password at each opening, shows it and posts the form. The password is three
syllables, one of `-+!?` and two digits, such as `tokavi-47`, without l, y, z, 0
or 1, which people mix up. Home, category pages, the map,
and the viewer do not offer this action.

### Move renames originals inside one source

A source takes moves when the server's user may write to it; there is no switch.
Only an admin who did not come by an album link gets the folder list and the
move. [A move](go/cmd/reveries/move.go) is a rename inside one source through
`os.Root` that keeps the file name. It takes the files the
[sidecar rules](go/internal/common/sidecars.go) group with the photo on disk,
such as the RAW, the XMP and the video of a live photo, and every copy of the
photo. The whole selection is checked first. The move is refused, and changes
nothing, when a file is gone, a source is not writable, the selection spans two
sources, or a file would share its name in the target with a file of another
folder. A rename that fails midway is undone. A move into Trash of photos that
all lie there already is refused too.

After a move the server asks the import to start at once; until it ends the
gallery shows the old folder. IDs, tags, comments and previews are keyed by
content, so they stay. With `server.importSources` off, the move shows after the
next import. A large move comes back in import batches of up to 200 photos. A
folder name that the source `excludes` hides the photos moved into it. Same
moment in the selection bar extends the selection over gaps of at most four
hours.

Trash is the folder `Trash` at the top of a source, which the gallery makes with
the marker file `.reveries-trash`. A `Trash` without the marker is somebody's own
folder: the gallery neither moves into it nor deletes from it. When the disk is
away the marker cannot be seen, and Trash stays hidden. The query `path:"Trash"`
lists the gallery's Trash, unless no source has a marked one and one shows
somebody's own folder of that name; the browser takes `inTrash` from the answer
and never reads the query. A photo with another copy
outside Trash stays in the gallery without the trashed one. A moved photo keeps
its folder below its last day, 180 days ahead, as in
`Trash/until 2027-06-22/Prague/a.jpg`. At start and once a day the server deletes
each such folder whose day is over. Anything else in Trash stays hidden and is
never deleted. The previews of a deleted photo stay until
`reveries storage purge`.

### Users live in one file the server owns

`server.auth.usersFile` names the YAML users file. It excludes
`server.auth.users`, and setting both is a startup error. Each user has
`username`, `password`, `filter`, `admin`, `name`, `picture`, `google`,
`oidc`, `passkeys`, `facebook`, `share` and `follows`. Each name in `follows`
matches the username pattern. A user with `share` is a share user:
it needs a filter, is never an admin, and is read-only. A username matches
`^[A-Za-z0-9._-]{1,64}$` and is not `anonymous`. Usernames are unique ignoring
case in inline configuration and the users file. Startup and saves reject
collisions such as `alice` and `Alice`, because tag queries compare names
ignoring case. Stored usernames keep their spelling. A password is
`{SHA256-salted}`, `{SHA}`, `{PLAIN}` or plain text; the server writes
`{SHA256-salted}`. A user
with no password, no provider id and no share token cannot sign in, and the admin
page says so. Inline `server.auth.users` stay for a static setup: their admin
and account pages are read-only.

At startup the file has to exist, list at least one user and one admin, and
name each provider id once. A save by the admin page or the account page runs
in this order:

1. Apply the edit to a copy of the users and invites and validate both.
2. Build a new gate and query executor from the list. Each filter has to
   parse, and a dry run against no entries refuses an expression nothing
   serves. A failure is 400 on the page, names the user, and writes nothing.
3. Write the whole file to a temporary name in its directory, then rename it
   over the file. One mutex serializes saves.
4. Swap the new gate and executor under the state lock a database reload
   takes. Every request reads the current pair, so a removed user is 401 on
   the next request and a changed filter applies to the next query.

A save that removes a user, or changes or clears a set password, provider id
or share token, ends that user's sessions. Setting a first password or binding a first
provider id does not. An open event stream ends at its next message or
keep-alive when a save replaced the gate or its session ended, and the browser
reconnects.

The server is the only writer while it runs. A hand edit happens at rest, and
a comment does not survive a save. The configuration file is not the store,
because it holds comments, environment references and command-line overlays.
A database is not the store, because there are five to fifty users.

Users appears after Albums for signed-in users. Its rows list non-share users
in username order, with their display name or username and personal tag cards.
The row count is the number of visible photos with that user's tags.
The optional `browseRow.cover` uses a visible 128 px preview. Card titles omit
`@<username>/` only in that user's row. Users exposes the tags before following
so the viewer can choose whose tags to show elsewhere.

```text
Users row ──► POST /auth/follow ──► users file: follows
                                         │
                                         ▼
                          tag visibility ──► refreshed browser pages
```

`POST /auth/follow` takes form fields `user` and `show`. A nonempty `show`
adds the username; an empty value removes it. The route returns 204 on success
and 400 for an unknown user, a share target or oneself. The account gate
refuses anonymous and share callers with 403. Inline users cannot save follows.
The initial page state includes the signed-in user's `follows` list.
The browser refreshes loaded pages after a change; another tab sees the change
on its next request. See [Users browse](go/cmd/reveries/browse_users.go) and
[follow writes](go/cmd/reveries/account.go).

The admin page lists one stacked form per user with the filter, admin flag, new
password, provider state, and the count of photos the user sees.
A table below it counts, per source, directory and tag, the photos each user
and `anonymous` sees; each group stops at 200 rows. The page is server HTML
with forms and no script.

For a filtered user without admin access, Create share link posts to
`/admin/users/{name}/share` and saves a `rand.Text()` token in `share`.
The page then shows `<publicUrl>/auth/share/<token>` and Remove share link.
Remove share link posts to `/admin/users/{name}/cancel-share` and clears the token.
The routes require `server.auth.usersFile`. Inline users cannot be edited.
Validation rejects an admin or unfiltered share user with 400 before writing the file.
An empty `share` is omitted from YAML. The album query stays live, so photos
added to its folder or tag join the link. Revocation cannot remove downloaded files.

The account page at `/auth/` shows the username,
name, picture and provider state. It saves the name and picture, and changes the
password. The current password is needed when one is set. A user who signed in
through a provider and has no password sets a first one without it. After a
password change a session user keeps a fresh session. The picture is the id of
a gallery entry that the user's filter shows, rendered as its 128 px preview.
Sign out appears only for a session, because the browser holds Basic
credentials.

### Sessions live in memory

A session is a random value of at least 256 bits mapped to a username and an
expiry, held in memory for 30 days. A restart ends these sessions.
A provider sign-in redirects to the provider for authentication. The cookie
`reveries_session` is `HttpOnly` and `SameSite=Lax`, with `Path` the path of
`server.publicUrl`, or the browser base path without one. Cookies use `Secure`
by default. An explicit HTTP `server.publicUrl` permits sending the session
over cleartext HTTP. The server
draws every session value fresh and never adopts a value that arrives in a
cookie. `POST /auth/logout` deletes the session, clears the cookie and
redirects to the base path.

### Google and any OIDC issuer share one sign-in path

Sign-in is the OAuth 2.0 authorization-code flow through `golang.org/x/oauth2`.
[go-oidc](https://github.com/coreos/go-oidc) reads an issuer's addresses and checks its
signed ID token. A provider is on when `server.auth.google`, `server.auth.facebook` or
`server.auth.oidc` has both `clientId` and `clientSecret`; `oidc` also needs an https `issuer`. It then needs an
https `server.publicUrl`, because the session cookie is `Secure`; a missing or
non-https value is a startup error. The redirect URI to register is
`<publicUrl>auth/<provider>/callback`. The server reads only the account id.
Instagram is not offered: the Basic Display API ended on 2024-12-04, and its
replacement needs a business or creator account
(https://developers.facebook.com/docs/instagram-platform/changelog).

| Provider | Addresses | Account id | Label |
| --- | --- | --- | --- |
| `google` | discovery at `https://accounts.google.com` | `sub` of the ID token | Google |
| `oidc` | discovery at `server.auth.oidc.issuer` | `sub` of the ID token | the issuer's host |
| `facebook` | fixed in [oauth.go](go/cmd/reveries/oauth.go), because Facebook sends no ID token in this flow | `id` of `/me`, called with `appsecret_proof` | Facebook |

An OIDC account is stored as the issuer address, a space and `sub`, because two issuers
can use an equal `sub`. After a change of `server.auth.oidc.issuer`, its users need a
sign-in link: an invite would make them a second account.
The gallery reads an issuer's addresses at the first sign-in and keeps them, so it
starts while the issuer is down. Until the issuer answers, its button gives 502 and
the other sign-ins work.

The server registers one route pair per provider name in this table. A
provider that is not configured answers 404 on both routes, and the sign-in
page shows no link for it.

1. `GET /auth/<provider>?return=&invite=` checks the invite token, expiry and
   remaining uses. An unusable invite returns 400. It draws a fresh random
   `state` and puts it, the provider, the invite, the return address and an end
   ten minutes ahead into the `reveries_state` cookie, signed with a key made at
   server start. The server keeps nothing, so a flood of starts cannot block
   the family. The handler redirects
   to the authorize URL with `client_id`, `redirect_uri`, `response_type=code` and
   `state`. Every provider gets the state as `nonce`; Google and `oidc` also get `scope=openid`.
2. `GET /auth/<provider>/callback` checks the cookie's signature and end and
   clears the cookie. A missing, changed or expired cookie, a provider
   mismatch, or a query `state` unlike the cookie's is 400.
3. The server exchanges the code for tokens. For an OIDC issuer it checks the ID
   token's signature, issuer, client, expiry and nonce and takes `sub`. For Facebook it calls
   `/me` with the access token and `appsecret_proof`, the hex HMAC-SHA256 of the
   token keyed with the app secret. It discards the tokens. Each call has a 10 s
   timeout. Any failure is 400 with one sentence, no session and no binding.
4. With an invite, the server checks the current grant and provider ID under
   the users mutex. A sign-in link adds the provider ID to its user and creates none.
   Any other valid redemption creates a user with an assigned
   username, the provider ID, and the grant's filter and admin flag. One file
   save publishes the new user and increments `used`. A successful callback
   starts a session and redirects to Account. An unusable grant or linked ID
   returns 400. A failed save returns 500.
5. For ordinary sign-in, the server looks up the user by provider ID. An id with no user
   gets the no-user page, 403, naming the provider and the id. Otherwise the
   server starts a session and redirects to the return path.

The return path has to start with the public base path, hold no `\`, no `//`,
no control character and no `..` segment, and be at most 2048 bytes. Any other
value becomes the base path, so a redirect cannot leave the gallery.

The users file is a YAML sequence when it has neither invites nor photo links.
Otherwise it is a mapping with `users`, `invites` and `links` sequences. Each invite has a unique
`token`, a UTC RFC 3339 `expires`, `maxUses`, `used`, and optional `filter`,
`admin` and `user`. The reader accepts legacy user keys `invite` and `invited`
for decoding only. The file is saved with mode 0600.

A photo link has `name`, `photo` (the entry id), `user` (its creator) and `expires`.
Each request for it checks the expiry and runs the creator's current filter over
that photo. Stopping sets `expires` to now and keeps the record, so only the same
user can use the name again. Deleting the user removes their links. The public page
carries the date and no description, because comments are written into that field.
Creating a link for a video first rewrites its preview without tags, chapters and
data streams, because phones store the place there. Previews made by this version
carry no tags.

Admin issues a link at `<publicUrl>join/<token>`, which redirects to
`<publicUrl>auth/sign-in?invite=<token>`. The token is a name the admin chose, in
lowercase letters, digits and single hyphens, or 26 random characters. A grant with
the admin flag refuses a name. Revocation
removes the invite and leaves created accounts active. Expired and spent
invites stay revocable, even if a query extension needed by their filter is
unavailable. Account saves display
names and pictures independently. Its picker pages through visible photos
with a 128 px preview and checks visibility again on save.

Four facts stay unchecked until the first sign-in with real keys. Facebook may
need a GET for its token endpoint, and may refuse a Bearer header on `/me`. The
Facebook dialog may ask for more than the public profile without a `scope`.
Google's consent screen in Testing may admit only the listed test users. The
session cookie `Path` may not reach the server through a prefix-stripping
proxy. Facebook ids are scoped to the app, so a new app orphans every bound
user.

### A passkey is a key pair, and the server keeps the public half

[go-webauthn](https://github.com/go-webauthn/webauthn) makes the questions to the device and
checks the answers. Passkeys are on with `server.auth.usersFile` and an https
`server.publicUrl` whose host is a domain name or `localhost`, because a browser
binds a passkey to that name. With an IP address or a bare machine name there
are none, and another host name that WebAuthn refuses stops the load. The page's
script shows the passkey form only on that host.

1. `POST /auth/passkey` returns the question for a sign-in, and `POST /auth/new-passkey` the
   question for a new passkey, for the `invite` in the form or else for the session's user.
   Each puts its data into the `reveries_passkey` cookie, signed as the provider state is, for five minutes.
2. The device asks for a fingerprint, face or screen lock and answers. `/finish` checks the
   signature, the challenge from the cookie, the origin, the host and that the device verified the person.
3. A sign-in starts a session for the username the device hands back, if the passkey is one of
   that user's. A new passkey is saved in `passkeys` on the user as `id`, `key` and `synced`. With an
   invite it redeems one use, as a provider does. Any failure is 400 without a session.

The server does not store the device's use counter, because phones copy passkeys and always send zero.

A sign-in link is an invite with `user`. `POST /admin/users/{name}/sign-in-link` makes one with
one use and seven days, and replaces the user's earlier one. It adds a passkey or a provider id
to that user. Deleting the user deletes the link.

### Cross-origin writes are refused

The password sign-in form, the passkey routes and gated routes sit behind Go's
`http.CrossOriginProtection`, which trusts the origin of `server.publicUrl`. Unless its
Origin is trusted, a request other than GET, HEAD or OPTIONS is 403 when its
`Sec-Fetch-Site` is not `same-origin` or `none`, or, without that header, when its
`Origin` is not the request's Host. A client that sends neither header, such as `curl`
or MCP, passes. `POST /api/events` answers 415 to a body that is not `application/json`.
The provider routes are GET and sit outside the gate: the `state` cookie and
`SameSite=Lax` guard them.

Five wrong passwords for one username from one client address, through Basic,
the sign-in form or the account page, cause subsequent attempts to answer 429
until 15 minutes after the last failure. Configured and unknown usernames use
the same limit. One client address may fail 100 times over all usernames in the
same window. An IPv6 client counts by its /64 network. The in-memory table holds
at most 4,096 entries. When it is full, the oldest one makes room.

### Every response carries security headers

Every response sends `X-Content-Type-Options: nosniff`,
`Referrer-Policy: strict-origin-when-cross-origin`,
`Cross-Origin-Opener-Policy: same-origin` and
`Permissions-Policy: camera=(), microphone=(), geolocation=()`. The webapp page
adds `Content-Security-Policy: default-src 'none'; script-src 'self';
style-src 'self' 'unsafe-inline'; img-src 'self' data:
https://*.tile.openstreetmap.org; media-src 'self'; connect-src 'self';
base-uri 'self'; form-action 'self'; frame-ancestors 'none'`. The page state is
a JSON block, so `script-src` needs no nonce. `img-src` names the OpenStreetMap
tile host because the Map page loads Leaflet tiles from it. `Referrer-Policy`
sends the origin on cross-origin requests because OpenStreetMap's tile policy asks for a
referrer.

Captioning stays out of scope while semantic retrieval clears its gate: held-out mean
Recall@5 above three times chance, with chance `min(5, corpus size) / corpus
size` per query, measured with real weights in
[the SigLIP model test](inference-api/tests/models/test_siglip.py).

The browser requests OpenStreetMap tiles for maps. Reverse geocoding reads a
local GeoNames extract, downloaded on the first extraction and never again, and
sends no coordinates over the network. Python inference has no gallery auth layer, so operators must keep
inference services on a private address.

## Events and tags

Tag acceptance uses a file lock, validates the full event, rejects an ID with
different content, and accepts an identical retry without a second append.
The server reprojects entries before it publishes the accepted event through
SSE. Tags remain in `events.db`; source media stay unchanged.

A tag named `@<username>/<name>` belongs to that user. Only that user writes
it, through `POST /api/events` and MCP `tag`. Search items,
`GET /api/entry/{id}`, `GET /api/suggest.json` and the browse rails show it to
the owner and to users whose `follows` lists the owner, except the Users rails
described above. Anonymous viewers see shared tags. Ownership uses the
case-sensitive username pattern `^[A-Za-z0-9._-]{1,64}$` before the first `/`.
Other names are shared tags. A personal `@alice/person/Bob` tag stays an album
tag and never names a People group. `GET /api/database.json`,
`GET /api/events.json`, the event stream and MCP `search` carry every tag.
Following controls display, not query matching or access to tag data. Sidecar
export preserves personal tag prefixes. A deleted user's tags keep their
prefix and remain visible to followers, and the user may stay in a `follows`
list. A tag that already starts with `@<word>/` reads as that user's; the query
`tag ~ "@"` lists such tags.

The Tag panel's Add to my tags prefixes unowned names with `@<username>/`.
The checkbox defaults to off and persists with browser preferences. The panel
shows every tag by the name people read. With the checkbox off, a typed name
that reads exactly like a listed tag adds that tag, and any other text is stored
as typed. Only the owner can add or remove
a personal tag; anyone who sees a photo can change its shared tags.

The write boundary accepts `addTag`, `removeTag`, `comment` and `removeComment`. Historical collection
records remain readable and retain their raw JSON on read and append.
Collection-only events do not stamp a photo with a colliding target ID.
Valid tags in mixed records still apply after unknown object-valued actions.
See [event acceptance](go/internal/events/accept.go),
[event JSON](go/internal/events/json.go), and
[history coverage](go/internal/events/history_test.go).

### Comments

A comment is one `userAction` event with one target and one `comment` action
whose value is 1 to 2,000 characters after trimming. The server sets `date`
when the body has none and `user` from the verified request, and writes the
fields in the order `type`, `id`, `date`, `targetIds`, `actions`, `user`; a
request without a username stores no `user`. The date is UTC with milliseconds.
`user` is the one key outside HomeGallery's event shape: HomeGallery applies only
`addTag` and `removeTag`, so it reads past a comment line. `removeComment` carries the
comment's event id, 403 unless the request's username equals that comment's
`user`, 404 for an id the target does not have; the file keeps both lines. A
comment event with a second action or target is 400. `events.Comments`
projects the live comments per target, oldest first; `events.Taggable` and
`events.Apply` do not carry them. `GET /api/entry/{id}`, and so MCP `get_entry`,
returns them as `comments` with the author's display `name`, and `own` for the
request's username, and omits them for a share user. A request without a username
owns none. Details lists them below the description, newest first, with a field
when editing is on. A new comment reaches open browsers on the event
stream like a tag. `export meta` writes the live comments of every commented
entry to `dc:description` (x-default) as one line each, oldest first, in the
form `<user> <YYYY-MM-DD>: <text>`; an entry with no live comment has no
element. After the server accepts an event, it releases the refresh lock and then
writes the sidecar of each target with the same writer, through
`export.WriteEntry`: tags to `dc:subject` and the other tag fields as `export
meta` does, comments to `dc:description`, every other field kept. Unlike `export
meta`, it writes over a sidecar the index does not list or whose checksum
changed, because the gallery is the only writer of the source files. A failed
write is logged and never fails the event; sources without an index file get
none. One mutex serializes the writes, each reading the latest events. See
[comment projection](go/internal/events/comments.go),
[comment handler](go/cmd/reveries/events.go) and
[sidecar writes](go/cmd/reveries/state.go).

Source directories provide implicit groups through exact, case-sensitive
`path:` queries. They are derived from `files[].filename`, do not appear in
`tags`, and cannot be removed by a tag event. Query order defines the order
within a group. There is no separate collection model; renaming a tag means
retagging its members, and collection REST paths return 404.

### People adds faces to groups

[Face grouping](go/cmd/reveries/face_groups.go) keeps each group as the sum of its
face vectors, the sum of their squared lengths and a count. These give the root
mean square distance from a face to all members, or between the members of two
groups, without reading the members again. Faces are added one at a time,
largest box in image pixels first, then by entry ID and face index:

1. A face joins the nearest group under 0.8 of the model's search distance, or
   starts a group.
2. A group that gained a face absorbs each group under 0.92 of that distance.
   The larger group stays.

The search distance is 0.55 for `face-api` and 1.128 for
`opencv/face_recognition_sface`, so the two limits are 0.44 and 0.506, and 0.902
and 1.038. Only descriptors with the same model, revision and dimensions are
compared. SFace excludes faces centered in a detected animal box unless a person
box also contains the center.

A database reload keeps the group of every face whose photo's descriptors did
not change, sums those groups again and adds the other faces by the same two
rules. The sums are dropped after the last step. A kept face is never compared
again. At a start no face is kept. A
running gallery and a restarted one can therefore group a library differently.

A load adds at most 200 faces, so the gallery opens at once. The
[file watcher](go/cmd/reveries/reload.go) adds the next 200 every 100 ms or
slower until none is left, and then tells open browsers to refresh. Until then
People shows the cards of the largest faces.

A group with three or more photos and a face at least 5% of the image wide is
listed. Its seed is its largest such face and stays the seed while it is in the
group, also when a larger group without a seed absorbs it. The face search of a seed opens its group; the card's count is the number
of members the user sees.

```text
previous groups ──► kept faces ─┐
                                ├──► join ──► merge ──► listed groups
database faces ───► other faces ┘                            │
                                                             ▼
journey events + events file ──► projection 1 ──► group names ──► derived events
                                                                     │
database + journey and derived events + events file ──► projection 2 ──► People cards
```

Grouping time, measured on a 24-thread Ryzen AI 9 HX PRO 370 with synthetic
SFace vectors, 100,000 photos and 60,000 faces in 20,000 groups: the first step
after a start takes 0.2 seconds, the longest 3 seconds and all 300 together 7
minutes, without the projection after each step. One core compares every new
face with every group. A new tag waits for the running step.

Grouping quality, measured with SFace on a public set of 45 people and 239
strangers, 1,411 faces: one pass makes 55 cards, 1.22 per person, 3 with two
people, leaves 4.3% of the faces in no card and puts 0.8% on another person's
card. A merge limit of 0.95 makes 1.11 cards per person and puts 2.1% on
another's card. Two people in one card are worse than one person in two, so the
limit is 0.92. Comparing with one seed face alone makes 81 cards, 47 with two
people. Adding in steps of 200 makes 52 cards, 1.16 per person, 4 with two
people, and puts 2.1% on another's card. No data measures the `face-api`
limits. Children and photos decades apart are the hard case: on FG-NET, 998
faces of 82 people, 19 of 129 cards hold two people.

A listed face group takes its name from the
`person/<name>` tag carried by the most members. Names match without case;
a tie leaves the group unnamed. The spelling carried by the most members
wins, with bytewise order breaking a spelling tie. The other members receive
a derived `addTag` before the events file applies. A stored `removeTag` of
the same spelling wins. Derived tags stay in memory and reach neither the
events file, `GET /api/events.json` nor XMP sidecars.
The Recent tags list also reads only the events file. Personal tags never name a group.
Each derived event has ID `person/<seed id>.<face index>`. Projected entries
include that ID in `appliedEventIds` and recompute their hash.
The [reload paths](go/cmd/reveries/state.go) derive names after projecting the
stored events, then project again with derived events first when needed.
Event reloads reuse automatic groups. Database reloads update them.
A signed-in user can merge two cards across the library. The events file
records their photo IDs and face anchors. A new detection still matches an anchor
by its photo and the place of its box. The merged card keeps those photos
and adds matches from the current groups: a face group follows the one group
with the most matching anchors, and a tie keeps only the stored photos. The
merged card takes the first chosen name, or the second when the first card has
none. A merge needs sight of every member of both cards, and a merge of a merged
card refers to the earlier one. Undo removes the merge from the projection, for
a user who sees every member; its author may undo it after members left the
library. Share and anonymous sessions cannot merge. Event downloads omit merges.

Photos with people opens the section’s `object:person` matches.
An unnamed group has an Unnamed person card with a `face:<seed>.<index>` query.
People cards come in order of importance, after Photos with people: each photo
the viewer sees in the section gives a person one point divided by its detected
faces. Ties go by photo count, then card key.
The card appears only if the viewer can see the seed photo. A named group uses
its `person/<name>` card. The cover uses the largest matching face among visible
members in scope; a named card without a face uses its best member that leads no earlier card.
The optional `browseGroup.face` supplies CSS background size and position for
a square crop, 1.5 times the larger face side, capped at the shorter image side
and clamped inside the image.
The browser uses an existing preview and needs no crop endpoint.

Name this person sends one ordinary `addTag person/<name>` event for the
loaded photos of a face search. Giving two groups the same name combines
their tag cards. Removing a name from one photo uses `removeTag` with that
stored spelling. Derived names respect stored removals across case spellings.
Two people who look alike can share a group; removing the name from the wrong
photos holds. A copied link to an Unnamed person card names a seed face that a
restart or a merge can replace, and the face search then matches by distance
alone.

### Own places are tags derived from coordinates

[Places](go/cmd/reveries/places.go) turns each `places` entry of the
configuration, with `name`, `latitude`, `longitude` and `radius` in metres,
default 500, into one derived `addTag` event, with ID `place/<name>` and no
date, targeting every entry whose coordinates are within the place's radius.
A database reload projects these events over the base entries once, and every
later projection starts from the result, so a tag write does not reapply
them. A stored `removeTag` of the name wins. A missing name or a coordinate out of
range stops the load, and a change applies at the next start. A place named
`Home` is the home of
[Trips](#trips-derive-from-dates-and-coordinates-once-per-database-generation).
The tags reach neither the events file, `GET /api/events.json` nor XMP sidecars; `GET /api/database.json` carries
them.

### Trips derive from dates and coordinates once per database generation

[Journeys](go/internal/journeys/journeys.go) finds trips in the base entries.
Home is the configured place named `Home`, else the 0.05° cell with the most
distinct shooting days among located, dated photos; distance is measured to
the centre of that cell. A photo more
than 30 km from home is away. A photo without coordinates is unknown, and a
photo whose date does not parse takes no part. In date order, then ID order,
a run of away photos ends at a home photo or at a gap over 72 h between two
away photos. A run of at least three away photos is a journey. Its members
are every dated photo from its first to its last away photo, unknown ones
included.

The title is the place and the months. The place is the `city` that at least
half of the located members share, else the `state`, else the `country`, else
nothing. The months read `June 2024`, `June to July 2024` or
`December 2024 to January 2025`, taken from the date as written, which is UTC
for the dates the database build writes. The builder prefers `GPSDateTime`
and interprets EXIF dates without an explicit offset as UTC. For geotagged
photos with neither `GPSDateTime` nor an explicit offset, the stored instant
differs from HomeGallery's by the offset HomeGallery infers from coordinates.
The tag is `journey/trip/<title>`, so Trips lists it as a card
titled by the place and the months. Two trips with one title share one card.
A later import can change a title, for example when another city leads, and a
`removeTag` of the old title then no longer matches. With few located photos the
home can be inferred at the longest trip.

```text
database ──► base entries ──► journeys ──► journey events
                   │                             │
                   └──► face groups ──► person events
                                                 │
journey events + person events + events file ──► projection ──► Trips and People cards
```

The [reload paths](go/cmd/reveries/state.go) apply journey events first, then
person events, then the events file, so a stored `removeTag` of the same
spelling wins. Each journey event has ID `journey/<first member id>` and no
date: projected entries list it in `appliedEventIds` and keep their
`updated`. Event reloads reuse the journey events of their generation;
database reloads and external events-file changes derive them again. Journey
tags stay in memory and reach neither the events file, `GET /api/events.json`
nor XMP sidecars; `GET /api/database.json` carries them like every projected
tag. Projection decodes only the entries an event targets. At
100,000 synthetic entries with 250 trips, derivation takes 53.8 ms,
projecting the journey events 596.5 ms and a full database reload 2.65 s on a
host at load 3 (`TestJourneyReloadLatency`, gated on derivation under 1 s).

### Stories are cut from dates, trips and folders when they are asked for

[Stories](go/internal/stories/stories.go) divides the dated photos a viewer may
see into episodes and names each story; the photos without a date follow. A
search is a second query: it narrows the stories and photos shown, and never
moves a cut or changes a title.

| Rule | Value | Why |
| --- | --- | --- |
| Order | ascending [date](go/internal/query/order_by.go) | rows, viewer and cuts agree on equal dates |
| Episode | a gap over 4 hours starts the next one | the limit of [Same moment](packages/webapp/src/list/moments.ts) |
| Story | the trip tag (`journey/<kind>/<name>`, in any letter case) on more than half of the episode's photos, else the event folder that holds more than half, else the month of its first photo | an episode is never split; exactly half does not count |
| Event folder | its own name has a letter, and the photos the viewer sees in it lie within 31 days | a folder of one event is a story; an archive of years is not |
| Without a date | with the event folder of its first file, else one story per folder, by path, after all others | a date that does not parse, or a year below 1000, counts as none |
| Key | `2025-05`, the trip tag itself, or `folder/<path>` | the title comes from the key alone |
| Pictures | 4 equal time slices per episode; in each a favorite, else the best [cover score](#query-paths), the middle photo among equals; a picture within 2 minutes of the one before is left out | a burst gives one picture |
| Photos without a preview | left out of the pictures, unless the episode has nothing else | a row always opens |
| Rows | oldest story first, photos without a date last | from past to future, as in Years |

[Story lists](go/cmd/reveries/story_lists.go) holds the built stories in memory
per access state, user and search, on the serving generation. Nothing is written
to disk. The first request builds the list, a ninth list clears the others, and
a new generation starts without lists. A list with a search `notice` serves only
the rows of its screen; the next screen asks the inference service again.

[The rows](go/cmd/reveries/browse_stories.go) come from
`GET /api/suggest.json?browse=stories`, with `q` to narrow them, and the pictures
of one row from `&section=<key>`. A picture opens the viewer in
`(story:"2025-05") order by date asc`, or after a search in
`(story:"2025-05") (dog) order by date asc`; the `story:` key is in the
[query reference](QUERIES.md#stories). For such a query `GET /api/search.json`
answers `story`, the query of the whole story and the name of the search, which
the viewer shows as `dog ×`.

Past the last photo of a story the viewer opens `/after?q=<its query>`, the
[end card](go/cmd/reveries/after_story.go): the same rows, from
`browse=after`, one for each related story. A story appears once, under its
first reason.

| Reason | Story |
| --- | --- |
| Next | the next row; the last one has none |
| With a person | the person on most photos of the story: the latest earlier story with them, else the earliest later one |
| In a place | the same for the city on most photos |
| Same week, another year | the latest episode that starts in the same ISO week of another year |
| Looks similar | the best `similar:` match of the story's first picture among the pictures of other stories, at the 0.5 floor of [media queries](go/internal/server/media_query.go) |

On every screen with rows the [arrow keys](packages/webapp/src/keys.ts) walk the
category strip, along a row, between the rows and to the paging buttons, and
Escape goes back, so a TV remote is enough. A trip or person name on a visible
photo can have been derived with the help of a photo the viewer does not see;
Stories shows the name as Trips and People do.

At 100,000 photos on four cores of a desktop the rows and one row take 1 ms, the
rows of a tag search 2 ms, a story in the viewer 105 ms and the end card 81 ms,
after a first build of about 1 s. The
[latency cases](go/cmd/reveries/search_latency_linux_test.go) bound each Stories
route at 200 ms (`make -C go test-latency`), and the
[memory test](go/cmd/reveries/story_lists_test.go) bounds a kept list at 24 bytes
per photo (`go test ./cmd/reveries -run TestStoryListMemory` in `go/`).

### The slideshow plays any list the stream can show

`/play?q=<query>` shows the preview of each item of a query on black, for the
item's `play` seconds. The Play icon in the bar opens it from Home, Photos
and search results. The slideshow reuses the stream's page
window. It asks for the next page when three items remain after the current
one, and starts again at offset 0 after the last item. Each slide fetches `GET /api/entry/{id}` for the
caption, the entry `description`, and one line of date, place and position. A
video shows its poster. The bar stays at the top, with Pause or Play,
Previous, Next and Open, which leaves for the viewer in the same query. Space
pauses or plays unless a button or link has focus, when the slideshow leaves Space
to that control. The arrow keys show the next or previous item. Escape leaves
the slideshow. See
[the slideshow](packages/webapp/src/slideshow/Slideshow.tsx).

The server fills `play` on every item of `GET /api/search.json`, against the
item before it in the whole result, so a page boundary changes nothing. Items
of a shared page carry `play` 0. The seconds are

```text
play = 4 + 4 × favorite + 2 × faces − 3 × duplicate
```

| Signal | Value 1 when | Reason |
| --- | --- | --- |
| `favorite` | the entry has the tag `favorite`, in any case | The one explicit statement of worth; a tag, so the Tag panel and MCP `tag` already set it |
| `faces` | the entry has a detected face | People hold the eye longer than scenery |
| `duplicate` | the cosine similarity of the SigLIP embedding to the previous item is at least 0.9, and both embeddings have equal model, version, revision and dimensions | Bursts and retakes take one second each |

A slideshow request, `slideshow=1`, also carries each item's `transition`: the
predecessor's full id `from`, the effect `id`, `ms`, `seed`, `amount` and
`direction` that bring the item on screen. A plan depends only
on the item and its predecessor in the whole visible, ordered result, so a page
computes only its own plans and a page boundary changes nothing; the first
item's plan starts from the last. See
[slideshow](go/internal/slideshow/schedule.go) and
[the effects](go/internal/slideshow/effects.go).

| Effect | Look | Milliseconds, and on a strong change | Normal weight | Strong weight |
| --- | --- | --- | --- | --- |
| `fade` | DOM crossfade | 300, 300 | 90 | 60 |
| `wipe` | soft diagonal reveal | 450, 550 | 4 | 12 |
| `zoom` | zoom dissolve, at most 8% of scale | 500, 600 | 2 | 8 |
| `aperture` | reveal from the centre or the edges | 500, 600 | 2 | 12 |
| `dip` | dissolve through a dim midpoint | 450, 550 | 2 | 8 |

Content changes the choice only for consecutive photos in date order, not across
the loop edge. Two dated photos are related when they share a UTC day and are at
most 2 hours apart, share a trip tag and are at most 36 hours apart, or lie on
neighbouring UTC days, at most 18 hours apart, at one place: within 2 km by GPS,
else with the same city and country. A related pair with a compatible SigLIP
similarity of 0.9 or more fades in 160 ms. Another related pair is a strong
change when it crosses a UTC day, moves 10 km or has a similarity of 0.55 or
less. The seed is a 32-bit hash of the policy `slideshow/2` and both photo IDs,
with no clock or random state, so equal facts give equal plans.

The browser runs the named effect and chooses nothing. An unknown or invalid
plan, or one whose `from` is not the photo on screen, crossfades in 200 ms. No
effect exceeds 600 ms. The `play` time starts when the photo is first shown.
While it shows, the photo scales slowly to 97.5% toward the side the plan's
direction names. Pause, a resize and a hidden page settle the effect, and a
hidden page also stops the clock. Only the next preview is loaded ahead.

The seconds range from 1 to 10, so nothing clamps them. The first item and an
entry without a compatible embedding are never duplicates. `seconds` stays the
length of a video. See [the play time](go/cmd/reveries/search.go).

A search item carries `burst` when the list runs by date, both it and the previous
item are photos taken at most two minutes apart, and the `duplicate` rule holds.
The photo list folds such a run into one tile led by the item with the longest play
time. Totals, paging, the viewer and selection count every photo.

## In-process MCP

The Go server exposes four MCP tools through the same authenticated and
prefixed route tree as the REST API.

| Tool | Result |
| --- | --- |
| `search` | Runs the gallery query language and removes vector payloads |
| `get_entry` | Returns one full-ID entry without vector payloads |
| `tag` | Adds or removes one tag through the durable event API |
| `plugins` | Reports compiled and HTTP service status |

The MCP handler calls the internal REST routes. It therefore keeps auth,
prefix, user-filter, validation, and persistence behavior in one path. It is
stateless and returns JSON responses. It exposes tools only, and no source
configuration, original-file deletion, arbitrary event actions or filesystem
paths. See [MCP registration](go/cmd/reveries/mcp.go).

## Query paths

All gallery searches run in Go. Search and suggestion routes match bare text
against the entry's names, tags, folders, places, dates and recognised text, and against the picture
by similarity, and order it by relevance: text matches first, then pictures. Other
queries default to ascending date order. Without the inference service, bare text
matches by text alone and the answer carries a `notice`; it is not cached. The database
API keeps bare text as flattened metadata search and preserves catalogue order
unless a query or plugin sets an order. MCP search uses that database contract.
An explicit `semantic:` term works on both paths. MCP forwards the query
unchanged, so use `semantic:"<text>"` for semantic search through MCP.

Compiled similar-image and face plugins resolve their seeds inside the same
user-filtered generation. Hidden and missing seeds both yield no matches.
An unsupported comparison returns HTTP 400 with
`Unknown cmp mapping. key=<key>, op=<op>`. The database route wraps this in
`Failed to filter database with query`. A query whose parse passes 50,000
Earley states also returns HTTP 400 (`query too complex`).

The [query reference](QUERIES.md) defines syntax, ordering, vector identity,
model thresholds, and errors. See [search transforms](go/internal/server/search_query.go),
[query composition](go/internal/server/query_executor.go), and
[ordering](go/internal/query/order_by.go).

`GET /api/suggest.json?browse=home|<category>` pages the category strip, the
year sections (`offset`, `limit`, `around`) and the group rails (`section`).
Every row carries a distinct entry count and a complete ready `query`, scope,
section and group included, which the browser submits unchanged. `stories` and
`after` have rows of single pictures, see
[Stories](#stories-are-cut-from-dates-trips-and-folders-when-they-are-asked-for). An ordinary
group's covers are up to four visible still-image samples from its eight best
members: highest score, then newest, then full ID. A card takes first the
members no earlier card shows, and a near-identical shot of one it already has
only when no other member is left. A People card keeps one face cover. Requests
without `browse` keep the suggestion response. The browser asks for 48 rows or
groups a page, runs at most four browse requests at once, keeps eight year
sections loading and holds at most 600 photos of a list. See
[browse requests](go/cmd/reveries/browse.go) and
[group cards](go/cmd/reveries/browse_groups.go).

The score is one linear layer on the stored SigLIP embedding, computed when a
generation is built. A photo without an embedding of the default model and
revision scores 0, the average. The
[weights](go/cmd/reveries/cover_weights.f32) are a ridge regression on 3,470
rated photos of the public AVA set. Measured on 25 test albums with injected
junk, junk led 4 of them, and 15 with the newest photo first.

`GET /api/suggest.json?browse=similar:<id>` returns the lanes of a photo, at most 24:
its own moment, then one per moment of the photos ranked by the compatible-embedding
similarity. A moment is the smallest album or folder of at least two visible photos,
else the calendar day. `&section=<photo id>` returns one lane of at most 24 photos that
starts at that photo. `browse=years&day=YYYY-MM-DD` puts the On this day row before the
years; the browser sends its own date.

## Extension model

Go extensions are compiled packages. They register extractor, database, or
query behavior in a deterministic registration order. The process does not load
runtime `.so` files or backend JavaScript modules. See the
[compiled registry](go/internal/plugins/compiled.go).

Plugin and inference clients resolve the configured host and require every address
to be loopback, RFC 1918 IPv4, or IPv6 unique-local. They dial a validated IP
directly and apply the same rule to redirects. Link-local destinations are
excluded because they can expose host infrastructure services. Reveries fetches `GET /plugin.json`
and each declared extraction schema in parallel across up to eight services.
Discovery has a five-second limit per service, shortened by a lower configured
timeout. Plugins register and run in configuration order. Reveries rebuilds a malformed
descriptor cache from the configured URLs.

A service with no descriptor, fetched or cached, at server start stays pending.
So does one that runs on a cached descriptor because it did not answer. The
server asks both every five seconds with the same loader. `/ready` and the
source import do not wait for them, because the inference service is optional.
A new photo imports without the fields the service would add. When the service
answers, the import runs again and adds them.

The descriptor declares capabilities,
artifact suffixes, media types, hooks, dependencies, and destination field
paths. A service does not ship a mapper module. Remote descriptors bind only
the `extractor` and `database` hooks; `query` and `ui` hooks fail registration,
as do duplicate names or capabilities and the artifact suffixes the gallery
keeps for itself ([reserved suffixes](go/internal/plugins/artifacts.go)).
Each database destination has one owner. Registration rejects equal paths and
overlapping parent and child paths and names both owners. An unsatisfied plugin
dependency fails registry startup. `reveries plugin list` reports every
blocked plugin as down and returns an error.

Descriptor registration is independent of `GET /ready`. The catalogue
refreshes expired health results when requested. A registered service keeps its
declared name while it starts. A configured service that fails to register stays
visible in `GET /api/plugins.json`. When a failed registration blocks source
import, the server continues to serve the gallery and plugin inventory. A
failed extraction leaves a failure manifest. See the
[service loader](go/internal/plugins/service.go).

Extraction sends a JPEG preview to `/extract?capability=<name>`. A capability
can declare `previewSize`; the gallery sends the largest stored preview within it, 800 px
by default. Reveries
validates the JSON response before it writes the artifact. Database mapping
copies declared fields only from capabilities with the `database` hook. Missing
source fields remain absent. The service scaffold names its capability
`<plugin-name>.metadata`.

`GET /api/plugins.json` and `reveries plugin list` read the same registry
catalogue. Settings → Plugins and its API are available before the first
database exists. The browser listing shows service URLs with user information,
query strings and fragments removed. It shows a discovery warning when the
live descriptor fails and the cached descriptor is in use, even if the
service passes its health check. Detailed diagnostics are available through
the local CLI.
Details shows versions, hooks, and field paths. A failed request offers Retry.

## Browser state

The server writes the page state into `<script id="gallery"
type="application/json">`, and `App.ts` parses it into `window.__homeGallery`
before the first render. The URL owns the query. Matching `window.__homeGallery.searchQuery` and
`searchPage` values seed the first render. React keeps one contiguous loaded
window, appends or prepends pages on scroll, and uses `around` for viewer links.
The full entry request is separate from thin page items.

SSE refreshes the stream at its first visible offset and the viewer around its
current ID. Request cancellation and sequence checks prevent stale responses
from replacing current results. Selection lives in memory and covers only the
loaded window. Closing the Tag panel clears it; a reset drops absent IDs.

The tag editor owns the panel slot: a 400 px side panel on desktop and a sheet
on a phone. Details is a column below the viewer photo. A shared viewer shows one visible entry and has no Home,
search, adjacent movement or query-expanding link.

For a signed-in user without a share token, the page state carries `user`: the username, the name,
and the storage name of the 128 px preview of the chosen picture, present only
while the user's filter shows that entry. On Home the Settings control shows
the picture as a 32 px circle, and its menu includes Account, a link to
`auth/`. Details ends with Use as my picture, a link to
`auth/?picture=<id>`, except on a shared page.

Pending and failed tag events live in application memory across panel changes.
A retry sends the same event ID and targets. The server response clears a
successful request, and SSE refreshes projected tags. There is no durable
write queue. Local storage keeps annotation, animation and tool-label preferences under
`gallery-single-view`. There is no browser catalogue, event replay, IndexedDB,
service worker, or offline mode.

See [application context](packages/webapp/src/AppContext.tsx),
[page loading](packages/webapp/src/api/usePage.ts), and
[tag writes](packages/webapp/src/panels/useTagWrites.ts).

## Source contracts and recorded evidence

Source contracts define behavior. Tests record evidence for one revision and
environment. A passing test does not state that an image is deployed or that a
release has final acceptance.

| Command | Source-defined scope |
| --- | --- |
| `make test` | Race-enabled Go units, browser utility units, and model-free Python units |
| `make test-components` | Mounted React component tests |
| `make e2e-local` | Three disposable whole flows with fresh imports, auth, prefix, source watch, tags, MCP, restart, and browser checks |
| `make test-all` | Build, fast tests, server latency, component tests, disposable whole flows, real-model tests, and the model pipeline |
| `make right` | Go vet, staticcheck, vulnerability scan, React type, build, and browser size checks, and Python type checks |
| `make image-test` | Runtime and inference image checks through the image harness |

RV169 in [BUGS.md](BUGS.md) records the remaining latency gap. Model, image,
and deployed smoke gates remain release requirements; local browser acceptance does not establish those results.
Go test and analysis commands use `./...`, so a new package enters the gate
without a Makefile edit. Expected IDs, bytes, selections and status codes come
from reviewed fixtures or product rules, never from Node or the function under
test. Acceptance requires a fresh frontend build, fresh and incremental imports,
clean images, a complete real-model data cycle, and browser flows with no
required skip.

`make -C go test-latency` bounds the p95 of fifty requests at 100,000 entries:
50 ms for search and suggestions, 200 ms for browse, similar, semantic and
slideshow requests. It also checks peak memory. The gallery image sets
`GOMEMLIMIT` to 400 MiB, under its 512 MiB limit. `make smoke` bounds search and
suggestions of the deployed gallery at 250 ms p95 over twenty requests.

See the [root Makefile](Makefile), [whole-flow runner](tests/e2e/run-local.sh),
[end-to-end fixtures and flows](tests/e2e/README.md), and
[image targets](scripts/image.mk). Runtime image checks enforce 512 MiB for
the gallery and 3 GiB for the inference app.

## Architectural decisions

### Files remain the durable store

The catalogue, indices, artifacts, and events remain portable
files. This avoids a database service. Operators must back up the related files
as one coherent set.

### One process owns product behavior

The Go executable owns the CLI, pipeline, server, and MCP endpoint. This keeps
configuration, query behavior, event acceptance, and shutdown in one native
runtime.

### Model work stays behind HTTP

Python owns the model libraries and weights. The HTTP boundary keeps those
dependencies out of the gallery process.

### Extensions stay explicit

Compiled Go extensions provide trusted in-process behavior. URL-only services
provide isolated extraction. Reveries rejects executable mapper modules from
remote services.
