---
status: proposed
---

# Plugins as microservices

## Problem

specs/2's "Compiled extension contract" (specs/2/1-go-gallery-port.md:36-58)
commits to compiled-Go-packages-only extensions and calls the resulting
registry "the current capability families" while promising compatibility —
it has no answer for today's dynamically-loaded JS plugins
(`packages/plugin/src/manager/load/loader.ts:98` resolves a plugin file or
directory into `importPlugin`'s `await import(fileUrl)` at line 31, loading
an arbitrary `package.json`-resolved entry) and no answer for ML at all
(SigLIP/objects/faces already run as a separate Python HTTP service, not a
plugin). Shipping it as written deletes the JS plugin ecosystem with no
migration path.

## Approach

This spec **supersedes** the exclusivity of specs/2's Compiled extension
contract. Compiled Go/TS packages remain valid for in-process,
dependency-free, hot-path capabilities (file-type sniffing, path safety,
EXIF/FFprobe leaf parsing — `go/internal/common`, `go/internal/extractor`).
Every plugin with its own model, runtime, or vendored dependency — the
"specific/special" plugins the owner named — ships as a separate HTTP
service under the contract below. ml-api is the first conforming service —
this formalizes a boundary that already exists rather than inventing one.
Captioning (spec 3/3's deferred section) would be the second, if and when
it is un-deferred; nothing here is captioning-specific.

## Discovery and registration

Config lists plugin base URLs (`plugins: [{url}]`). Gallery fetches
`GET /plugin.json` from each: `{name, version, apiVersion, capabilities[]}`.
Registration fails loudly on duplicate name, unsupported `apiVersion`, or an
unmet capability dependency — mirroring the duplicate/cycle/version checks
`go/internal/plugins/registry.go` already enforces for compiled packages,
now applied to remote descriptors too. Startup order is the same sorted-name
order already specified there.

## Lifecycle and health

`GET /health` (process liveness) and `GET /ready` (initialization done) —
generalizes the contract ml-api already implements
(specs/1/1-python-ml-api.md) to every plugin service. Gallery polls `/ready`
before routing any request to a plugin; an unreachable or not-ready plugin is
DOWN.

## Wire protocol, per capability family

- **Extraction**: `POST /extract` with the entry's relevant preview bytes and
  metadata; the response is validated against the plugin's own
  `GET /extract.schema.json` before gallery writes it to storage — mandatory
  for every plugin, closing the gap where only the SigLIP embedding path
  validates today (`validateSiglipEmbedding` in
  `extractor/src/extract/image/api-server.js`) while the object/face mappers
  (`database/src/media/objects.js`, `faces.js`) assume shape validity with no
  check on write.
- **Database mapping**: a plugin declares a field-path list, not code;
  gallery's mapper folds the already-validated extraction artifact onto the
  entry by path. No per-plugin JS mapper module to write or trust.
- **Query**: a plugin declares which query fields or scoring it serves;
  gallery calls `POST /query/prepare` once per query with that plugin's
  parsed predicate values and merges the returned per-entry-id score/match
  map into the existing synchronous filter/sort phase — the async-prepare,
  sync-filter contract already proven for semantic search (RV1,
  `packages/plugin/src/query/queryExecutor.ts`), generalized to any plugin.
- **UI**: a plugin may serve static assets at `GET /ui/*` for gallery to
  mount under a namespaced path. Ships only once a plugin actually needs
  bespoke UI — data-only plugins (captions, tags) render through existing
  generic webapp components. Ship the data contract first.

## Failure isolation

A DOWN plugin's extraction stage is skipped for new entries, and that
outcome is recorded in the plugin's own failure manifest (spec 3/3's pattern,
generalized) — never silently "nothing to do here," which is how
`api-server.js`'s `ERROR_THRESHOLD`-then-skip behaves today. Previously
written data keeps serving unaffected; queries against a DOWN plugin's fields
degrade to no-match, not to an error for the whole query.

## Versioning

`apiVersion` (wire protocol) and the plugin's own `version` (implementation)
are both required and both immutable per registration. A protocol-mismatched
plugin fails registration loudly rather than degrading silently.

## Supersedes

specs/2/1-go-gallery-port.md, "Compiled extension contract" section
(lines ~36-58): its registry design and deterministic ordering are retained
for compiled packages, but the line "the portable first release does not
load Go `.so` files... normal Go package linked into the binary" is no
longer the *only* extension mechanism — it is one of two, alongside the
microservice contract above.
