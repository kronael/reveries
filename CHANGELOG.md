# Changelog

## [Unreleased]

To move an existing gallery to this version, follow the
[upgrade steps](INSTALL.md#upgrade).

### Added

- Stories groups trips, event folders and months into rows, oldest first.
  Open a picture, follow the story and choose a related one at the end.
  Stories also works on search results.
- TV remotes can navigate rows, the category strip and the photos of a list,
  such as a person's, with arrows. Escape goes back.
- Browse starts with On this day: photos from today's date in earlier years.
  Similar groups matches by album or moment. Near-identical shots share one
  tile.
- Search reads text in photos. Details shows the words it finds.
  A slider on the right edge scrolls long lists by month. Drag it and the
  photos follow, with the years on its track. It works with a mouse or a
  keyboard too. On a phone only its thumb takes the finger, and holding it
  moves nothing. With a mouse it stays in view and the wheel works over it.
- Configure `places` to tag photos within a radius. Trips uses `Home` as
  its starting point when you define that place.
- Admins can move originals together with RAW, XMP and live-photo files.
  Select event extends selection across gaps of up to four hours.
- Trash keeps photos under their deletion day and original folder at the
  top of the source. Only admins see them. The server deletes them after
  that day ends, 180 days from the move.
- The `hidden` tag hides a photo from everyone except admins, including
  invitees. It drops out of search, albums, counts, downloads and public links.
- People who can see a photo can download the original unless the source
  sets `downloadable: false`. Download as ZIP accepts a search or selection.
  Each opening generates a password such as `tokavi-47`. Use 7-Zip on
  Windows. `/api/zip` accepts POST only.
- Invited users can join and sign in with a fingerprint, face or screen lock.
  Passkeys need `server.auth.usersFile` and an HTTPS `server.publicUrl`.
  Add more in Account. A one-time sign-in link lets someone with a lost
  phone add a passkey or provider to the same account.
- `server.auth.oidc` supports OpenID Connect. Google sign-in checks the
  signed ID token and keeps existing links.
- Admin lists Users, Invites and Links with detail pages. Access compares
  what users see. Invites have an expiry, use count and prepared email.
- A member makes a link to a photo with one tap. It works for ever; tiles set
  it to 1 year, 30 days or 7 days. Its last part can be given a name, which
  gets eight random characters and replaces the old address. It can be shared
  through the phone's share menu, WhatsApp, Facebook, X or email.
- An invite works for 7 days, 30 days, 1 year or for ever, for one person
  unless you allow more. Its name is optional and gets eight random
  characters too.
- An invite also adds photos or admin rights to an account that exists. The
  member opens it, sees what it adds and confirms. A person who is signed out
  signs in first and keeps the invite.
- `clientSecretFile` of a sign-in provider names a file with the client secret,
  so the configuration holds no secret.
- Admins see Invite people to these photos in the Actions of a folder, tag,
  place, date or named person. It opens the invite form with that filter.
- Put back in Trash returns photos to the folders they came from.
- A folder directly in a source may be a link. Its photos stay while its disk is
  away.

### Changed

- A folder with a date at the start of its name reads as a name:
  `20240518_our-trip` is shown as "Our trip, 18 May 2024". Search finds it by
  its words too. The folder on the disk stays as it is.
- In the forms for users and invites, All photos is a box to tick. An empty
  filter is refused, so nobody gets every photo by accident.
- A user with a filter sees no trips: photos they may not see also give a trip
  its name. Raw answers and downloads leave out other people's tags and the
  sidecar files for them too.
- Texts are simpler. Errors say what to do next, Links in Admin names each photo
  by its folder and file, and people show by name. Tool labels is now Names under
  buttons, Debug is Advanced, Same moment is Select event and Show in all photos is Show
  photos around this time.
- Comment stands under a photo in place of Details. Move is Move or delete,
  because Trash is there. Done stays in the first row of the selection bar.
- A folder stands before the folders inside it, and counts say photos everywhere.
- `path:trips` finds the folder with everything in it, also as a filter of a
  user or an invite. `not path:private` shuts out its folders too. **Check your
  users and invites:** a filter `path = trips` now also shows the folders in it.
- The disks can sleep. With no signed-in person for 10 minutes the gallery does
  not read the photos or the data: it no longer walks the folders every second
  or looks at its two data files ten times a second. See
  [Let the disks sleep](INSTALL.md#let-the-disks-sleep).
- The kernel tells the gallery about new files. A network drive, which tells
  nothing, is read at the first visit of a day. Raise
  `fs.inotify.max_user_watches` if the log asks for it.
- A failed import is tried again after 10 seconds, then less and less often.
  A source that cannot be read at start is read later, and the server runs on.
- Old Trash is deleted at start and at most once a day while somebody is there.
- A browser keeps previews for a day. After a right to see a photo is withdrawn,
  a browser that has its preview may show it that long. Signing out clears them
  over HTTPS.
- Refused sign-ins are logged at most once a minute for an address, with their
  count. The inference service writes no line per request.
- A folder the server may not read, such as `lost+found`, is skipped instead of
  stopping the import.
- Trash shows the retention period, a notice after a move and the deletion
  date in Details. Empty Trash says so. Move a photo out to download it.
  The viewer offers only Details there. Move omits Trash as a destination.
- Settings shows Shortcuts for fine pointers. Phones have bottom tabs and
  sheets. The grid fills the width. Comments sit near the top of Details.
- Sort by calls File status changed “Date added”. Lists, years and albums
  default to newest first. Stories run oldest first. Dates use English, such as `12 February 2024` and `March 2022`.
  List titles include single dates (`11 February 2024`), months, years
  (`2024`) and ranges (`1 September 2024 to 6 September 2024`).
- Tags hide `journey/trip/` and `person/` in labels. `@user/garden` reads
  “garden · user”. Type an exact label in Edit tags to add the listed tag.
  Other input stays as typed.
- With the `/vision` service configured, the next import looks for faces in
  older photos again. On 500 public WIDER FACE pictures, detection rose from 55%
  to 68%.
- Album, trip, year and place covers favour higher scores and skip similar
  shots while other choices remain.
- People divides one point per photo among its faces and ranks cards by
  total points. Comparing all faces in a group reduces duplicate cards and
  mixed identities. Cards fill in batches after startup and can change.
  New photos join existing groups.
- Two faces in one photo now always count as two people, so relatives who
  appear together get their own cards.
- People shows a card only for a person with a clear face, turned to the camera,
  and shows the clearest one. Somebody you named keeps their card. Some people
  lose their card. The next import brings this to an existing gallery without
  detecting faces again. Until it ends, People shows the named people only.
- People is one grid of faces over all years, three in a row on a phone,
  instead of rows per year, everyone on one page. The server cuts small face pictures, about 10 KB
  each, so the page loads far less.
- The gallery opens on Photos, with every photo you may see, also after joining
  by an invite. Home is now Browse. Photos, Browse, Search and Settings stand in
  the bar, on a phone at the bottom. Other pages begin their bar with Back. A
  person's bar has their face and their name, or Name this person.
- On a filtered list, Stories moved into Actions, so a phone's bar has room
  for the title.
- Tap a person's name to change it: the new name replaces the old one on all
  their photos. A name that somebody already has is asked about first,
  because it puts both on one card for good.
- The gallery answers a tag or a name before it has written the files beside
  the photos, which goes on in the background. A stop waits for them.
- A name now stays with the person it was given to. Before, one tagged photo
  named everybody on it, so naming a child could name nearly the whole family.
  Names given before repair themselves.
- An empty People page says what it takes to get a card, and a named person
  without a found face shows a photo instead of a grey square.
- A reload keeps your place in a list and in People.
- Merging says 1 of 2 and Merge, and Undo merge is on the merged person's
  page.
- With Debug, Show annotations on, a found face in Details offers Open this
  person, or Find photos with this face.
- A person's link works from any face of that person, and says so when they
  were sorted anew.
- Imports continue during inference outages. Missing fields follow when
  the service answers. Plugin extraction uses full JSON Schema validation
  without loading files or URLs.
- `reveries --version` prints the tagged build version. Put it before a
  command. After a command it fails.
- `server.auth` without users would expose the gallery. Startup rejects
  it unless `server.auth.public.filter` stands without rules or providers.
- `/api/database.json` returns 400 for nonnumeric paging values, `offset`
  below 0 or `limit` below 1. Limits from 1 to 9 work as requested.
- The logo is the ringed fern aura of the author's picture, in black and green.

#### Startup checks

The gallery reports the problem and stops for any of the following.

- A file named by `--config` or `REVERIES_CONFIG` is unreadable, a `.json`
  file contains invalid JSON, YAML has a second document or a key repeats.
- A section or directory has the wrong type, `sources` isn't a list,
  sources share an index or `server.auth` is empty.
- An unknown `{...}` occurs in `sources[].index`, `sources[].excludeFromFile`,
  `storage.dir`, `database.file`, `events.file`, `server.auth.usersFile`
  or `geonames`.
- A command has an unexpected positional argument, an invalid port or
  prefix, or an unsupported `REVERIES_` variable.

### Fixed

- A 4K video or a 48-megapixel HEIC photo needs about 300 MiB to convert, not up
  to 620. Give the gallery container 768 MiB: 512 MiB do not hold a large library
  and such a conversion. One file that is too large no longer stops the import.
- A library of 12,000 analysed photos starts within the 512 MiB of the gallery
  container, where the system killed it before. An import builds the database
  photo by photo, and a reload keeps the photos that did not change.
- A refused or failed move into Trash leaves every photo in its folder, also
  when the selection spans several folders.
- Search ranks names, tags, folders, dates and pictures by relevance.
  A stray quote such as `a"` leaves the cards below intact.
- Browse and search report the first error with line and column or name
  the exceeded limit. Limits on long or deeply nested queries avoid slow searches. Queries accept
  65,536 bytes and 500 conditions, including 32 picture comparisons
  (`semantic:`, `similar:`, `face:` and searched words). Filters listing
  about 300 IDs work again.
- Missing or hidden photo and Similar links say `Photo not found.` once
  without Retry. Other photo, map and tag failures offer Retry.
- Startup errors hide passwords even after a colon without a space or
  with an unquoted leading `*` or `!`.
- A flood of sign-in attempts no longer blocks other people's sign-in. Opening
  an album link preserves an unfiltered member session.
- New video previews omit location. Zoom in Trash uses only the preview.
- Import logs damaged photos and lists them without previews. Other photos
  still appear. `run import` exits 1 and retries damaged files when they
  change. Ctrl-C during the last photo exits 130 and leaves it for the next
  import without recording a failure.
- A source that is empty or not there keeps its photos in the catalogue and
  logs the directory, so a missing mount removes nothing and the server still
  starts.
- Tag and comment writes preserve other programs' XMP tags and descriptions,
  including translations.

### Removed

#### Configuration

- The data path is `/srv/data/reveries`, not `/srv/data/reveries_dev`. Set
  `REVERIES_DATA` to your existing data directory, even if it is still
  `/srv/data/reveries_dev`. In `reveries.config.yml`, replace
  `/srv/data/reveries_dev` with `/srv/data/reveries`, including
  `server.auth.usersFile`. Remove `server.openBrowser`.
- Move `server.auth.users` entries, including `name: password` pairs, to
  `server.auth.usersFile` with `username` and `password`. Give one user
  `admin: true`. Admin and Account can edit the file.
- Replace `type` and `value` in `server.auth.rules` with `- allow: <address>`
  or `- deny: <address>`. Both old authentication forms prevent startup.
- Drop `{key.path}`, `{ENV_VAR}` and arbitrary `{basename(...)}` expansions.
  Paths support `~`, `.`, `./`, `{baseDir}`, `{configDir}` and `{cacheDir}`.
  `sources[].index` also accepts `{basename(dir)}`.
- The gallery stopped searching beside the binary, in hidden files in
  `$HOME` and in `/etc`. See [configuration lookup](INSTALL.md#configuration).
- Replace `configPrefix` with explicit `sources[].index`, `database.file`
  and `events.file` paths.
- Move `extractor.excludes`, `extractor.excludeFromFile`, `database.excludes`
  and `database.excludeFromFile` to `sources[]` or use `.galleryignore`.
- Remove `extractor.image.previewSizes`, `extractor.image.previewQuality`,
  `extractor.video.previewSize`, `extractor.stream.skip`, `extractor.stream.limit`
  and `extractor.apiServer.concurrent`. Built-in values apply.
  `extractor.apiServer.disable` accepts only `textRecognition`.
- Drop `server.key`, `server.cert`, `--key` and `--cert`. Use an HTTPS proxy.
  Replace `server.basePath` and `--base-path` with `server.prefix`,
  `server.publicUrl` or the automatic relative `<base href>`.
- Drop `webapp.sources` and `webapp.format`. Dates use English. Remove
  `webapp.disabled`, `webapp.pages`, `webapp.pages.mediaView` and `?disabled=`.
  Album links are read-only without them.
- Remove `database.maxMemory`, `extractor.stream.printEntry`, `--print-entry`,
  `server.openBrowser`, `--open-browser` and `server.api`. Validation names
  rejected keys.
- Remove `sources[].offline`, `sources[].matcher`, `--matcher` and
  `database.supportedTypes`. Sources are mounted directories. Indexing uses
  size, ctime and inode. The database includes images, raw images and videos.
- GeoNames resolves places offline. Drop `extractor.geoReverse.url`,
  `extractor.geoReverse.addressLanguage`, `--geo-server` and `--geo-address-language`.
- Drop `extractor.useNative` and `--use-native`. Image previews use `ffmpeg`
  and `convert` for HEIC. Video uses the default 720p H.264 MP4 command
  without `extractor.video.{ext,scale,frameRate,maxVideoBitRate,videoEncoder,preset,profile,level,addFfmpegArgs,customFfmpegArgs}`.

#### Commands and services

- `reveries run import` replaces `reveries index`, `index stats`,
  `reveries extract`, `reveries database` and `database remove`. It reports
  counts and fills missing vectors without `scripts/migrate-to-siglip.sh`.
  Exclude photos at the source or move them to Trash.
- Local directories replace `reveries fetch`. Play on TV with `GET /play`
  in a browser in place of `reveries cast`. Running `reveries` alone prints
  `--help`. There is no `reveries interactive`.
- Replace `reveries plugin create`, `pluginManager.dirs` and plain URL
  strings with `- url: ...` under `pluginManager.plugins`. The HTTP response
  from `/api/plugins.json` omits `extensions`.
- Compose dropped the `extraction` profile and `extract` service.
  `reveries` imports directly. The Perl plugin and exclude file in `examples/`
  are gone. Use HTTP plugins and your own `sources[].excludeFromFile`.
- The inference service mounts `/embeddings` and `/vision` with pinned
  models. Drop `INFERENCE_APPS`, `SIGLIP_MODEL`, `OBJECT_MODEL`,
  `FACE_DETECTOR_MODEL`, `FACE_RECOGNIZER_MODEL`, `TEXT_DETECTOR_MODEL`,
  `TEXT_RECOGNIZER_MODEL` and their `_REVISION` variables.
- The gallery handles semantic search internally. Its `POST /text-embed`
  route is gone. Replace `/view/files/`, `/plugins/` and bare `GET /api/sources`
  with `/files/` and `/api/sources/<index>/<file>`.
- Remove `server.remoteConsoleToken`, `--remote-console-token`,
  `POST /api/debug/console` and `remote-console.js`; use browser DevTools and
  server logs. Remove the `file` logger, `logger[].file`, `--log-file` and
  `--log-file-level`; read the console or container log.

#### Flags and environment

Configure `logger`, `server.auth.usersFile`, `server.auth.rules`, `storage.dir`,
`database.file`, `events.file`, `extractor.apiServer` and `server.watchSources`
in the file. Drop `--log-level`, `--log-json-format`, `--user`,
`--ip-whitelist-rule`, `--storage`, `--database`, `--events`, `--api-server`,
`--api-server-timeout` and `run import --watch`.

Use long flags and `plugin list`. Only `-h` survives among short flags such
as `-c`, `-H`, `-p`, `-f` and `-n`. Remove `plugin ls`, `plugin list --json`,
`--print-port`, `--auto-config`, `--index`, `run import --initial`,
`--update`, `--small-files`, `--watch-delay`, `--watch-max-delay`,
`--watch-poll-interval` and `--import-on-start`.

Keep `REVERIES_HOST`, `REVERIES_PORT`, `REVERIES_CONFIG`, `REVERIES_CONFIG_DIR`,
`REVERIES_CACHE_DIR`, `REVERIES_WEBAPP_DIR` and `REVERIES_READY_URL_FILE`.
An unknown nonempty `REVERIES_` variable prevents startup. Move settings from the following variables into the file.

`REVERIES_ADD_LIMITS`, `REVERIES_API_SERVER`,
`REVERIES_API_SERVER_CONCURRENT`, `REVERIES_API_SERVER_TIMEOUT`,
`REVERIES_AUTO_CONFIG`, `REVERIES_BASE_DIR`, `REVERIES_CERT`,
`REVERIES_CHANGES_AFTER`, `REVERIES_CHECKSUM`, `REVERIES_CHECKSUM_FROM`,
`REVERIES_CONCURRENT`, `REVERIES_CONFIG_PREFIX`, `REVERIES_DATABASE`,
`REVERIES_DIRECTORY`, `REVERIES_DRY_RUN`, `REVERIES_EVENTS`,
`REVERIES_EXCLUDE`, `REVERIES_EXCLUDE_FROM_FILE`,
`REVERIES_EXCLUDE_IF_PRESENT`, `REVERIES_FORCE`, `REVERIES_FULL_VERSION`,
`REVERIES_IMPORT_ON_START`, `REVERIES_IMPORT_SOURCES`, `REVERIES_INDEX`,
`REVERIES_INITIAL`, `REVERIES_IP_WHITELIST_RULE`, `REVERIES_JOURNAL`,
`REVERIES_JSON`, `REVERIES_KEEP`, `REVERIES_KEEP_KNOWN`, `REVERIES_KEY`,
`REVERIES_LIMIT`, `REVERIES_LOG_FILE`, `REVERIES_LOG_FILE_LEVEL`,
`REVERIES_LOG_JSON_FORMAT`, `REVERIES_LOG_LEVEL`, `REVERIES_LONG`,
`REVERIES_MAX_FILESIZE`, `REVERIES_PREFIX`, `REVERIES_PRINT_PORT`,
`REVERIES_REMOVE`, `REVERIES_SKIP`, `REVERIES_SMALL_FILES`, `REVERIES_SOURCE`,
`REVERIES_STORAGE`, `REVERIES_UPDATE`, `REVERIES_USER`, `REVERIES_WATCH`,
`REVERIES_WATCH_DELAY`, `REVERIES_WATCH_MAX_DELAY`,
`REVERIES_WATCH_POLL_INTERVAL`, `REVERIES_WATCH_SOURCES`.

## [v0.1.8] — 20261207

> Reveries v0.1.8 — comments, written into the photo's sidecar
>
> Each photo takes comments, and the gallery keeps every photo's tags and comments in its XMP sidecar.
>
> • Comments — signed-in users add a comment under a photo; only the author removes it.
> • Sidecars — each tag or comment change writes the photo's `.xmp` file next to it.
> • Shares — a shared photo shows no comments.
>
> Full notes: https://github.com/kronael/reveries/blob/master/CHANGELOG.md

### Added

- Comments at the end of Details. A comment is a `userAction` event; the server sets `user` and `date`. `removeComment` is allowed only to the author. MCP `get_entry` returns the comments.
- The server writes a photo's XMP sidecar after each accepted tag or comment event: tags in `dc:subject`, comments in `dc:description`, one line per comment. Other fields stay. A failed write is logged and the event still succeeds.

### Changed

- `reveries export meta` writes comments to `dc:description`.

### Fixed

- A sidecar uses the digiKam namespace that exiftool writes, so a removed tag no longer stays in `digiKam:TagsList`.

## [v0.1.7] — 20261206

> Reveries v0.1.7 — place names offline, safer sign-in
>
> Photo places are named from a local GeoNames copy, so coordinates no longer leave the host, and sign-in resists password guessing.
>
> • Places — city, region and country come from GeoNames, downloaded once on the first import.
> • Sign-in — five wrong passwords for a user from one address answer 429 for 15 minutes.
> • Access — a gallery without a public view asks anonymous visitors to sign in.
> • Security headers — every page sends a Content-Security-Policy.
> • Config — a value in the config file is no longer overwritten by a flag default.
>
> Full notes: https://github.com/kronael/reveries/blob/master/CHANGELOG.md

### Changed

- `extractor.geoReverse.url` defaults to empty; place names come from the GeoNames extract in `extractor.geoReverse.geonames` (default `{configDir}/geonames`), downloaded on the first extraction. A city outranks its districts.
- `database.supportedTypes` is a list; `supportedTypes: image` must be written `[image]`.
- The page state is a JSON script block, so the page runs under `script-src 'self'`.
- The Ansible role takes `reveries_trusted_proxies` for `server.auth.trustedProxies`.

### Fixed

- `server.importSources: false` and `watchSources: false` in the config file take effect (RV120).
- A client from an allowed address without credentials gets the sign-in page unless the gallery has a public view (RV174).
- Five wrong passwords for one user from one address answer 429 on Basic and on the account page for 15 minutes (RV176).
- A list of ids that start with a letter parses in linear time (RV179).
- Every response sends `X-Content-Type-Options`, `Referrer-Policy`, `Cross-Origin-Opener-Policy` and `Permissions-Policy`; the page sends a Content-Security-Policy (RV192).

## [v0.1.6] — 20261203

> Reveries v0.1.6 — a cleaner phone layout and faster reloads
>
> Phone screens lose their clipped and doubled controls, and a large library reloads about twice as fast.
>
> • Phones — the slideshow bar fits at 320 px and the viewer tools fit one row.
> • Home — cards in a row show different cover photos; a year's card is named "All of 2026".
> • Shortcuts — each key shows once; touch screens hide the Shortcuts button.
> • Reload — only the photos an event changes are reprocessed.
> • The server keeps watching when a photo folder disappears after start.
>
> Full notes: https://github.com/kronael/reveries/blob/master/CHANGELOG.md

### Fixed

- The phone slideshow bar hides its title and fits every control at 320 px.
- The five viewer tools fit one row on a phone, and opening a panel keeps Details below the photo.
- Cards in one Home row prefer covers that earlier cards do not show; a year's first card is "All of <year>".
- Shortcuts lists each key once; touch screens hide the Shortcuts button.
- Disclosure markers show on "Technical details"; tile hover marks show only where a pointer can hover.
- A phone photo list shows its filter chip only for year, similar and face lists.
- A reload reprocesses only entries that events change (100,000 entries: 6.8 s → 2.7 s).
- The server keeps watching when a source disappears after the startup import.

## [v0.1.5] — 20261130

> Reveries v0.1.5 — a simpler gallery and a livelier slideshow
>
> Photos open fullscreen with details one scroll away, and the slideshow plays transitions between photos.
>
> • Slideshow — scheduled fade, wipe, zoom, aperture and dim effects, plus a slow drift on each photo.
> • Viewer — the photo fills the screen; scroll down for date, place, files and tags.
> • Keys — `p` plays a slideshow from any list, `?` lists every key on the current screen.
> • Trips — trips away from home appear in Trips by themselves, from photo dates and GPS.
> • Albums with several photos show a four-photo mosaic cover.
> • Security — the Go build uses 1.27.4, which fixes a net/http vulnerability in 1.27.3.
>
> Full notes: https://github.com/kronael/reveries/blob/master/CHANGELOG.md

### Added

- The slideshow plays a server-chosen transition between photos: mostly quiet, stronger on scene changes.
- Each slideshow photo drifts slowly while it shows; Animations off or reduced motion turns it off.
- `p` starts the slideshow wherever Play shows; `?` and Shortcuts in the Home menu list the keys.
- Trips lists journeys derived from dates and GPS (`journey/trip/<place> <month year>`), stored nowhere.
- Group cards show up to four covers; People cards keep one face.
- Every list has a server-made title, the same after a reload as from its card.

### Changed

- The viewer shows the photo fullscreen; Details is a column below it on every screen size. The Info panel is gone.
- Repeated search and suggest answers come from a per-generation cache keyed by the user's access.
- The gallery has no browse or viewer animations; WebGL serves only the slideshow.
- The webapp no longer uses react-router; Home under a path prefix is `/<prefix>/`.
- Security: the Go build and image use Go 1.27.4, fixing GO-2026-6859 in net/http.

## [v0.1.4] — 20261025

> Reveries v0.1.4 — years on Home, automatic People, personal tags and album links
>
> Home shows year rows with each year's albums. People groups faces without names.
>
> • People groups faces automatically; a person tag on one photo names the whole group.
> • A tag named `@<user>/<name>` is personal; others see it after they follow that user on Users.
> • An admin can send a read-only link that opens one album without an account.
> • A photo list downloads its originals as one zip.

### Added

- The Tag panel's Only for me makes a tag yours.
- Users lists each user with their picture and tags; Show their tags follows a user.
- A tag named `@<user>/<name>` belongs to that user and shows to others only after they follow the user.
- The demo set includes three recurring astronauts, a shared photo, and two strangers for automatic People.
- People cards show a face; Name this person names a face group.
- People groups faces automatically, with Unnamed person cards and face covers.
- A person tag on one photo names its face group.
- `make bundle` packages the standalone Linux CLI and checks it outside the checkout.
- Admins can create and remove album share links for filtered users without admin access.
- An admin can send a share link that opens one album, read-only, without an account.
- `/api/zip?q=` downloads a query's originals as one zip.
- A photo list's Actions offer Download album.

### Changed

- The guides explain automatic People groups, personal tags and following users.
- The webapp's shipped JavaScript limit is 452000 bytes; the source limit stays 3500 lines.
- Cards in a year row sort by their newest photo, newest first.
- Home shows year rows, newest year on top, with each year's albums newest first. Search results on Home stay a photo grid.
- The installation guide explains how GPS fills Places and how to disable address lookups.
- Deployment and test instructions use example.com addresses.
- Deployment requires a public URL from inventory or an external vars file; owner and group defaults are `reveries`.
- Users section rows carry no query; each user's tag cards carry their own.
- Usernames must differ in more than letter case; startup and saves reject `alice` next to `Alice`.

### Fixed

- Revoking a share link ends its sessions before the change takes effect, so no session keeps write access.
- A share viewer can sign out from Settings.
- People preserves a user's removal of a person tag.
- The Users follow switch keeps its state after leaving and returning to Users.
- The follow switch shows its new state at once.
- Share viewers get no Users category.
- Albums count only photos with a tag the user can see.
- Name this person appears only for a face query, not for `face:` inside a quoted tag.
- Removing `person/ Anna` also removes the derived `person/Anna`.
- `make bundle` packages only the current build's assets and removes its temporary directories.

## [v0.1.3] — 20261022

> Reveries v0.1.3 — viewer controls, browser caching and licensed demos
>
> The viewer keeps photo tools open. Browser Back and Escape return to the preceding view.
>
> • Swipe up or scroll down for Details; swipe down to close a panel or go back.
> • Storage files revalidate with an ETag, and hashed browser assets cache for a year.
> • `make demo-set` builds licensed demo media; `make test-demo` checks import, models and browser tasks.
> • The server accepts any Host header, with gallery access controlled by sign-in and user filters.
> • Security: the Go build uses 1.27.3, which fixes a crypto/x509 vulnerability in 1.27.2.
> • Breaking: `/ready` hides error text, `//x` gets 404, and import rejects sources that share an index.
> • Breaking: the inference image reads `UVICORN_HOST` and `UVICORN_PORT`, not `PORT`.

### Added

- In the viewer, swipe up or scroll down to open Details, and swipe down to close a panel or go back.
- The viewer shows Previous and Next on touch screens.
- `make demo-set` builds a licensed demo gallery from verified media, and `make test-demo` checks import, real models, browser tasks and restart persistence.
- The viewer bar has Play slideshow.
- Home has Select photos when editing is allowed.
- `reveries <command> --help` lists the options. `reveries storage` and `reveries run` name their subcommands.
- A configuration file can use YAML merge keys (`<<`). A key set in the file wins over a merged one.
- A search that needs over 50,000 parse states gets 400 `query too complex`, over HTTP and MCP.
- `/api/database.json` answers 400 to `q[]`, `q[0]` and `q[x]`.
- `POST /text-embed` answers 415 to a bad charset or encoding.

### Changed

- Folder cards in Albums and Years show their full relative paths.
- The viewer keeps Edit tags, Details, Similar, Download and Copy link in an open toolbox; Tool labels in Settings controls the visible names.
- The bar offers Home; browser Back, or Escape in the viewer and slideshow, goes back.
- The server accepts any Host header; sign-in and user filters control gallery access.
- Face extraction skips crops and descriptors for detections below the gallery's 0.7 score cutoff.
- Browsers cache content-hashed webapp assets for a year.
- Fit-size views use previews; zoomed photos can load permitted originals.
- Storage files use `no-cache` and an ETag from size and modification time; unchanged files return 304 after validation.
- **Upgrade:** storage responses cached before the upgrade can remain fresh for two days.
- The development gallery is served through two nginx proxies.
- **Breaking:** `/ready` answers 503 `{"status":"reload failed"}` and logs the error. It no longer sends the error text.
- **Breaking:** a request path that cleaning would change, such as `//x`, gets 404 instead of a redirect.
- **Breaking:** `reveries run import` checks the configuration, and it rejects two sources that share an index file before it writes.
- **Breaking:** the inference image reads `UVICORN_HOST` and `UVICORN_PORT`, default `127.0.0.1` and 49180, and its health check reads `UVICORN_PORT`. The image no longer reads `PORT` and no longer takes the `--port` argument. `config.py` still reads `PORT`.
- A new storage file gets the mode that the umask allows. A rewrite keeps the mode and clears the world-write bit. `users.yml` stays 0600.
- **Upgrade:** a storage file that v0.1.2 wrote and Reveries has not rewritten keeps its mode, which can be 0666. Run `chmod -R o-w <storageDir>` to clear the world-write bit of these files.
- The gallery image health check reads `REVERIES_PORT`, default 49179, and the compose health checks come from the images.
- HTTP shutdown waits at most 5 seconds. The server closes a connection idle for 120 seconds, and a request that takes over 60 seconds to arrive. Event streams stay open.
- `--log-level warn` and `error` show failures.
- A command-line option takes precedence over its environment variable.
- The extractor sends the largest preview of 800 px or less to services.
- Extractor excludes match like gitignore.
- Video transcoding has no tool timeout.
- Groups within a section use distinct covers.
- `!=` on `iso`, `width`, `height`, `latitude`, `longitude` and `duration` matches an entry with no value.
- Icon buttons show their names on hover.
- Tab stops once per photo.
- The bar and browser tab name the current page.
- The slideshow bar holds Previous, Pause or Play, Next and Open.
- Inference decodes images off the event loop and admits one image per model.
- Object detection keeps the 20 best objects.
- Face detection finds more faces in group photos.
- Container `memswap_limit` equals `mem_limit`.

### Fixed

- Video duration labels read ExifTool values such as `5.00 s` as seconds.
- Images built with tracked changes include `-dirty` in their source commit label.
- Image tests name timed-out Docker commands, retain container logs and honor the inference request timeout.
- New extraction failure reports follow the umask.
- Live streams refresh when another process appends an event just before a tag save.
- Event merges accept empty files; appends preserve symlinks and bind mounts, and reads use the locked handle.
- Warnings about filenames that are not valid UTF-8 use the configured logger during imports.
- Refused named credentials use the error logger.
- Text-embedding failures use the error logger.
- Indexing skips disappearing subdirectories.
- The watcher suppresses repeated scan errors until the error changes or a scan succeeds.
- Page routes reject bracketed search parameters such as `q[]`, `q[0]` and `q[x]` with HTTP 400.
- Leaving the viewer closes its tag editor.
- Typing in the phone tag editor keeps the sheet at half height.
- A paused slideshow stays paused after Open and a return through Escape or browser Back.
- A failed photo-details request offers Retry.
- Home Settings can reopen failed tag changes.
- An empty search or list has no Play button.
- **Security:** the Go build uses 1.27.3, which fixes the `crypto/x509` standard library vulnerability that `govulncheck` reports in 1.27.2.
- Escape and browser Back from the viewer restore the last photo viewed.
- PageDown, Space, Home and End scroll the grid.
- Viewer keys work beside panels and after clicking an arrow.
- The slideshow handles Escape and arrows while a button has focus.
- An unknown photo shows the server's message.
- A category the gallery does not offer goes Home.
- A refused tag change shows the server's message.
- Closing the viewer without stepping keeps the grid scroll.
- A symlinked source directory indexes its target.
- The index skips files that vanish or have a non-UTF-8 name.
- An empty `events.db` loads as no events.
- A save by the server itself does not reload the database.
- A failed watched import removes its journals, logs at error level and retries.
- Storage purge removes write temporaries at least one hour old.
- A semantic term in a user or public filter fails at load.
- An `extractor.apiServer.timeout` of 0 means 30 seconds, and a negative value fails.
- `bytes=-0` gets HTTP 416.
- `--remote-console-token` enables the debug route.
- Scoped plugin dependencies resolve.
- Inference accepts MPO image files.
- Inference accepts media types with any letter case.
- Inference routing errors use the `error` object with `code` and `message` fields.

## [v0.1.2] — 20261018

> Reveries v0.1.2 — sign-in, admin page and slideshow
>
> Users sign in and see the photos their filter allows, an admin manages them on one page, and lists play as slideshows.
>
> • Sign in with a password, or with Google or Facebook through an admin's invite link.
> • The admin page adds users, sets their filters and shows which photos each one sees.
> • The account page sets your name, your picture from any photo you see, and your password.
> • The slideshow plays Home, search results or any group, and works by touch.
> • Breaking: one inference app serves `/embeddings` and `/vision` on port 49180.
>
> Full notes: CHANGELOG.md

### Added

- Users live in `server.auth.usersFile`, and the admin page at `/admin/` manages them.
- Google and Facebook sign-in use `server.auth.google`, `server.auth.facebook` and invite links.
- The 401 body is a sign-in page with a link per provider and a Basic link.
- The account page at `/auth/` sets a name, a picture and a password, and signs out.
- The slideshow at `/play?q=` plays any photo list.
- Every search item carries `play`, a play time of 1 to 10 seconds.
- `server.auth.trustedProxies` names the proxies whose `X-Forwarded-For` header is read.
- Home continues into the photo stream after the categories.
- `INFERENCE_APPS` selects the inference sub-apps to mount, `embeddings,vision` by default.
- The Ansible role requires sign-in and needs `reveries_admin_password_hash` on the first apply.
- CI publishes the `ghcr.io/kronael/reveries` and `ghcr.io/kronael/reveries-inference` images.

### Changed

- **Breaking:** one inference app on port 49180 mounts `/embeddings` and `/vision`.
- **Breaking:** `extractor.apiServer.url` must end in `/embeddings`.
- **Breaking:** the vision plugin URL must end in `/vision`.
- **Breaking:** port 49181 and the separate embeddings and vision services are gone.
- **Breaking:** the inference container limit is 3 GiB, where each service had 2 GiB.
- **Breaking:** with users and no `server.auth.public.filter`, an allowed address sees no entry (RV174).
- **Breaking:** only a peer in `server.auth.trustedProxies` may set `X-Forwarded-For`.
- **Breaking:** a `Host` other than the `server.publicUrl` host, `localhost` or an IP gets 421.
- **Breaking:** `server.publicUrl` must be an absolute http or https URL.
- **Breaking:** the server sends no CORS headers, and a cross-origin write to a gated route is 403.
- **Breaking:** `POST /api/events` needs `application/json`.
- The gate checks the session, then Basic credentials, then the address rules.
- With users, `/files` and `/api/sources` answer `Cache-Control: private`.
- With users, `/api/sources` also sends `nosniff` and `Content-Disposition: attachment`.
- Face detection runs on an image shrunk to about 1280 px, and descriptors use the original pixels.
- Counts, dates and sizes read as text, and search suggestions are one-line chips.
- Every screen has one content column and one scroll root, and the viewer bar overlays the photo.

### Fixed

- A filtered user no longer reaches the files, originals, tags or events of a hidden entry (RV83).
- A hidden event leaves the event list and stream, and a tag write needs every target visible.
- A forged `X-Forwarded-For` no longer opens the gate (RV89).
- A wrong user name from an allowed address stays anonymous (RV104).
- A filter or query with an expression nothing serves fails instead of matching every entry (RV92).
- A password with a colon signs in (RV132), and refusal logs quote the user name (RV133).
- `reveries server --user` and `--ip-whitelist-rule` start (RV94).
- A search `around` naming a missing or hidden entry answers the page at `offset`, not 404.
- The sign-in return path refuses control characters and any path over 2048 characters.
- At most 1000 provider sign-ins wait at once for 10 minutes, and the next start gets 503.
- `server.auth.trustedProxies` refuses `all`.
- A sign-in provider needs an https `server.publicUrl`, because its cookies are Secure.
- An open event stream ends when its user's access changes.
- The Search shortcut restores the results and draft, and a resized rail keeps its group.
- A tag named `experience/` with no album name shows as a tag.
- A malformed date shows as written instead of throwing.

## [v0.1.1] — 20261014

> Reveries v0.1.1 — native pipeline and plain browsing
>
> Browse real year, person, and trip groups, search from Home, and run the photo pipeline with the native Go CLI.
>
> • Native import and serving cover indexing, extraction, database, plugins, and local search.
> • Server pages keep search and group browsing out of a full browser catalogue.
> • Plain category rails preserve Home, Return, and photo positions; annotations default off.
> • Vitest and GitHub workflows check the browser, runtime images, and inference services.
> • Runtime limits are 512 MiB for the gallery and 2 GiB for each inference profile.
>
> Full notes: CHANGELOG.md

### Added

- Product references cover browser routes, tasks, queries, source builds, inference setup and
  operator workflows.
- Licensed desktop/mobile reference captures and an architecture diagram accompany the product
  references.
- Native Go CLI and service run index → extract → database → server, with HTTP inference and
  plugins.
- Server-paged search, suggestions, individual entries, durable tags, and four MCP tools support the
  browser.
- V1 shows supported year, person, trip, place, and album groups through vertical sections and
  horizontal rails.
- People and Trips use supplied person/journey tags. Automatic grouping remains deferred.
- Home search and separate Home/Return actions preserve query drafts, photo anchors, and rail
  positions.
- Annotations and retained animations default off; Settings provides both switches. V1 uses plain
  photos and has no WebGL.

### Changed

- Vitest browser projects and GitHub verification workflows cover component and native browser
  behavior.
- Runtime limits are 512 MiB for the gallery and 2 GiB per inference profile, with a 400 MiB Go heap
  target.
- Reveries uses GPL-3.0-only and retains the full HomeGallery MIT notice and Sebastian Felis (xemle)
  <sebastian@silef.de> attribution.
- **Breaking:** use the `reveries` executable and `reveries.config.yml` or `.json`. Rename
  `GALLERY_*` variables to `REVERIES_*`, including `REVERIES_CONFIG` and `REVERIES_CONFIG_DIR`.
- **Breaking:** full-catalogue browser bootstrap, tree routes, static export, and collection
  routes/writes are retired.
- The closed schema rejects `server.api.tree` and `pluginManager.disabled`. Remove the retired
  offline deployment flag.
- Historical collection event JSON remains readable. Tags and exact directories supply supported
  grouping.
- HomeGallery persisted formats and `@home-gallery/webapp` remain supported. CLI compatibility
  version stays `1.20.0`.

### Operator note

- **Critical open risks:** RV89 permits spoofed forwarded-IP authentication bypass. RV92 permits
  unsupported queries to match every entry, including destructive operations and access filters.
- RV107 can corrupt imports when sources share an index. RV120 ignores configured source lifecycle
  flags, and RV121 permits duplicate importers.
- RV122 leaves swap uncapped. RV169 retains five search/suggestion latency failures. See BUGS.md for
  these and other open defects.
- Final 100,000-entry browse cases and peak RSS pass their existing bounds. BUGS.md RV169 owns the
  measurements.

### Verification

- Final source passes 92 mounted browser tests, four headed Chromium/native flows, types and build.
  It uses 2756 handwritten lines and 442126 JavaScript bytes; independent review closes all V1
  holds.
- Real vision, SigLIP and the fresh 176-photo native pipeline pass; each inference profile stays
  below 2 GiB. Go vet/staticcheck/govulncheck and Python analysis pass.
- Required make test-all stops on the five accepted RV169 latency failures; no assertion is
  weakened.
- Images built from `3f43cac` pass gallery and both inference-profile contracts. Deployment uses
  exact image IDs; a repeat apply changes nothing. Public smoke passes before and after restart.
- The release includes the Home Search smoke-flow correction. Runtime build inputs match `3f43cac`.
  Component versions are webapp 1.0.1 and inference 0.1.1.

## [v0.1.0] — 20261002

> Reveries v0.1.0 — first checkpoint, one line
>
> The first tagged Reveries checkpoint: a small Go server for the HomeGallery browser, plugins as web services, and local photo search.
>
> • A 14.7MB Go binary serves the gallery; its database and previews match the Node server byte for byte.
> • Type "a dog" and get the dog: local SigLIP search works on the TypeScript server.
> • Plugins are HTTP services in any language, registered by URL alone — a Perl example ships.
> • A mistyped config key now stops the gallery instead of being silently ignored.
>
> Full notes: CHANGELOG.md

### Added

- Go gallery server (`go/cmd/gallery`): webapp, database, storage files, events,
  health and readiness, shipped as a distroless image (`Dockerfile.gallery`).
- Semantic text-to-image search on SigLIP embeddings: `q=semantic:<text>` in the
  browser and the query API of the TypeScript server, with a 0.05 cutoff
  derived from measured scores.
- Python FastAPI inference services in `inference-api/`, replacing the Node ML
  API: embeddings, and objects plus faces, as two separate services.
- Plugin services: `pluginManager.plugins: [{url}]`, discovery through
  `GET /plugin.json`, per-plugin failure manifests, `GET /api/plugins.json` and
  `gallery plugin list`.
- Nondestructive migration to SigLIP that keeps legacy embeddings
  (`scripts/migrate-to-siglip.sh`).

### Changed

- **Breaking:** the configuration schema is closed. An unknown or mistyped key
  now fails the load with exit 1 (`/database: unknown key 'filee'`).
- **Breaking:** `ml-api/` is now `inference-api/`, and its image is
  `reveries-inference-api:local`. It runs as two services, embeddings and
  vision.
- Compose serves the Go image beside the inference services.

### Fixed

- Source file route refused paths outside the source directory (path
  traversal).
- The gallery entry point and server start from a plain install (missing
  logger and body-parser dependencies).
- The image builds again (the pinned Node base tag did not exist).
- The inference service starts: SentencePiece, Torchvision and timm backbone
  dependencies resolved and cached in the image.
- Semantic search returned nothing in the browser (0.5 cutoff) and the whole
  library on the server (plugin registered only in the browser).

### Operator note

**Security:** the Go server enforces no authentication. It ignores
`server.auth` users and rules (BUGS.md RV65), so keep it on a trusted network.

**Security:** `govulncheck` reports five standard library vulnerabilities in
the go1.25.12 toolchain (fixed in go1.25.13), and the image builds with Go
1.27rc2, which the scan cannot check (RV67).

The Go server is not at parity with the TypeScript server: it has no search
(RV64) and lacks four API routes (RV66). Index, extract and database build still
need the TypeScript CLI.

Not verified on this host: `make test-all` and the image tests, which need more
memory than the host has (project `CLAUDE.md`). Known open defects: extraction
exits 0 when every inference call fails (RV32, RV55), and INSTALL.md still
serves the Node image (RV47).
