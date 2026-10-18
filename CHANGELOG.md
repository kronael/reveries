# Changelog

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
