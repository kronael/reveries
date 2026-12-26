# Changelog

## [Unreleased]

### Added

- Stories shows each trip, event folder or month as a row of pictures, oldest first: open one, step through it and go on to a related one. It works on a search too, and with a TV remote.
- The arrow keys walk every screen with rows and its category strip, and Escape goes back, so a
  TV remote can use Home.
- Passkeys: an invited person joins with a fingerprint, face or screen lock and signs in the same way, without a password or another company. Account adds more passkeys. They need `server.auth.usersFile` and an https `server.publicUrl`.
- An admin makes a one-time sign-in link for a user who lost their phone. It opens the same
  account and takes a new passkey or a provider account.
- The tag `hidden` shows a photo to admins only: it leaves search, albums, counts, downloads, invited accounts, album links and public photo links.
- `server.auth.oidc` adds a sign-in button for any OpenID Connect issuer. Google sign-in now checks Google's signed ID token; linked Google accounts stay linked.
- Admin is a console: Users, Invites, Links and Access, each with a list and a page per item.
- Invites have an end, a number of uses and an email text. Their link is random; a name you choose gets eight random characters.
- A member shares one photo by its own link, with a chosen name and end, through the phone's share menu, WhatsApp, Facebook, X or email.
- Similar shows lanes built from one photo: each similar photo with the rest of its album or moment. Home starts with On this day.
- Near-identical shots of one moment show as one tile.
- Text inside photos is found by search and shown in Details.
- A slider on the right edge scrolls long lists by month.
- `places` in the configuration: photos within a place's radius get its name as a tag, and a place named `Home` is the home point of Trips.
- Move in the selection bar: an admin moves the selected originals into a folder, with their RAW, XMP and live-photo files. Same moment extends a selection over gaps of at most four hours.
- Trash: a folder the gallery makes at the top of the source. Only admins see its photos, where each photo keeps its folder below its last day, 180 days ahead. The server deletes it when that day is over.
- Everyone who sees a photo can download its original; `downloadable: false` on a source turns that off.
- Download as ZIP works for a search and for selected photos, and 7-Zip opens the archive on Windows. Every archive has a password that is easy to type, such as `tokavi-47`. The Download panel makes a new one each time it opens. `/api/zip` takes POST only.

### Changed

- Trash says that it deletes: the notice after a move, the Trash screen and Details say when. An empty Trash says so.
- Settings offers Shortcuts only where the pointer is not a finger.
- Sort by calls the time a file arrived or was moved `Date added`, not `File status changed`.
- A link to a photo that is gone or hidden, its Similar link too, says `Photo not found.` once, without Retry.
- Dates and months are written one way, in English: `12 February 2024`, `March 2022`. A list of one day, month or year is titled that way, such as `11 February 2024` and `2024`, and a range of days, such as the one a map opens, `1 September 2024 to 6 September 2024`.
- A tag has one name: a trip or a person shows without its `journey/trip/` or `person/` part, and `@babi/Zahrada` as `Zahrada · babi`. In Edit tags a listed tag typed as it reads, such as a trip's or a person's name, adds that tag; anything else is stored as typed.
- A photo in Trash offers Details and Move only: the tools the server refuses there, Download among them, are gone. Move it out of Trash to download it; Move does not offer Trash again.
- Finds many more faces, and looks at older photos again in the background (on 500 public WIDER FACE pictures: 68% of the faces instead of 55%).
- Album, trip, year and place cards show their best photos instead of their newest, and skip near-identical shots while there are others.
- Lists run from the oldest photo to the newest.
- People cards come in order of importance, not of date: a photo gives each person in it one point shared by its faces.
- People compares a face with all faces of a person, not with one. One person gets fewer cards and two people share one far less often. New photos join the existing cards. After a start the cards fill up in small steps while the gallery is in use, and they can differ from before.
- The phone has a bottom tab bar and bottom sheets. The photo grid fills the width, and comments come first in Details.
- Photos import while the inference service is down; its fields follow when it answers.
- A plugin's extraction schema is now checked by the full JSON Schema rules and may not load a file or a URL.
- `reveries --version` prints the version of a tagged build.
- A configuration with `server.auth` but no users stops the server, because it would be open to everyone; only `server.auth.public.filter` without rules or a sign-in provider starts without users.
- `/api/database.json` answers 400 to an `offset` or `limit` that is not a number, to an `offset` below 0 and to a `limit` below 1. A `limit` from 1 to 9 gives that many entries.
- The gallery stops at start instead of guessing, and names what is wrong: a configuration file named by `--config` or `REVERIES_CONFIG` that cannot be read, a `.json` file that is not JSON, a second YAML document, a key written twice, a section or directory key of the wrong type, `sources` that is no list, an empty `server.auth`, an unknown `{...}` in `sources[].index`, `sources[].excludeFromFile`, `storage.dir`, `database.file`, `events.file`, `server.auth.usersFile` or `geonames`, two sources with one index, an argument that is not a flag, a bad port or prefix, or a `REVERIES_` variable it does not read.
- `reveries --version` comes before a command; after one it fails.
- The logo is the ringed fern aura of the author's picture, in black and green.

