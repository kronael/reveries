# Changelog

## [Unreleased]

- Document every browser route, user task, and operator workflow in the product references.
- Define supported query syntax and the Go/Node runtime differences.
- Document source builds, absolute host paths, inference setup, and separate browser-test prerequisites.
- Add desktop/mobile screen captures and an architecture diagram with mobile overviews.
- Distribute Reveries under GPL-3.0-only and retain HomeGallery's full MIT notice and Sebastian Felis (xemle) attribution.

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
  `gallery plugin list`. Spec: `specs/3/2-plugins-as-microservices.md`.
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
