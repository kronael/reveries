---
status: proposed
---

# Reveries product architecture

## Problem

Node is currently the only runtime and it does not start from its own documented
setup: `gallery.js:14` imports `@home-gallery/logger` as its first statement, but
root `package.json` lists nineteen of twenty workspace packages and omits both
`logger` and `types` — `node gallery.js --help` fails with
`ERR_MODULE_NOT_FOUND` (BUGS.md RV31). Production still ships this process
(`Dockerfile:20-50` `ENTRYPOINT ["node","/app/gallery.js"]`,
`docker-compose.yml` gallery service `command: ["run","server"]`).

specs/2 already commits to one Go binary replacing Node, but `go/Makefile:12`
builds only `dist/parity`; no `cmd/gallery` exists. `go/internal` is a
substantial, already-ported *logic* layer — storage read/write
(`go/internal/storage/*`), database migration (`go/internal/database/migrate.go`),
event read/apply (`go/internal/events/*`), the full query parser/filters
(`go/internal/query/*`), and server logic for webapp injection, database
response bodies, auth-rule compilation, and file serving
(`go/internal/server/*`) — but nothing wires any of it into a running process:
there is no `net/http.Server`, no CLI command executor, and no source-import
orchestration anywhere in `go/`. `go/internal/extractor` has EXIF/FFprobe/preview
leaf logic but no pipeline orchestration; there is no Go equivalent of indexing
(`packages/index`) or CLI command execution at all.

Config, events, and database persistence fail OPEN today: `expand-defaults.js`
spreads unknown config keys through unchanged and its own generated schema
disagrees with its own defaults (`gallery.config.schema.json:246` documents API
concurrency 30, `expand-defaults.js:75` defaults 5); Go's `read_config.go:98`
collapses an invalid config into `{}`; `append-event.ts:26-29` stats then
appends (a race, not an atomic write); `read-events.ts` logs and skips an
unparseable line instead of failing the read; `read-database-stream.js` emits
the migrated-version header before any entry is confirmed migrated, and its
migration mapper catches a per-entry failure and passes the entry through
*unmigrated* while the header already claims the new version.

## Approach

Go is the target gallery server and CLI — this is not a new decision, specs/2
already states it. What's missing is a concrete, staged path, because today
Go has proven logic and no process, while Node has a process (currently
broken) and no logic gaps.

### Target topology (after both gates below)

- `gallery` — Go binary (`cmd/gallery`). Owns the HTTP surface (static webapp,
  database/query/events/media routes, auth), the CLI, and source-watching
  import. The only public-facing process.
- `inference-api` — Python/FastAPI, deployed as `inference-embeddings` and
  `inference-vision`. SigLIP embeddings, object detection, face
  descriptors, and (once RV35 and RV34 clear, per spec 3/3) the only server
  a search query needs to reach. Internal-only.
- `mcp-gallery` — new thin process (spec 3/4). Calls `gallery`'s existing HTTP
  API; not a plugin, a client, like a browser.
- `webapp` — React/Vite build. No runtime process; static output served by
  `gallery`.
- Node/pnpm — build-time only, producing the webapp bundle. No Node process
  ships in any runtime image.

No `captioner` ships in this topology. Per the owner's decision, captioning
is deferred — see spec 3/3's "Deferred" section — and returns only if
semantic search alone proves insufficient. Nothing else in this topology
changes if it does: `captioner` would still be a sibling inference-layer
service, not a router inside an existing one, for the reasons spec 3/3 already
states.

Plugins-as-microservices (spec 3/2) is why Go never needs a JS runtime:
an inference service (and any other plugin, per spec 3/2) is HTTP regardless
of which language calls it, so "replace the Node backend" and "plugins are
separate services" are the same decision seen from two sides.

### Interim topology (now → cutover)

Node remains the only runtime until Gate A passes. After Gate A, `gallery`
(Go) can take the read/tag surface in production while Node's CLI keeps
performing index/extract/database-build against the *same* on-disk files —
safe because Go only reads (plus one write path, tagging) while Node performs
the heavier writes, and both honor the same atomic-append discipline below.
Node is removed from every runtime image only after Gate B.

### Gate A — `cmd/gallery serve`

Minimum route set, built from the already-ported packages above plus a real
`net/http` server, the fail-closed config loader below, and basic-auth
middleware:

- static webapp + index injection (`internal/server/webapp.go`)
- `GET /api/database.json` (query via `internal/query`)
- `GET /api/events.json`, `POST /api/events` (tagging)
- `/files/*` static serving of the storage dir (`internal/server/serve_file.go`)
- `GET /health`, `GET /ready`

Deferred to Gate B: source import/watch, extract, database build, CLI
dispatch, and the tree/sources/debug/text-embed-proxy routes — none of these
have Go orchestration; index and CLI execution have no Go code at all yet.

### Gate B — `cmd/gallery` full pipeline

Ports index, extract (calling any plugin per spec 3/2), database
build, CLI dispatch, and source watch. Node is removed from every
runtime image only once this passes; it survives solely as a webapp build
dependency in CI/dev images, exactly as the Dockerfile's builder stage already
treats it.

## Fail-closed persistence contract

Must land identically in Node and Go — both write the same on-disk formats,
and Gate A's staged topology has two processes appending to the same files.

- **Config**: schema validation at load; an unknown or mistyped key is a hard
  startup error, never a silently-retained typo or an unrelated default.
  Fixes `expand-defaults.js`'s unconditional spread, the schema/default
  mismatch above, and Go's `{}`-on-invalid-input.
- **Events**: appends are one locked, atomic operation (fixes the
  stat-then-append race). A line that fails to parse on read is a hard read
  failure, not a logged-and-skipped line — the header-type-mismatch path
  already destroys the stream correctly; generalize that to every line.
- **Database build/migration**: a storage read failure never substitutes
  empty metadata (fixes `read-storage-data.js`'s `{files:[],meta:{}}`
  fallback); a per-entry migration failure aborts that entry into a manifest
  rather than passing it through unmigrated under an already-advanced header.
- **Plugin responses**: validated against a declared schema before being
  written to storage, for every plugin, always — today only the SigLIP
  embedding path validates (`validateSiglipEmbedding`); the objects/faces
  mappers assume shape validity with nothing checking it on write. Spec 3/2's
  wire protocol makes validation mandatory.
- **Extraction exit status**: a stage that disables itself after repeated
  plugin failures (RV32) fails the command with a non-zero exit and a durable
  per-plugin failure manifest, not a warning and exit 0.

## Delivery gate

Fail-closed config validation ships in Node first (cheapest, unblocks
collections and, if captioning is ever un-deferred, that work too); Go's
loader gets the same rule before Gate A.
`make -C go test` / `right` / the parity suite stay green throughout — a
mismatch is fixed in Go unless the divergence *is* one of the fail-closed
fixes above, in which case the Node oracle changes first, per specs/2's
parity method.