### Fixed

- Search finds names, tags, folders, dates and pictures, best matches first.
- A password that starts with `*` or `!` without quotes, or that follows its colon without a space, is no longer printed by the start error.
- A flood of sign-in attempts no longer blocks other people's sign-in.
- An album link no longer ends a member's own session.
- A photo, tag change or map that fails to load says so and offers Retry.
- New video previews carry no location.
- A long or deeply nested search no longer takes tens of seconds. A query may be 65,536 bytes long and have 500 conditions, 32 of which may compare pictures (`semantic:`, `similar:`, `face:` and searched words), so a user filter that lists some 300 ids loads again.
- A damaged photo no longer stops the import: the other photos appear, the damaged one appears without a preview, the log names it and `run import` exits with 1. It is read again when the file changes.
- A `.json` settings file with a key written twice stops the start, as a YAML file does.
- A tag or comment change keeps what other programs wrote into the photo's sidecar: their description, their description in other languages and their tags.
- A query that cannot be read says what is wrong: the first mistake with its line and column, or the limit it passes. Browse and search show the same sentence.
- A source disk that is not mounted no longer takes its photos out of the gallery: a source folder that holds nothing at all keeps them, and the log names it.
- Zoom on a photo in Trash stays at the preview instead of asking for the original the server refuses.
- Ctrl-C during the last photo of an import exits 130 and no longer records that photo as failed; the next import reads it.
- A search with a stray quote, such as `a"`, no longer breaks the cards under it.

### Removed

