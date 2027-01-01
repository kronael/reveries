# Reveries architecture

Reveries keeps the gallery in files. [Back up](INSTALL.md#back-up) those files
and your originals.

## Runtime ownership

The [Go executable](go/cmd/reveries/cli.go) runs the same [packages](go/internal)
for batch jobs and the [server](go/cmd/reveries/serve.go). Both use the same
configuration, queries and rules for writing data. There is no database service.

```text
sources ──► index ──► extraction ──► database ──► server ──► React or MCP
                          ▲                         ▲
                   HTTP services                 events
```

The [image](Dockerfile) includes Go's executable, media tools, browser files,
schema, example configuration and license notices. React 19 and Vite make up
`@home-gallery/webapp`. See the [routes](packages/webapp/src/AppRoutes.tsx)
and [application state](packages/webapp/src/AppContext.tsx).
Python keeps model libraries and weights in a separate [HTTP service](inference-api/README.md).
Keep it on a private address. Gallery sign-in does not protect it.

Use [`reveries run init`](INSTALL.md#configuration) for setup and `run import` for a batch.
`serve`, `server` and `run server` start the same server. Other commands are
`plugin list`, `export meta` and `storage purge`. Use `-h` or `--help` for usage,
`--version` for the version and `--full-version` for build details.
See [operator tasks](FLOWS.md#operator-flows).

## Regular work needs a person

Disks sleep only if nothing touches them on a timer. A
[presence](go/internal/presence/presence.go) is kept in memory: somebody is
there for 10 minutes after a request by a named account, by session or Basic,
album sessions included. Health checks, strangers, public photo links, static
files and the event stream do not count. A gallery without accounts counts every
request that passes the sign-in gate. An open tab fetches its list again when
the gallery publishes a change, and that counts. The page and the stream's
greeting carry one number for the catalogue and accounts, taken from the clock,
so a reconnect asks for nothing unless that number changed. Without a person
the server does not read the sources, `database.db` or `events.db`, ask plugin
services or delete old Trash. A new visit wakes these loops at once.

Work already started runs to its end: the import at start, missing results and
face groups. The page is served from memory, so a person who comes back sees the
gallery before any disk has spun up.

## Serving generations

A generation is a snapshot of the catalogue with events applied. Go prepares
vector metadata, small search items and suggestion names before swapping the
snapshot under a read/write lock. Each request uses one snapshot throughout.

The server asks the kernel for notices about the database and event files and
looks at them only after one, while [somebody is there](#regular-work-needs-a-person).
Its own imports say when they published, so they show at once with nobody there.
On a successful [reload](go/cmd/reveries/reload.go),
a server-sent event (SSE) tells browsers to refresh. Offsets can shift between
page requests until then. A failed reload keeps the last good snapshot, logs the
error and makes `/ready` return 503 with `{"status":"reload failed"}`.

Each generation [caches](go/cmd/reveries/answers.go) HTTP 200 JSON bodies for
search and suggestions, including browse. A repeat skips filtering, sorting,
counting and paging. The entry and database routes bypass this cache.

- The key includes the access state, username, method, path and raw query.
  Each album user has separate results. Admin edits and follow changes replace
  the access state, so the next request misses even without a reload.
- Before adding a result that takes the bodies and key strings over 16 MiB,
  the server clears the map. A new generation, even after one tag edit,
  starts empty. The cache keeps even a single oversized result after clearing.
  It lives only in memory. Responses use `Cache-Control: no-store`.
- New requests still scan the catalogue. See [RV169](BUGS.md) for cold requests
  at 100,000 entries. The inference client keeps the last 32 distinct text
  embeddings by lowercased text. Concurrent requests for a term share one fetch.

## Native data pipeline

[Import](go/internal/pipeline/import.go) works in growing batches so people
can browse while it runs. The stages are internal to [`reveries run import`](go/cmd/reveries/cli_import.go).

1. Index the source directories. A source may be a symlink. Both the watcher
   and index follow it, but `base` and checksum paths keep the configured name.
   A folder directly in a source may be a link too. While its target is away or
   empty, its photos stay in the gallery. Admins cannot move them. Other links
   are skipped, and the log names them. A source keeps its
   entries when its `dir` changes, as after a move to another disk.
2. [Extract](go/internal/extractor/pipeline.go) previews and metadata under each
   file ID. Go uses ExifTool, FFmpeg, FFprobe, ImageMagick, native image operations
   and optional HTTP services. Only successful entries update the cache.
   The tools run in the gallery's container with few threads. With a
   `GOMEMLIMIT`, one file is converted at a time and the gallery halves that limit
   meanwhile. When memory still runs out, the kernel stops the tool first. A
   stopped or too slow conversion starts again after a minute, three times at
   most. A file that still fails stays without a preview until it changes. The
   log names it, and the import goes on.
3. Group media with sidecars and write the catalogue. Each `files[]` item
   identifies a source file. Tags can group unrelated entries.
4. Publish the catalogue before applying each source journal. The server
   loads the result and applies events. Browsing requires the server.

`server.importSources` and `server.watchSources` default to true. The
[watcher](go/internal/pipeline/watch.go) does not poll the folders. The import
at start walks them and asks the kernel ([inotify](go/internal/notice/folders.go))
for notices about each one. Excluded folders get none,
and a folder the server may not read is logged once and skipped, with the
photos already known below it kept.

A notice only says that something may have changed, and it waits in the kernel.
While somebody is there, the watcher reads it, waits for 10 quiet seconds or at
most 10 minutes, walks the sources again and imports if sorted paths, sizes or
modification times differ. That walk sets the watches anew, so new, moved and
removed folders are followed. After a pause the walk runs at the first visit,
and files whose status change time is over 10 seconds old are imported without
a new wait. A visit with no notice reads nothing.

Notices do not show everything. Network drives give none for changes made
elsewhere, so one walk runs at the first visit of a day. The next visit walks
after the kernel dropped notices. A source that is away or empty, or a folder
that could not be watched, is walked at each visit after a pause and every 10
minutes while somebody is there. When the kernel allows no more watches, the log
says so once and names `fs.inotify.max_user_watches`.

A disk mounted or unmounted inside a source gives no notice either. While
somebody is there the watcher compares `/proc/self/mountinfo`, which the kernel
answers from memory, and walks when it changed.

A failed import is tried again after 10 seconds, then twice as long each time up
to a day, at once when the sources change, and only while somebody is there.
With `watchSources: false` a failed import is logged and the next one runs when
something asks for it. Changes during an
import stay pending. A move or a service coming online requests an immediate
import. A service that restarts with nobody there is not seen to come online:
after an import that got no result for some photo, its next answer requests one
more import, and that one asks for no other.

A damaged file enters the catalogue without a preview. Import logs the file,
continues and retries it when it changes. The CLI reports counts and exits 1
if any files were unreadable. A missing tool, timeout or full disk stops the
batch. Interrupting import with Ctrl-C exits 130. The next import retries
the interrupted file.

After new files, import fills in missing results from stored previews, 100
photos at a time. A failure here goes to the log and leaves the import successful.

With `inferenceVision` 1.3 or later these batches also refresh face detections
whose `runtimeVersion` starts with `detector/2:`. They retry empty results
with a version outside `detector/`. HomeGallery results without a
`runtimeVersion` stay intact. A fresh result that still reads as old, as from a
service rolled back to another detector, is stored with `askedVersion`, the
service's version: it is asked again only for another version or another photo.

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
| Extraction failures | `extraction-failures.ndjson` under storage, of the last run that had files | [extractor pipeline](go/internal/extractor/pipeline.go) |

Database entries contain identity, type, date, dimensions, previews, source
files, and mapped metadata. Optional fields stay absent when no source value
exists. The native mapper preserves the legacy `similarityHash`, maps SigLIP
data to `semanticEmbedding`, and keeps legacy face descriptors. A missing face
model means `face-api` to the query executor. The mapper reads legacy
`*-similarity-embeddings.json` files for that hash. See the
[database mapper](go/internal/database/build.go) and the
[face omission test](go/internal/database/faces_test.go).

For dates and descriptions, the builder reads metadata sidecars first.
It takes the first nonblank `ImageDescription` and trims it. Within each
EXIF record it tries `GPSDateTime`, `SubSecDateTimeOriginal`, `DateTimeOriginal`
and `CreateDate` in order. With no usable date it keeps the indexed modification
time. File names and EXIF `ModifyDate` do not supply capture dates.

Each database file record stores its indexed `mtimeMs`, including epoch
zero, and `ctimeMs` when the index supplies it. Both use fractional Unix
milliseconds. Sidecars and duplicates keep their own times. The primary file
is `files[0]`. Modification time tracks content changes. Status change time
also tracks metadata changes such as chmod. Legacy file records with absent
timestamps remain readable, and a rebuild fills the fields from the index.

A semantic vector carries `schema: 1`, `model: "siglip"`,
`version: "google/siglip-base-patch16-256@<revision>"`, `dimensions: 768`,
`encoding: "float32"` and a `data` array of that length.
Keep the configured revision aligned with the loaded weights.
See [SigLIP](inference-api/siglip.py), [vector compatibility](go/internal/query/vectors.go)
and [media queries](go/internal/server/media_query.go) for the [comparison rules](QUERIES.md).

Reveries uses SHA-1 where the persisted HomeGallery contract requires it. It
does not use that hash as a security primitive. The
[compatibility hash](go/internal/common/hash.go) also preserves Node string
byte behavior. The database builder preserves stable entry ordering, field
omission, and hashes.

Configuration, event append, database replacement, extraction and plugin output
fail closed. A failed operation keeps the last complete readable data or returns
a visible error, and a health response is not proof that batch work completed.

## HTTP server

[Routes](go/cmd/reveries/routes.go) below start at `server.prefix`. The browser
uses relative URLs at `/` and behind a proxy that strips `/reveries/`.
Terminate TLS at the proxy. The server supports compression and byte ranges
and sends no CORS headers. Unknown API routes return API errors. Unclean paths
such as `//` or `..` segments return 404 without a redirect.

The server allows 10 seconds to read the headers, 60 to read the whole
request and 120 for an idle connection. Shutdown allows 5 seconds for open responses, then closes
them and exits 0. A range of `bytes=-0` returns 416 with `Content-Range: bytes */<size>`.

### Gallery data

- [Database](go/cmd/reveries/database.go) `GET /api/database.json` applies the
  user filter and `q` before `offset` (at least 0) and `limit` (at least 1).
  Invalid values return 400.
- [Search](go/cmd/reveries/search.go) `GET /api/search.json` returns items,
  total, offset, limit, `title` and month offsets in date order. Face searches
  and lists of one person set `nameable`. A list of one person has that
  person's `face`, and their `name`, also as `title`, once they have one.
  For an admin who can create invites, a list of folders, tags, places or dates
  also sets `inviteFilter`, the query without its sort order. Trips have none,
  because new photos can change their name. If `around` names a hidden or missing
  entry, paging uses `offset`. See [Stories](#stories-are-cut-from-dates-trips-and-folders-when-they-are-asked-for)
  and [slideshow timing](#the-slideshow-plays-any-list-the-stream-can-show).
- [Suggestions](go/cmd/reveries/suggest.go) `GET /api/suggest.json` lists tags,
  directories, years, places, videos and recent tags. See [browse](#query-paths)
  for `browse=stories`, `browse=after` and other categories.
- [Entry](go/cmd/reveries/entry.go) `GET /api/entry/{id}` returns one visible entry
  without vectors. It includes tag queries and, for dated photos, `dayQuery`.
  Use the full ID or a unique prefix of at least five characters. Trash requires the full ID.
- [Files](go/cmd/reveries/files.go) `GET /files/<artifact>` serves [regular files](go/internal/server/serve_file.go)
  under storage. [Originals](go/cmd/reveries/sources.go) use `GET /api/sources/<index>/<file>`.
  `GET /files/faces/<photo id>.<n>` [cuts face `n`](go/cmd/reveries/faces.go)
  out of the smallest still preview that shows it at 240 px, or else the
  largest: a square half as large again as the face, at most 320 px, JPEG. Two
  are cut at a time. A hidden or trashed photo has no face. The answer is cached
  as a preview is.
  See [ZIP](#album-downloads-stream-originals-under-the-users-filter) and [Move](#move-renames-originals-inside-one-source).
- [Events](go/cmd/reveries/events.go) `GET /api/events.json` lists visible events.
  `GET /api/events/stream` sends edits and database reloads. [Write an event](#events-and-tags)
  with `POST /api/events`. People uses `POST /api/people/merge`.
- [Plugins](go/cmd/reveries/plugins_http.go) use `GET /api/plugins.json`.
  [MCP](#in-process-mcp) uses `POST /mcp`.

Search returns 200 items by default. Set `limit` from 1 to 1,000 and `offset`
to zero or more. `around` accepts one prefix of 4 to 40 letters, digits or
underscores. The first match selects its aligned page. Month offsets refer
to the full result.

A list item carries ID, type, date, dimensions and previews sorted by size.
Colour, tags and nonzero coordinates are optional. Only videos have `seconds`,
read from a number or a text such as `1:02:03.5` or `12.5 s`. Unreadable text
gives zero.

Suggestions count the visible matching entries. `text` narrows tags, folders and
places by case-insensitive prefix. Folders also match their last segment.
For `@user/`, `person/` and `journey/` tags it also tries the part after the
first slash. Years and the word videos follow the typed text too. Covers use the
smallest preview of the newest match. Year suggestions omit covers.
Ordinary lists default to 12 rows and accept `limit` from 1 to 1,000. Years come newest first.
Recent tags are the last ten distinct added tags with a target the user sees. A
name the query language cannot express fails the suggestions, while the entry
route reports it for that tag alone in `tagQueries`.

Search JSON and HTML bootstrap pages describe explicit ordering with
`orderBy.start`, the zero-based UTF-16 offset of the clause in the query. For
`date`, `filename`, `mtime` and `ctime` the object also includes `key` and
resolved `direction`. Other explicit orders carry only `start`. Implicit order
omits the object. The server fills the first page from the `q` parameter.
`/search/<term>` holds its query in the path, so the browser loads that page
from `/api/search.json`. A missing viewer target gives an empty initial page.
Public photo links serve a separate HTML page.

## Authentication and access scope

Without users, requests need no credentials. A `server.auth` section requires
users unless it supplies a public filter without rules or providers. With users,
the [gate](go/internal/server/auth.go) covers the gallery, APIs, files, MCP,
Account and Admin. Basic credentials work for API clients.

Static assets, sign-in, invites and public photo links sit outside the gate.
So do `GET /privacy`, `GET /terms`, [`GET /about`](go/cmd/reveries/about.go)
(version, commit and build date), `/health` (process) and `/ready` (loaded state).

`/health` and `/ready` answer from memory, log nothing and count as no person.
The gallery image's [health check](Dockerfile) asks `/ready` every 30 seconds.
The inference image asks its own `/ready` with `bash`, without starting Python,
and writes no line per request.

The web app is read into memory at start, so a request without a sign-in reaches
no disk unless a public view lets it see photos. Refused passwords, passkeys and
provider sign-ins are [logged](go/internal/server/guesses.go) with the client
address at most once a minute for an address: the first at once, then the last
one with the count. Past 100 addresses the rest share one count. Only such a
refusal asks to `Block client`. A provider that cannot answer and a passkey
prompt that expired are error lines without an address, at most one a minute.

### Sign-in is the gate for requests with any Host

The server accepts any `Host`. It checks credentials in order.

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
│ address rules  ├── allowed with public view ─────► anonymous
└───────┬────────┘
        │ denied or no public view
        ▼
Sign-in page for browsers, Basic challenge for API clients
```

- A session names its user only while that user is still listed. A Basic
  header names a user only when the password matches, so a wrong name from an
  allowed address stays anonymous when the gallery has a public view. A
  malformed Authorization header is 500 unless a session names the user.
- `server.auth.rules` are the address rules. The first matching rule decides,
  and an address that no rule names is allowed. The default is `allow 127/8`
  then `deny all`. `deny: all` challenges every client.
- A request from an allowed address without credentials is anonymous only when
  the gallery has a public view: `server.auth.public.filter`. Without one it is
  challenged like any other client.
- On a private gallery, anonymous `GET /` requests get 200 with the app name,
  the password form, links to configured providers, and links to the policies.
  An unauthorized browser navigation shows sign-in without a Basic challenge.
  API clients get 401 with a Basic challenge. `GET /auth/sign-in` accepts a
  local return path. `POST /auth/sign-in` takes the password form. A valid invite
  offers passkeys or configured providers and hides the password form.

### Trusted proxies decide whose X-Forwarded-For is read

`server.auth.trustedProxies` lists IPv4 networks or `localhost`, and refuses
`all` at load. Without the key, or from a peer outside the list, the peer
address is the client and the header is ignored. From a listed peer the client
is the rightmost `X-Forwarded-For` address that is not listed, or the leftmost
when all are listed. Any non-IPv4 entry counts as unlisted.
See the [local proxy warning](INSTALL.md#access).

### Anonymous sees nothing unless a public filter says otherwise

Anonymous is a request with no verified user. Its filter is
`server.auth.public.filter`. With users and no public filter, the server gives
anonymous the filter `id:0 and not id:0`, false for every entry. A public
filter without users filters every request as anonymous.

### The user's filter is the permission on every route

The [server](go/internal/server/user_filter.go) combines each query with the
user's `filter` using `and`. An invite sets the initial filter or widens it. Combine terms
with `and`, `not` and parentheses. For example, `tag:family` selects a tag,
`index = family` a source and `path:2024/holiday` one folder with everything in
it.

Even without a personal filter, non-admins, album links and public views get
`not tag = hidden`. Case does not matter. An open gallery without a public
filter hides nothing. Public photo links always exclude hidden photos.
Hiding one blocks its link and prevents new links.

| Route | A hidden entry |
| --- | --- |
| `/api/search.json`, `/api/database.json`, `/api/suggest.json` | Absent from items, totals and counts |
| `/api/entry/{id}`, MCP `get_entry` | 404, MCP error |
| `/files/<name>` | 404 for a hidden ID or unrecognised storage name |
| `/files/faces/<id>.<n>` | 404 |
| `/api/sources/<index>/<file>` | 404 |
| `/api/zip` | Left out of the archive |
| `GET /api/events.json`, `GET /api/events/stream` | An event with any hidden target is left out |
| `POST /api/events`, MCP `tag` | 403 if any target is hidden or the caller lacks permission |
| `POST /auth/account` with `picture` | 400 |

A photo whose files all lie in the gallery's own Trash is a hidden entry for
every user. An admin gets it from `/api/search.json` for the query
`path:"Trash"`, which answers `inTrash: true`, and from `/api/entry/{id}` and `/files/<name>`
([trash.go](go/cmd/reveries/trash.go), [Move](#move-renames-originals-inside-one-source)).

With users or a public filter, an id that names no entry is hidden from
everybody. An open gallery accepts events for unknown ids. With users configured,
storage downloads use `Cache-Control: private` and an ETag from file size and
nanosecond modification time, `public` without users. A browser keeps previews
for a day (`max-age=86400`) and asks each time for `.json` results
(`no-cache`), which are rewritten under the same name. A preview is named after
the content of its original. A browser that has one may show it for up to a day
after the right to see the photo is withdrawn.
Original downloads at `/api/sources/<index>/<file>` use `private, max-age=7200`
with users, plus `X-Content-Type-Options: nosniff` and `Content-Disposition: attachment`.
Vite's hashed files under `/assets/` use `public, max-age=31536000, immutable`.

### Album downloads stream originals under the user's filter

[`POST /api/zip`](go/cmd/reveries/zip.go) accepts a form with `password` and
one `id` per selected photo, or a query `q`. IDs take precedence. The password
must come from the body to keep it out of URLs and logs. Fewer than 7 bytes
returns 400. Album users can download too.

The [browser](packages/webapp/src/panels/ZipPanel.tsx) generates three
syllables, each a consonant from `bdfghjkmnprstv` and a vowel from `aeiou`.
It appends one of `-+!?` and two digits from 2 to 9.

The server checks each original with `server.OpenRegularFileInRoot` before
sending headers. It keeps selection or query order and skips sources that
forbid downloads. No eligible files gives 404, "No downloadable photos".
If all originals are missing it returns 500. Otherwise `Missing photos.txt`
lists missing originals. Previews never replace them.

Each file in the archive keeps its bytes and modification time. Its UTF-8 name
is `<index>/<filename>`.
For Windows, `<>:"|?*\` become `_` and each path segment loses trailing dots
and spaces. Names that collide ignoring case gain underscores before the extension.

The gallery streams `Content-Type: application/zip` with `Cache-Control: private,
no-store`, or `public, no-store` in a gallery without users.
The name comes from the list title or `photos.zip` for a selection. It sends
`Content-Length` below 4,294,967,295 bytes (roughly 4 GiB). Larger archives stream
without a length and use Zip64 as needed. A read failure logs through `gallery.errorf`
and breaks the connection so the browser reports failure.

The server keeps no archive on disk. `zip.Store` skips compression because
JPEG, HEIC and MP4 shrink little. [Classic ZIP encryption](go/cmd/reveries/zip_cipher.go)
works with more built-in tools than AES but offers little protection against
an expert. File names stay readable. Microsoft names 7-Zip for encrypted archives on Windows 11 24H2.
Opening them in File Explorer remains unverified.

### Move renames originals inside one source

`GET /api/move` lists writable folders. `POST /api/move` moves each `id` into
`folder`, or returns trashed photos to their original folders when `restore=1`
is sent without `folder`. Both require admin access and a writable source (403 otherwise).
A refused move or put back returns 409 and a reason.

The server checks its own write access. Album links never allow moves.
[A move](go/cmd/reveries/move.go) keeps each file name and uses `os.Root`
to stay inside the source. It includes the files the
[sidecar rules](go/internal/common/sidecars.go) group with the photo on disk,
such as the RAW, the XMP and the video of a live photo, and every copy of the
photo. The whole selection is checked first. The move is refused, and changes
nothing, when a file is gone, a source is not writable, the selection spans two
sources, or the destination would group files from different folders as
sidecars, even with different extensions. Use a relative folder path without
backslashes or components starting with a dot. The server tries to undo
completed renames if one fails. A move into Trash of photos that
all lie there already is refused too.

The server requests an import after a move. With `server.importSources: false`,
run it yourself. The old folder stays visible until import processes the move,
up to 200 photos per batch. IDs depend on content, so tags, comments and
previews stay with the photo. **Moving to an excluded folder hides the photos.**

The gallery creates `Trash` at the source root and marks it with
`.reveries-trash`. It never moves into or deletes from an unmarked Trash.
If no mounted source has the marker, `path:"Trash"` can show an ordinary
folder with that name. The browser checks `inTrash` in the response.
When a disk is absent, its Trash stays hidden. Copies outside Trash stay visible.

The gallery preserves the original path under a date 180 days ahead, as in
`Trash/until 2027-06-22/Prague/a.jpg`. Put back (`restore=1`) strips
`Trash/until <date>/` and returns each selected photo and its sidecars to that
folder (or the top of the source when there is no subfolder). Like Move, it is
all-or-nothing: a name collision, an unmakable folder or a photo in Trash
without a `Trash/until <date>/` path refuses everything and tells the admin to
use Move. **At startup, and at most once a day
while somebody is there, it deletes folders whose date has passed.** Other files in Trash stay hidden and escape
deletion. Previews remain until `reveries storage purge`.

### Users live in one file the server owns

[The users file](go/cmd/reveries/users.go) is the one `server.auth.usersFile`
names. Edit it by hand only with the server stopped. Saves replace the file and
discard comments. Keeping users separate preserves comments in the gallery
configuration. `server.auth.users` prevents startup.

The file is a YAML sequence of users. With invites or photo links it becomes
a mapping with `users`, `invites` and `links` sequences. The reader accepts
`invite` and `invited` on a user but never uses or saves them.

A record has `username` and can include `password`, `filter`, `admin`,
`name`, `picture`, `google`, `oidc`, `passkeys`, `facebook`, `share` and `follows`.
Usernames match `^[A-Za-z0-9._-]{1,64}$` and exclude `anonymous`. They keep
their spelling but must be unique ignoring case because tag queries ignore case.
Each name in `follows` must match the same pattern. A provider ID belongs to one user.

The server reads `{SHA256-salted}`, `{SHA}`, `{PLAIN}` and plain text passwords.
It writes `{SHA256-salted}`. Admin shows "Cannot sign in" if a user has no
password, linked provider, passkey or share link.

[Admin](go/cmd/reveries/admin.go) serves HTML forms without script. Non-admins
get 403. `GET /admin/` lists users. `GET /admin/create-user` and
`GET /admin/users/{name}` open separate forms. `POST /admin/users` accepts
`username`, `all` or `filter` (never neither and never both), `admin` and `password`.
Set `new` to require a new name.
An empty password keeps the existing one. Use `POST /admin/users/{name}/delete`
to delete or `POST /admin/users/{name}/unlink/{provider}` to unlink.
`GET /admin/access` compares photo counts by source, directory and tag
for each user and a guest without an account, up to 200 rows per group.

The server limits admin forms to 64 KiB and processes one save at a time.

1. Validate a copy of the users, invites and links. Keep at least one admin.
2. Build the gate and query executor. Parse each filter and test it against
   an empty list. A bad filter returns 400 with the username and writes nothing.
3. Write a temporary file beside the original and rename it over the original.
4. Swap the gate and executor under the reload lock. The next request sees
   the change. A deleted user loses access to the private gallery.

Deleting a user, removing a passkey or replacing or clearing an existing
password, provider ID or share token ends that user's sessions. Adding a first
credential keeps sessions. An open event stream checks the session, gate and
user record at the next message or 25-second keep-alive. The browser reconnects
if the server closes the stream.

### Account and follows

[`GET /auth/`](go/cmd/reveries/account.go) shows the username, profile and
provider links. `POST /auth/account` trims `name` and `picture`. Omit a field
to keep it or send an empty value to clear it. Display names can repeat.
`?pick=1&offset=0` lists up to 24 visible images per page in gallery order.
Each needs a 128 px preview under `/files/`. The server checks the entry ID again
on save. An invalid picture returns 400 and changes neither field.

`POST /auth/password` requires a nonempty new password (400) and, if set,
the correct current password (403). A session user gets a fresh session on success.
Only session users see Sign out, since the browser holds Basic credentials.

`GET /api/suggest.json?browse=users` requires a signed-in user (400 otherwise).
Users appears after Albums for signed-in users. Its rows list non-share users
in username order, with their display name or username and personal tag cards.
The row count is the number of visible photos with that user's tags.
Card titles in that row omit `@<username>/`.
The optional `browseRow.cover` uses a visible 128 px preview. A row lets you
see personal tags before deciding whether to follow their owner.

`POST /auth/follow` takes form fields `user` and `show`. A nonempty `show`
adds the username. An empty value removes it. The route returns 204 on success
and 400 for an unknown user, a share target or oneself. The account gate
refuses anonymous and share callers with 403.
The initial page state includes the signed-in user's `follows` list.
The browser refreshes loaded pages after a change. Another tab sees it
on its next request. See [Users browse](go/cmd/reveries/browse_users.go) and
[follow writes](go/cmd/reveries/account.go).

### Album links

For a filtered user without admin access, Create share link posts to
`/admin/users/{name}/share` and saves a `rand.Text()` token in `share`.
The page then shows `<publicUrl>/auth/share/<token>` and Remove share link.
Remove share link posts to `/admin/users/{name}/cancel-share` and clears the token.
Validation rejects an admin or unfiltered share user with 400 before writing the file.
An empty `share` is omitted from YAML. The album query stays live, so photos
added to its folder or tag join the link. Revocation cannot remove downloaded files.

[`GET /auth/share/<token>`](go/cmd/reveries/session.go) needs no credentials.
An unknown token returns 404, "This link no longer works", without a cookie.
A valid token has no expiry. It opens a read-only session unless the visitor
already has an unfiltered member session. The response redirects with 303 to
`photos?q=<URL-encoded filter>` under the public base.

Share users get 403 on Account and event writes, including MCP writes.
Event writes say "A share link cannot change tags". The browser gets
`shareSession` without `user`, so it hides Account, editing and Use as my picture.
`GET /share/<id>` only redirects to `/view/<id>` and grants no access.

### Invites and sign-in links

[Admin](go/cmd/reveries/admin.go) lists invites at `GET /admin/invites`.
`GET /admin/create-invite` opens the form and accepts `?filter=...` to pre-fill
the filter field. `POST /admin/invites` needs passkeys
or a sign-in provider to be set up, `days` (1 to 3,650, or `forever`), a
positive integer `maxUses`, and either `all` or `filter` (never neither and
never both). The form offers 7 days, which is chosen, 30 days,
1 year and For ever, and one use. For ever is written as a date a hundred years
on. Checking `all` leaves the account unrestricted by a
personal filter. The optional `admin` flag grants user and invite management.
Invalid input gives 400 without a write. Success opens
`GET /admin/invites/{token}`.

Each [invite](go/cmd/reveries/invites.go) stores a unique `token`, RFC 3339 UTC
`expires`, `maxUses`, `used` from zero through `maxUses` and optional `filter`,
`admin` and `user`. The token defaults to 16 random characters. An optional
`name` of lowercase letters and digits separated by single hyphens gets a
hyphen and eight random characters, even for an admin invite.

`GET /join/<token>` redirects to `<publicUrl>auth/sign-in?invite=<token>`.
A signed-in member sees what the invite adds and confirms it with
`POST /auth/invite`. The member's filter becomes `(own) or (invite)`, an invite
without a filter removes it, and the `admin` flag adds admin rights. Nothing is
taken away. The member lands on the invite's photos, or `/photos` when the
invite covers all photos. An invite that adds nothing
spends no use and opens those photos, also when it is spent or expired. The
session of an album link counts as a stranger.

Only a successful redemption spends a use, and the new member lands on `/photos`.
Their username starts with `u-` and a random suffix.
`POST /admin/invites/{token}/revoke` removes even an expired or spent invite
with an unusable filter. Existing accounts stay active.

A sign-in link is an invite with `user`. `POST /admin/users/{name}/sign-in-link` makes one with
one use and seven days, and replaces the user's earlier one. It adds a passkey or a provider id
to that user and lands on `/photos`. Deleting the user deletes the link.

### Public photo links

[`POST /api/links`](go/cmd/reveries/photo_links.go) takes `photo`, an optional
`days` (1 to 3,650, or `forever`, which nothing chosen means) and an optional
`name` with the same suffix rule as invites. Only a signed-in member may create
one (403 otherwise). A photo the member cannot see returns 404. A photo tagged
`hidden`, one without a preview, or one the member already shares returns 409.

`POST /api/links/{name}` changes a link that still works, for its owner or an
admin: `days` sets another end, counted from now, and `name` another name, which
gets new random characters, so the old address stops working and tells nothing
about the new one. `DELETE /api/links/{name}` stops the caller's link. The
answers leave `expires` out for a link that works for ever.

The users file stores an `expires` date a hundred years on. The server gives
a record without `expires` the same end date.
Admins can use `GET /admin/links`, `GET /admin/links/{name}` and
`POST /admin/links/{name}/stop` for any link.

`GET /s/<name>` opens the public page. Use `GET /s/<name>/photo` for the largest
preview or `GET /s/<name>/video` for video. Unknown, stopped or expired links
return 404. A photo link has `name`, `photo` (the entry id), `user` (its
creator) and `expires`. Each request for it checks the expiry and runs the
creator's current filter over that photo. Stopping sets `expires` to now and
keeps the record, so its name is never used again. Deleting the user removes
their links. The public page carries the date and no description, because
comments are written into that field. Before sharing a video the server strips
tags, chapters and data streams from its preview because phones can put
locations there. New previews omit tags.

### Sessions live in memory

A session is a random value of at least 256 bits mapped to a username and an
expiry, held in memory for 30 days. A restart ends these sessions.
The cookie `reveries_session` is `HttpOnly` and `SameSite=Lax`, with `Path` the path of
`server.publicUrl`, or the browser base path without one. Cookies use `Secure`
by default. An explicit HTTP `server.publicUrl` permits sending the session
over cleartext HTTP. The server generates a fresh value for every session.
`POST /auth/logout` works for album visitors too. It deletes the session,
clears the cookie and redirects to the base path. Over https it also sends
`Clear-Site-Data: "cache"`, so the browser drops the previews it kept.

### Google and any OIDC issuer share one sign-in path

The server uses the OAuth 2.0 authorization-code flow in `golang.org/x/oauth2`.
[go-oidc](https://github.com/coreos/go-oidc) discovers endpoints and verifies
signed ID tokens. See [provider setup](INSTALL.md#access). A provider is on only
with both `clientId` and a client secret (`clientSecret`, or the file `clientSecretFile`). It then needs an HTTPS
`server.publicUrl`, or the server does not start. Both routes of an unconfigured
provider return 404 and the page omits its button.

- `GET /auth/google` uses `https://accounts.google.com`. The gallery reads only `sub`.
- `GET /auth/oidc` uses `server.auth.oidc.issuer` and labels the button with its host.
  The account key joins issuer and `sub` with a space so issuers can reuse IDs.
- [`GET /auth/facebook`](go/cmd/reveries/oauth.go) uses v25.0, `www.facebook.com/v25.0/dialog/oauth`
  and `graph.facebook.com/v25.0/` for `oauth/access_token` and `me?fields=id`.
  It supplies an `id` in place of an ID token. Instagram is unavailable.

The gallery discovers an issuer on first use and saves its addresses in memory.
An unavailable issuer gives 502 without blocking startup or other providers.

1. `GET /auth/<provider>?return=&invite=` checks the invite token, expiry and
   remaining uses. An unusable invite returns 400. The server puts a random `state`, provider, invite,
   return address and ten-minute expiry in `reveries_state`. A key generated
   at startup signs the cookie. The server keeps no pending sign-in records.
   It redirects to the provider with `client_id`, `redirect_uri`, `response_type=code` and
   `state`. Every provider gets the state as `nonce`. Google and `oidc` also get `scope=openid`.
2. `GET /auth/<provider>/callback` checks the cookie's signature and expiry and
   clears the cookie. A missing, changed or expired cookie, a provider
   mismatch, or a query `state` unlike the cookie's is 400.
3. The server exchanges the code for tokens. For OIDC it checks signature,
   issuer, client, expiry and nonce. For Facebook it sends the access token to
   `/me` with `appsecret_proof`, the hex HMAC-SHA256 of the token keyed with
   the app secret. Calls time out after 10 seconds. It discards the tokens.
   Failure returns 400 without a session or account link.
4. A provider ID that has a user signs that user in and returns to
   `/join/<token>`, unless the invite is a sign-in link. With any other ID the
   server rechecks the grant and the ID under the users
   lock. A sign-in link attaches the ID to its user. A regular invite creates a
   user with the grant's filter and admin flag. One save records the account
   and increments `used`. Failure returns 500 without spending a use.
   An invalid grant or ID already in use returns 400. Success starts a session
   and opens Photos.
5. Ordinary sign-in looks up the provider ID. An unknown ID gets a 403 page
   naming the provider and ID. Success starts a session and redirects back.

The return path has to start with the public base path, hold no `\`, no `//`,
no control character and no `..` segment, and be at most 2048 bytes. Any other
value becomes the base path, so a redirect cannot leave the gallery.

Real provider sign-in still needs verification. Facebook may need GET at the
token endpoint, reject a Bearer header on `/me` or ask for more than the public
profile without `scope`. Facebook IDs belong to one app. Changing apps breaks
those links. Google Testing may admit only listed users. A stripping proxy
may prevent the session cookie from reaching the server because of its `Path`.

### A passkey is a key pair, and the server keeps the public half

A browser binds a [passkey](go/cmd/reveries/passkey.go) to a host. Set
`server.auth.usersFile` and an HTTPS `server.publicUrl` with a domain or
`localhost`. IP addresses and bare machine names disable passkeys. Another
host that [go-webauthn](https://github.com/go-webauthn/webauthn) rejects
stops startup. `GET /auth/passkey.js` shows the form only on the chosen host.

1. `POST /auth/passkey` starts sign-in. `POST /auth/new-passkey` registers a key
   for the form's `invite` or the user of the current session. Basic credentials
   are not enough. The server sends a challenge and signs a five-minute
   `reveries_passkey` cookie.
2. The device verifies the person by fingerprint, face or screen lock.
   Post its reply to `/auth/passkey/finish` or `/auth/new-passkey/finish`.
   The server checks the signature, challenge, origin, host and verification.
3. Sign-in requires a key belonging to the returned username. Registration saves
   `id` and public `key` in unpadded base64url. The optional `synced` flag means
   the key can be copied to another device. The server stores no use counter,
   because a synced passkey can report zero. Registration by invite spends one
   use.

Success at either finish route returns 204. A failed check gives 400
without creating a session. Disabled passkey routes return 404.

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
https://*.tile.openstreetmap.org; manifest-src 'self'; font-src 'self';
media-src 'self'; connect-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'`.
The JSON page state needs no script nonce. Leaflet loads tiles from
OpenStreetMap, whose tile policy asks for a referrer. The browser sends the origin.

## Events and tags

[`POST /api/events`](go/cmd/reveries/events.go) accepts one `application/json`
`userAction` up to 1 MiB (413 above that). Use a nonempty `id` and at least one entry in each of `targetIds` and
`actions`. Each action needs `action` and `value`. Empty IDs and blank tags fail. The server validates all of them before appending under a file
lock. A new event returns 201. An identical retry returns 200 without another
append. Reusing an ID for different content returns 409. The server applies
the event to entries before it announces it over SSE.
Tags live in `events.db`. The gallery leaves the media bytes alone.

A tag named `@<username>/<name>` belongs to that user. Only that user writes it,
through `POST /api/events` and MCP `tag`. Search items, `GET /api/entry/{id}`,
`GET /api/suggest.json` and the browse rails show it to the owner and to users
whose `follows` lists the owner, except the Users rails described above.
Anonymous viewers see shared tags. The owner is the username before the first
`/`, with letter case kept. Other names are shared tags. A personal
`@user/person/child` tag stays an album tag and never names a People group.
`GET /api/database.json`, `GET /api/events.json`, the event stream and MCP
`search` carry every tag on visible photos. Following controls display, not
query matching or access to tag data.

A user with a filter gets less beside their photos. Everywhere they miss the
trips, because photos they may not see also give a trip its name and date. The
raw answers above leave out `appliedEventIds` and the personal tags of people
they do not follow. A download leaves out `.xmp` sidecars, which hold comments
and every personal tag.

Sidecar export preserves personal tag
prefixes. A deleted user's tags keep their prefix and remain visible to
followers, and the user may stay in a `follows` list. Check existing names with
`tag ~ "@"` before assigning usernames.

The Tag panel's Add to my tags prefixes unowned names with `@<username>/`.
The checkbox starts off and persists with browser preferences. When it is off,
typing a displayed tag name exactly selects that tag. Other text stays as typed.
Share users cannot edit shared or personal tags.

The write boundary accepts `addTag`, `removeTag`, `comment` and `removeComment`. A new collection
action returns 400. Reads and appends preserve existing collection records as raw JSON.
Collection-only events do not stamp a photo with a colliding target ID.
Valid tags in mixed records still apply after unknown object-valued actions.
A valid user event with only unknown non-collection actions still records
its ID in `appliedEventIds`.
See [event acceptance](go/internal/events/accept.go),
[event JSON](go/internal/events/json.go), and
[history coverage](go/internal/events/history_test.go).

### Comments

Use one target and one action for each comment or removal. A mixed event
returns 400. `comment` takes 1 to 2,000 characters after trimming.
The server overwrites `user` with the verified username and omits it for
anonymous requests. If `date` is absent, it adds UTC time with milliseconds.
Send a date with a comment you may retry. Without one the retry gets a new time
and returns 409.
Field order is `type`, `id`, `date`, `targetIds`, `actions`, `user`.
Only `user` extends HomeGallery's event shape. HomeGallery reads past comments
and applies `addTag` and `removeTag`.

`removeComment` names a comment event ID on that target. A missing comment
returns 404 and a different author gets 403. Both lines stay in the log.
[`events.Comments`](go/internal/events/comments.go) returns live comments
oldest first. `events.Taggable` and `events.Apply` leave them out.

The entry API and MCP `get_entry` return live `comments` with `id`, `date`,
`text` and `own`. Only a signed-in author gets `own: true`. The optional
`user` identifies the author and `name` shows their display name or username.
Share users get no comments. The event stream carries new comments to open browsers.

### Sidecars

`export meta` writes tags to `dc:subject` and related tag fields. It writes
live comments to `dc:description` (x-default), oldest first, one line per
comment in the form `<user> <YYYY-MM-DD>: <text>`. It updates only gallery
tags and comment lines below other programs' text. It leaves descriptions
alone on photos that never had comments.

After accepting an event, the server answers and then calls
[`export.WriteEntry`](go/cmd/reveries/state.go) for each target with an index,
in the background: a name on many photos takes many seconds to write. The writes
run one after another in the order of the events, and each reads the latest
events. Shutdown and Move wait for them; the Compose file gives a stop five
minutes. The server writes
even to a sidecar that the index does not list or whose checksum changed,
because it expects to be the only writer of the source files. Do not let another
program write sidecars at the same time. `export meta` skips such sidecars. A
failed sidecar write goes to the log and leaves the event in force.

Source directories provide implicit groups through case-sensitive `path:`
queries, each with everything below the folder. They are derived from `files[].filename`, do not appear in
`tags`, and cannot be removed by a tag event. Query order defines the order
within a group. Rename a tag by retagging its members. Collection REST paths return 404.

### People adds faces to groups

People groups faces across the library. It can show the largest faces before it
finishes.

The [database mapper](go/internal/database/build.go) needs nonzero image
dimensions and a box with score at least 0.7. It stores box coordinates as
fractions, with three decimal places for position and two for size. Legacy
faces can include age to one decimal place, gender above 0.7 confidence and
up to two expressions scoring above 0.3. Other gender values read `unknown`.
A face with five points also gets `clearness`, its detector score, when its
eyes are at least 1.5% of the longer picture side apart and its nose is at most
0.7 of the way from the middle of the eyes to one eye. Other faces have none.
Each import builds the database from the stored detections, so an existing
gallery gets the number at its next import without detecting again.

[Face grouping](go/cmd/reveries/face_groups.go) keeps each group as the sum of its
face vectors, the sum of their squared lengths and a count. These give the root
mean square distance from a face to all members, or between the members of two
groups, without reading the members again. Faces are added one at a time,
largest box in image pixels first, then by entry ID and face index.

1. A face joins the nearest group under 0.8 of the model's search distance, or
   starts a group.
2. A group that gained a face absorbs each group under 0.92 of that distance.
   The larger group stays.

Two faces in one photo are never one person: neither rule joins a face or a
group to a group that has a face in the same photo. A
[merge by hand](#names-and-merges) may join two such cards, since the person
decides.

[Search distances](go/internal/server/media_query.go) depend on the model
name before `@`. Grouping skips unknown models. Comparisons require matching
model, revision and dimensions. SFace skips faces centred in an animal box
unless a person box also contains the centre.

| Model | Search | Join | Merge |
| --- | ---: | ---: | ---: |
| `face-api` | 0.55 | 0.44 | 0.506 |
| `opencv/face_recognition_sface` | 1.128 | 0.9024 | 1.03776 |

A database reload keeps the group of every face whose photo's descriptors did
not change, sums those groups again and adds the other faces by the same two
rules. The sums are dropped after the last step. Kept faces skip individual comparison. A restart groups every face afresh,
so it can produce different cards.

A load adds at most 200 faces, so the gallery opens at once. The
[file watcher](go/cmd/reveries/reload.go) adds the next 200 every 100 ms or
slower, from the events in memory, until none is left, and then tells open browsers to refresh. Until then
People shows the cards of the largest faces.

A group of three or more photos gets a card when one of its faces is clear: a
[clearness](#people-adds-faces-to-groups) of at least 0.925. Faces of the
`face-api` model have no five points, so there a face at least 5% of the image
wide counts as clear. A group that somebody [named](#names-and-merges) keeps its
card without a clear face, while it has a face at least 5% wide. Other faces
still join a group.

The seed of a card is its largest clear face, or else its largest face 5% wide.
It stays the seed while it is in the group, also when a larger group without a
clear face absorbs it. The face search of any face of a card opens that group,
and the card counts visible members. A group without a card is searched like a
single face.

#### How long grouping takes

Grouping time, measured on a 24-thread Ryzen AI 9 HX PRO 370 with synthetic
SFace vectors, 100,000 photos and 60,000 faces in 20,000 groups: the first step
after a start takes 0.2 seconds, the longest 3 seconds and all 300 together 7
minutes, without the projection after each step. One core compares every new
face with every group. A new tag waits for the running step.

#### How often groups mix people

Measured on 272 people in 34 public event albums of the PIPA set, 2,734 photos
with faces. "Before" lists every group with a face 5% of the picture wide, shows
its largest face and lets one photo put two faces on a card. The limits of 0.8
and 0.92 are the same in both columns.

| | Before | With both rules |
| --- | ---: | ---: |
| Cards | 626 | 430 |
| Cards per person | 1.43 | 1.08 |
| Cards that clearly mix people | 21 | 5 |
| Covers judged clear and frontal | 30 of 60 | 48 of 55 |
| Labelled faces on no card | 23% | 29% |
| People with a card | 247 | 228 |

Of the 247 people with a card before, 25 lose it and 6 others gain one. In a
family album with children, 589 photos of 26 people, the faces on a wrong
person's card fall from 24% to 1.4%. One person judged the covers, on a sample
of the cards of the study that chose the rules.
Brothers, sisters and babies who never share a photo can still share a card.
About one person in 13 has two. There are no measurements for `face-api`.

#### Names and merges

A `person/<name>` tag names a whole photo, so a face group takes a name from
the tags of its photos. Names match without case. Claims are read in order: the
group with the most photos of a name first, and of two with as many the smaller
one. A group takes the name of a claim when half of its photos carry it. A name
that no group holds yet also goes to a group with a tagged photo that shows no
other face, or with more of its photos than any other group, two at least. So
one tag on a photo of five faces names nobody. A name never goes to two groups
that share a photo, and a group whose tags fit two names equally, or an equal
group of the same photos, stays unnamed. The spelling on most of the group's
photos wins, with bytewise order breaking a spelling tie. The other members
receive a derived `addTag` before the events file applies. A stored `removeTag` of
the same spelling wins. Derived tags stay in memory and reach neither the
events file, `GET /api/events.json` nor XMP sidecars.
The Recent tags list also reads only the events file. Personal tags never name a group.
Each derived event has ID `person/<seed id>.<face index>`. Projected entries
include that ID in `appliedEventIds` and recompute their hash.
The [reload paths](go/cmd/reveries/state.go) derive names after projecting the
stored events, then project again with derived events first when needed.
Event reloads reuse automatic groups. Database reloads update them.

[`POST /api/people/merge`](go/cmd/reveries/person_merge.go) takes a form of
at most 8,192 bytes. Send two different card keys as `left` and `right` or a
merge ID as `undo`. The log stores `personMerge` and `undoPersonMerge` events.

A signed-in user can merge two cards across the library. The events file
records their photo IDs and face boxes. A new detection on the same photo matches
when the centres differ by at most half the larger width horizontally and
half the larger height vertically. The merged card keeps the recorded photos
and follows the group with the most matching faces. A tie keeps only the
recorded photos. The
merged card takes the first chosen name, or the second when the first card has
none. A merge needs sight of every member of both cards, and a merge of a merged
card refers to the earlier one. The People sections response lists visible active merges in `merges`.
Undo the outer merge before undoing one inside it. Undo requires access to
every member. The author can undo after members leave if the remaining ones
are visible. Share and anonymous sessions cannot merge. Event downloads omit
merges and the event stream signals a reload.

People is one list over all years, `browse=people&section=all`, with every
card in one answer whatever the `limit`: 500 people make 273 KB, built in 37 ms
for 20,000 photos on a 24-thread Ryzen AI 9 HX PRO 370. A merge is
undone on the merged person's page; People itself has an undo row only for a
merge that no card shows, such as one whose photos have all left. Photos with
people opens its `object:person` matches.
An unnamed group has an Unnamed person card with a `face:<seed>.<index>` query.
People cards come in order of importance, after Photos with people: each photo
the viewer sees gives a person one point divided by its detected
faces. Ties go by photo count, then card key.
Where the viewer may not see the seed photo, the query names the face that the
card shows instead, so no card names a hidden photo. A named group uses
its `person/<name>` card. The card's `face` names, as `<photo>.<n>`, the
clearest matching face among visible members, the larger one in a tie. The
browser shows it from [`/files/faces/`](#gallery-data), on the card and in the
bar of the person's list. A named card without a face has its covers only.

The title of a person's list sends one ordinary event for all photos of the
list and of the name it had: `removeTag` of each stored spelling of the old
name, then `addTag person/<name>`. A merge of named people finds them by their
recorded faces under the new name. Giving two groups the same name combines
their tag cards. Removing a name from one photo uses `removeTag` with that
stored spelling. Derived names respect stored removals across case spellings.
If two people look alike and share a group, remove the name from the
wrong photos. A copied link to an Unnamed person card names a seed face, and
the link finds whichever group holds that face now. A face in no group matches
by distance. A face the face service has since dropped answers with the photo's
only grouped face, and otherwise with nothing, which the browser explains.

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
Place tags appear in `GET /api/database.json`, but not in the events file,
`GET /api/events.json` or XMP sidecars.

### Trips derive from dates and coordinates once per database generation

[Journeys](go/internal/journeys/journeys.go) finds trips in the base entries.
Home is the configured place named `Home`, else the 0.05° cell with the most
distinct shooting days among located, dated photos. Counting days keeps
one busy shoot from deciding where home is. Measure from the centre of the
winning cell. A photo more than 30 km from home is away. A photo without coordinates is unknown, and a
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
`removeTag` of the old title then misses the new title. With few located photos the
home can be inferred at the longest trip.

The [reload paths](go/cmd/reveries/state.go) apply journey events first, then
person events, then the events file, so a stored `removeTag` of the same
spelling wins. Each journey event has ID `journey/<first member id>` and no
date. Projected entries list it in `appliedEventIds` and keep their
`updated`. Event reloads reuse the journey events of their generation.
Database reloads and external events-file changes derive them again. Journey
tags stay in memory and reach neither the events file, `GET /api/events.json`
nor XMP sidecars. `GET /api/database.json` carries them like every projected
tag. Projection decodes only the entries an event targets. At
100,000 synthetic entries with 250 trips, derivation takes 53.8 ms,
projecting the journey events 596.5 ms and a full database reload 2.65 s on a
host at load 3 (`TestJourneyReloadLatency`, gated on derivation under 1 s).

### Stories are cut from dates, trips and folders when they are asked for

[Stories](go/internal/stories/stories.go) groups the photos the viewer can see.
A search narrows the rows and photos without changing story boundaries or
titles. People and Trips can derive a name from photos outside the viewer's filter.

1. Sort by [ascending date](go/internal/query/order_by.go). A gap over 4 hours
   starts an episode, as in [Select event](packages/webapp/src/list/moments.ts).
2. Keep the episode together. Use a trip tag (`journey/<kind>/<name>`, any case)
   on more than half the photos. Otherwise use an event folder with that majority.
   A folder qualifies if its name contains a letter and its visible photos span
   at most 31 days. Otherwise use the first photo's month.
3. The key is the trip tag, `folder/<path>` or a month such as `2025-05`. The
   title comes from the key alone. Stories run oldest first.
4. A photo with an invalid date or a year below 1000 counts as undated. It joins
   the event-folder story of its first file. The rest form one story per folder,
   by path, after the dated stories.
5. Divide each episode into four equal time intervals. In each, prefer a
   favorite, then the best [cover score](#query-paths), then the middle photo
   among equals. Skip pictures within two minutes of the previous choice.
   Skip photos without previews unless the whole episode lacks them.

The server keeps [story lists](go/cmd/reveries/story_lists.go) in memory
per access state, user and search, on the serving generation. Nothing is written
to disk. The first request builds the list, a ninth list clears the others, and
a new generation starts without lists. A list with a search `notice` serves only
the rows of its screen. The next screen asks the inference service again.

[The rows](go/cmd/reveries/browse_stories.go) come from
`GET /api/suggest.json?browse=stories`, with `q` to narrow them, and the pictures
of one row from `&section=<key>`. A picture opens the viewer in
`(story:"2025-05") order by date asc`, or after a search in
`(story:"2025-05") (dog) order by date asc`. The `story:` key is in the
[query reference](QUERIES.md#stories). For such a query `GET /api/search.json`
answers `story`, the query of the whole story and the name of the search, which
the viewer shows as `dog ×`.

Past the last photo of a story the viewer opens `/after?q=<its query>`, the
[end card](go/cmd/reveries/after_story.go): the same rows, from
`browse=after`, one for each related story. The first matching reason wins.

1. Next story, unless this is the last.
2. With the person in the most photos. Use the latest earlier story with
   them or, failing that, the earliest later one.
3. In the most frequent city, with the same time rule.
4. Same week in another year. Use the latest episode starting in that ISO week.
5. Looks similar. Compare the first picture with other stories' pictures
   and take the best `similar:` match at the [0.5 minimum](go/internal/server/media_query.go).

At 100,000 photos on four cores of a desktop the rows and one row take 1 ms, the
rows of a tag search 2 ms, a story in the viewer 105 ms and the end card 81 ms,
after a first build of about 1 s. The
[latency cases](go/cmd/reveries/search_latency_linux_test.go) bound each Stories
route at 200 ms (`make -C go test-latency`), and the
[memory test](go/cmd/reveries/story_lists_test.go) bounds a kept list at 24 bytes
per photo (`go test ./cmd/reveries -run TestStoryListMemory` in `go/`).

### The slideshow plays any list the stream can show

[`GET /play?q=<query>`](packages/webapp/src/slideshow/Slideshow.tsx) uses
the list's page window. The player requests more when three items remain
and starts at offset 0 after the last. It fetches `GET /api/entry/{id}`
for each slide's `description`, date and place. The caption includes the
position. Videos show their posters. A 1920 px preview can look soft on a 4K TV.

[Search](go/cmd/reveries/search.go) gives every item a `play` time. Start with 4
seconds. Add 4 for the tag `favorite`, in any letter case, and 2 if the photo
has a face, however many. Subtract 3 for a duplicate, a compatible SigLIP vector
with cosine similarity at least 0.9 to the previous item in the whole result.
The first item and incompatible vectors never count as duplicates. The result
ranges from 1 to 10 seconds without clamping. `seconds` remains the video
duration.

`slideshow=1` adds `slideshow: true`. With at least two results it adds a
`transition` for each item.
Each plan gives the previous full ID `from`, effect `id`, `ms`, `seed`,
`amount` and `direction`. The server computes plans for the requested page
using neighbours in the full ordered result. The first transition starts
from the last item. See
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

The browser plays the requested effect. A missing or invalid plan, an unknown
effect or a `from` that differs from the current photo gives a 200 ms crossfade.
No effect exceeds 600 ms. The `play` time starts when the photo is first shown.
While it shows, the photo scales slowly to 97.5% toward the side the plan's
direction names. Pause, a resize and a hidden page settle the effect, and a
hidden page also stops the clock. Only the next preview is loaded ahead.

Outside slideshow mode a search item carries `burst` when the list runs by date, both it and the previous
item are photos taken at most two minutes apart, and the `duplicate` rule holds.
The photo list folds such a run into one tile led by the item with the longest play
time. Totals, paging, the viewer and selection count every photo.

## In-process MCP

[Streamable HTTP](go/cmd/reveries/mcp.go) accepts up to 1 MiB per request.
The stateless server calls the REST handlers directly under the caller's
identity. It returns JSON or a tool error. Use full IDs of 40 lowercase hex digits.

- `search(query)` forwards `q` to the database route and returns entries in result order.
- `get_entry(id)` uses the entry route. Missing, hidden or trashed entries fail.
  Both read tools include relative `previewUrls` and omit the vectors of the entry
  and its `faces`. `search` also omits those of `plugin.inferenceVision`.
- `tag(entry_ids, tag, action)` accepts `add` or `remove`. The server validates
  all IDs before sending one event. Success follows durable append and projection.
- `plugins()` returns the HTTP service catalogue.

MCP offers no resources, source configuration, file deletion, arbitrary event
actions or server filesystem access.

## Query paths

The [query reference](QUERIES.md) defines syntax, ordering, vector identity,
model thresholds, and errors. See [search transforms](go/internal/server/search_query.go),
[query composition](go/internal/server/query_executor.go), and
[ordering](go/internal/query/order_by.go).

`GET /api/suggest.json?browse=home` returns the category strip. Home rejects
`section`, `around` and `offset`. It returns `level: home` and `limit: 0`.
Use `browse=<category>` for `sections` and add `section` for `groups`.
`scope` holds the trimmed query and `count` counts distinct visible matches.
Each group has a complete `query` with the scope, section and group. The
browser sends it unchanged.

Supply `browse`, `section`, `around` and `day` at most once each. Ordinary
sections take a year from 1000 to 9999 or `undated` outside Years. People
also takes `all`, one list over all dates. Users takes a listed username.
Stories uses a [story key](QUERIES.md#stories).
Paged browse takes `offset` from zero and `limit` from 1 to 48, default 12.
People groups use the full row count as the page size. `total` counts rows.
`around` aligns the page to a row key. A missing key gives 404.

### How the gallery picks a cover

Ordinary groups show up to four visible stills from the best eight members.
Rank by score, then newest date, then full ID. Within that order, take
unseen photos first, then photos shown earlier and finally earlier lead
photos. Near duplicates come last. Videos contribute still previews.
People cards use one face. A page of 48 groups can carry up to 192 covers.
The browser keeps up to eight rows active and holds at most 600 list items. See [browse](go/cmd/reveries/browse.go)
and [group cards](go/cmd/reveries/browse_groups.go).

At load time the gallery scores each SigLIP embedding with one linear layer.
Photos without the default model and revision get the average score, zero.
Ridge regression on 3,470 rated AVA photos supplied the [weights](go/cmd/reveries/cover_weights.f32).
In 25 test albums with deliberately poor photos, one of those photos led
4 albums by score and 15 by newest first.

### Similar photos and On this day

`GET /api/suggest.json?browse=similar:<id>` returns up to 24 rows. The photo's
own moment comes first. Other moments follow in [similarity order](QUERIES.md#rank-pictures-by-similarity). A moment is the smallest album or folder with at least
two visible photos, or the calendar day if neither qualifies. Add
`&section=<photo id>` for up to 24 photos starting at that photo.

`browse=years&day=YYYY-MM-DD` puts On this day before the years. The browser
sends its own date. Use `section=day:YYYY-MM-DD` for the cards.

## Extension model

Go features call ordinary functions in the server. It loads neither runtime
`.so` files nor backend JavaScript. An HTTP service needs only a base URL.
The [loader](go/cmd/reveries/cli_plugin.go) takes `extractor.apiServer.url`
first, then each `url` in `pluginManager.plugins`, skipping duplicates.
The CLI and server use this same list and cache descriptors and schemas in
`plugin-services.json` under storage.

### Discovery

All resolved addresses must be loopback, RFC 1918 IPv4 or IPv6 unique-local.
The client dials a checked IP and checks redirects too. Link-local addresses
could expose host services. The same rules apply to inference.

The [loader](go/internal/plugins/service.go) contacts up to eight services
in parallel and registers them in configuration order. Discovery allows five
seconds per service or the configured timeout if shorter. The default request
timeout is 30 seconds. Responses may contain up to 8 MiB.

1. `GET /plugin.json` declares `name`, `version`, `apiVersion` and
   capabilities. API `1.0` accepts major 1 alone or with numeric minor and patch.
2. Each capability declares media types, a file suffix, hooks and field paths.
   `entrySuffix` needs a name ending in `.json` with no path separators.
   [Gallery suffixes](go/internal/plugins/artifacts.go) are reserved.
   Names, capabilities and artifact keys must be unique.
3. Only `extractor` and `database` hooks can run remotely. The server rejects
   `query` and `ui`. Each destination under `plugin` has one owner.
   Equal paths and parent-child overlaps fail with both owners' names.
4. The gallery compiles the JSON Schema from `GET /extract.schema.json?capability=<name>`
   at registration. Schemas cannot load files or URLs. A malformed cache
   triggers fresh discovery.

### Readiness and extraction

Registration and readiness answer different questions. A registered service
keeps its name while it starts. The gallery probes `GET /ready` before
extraction and caches the result for five seconds. A failed request expires it.
The catalogue refreshes expired results on request.

A service missing at startup stays pending, even with a cached descriptor. The
server retries every five seconds while somebody is there, without holding up
gallery readiness or new photos. When it answers, import can fill the gaps. A service whose registration
fails, for example over a name or field another service owns, is left out until
the server restarts. Import, the gallery and the plugin list go on without it. A
`plugin-services.json` that cannot be read or written stops the server. The CLI
can print `DOWN` and exit successfully. Check the service rows.

`POST /extract?capability=<name>` sends the largest stored JPEG preview within
`previewSize`, by default 800 px. The gallery validates the JSON before writing
the artifact. Extraction failures go in the failure manifest. The database
hook copies only declared fields, skipping absent values. The plugin supplies
no mapper code. The gallery itself reads `semantic-embeddings.json`,
`objects.json` and `faces.json` for built-in fields. Ordinary database reads
can use saved results while the service is down.

Settings and `GET /api/plugins.json` work before the first database loads.
They list failed registrations too. Browser URLs omit credentials, query
strings and fragments. A cached descriptor after failed discovery shows a
warning even if readiness succeeds. See Details for versions, hooks and fields.
Use Retry after a failed request or `reveries plugin list --long` for local diagnostics.

## Browser state

The [server](go/cmd/reveries/webapp.go) writes the initial page into `<script id="gallery"
type="application/json">`, and `App.ts` parses it into `window.__homeGallery`
before the first render. The URL owns the query. Matching `window.__homeGallery.searchQuery` and
`searchPage` values seed the first render. React keeps one contiguous loaded
window, appends or prepends pages on scroll, and uses `around` for viewer links.
The viewer fetches the full entry separately. [Browse](packages/webapp/src/browse/useBrowse.ts)
runs at most four requests at once. If an anchor returns 404, the browser
tries the saved offset, then the last page if that offset is past the end.

SSE refreshes the stream at its first visible offset and the viewer around its
current ID. Request cancellation and sequence checks prevent stale responses
from replacing current results. Selection lives in memory and covers only the
loaded window. Closing Edit tags clears selection. A reset drops absent IDs.

For signed-in members, `user` carries the username, display name, follows and
the storage name of the 128 px profile preview while visible. Details links
to `auth/?picture=<id>`. See [screen states](SCREENS.md) for shared pages.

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

A local test describes one build and environment. It cannot confirm deployment.
See the [Makefile](Makefile), [browser suite](tests/e2e/README.md)
and [image tests](scripts/image.mk).

- `make test` runs Go with the race detector, browser utilities and model-free
  Python tests. `make test-components` mounts React controls.
- `make right` runs Go vet, staticcheck and the vulnerability scan, Python
  checks and the webapp type, build and size checks. [Browser limits](scripts/webapp-size.sh)
  are 4,413 handwritten TypeScript and TSX lines and 463,000 shipped JavaScript bytes.
- `make test-all` builds afresh and adds server latency, component tests,
  `make e2e-local` and real model and pipeline tests to the fast suite.
  Allow extra time and memory, media tools and browser dependencies.
- For release, run model and image checks sequentially. `make image-test`
  checks clean shutdown and limits of 512 MiB for the gallery and 3 GiB for inference.
  Check the deployment with `make smoke`.

Go test and analysis use `./...` to include new packages automatically.
[Process tests](go/cmd/reveries/cli_process_test.go) build the executable and
check command output, side effects and exact exit codes. A signal exit fails
an expected nonzero status check.
Fixtures and product rules supply expected IDs, bytes, selections and statuses
independently of the functions under test. Release checks cover fresh and
incremental imports, complete model output, model identity, retrieval quality,
clean images and browser flows without required skips.

`make -C go test-latency` times fifty requests per case through the real routes
without race checks. Of 100,000 synthetic entries, 10,000 have embeddings and
face descriptors. The 95th percentile must stay within 50 ms for search and
suggestions and 200 ms for browse, similar, semantic and slideshow requests.
This measures repeated requests. Peak memory must fit the gallery limit.
Two more cases hold memory: loading 12,000 analysed photos with a face each,
reloading them with one changed and answering with all of them stays within the
gallery limit, and building a database of 4,000 without a running server within
128 MiB. These read and write one entry at a time, and an entry keeps its
vectors only as numbers. A vector whose text differs from Go's spelling, such as
`1e-07`, also stays as text.
The image sets `GOMEMLIMIT` to 400 MiB. Smoke tests allow 250 ms at the 95th
percentile over twenty requests for search and suggestions.

[CI](.github/workflows/build-binary.yml) checks pull requests, pushes to
`master` and `v*` tags. It runs `make bundle` to package and smoke-test the
standalone Linux CLI with browser files, schema, licenses and notices.
