# Changelog

## [Unreleased]

### Added

- Users live in a file the server owns, `server.auth.usersFile`. The admin page at `/admin/` adds,
  edits and deletes users, sets filters and passwords, and shows which sources, directories and tags
  each user sees. A saved change holds on the next request.
- Sign-in with Google or Facebook through `server.auth.google` and `server.auth.facebook`. An admin
  sends an invite link that binds one provider account to one user. The session cookie
  `reveries_session` lasts 30 days.
- The 401 body is a sign-in page with a link per configured provider and a Basic password link. The
  `WWW-Authenticate: Basic` header stays.
- The account page at `/auth/` sets a name, a picture and a password, and signs out. The viewer's
  Use as my picture and Settings then Account open it, and Settings shows the picture.
- The slideshow at `/play?q=` plays any photo list. Every search item carries `play`, 1 to 10
  seconds from the `favorite` tag, a detected face and similarity to the photo before it.
- `server.auth.trustedProxies` names the proxies whose `X-Forwarded-For` header is read.
- Home continues into the photo stream after the categories.

### Changed

- **Breaking:** with users configured and no `server.auth.public.filter`, a request from an allowed
  address without credentials sees no entry. RV174 records that such a request is not challenged.
- **Breaking:** `X-Forwarded-For` is read only from a peer in `server.auth.trustedProxies`, and `all`
  is refused. The gate checks the session, then Basic credentials, then the address rules.
- **Breaking:** a request whose `Host` is not the host of `server.publicUrl`, `localhost` or an IP
  literal gets 421. `server.publicUrl` has to be an absolute http or https URL, and a sign-in
  provider needs https.
- **Breaking:** the server sends no CORS headers. A cross-origin write to a gated route is 403, and
  `POST /api/events` needs `application/json`.
- With users configured, `/files` and `/api/sources` answer `Cache-Control: private`, and
  `/api/sources` sends `X-Content-Type-Options: nosniff` and `Content-Disposition: attachment`.
- Counts, dates and sizes read as text for people. Search suggestions are one-line chips. Native
  controls render dark, and every screen has one content column and one scroll root.
- The viewer bar overlays the photo and names the date and the position in the query.

### Fixed

- A filtered user can no longer reach the files, originals, tags or events of an entry the filter
  hides (RV83). An event with a hidden target is left out of the event list and the stream, and a
  tag write needs every target visible.
- A forged `X-Forwarded-For` no longer opens the gate (RV89). A wrong user name from an allowed
  address stays anonymous (RV104).
- A filter or query with an expression nothing serves fails instead of matching every entry (RV92).
- A password with a colon signs in (RV132), and refusal logs quote the user name (RV133).
- `reveries server --user` and `--ip-whitelist-rule` start (RV94).
- `around` naming a missing or hidden entry answers the page at `offset` instead of 404.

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