- Users written in the configuration under `server.auth.users`, also as `name: password` pairs — put them into the file named by `server.auth.usersFile`, each with `username` and `password`, and give one of them `admin: true`; the gallery does not start with the old key. The Admin and Account pages can now always be edited.
- A rule in `server.auth.rules` written with `type` and `value` — write `- allow: <address>` or `- deny: <address>`; the gallery does not start with the old form.
- `{key.path}`, `{ENV_VAR}` and `{basename(...)}` in the configuration — a path may start with `~`, `.` or `./` and use `{baseDir}`, `{configDir}` and `{cacheDir}`; `sources[].index` may use `{basename(dir)}`.
- The configuration search beside the program, in hidden files in `$HOME` and in `/etc` — `--config` or `REVERIES_CONFIG` names the file; without them `REVERIES_CONFIG_DIR`, the working directory, and `~/.config/reveries` are searched.
- The flags `--log-level`, `--log-json-format`, `--user`, `--ip-whitelist-rule`, `--storage`, `--database`, `--events`, `--api-server`, `--api-server-timeout` and `run import --watch` — write `logger`, `server.auth.usersFile`, `server.auth.rules`, `storage.dir`, `database.file`, `events.file`, `extractor.apiServer` and `server.watchSources` in the configuration.
- The flags `--print-port`, `--auto-config`, `--index`, `plugin list --json`, `run import --initial`, `--update`, `--small-files`, `--watch-delay`, `--watch-max-delay`, `--watch-poll-interval` and `--import-on-start`, every short flag but `-h` (`-c`, `-H`, `-p`, `-f`, `-n` and the others) and `plugin ls` — use the long flags and `plugin list`.
- The variables `REVERIES_ADD_LIMITS`, `REVERIES_API_SERVER`, `REVERIES_API_SERVER_CONCURRENT`, `REVERIES_API_SERVER_TIMEOUT`, `REVERIES_AUTO_CONFIG`, `REVERIES_BASE_DIR`, `REVERIES_CERT`, `REVERIES_CHANGES_AFTER`, `REVERIES_CHECKSUM`, `REVERIES_CHECKSUM_FROM`, `REVERIES_CONCURRENT`, `REVERIES_CONFIG_PREFIX`, `REVERIES_DATABASE`, `REVERIES_DIRECTORY`, `REVERIES_DRY_RUN`, `REVERIES_EVENTS`, `REVERIES_EXCLUDE`, `REVERIES_EXCLUDE_FROM_FILE`, `REVERIES_EXCLUDE_IF_PRESENT`, `REVERIES_FORCE`, `REVERIES_FULL_VERSION`, `REVERIES_IMPORT_ON_START`, `REVERIES_IMPORT_SOURCES`, `REVERIES_INDEX`, `REVERIES_INITIAL`, `REVERIES_IP_WHITELIST_RULE`, `REVERIES_JOURNAL`, `REVERIES_JSON`, `REVERIES_KEEP`, `REVERIES_KEEP_KNOWN`, `REVERIES_KEY`, `REVERIES_LIMIT`, `REVERIES_LOG_FILE`, `REVERIES_LOG_FILE_LEVEL`, `REVERIES_LOG_JSON_FORMAT`, `REVERIES_LOG_LEVEL`, `REVERIES_LONG`, `REVERIES_MAX_FILESIZE`, `REVERIES_PREFIX`, `REVERIES_PRINT_PORT`, `REVERIES_REMOVE`, `REVERIES_SKIP`, `REVERIES_SMALL_FILES`, `REVERIES_SOURCE`, `REVERIES_STORAGE`, `REVERIES_UPDATE`, `REVERIES_USER`, `REVERIES_WATCH`, `REVERIES_WATCH_DELAY`, `REVERIES_WATCH_MAX_DELAY`, `REVERIES_WATCH_POLL_INTERVAL`, `REVERIES_WATCH_SOURCES` and every other `REVERIES_` name the program does not know — the gallery does not start with one of them set; write the setting in the configuration file. `REVERIES_HOST`, `REVERIES_PORT`, `REVERIES_CONFIG`, `REVERIES_CONFIG_DIR`, `REVERIES_CACHE_DIR` and `REVERIES_WEBAPP_DIR` stay.
- `configPrefix` — write the file names in `sources[].index`, `database.file` and `events.file`.
- `reveries index` (with `index stats`), `reveries extract` and `reveries database` (with `database remove`) — `reveries run import` reads, extracts and builds the database, and prints the counts. To drop photos, move them to Trash or exclude them on their source.
- `extractor.excludes`, `extractor.excludeFromFile`, `database.excludes` and `database.excludeFromFile` — set them on `sources[]`, or put `.galleryignore` in a folder.
- `extractor.image.previewSizes`, `extractor.image.previewQuality`, `extractor.video.previewSize`, `extractor.stream.skip`, `extractor.stream.limit` and `extractor.apiServer.concurrent` — the built-in values apply.
- `extractor.apiServer.disable` takes `textRecognition` only — remove any other name.
- `server.key` and `server.cert` (`--key`, `--cert`) — put a reverse proxy in front for HTTPS.
- `webapp.sources` — remove it.
- A plain URL string in `pluginManager.plugins` — write `- url: ...`.
- The `file` logger (`logger[].file`, `--log-file`, `--log-file-level`) — read the log from the console or the container.
- `/api/plugins.json` no longer lists `extensions`.
- The Compose profile `extraction` and its `extract` service — the `reveries` service imports by itself.
- `examples/`, a Perl plugin and an exclude file — `pluginManager.plugins` takes any HTTP plugin, and `sources[].excludeFromFile` takes your own file.
- `INFERENCE_APPS`, `SIGLIP_MODEL`, `OBJECT_MODEL`, `FACE_DETECTOR_MODEL`, `FACE_RECOGNIZER_MODEL`, `TEXT_DETECTOR_MODEL`, `TEXT_RECOGNIZER_MODEL` and their `_REVISION` variables — the inference service serves `/embeddings` and `/vision` with the pinned models it ships.
- `reveries fetch` — the single home server reads local source directories directly.
- `reveries cast` — play photos on a TV through the browser slideshow (`GET /play`).
- `reveries plugin create` and `pluginManager.dirs` — configure HTTP plugin services under `pluginManager.plugins`.
- `reveries interactive` — running `reveries` without a command now prints `--help`.
- `scripts/migrate-to-siglip.sh` — `reveries run import` adds the missing vectors itself.
- `POST /text-embed` — semantic search embeds queries on the server.
- `server.remoteConsoleToken`, `--remote-console-token`, `POST /api/debug/console`, and `remote-console.js` — use browser DevTools and server logs.
- `database.maxMemory`, `extractor.stream.printEntry`, `--print-entry`, `server.openBrowser`, `--open-browser`, and `server.api` — remove these keys from old HomeGallery configuration files; the schema now rejects them by name.
- `server.basePath` and `--base-path` — use `server.prefix`, `server.publicUrl`, or let the server emit a relative `<base href>` automatically.
- `sources[].matcher`, `--matcher`, and `database.supportedTypes` — indexing always matches by size, ctime, and inode, and the database always includes images, raw images, and videos.
- `/view/files/`, `/plugins/`, and bare `GET /api/sources` — use `/files/` and `/api/sources/<index>/<file>`.
- `webapp.format` — dates always use the browser's locale format via `Intl.DateTimeFormat`.
- `extractor.geoReverse.url`, `extractor.geoReverse.addressLanguage`, `--geo-server`, and `--geo-address-language` — place names are resolved offline from GeoNames.
- `sources[].offline` — every configured source is treated as a mounted directory.
- `extractor.useNative` and `--use-native` — image previews always use `ffmpeg` (and `convert` for HEIC).
- `extractor.video.{ext,scale,frameRate,maxVideoBitRate,videoEncoder,preset,profile,level,addFfmpegArgs,customFfmpegArgs}` — video previews always use the default 720p H.264 MP4 `ffmpeg` command.
- `webapp.disabled`, `webapp.pages`, `webapp.pages.mediaView`, and `?disabled=` — read-only album links stay read-only through `shareSession`.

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
