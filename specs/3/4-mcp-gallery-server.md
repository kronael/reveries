---
status: proposed
---

# MCP gallery server

## Problem

No agent control surface exists. The data model supports per-entry tags via
an append-only event log (`packages/events/src/models.ts`:
`{type: 'userAction', targetIds, actions: [{action, value}]}`, replayed onto
database entries by `apply-events.ts`) but nothing resembling a named,
ordered collection — `entry.groups`
(`packages/database/src/stream/map-slim-entry.js:8`) is RAW+JPEG sidecar
grouping, not a user-curated album or slideshow. The only query surface today
is `GET /api/database.json?q=` (`packages/server/src/api/database/index.js:127`)
executing the query language in `packages/query`.

## Approach

`mcp-gallery` is a new, separate process — an MCP server that is a **client**
of gallery's existing HTTP API, exactly like a browser, not a plugin under
spec 3/2's contract (that contract is for services that contribute
capabilities into the pipeline; this one only consumes the finished API, and
works unchanged whether the API is served by Node or by `cmd/gallery` per
spec 3/1 — the HTTP contract, not the language behind it, is what MCP
depends on). It authenticates with its own dedicated basic-auth user
(`packages/server/src/auth/index.js`), configured and revocable independently
of browser users, so agent actions are never indistinguishable from a
person's.

## Collections — the one new mechanism

Reuse the existing event log rather than inventing a second store. Add two
`EventAction` kinds: `putCollection` (value: JSON
`{id, name, kind: "album"|"slideshow", entryIds: string[]}`, whole-object
replace, `targetIds: [collectionId]`) and `deleteCollection` (tombstone by
id). Extend `apply-events.ts` with a second projector alongside the existing
per-entry `Taggable` reducer, and add `GET /api/collections.json` — mirrors
`GET /api/events.json`, backed by replaying the same `events.db` at server
startup and after each new event. One durable log, two projections, no new
on-disk file format.

## MCP surface

**Tools:**

- `search(query)` → `GET /api/database.json?q=<query>`, passing gallery's own
  query language through unchanged: `tag:`, `type:`, date/camera/geo fields,
  `object:`, bare text (now including captions per spec 3/3), and
  `semantic:` fused image/caption embedding order. The last of these depends
  on spec 3/3's registration fix — the semantic query plugin must be
  registered in the server's own `pluginManager`, not only the browser's —
  because this tool calls the server API directly and gets no scoring at
  all until that fix ships.
- `get_entry(id)` → `q=id=<hash>&limit=1` — the `id=` field predicate already
  exists (`go/internal/query/cmp_table.go:56`).
- `tag(entryIds[], tag, action: add|remove)` → `POST /api/events` with an
  `addTag`/`removeTag` userAction — the existing mechanism, unchanged.
- `create_or_update_collection(id?, name, kind, entryIds[])` /
  `delete_collection(id)` → the new event actions above.
- `list_collections()` / `get_collection(id)` → `GET /api/collections.json`.

**Resources:** `gallery://database` (paginated entries), `gallery://entry/{id}`
(entry including caption, tags, objects, faces, preview URLs),
`gallery://collections`, `gallery://collection/{id}`.

## Auth and mutation scope

The MCP user may add/remove tags and create, update, or delete collections.
It may **not** change source configuration, delete original files, or act
outside the tag/collection event vocabulary — the event log's fixed action
set is the enforcement boundary: an unrecognized `action` is rejected by the
existing event validator (`events/index.js`'s `isValidEvent`, extended to
recognize only the actions above). No filesystem access is exposed to the
agent; every mutation is one more line in the same durable, fail-closed event
log defined in spec 3/1 — nothing MCP-specific to get wrong.

## Rendering

A slideshow or album an agent creates is immediately queryable through
`GET /api/collections.json` and `GET /api/database.json?q=id=...` for each
member; it becomes *usable* once the existing React webapp adds one
list-and-play view over those two endpoints. Called out here because it is a
webapp gap, not an MCP gap — the MCP server itself needs nothing further to
make a collection real.
