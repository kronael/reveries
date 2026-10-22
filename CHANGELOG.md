# Changelog

## [Unreleased]

### Added

- The viewer bar has a Play slideshow button that starts the show at the viewed photo. A shared page and a one-photo list do not show it.
- The Home stream shows Select photos when editing is allowed, as the search and group pages do.
- `reveries <command> --help` lists the options of the command. `reveries storage` and `reveries run` without a subcommand name the subcommands.
- A configuration file can use YAML merge keys (`<<`) from one alias or a list of aliases. A key set in the file itself wins over a merged one.
- A search that needs more than 50,000 parse states gets 400 `query too complex`, over HTTP and over MCP.
- The server rejects `q[]`, `q[0]` and `q[x]` on `/api/database.json` with the 400 that a repeated `q` gets.
- `POST /text-embed` answers 415 to a charset that is not `utf-*` and to a `Content-Encoding` other than identity.

### Changed

- Icon buttons show their name as a tooltip on hover.
- Tab moves between photos in one stop each. After Select photos, Enter or Space on a photo selects it, so the keyboard needs no corner circle.
- A group page shows its photo count in the bar. A tag search heading reads `Tag food`, not `tag:"food"`. The browser tab title names the page, such as `Summer · 2 photos · Reveries`.
- The slideshow bar holds Previous, Pause or Play, Next and Open, and the details line ends with the position, such as `2 of 3`. A show started from a search is titled by its query.
- **Breaking:** `/ready` answers 503 `{"status":"reload failed"}` and logs the error. It no longer sends the error text.
- **Breaking:** a request path that cleaning would change, such as `//x`, gets 404 instead of a redirect.
- **Breaking:** `reveries run import` checks the configuration, and it rejects two sources that share an index file before it writes.
- **Breaking:** the inference image reads `UVICORN_HOST` and `UVICORN_PORT`, default `127.0.0.1` and 49180, and its health check reads `UVICORN_PORT`. The image no longer reads `PORT` and no longer takes the `--port` argument. `config.py` still reads `PORT`.
- The gallery image health check reads `REVERIES_PORT`, default 49179. The port in the configuration file stays the port the server uses.
- The compose health checks come from the images and no longer repeat the port.
- The HTTP shutdown waits at most 5 seconds, below the 10 second Docker grace, and then closes the downloads still running. The waits for the sources and the database build have no limit.
- The server closes a connection that stays idle for 120 seconds and a request that takes more than 60 seconds to arrive. Event streams stay open.
- `--log-level warn` and `--log-level error` show failures: a failed import, a failed plugin service, a failed reload. JSON log lines of a failure carry `"level":"error"`.
- An option on the command line beats its environment variable. The environment fills only the options that the command line leaves unset.
- A new storage file, index, `database.db`, `events.db` or `.xmp` sidecar gets the mode that the umask allows, not 0600 or 0666. A rewrite keeps the mode of the existing file and clears its world-write bit, so a 0666 file becomes 0664 and a 0600 file stays 0600. `users.yml` stays 0600.
- **Upgrade:** a storage file that v0.1.2 wrote and Reveries has not rewritten keeps its mode, which can be 0666. Run `chmod -R o-w <storageDir>` to clear the world-write bit of these files.
- The extractor sends the largest preview of 800 px or less to the inference and plugin services. When every preview is larger, it sends the smallest one.
- The extractor and the database build match `extractor.excludes` and `database.excludes` like gitignore: `*.png` reaches nested files, `dir/` matches a directory and `!pattern` re-includes. An invalid pattern stops the run.
- A video transcode runs without the tool timeout, and it renders into a temporary file in the storage directory instead of memory.
- A group in a section shows its newest photo as the cover. When an earlier group shows that photo, the group shows its second newest photo, unless an earlier group shows that one too. A section drops All photos when the only other group has as many photos.
- `!=` on `iso`, `width`, `height`, `latitude`, `longitude` and `duration` matches an entry that has no value.
- A shared page names the largest preview as its image, and `og:image:width` and `og:image:height` are the width and height of the entry.
- A read of `events.db` needs no write access and leaves no `.lock` file.
- The configuration schema states the defaults the code applies: `extractor.apiServer.concurrent` 5, `extractor.geoReverse.addressLanguage` `"en"` and `extractor.video.maxVideoBitRate` 4000.
- The schema and the `--print-entry` help say that Reveries accepts `database.maxMemory`, `server.openBrowser` and `extractor.stream.printEntry` and ignores them.
- The README says that a path starting with `./` resolves against the directory of the configuration file.
- `INSTALL.md` starts the inference service, runs the extraction, and then starts the gallery, so two importers never work on the same files.
- `docker-compose.yml` and the Ansible template set `memswap_limit` equal to `mem_limit`, so a container cannot use swap.
- `QUERIES.md` says that range bounds compare as text and that the ratio shortcuts accept only `=` and `:`.
- The inference app decodes an image off the event loop and admits one image per model at a time. A queue of requests holds no decoded image.
- A route without its model answers 503 before it reads the body.
- The inference app keeps the 20 objects with the highest scores, and the face detector keeps every candidate for non-maximum suppression, so group photos find more faces.

### Fixed

- An unknown photo shows the server's message, such as `entry not found`, not its JSON body. A category the gallery does not offer, such as `/browse/places` without a map, goes Home.
- PageDown, Space, Home and End scroll the photo grid as soon as it opens, before a tile has focus.
- Return from the viewer, Escape in it and Back land on the last photo viewed, not the one opened.
- The viewer keeps its arrow, Home and End keys while Details or Edit tags is open, and Escape closes the panel before it leaves the viewer. Edit tags puts the cursor in Add tag on a wide screen.
- A source directory that is a symlink indexes the files of its target. The index no longer reports every entry as removed.
- The index skips a file that disappears during a scan, and it skips a name that is not valid UTF-8 with one warning per update.
- `maxFilesize` applies to files and no longer prunes directories. A symlink has its own creation time.
- An empty `events.db` loads as no events, and the first append writes it so that a crash cannot leave 0 bytes.
- A failed import removes the journals that it created. A failed import, at startup or later, is logged at error level, the server keeps answering, and the next poll tries again.
- A save by the server itself does not reload the database. An event stream ends only when its own user changes, not when another user changes.
- Storage purge removes the temporary files that an interrupted write leaves.
- A configuration with a semantic term in a user filter or in the public filter fails at load and names the user.
- An `extractor.apiServer.timeout` of 0 means the default of 30 seconds. A negative value fails the configuration load.
- A range request `bytes=-0` gets 416.
- `--remote-console-token` turns on the debug route.
- A plugin dependency named `@scope/pkg`, `@scope/pkg@1.2` or `name@1` resolves, and an empty dependency counts as missing. A camelCase spelling of a reserved entry suffix cannot take a reserved key or the key of another service.
- The inference app accepts multi-picture JPEG (MPO) files, and it reads a media type in any case, with spaces and parameters.
- The inference app answers routing errors, such as 404 and 405, with `{"error":{"code","message"}}`.
- In the slideshow, Escape and the arrow keys work while a button has focus. Escape closes an open Actions menu before it leaves the slideshow, and Space on a focused button presses the button.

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
