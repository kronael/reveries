---
status: shipped
---

# Tags replace collections

## Problem

Tags already express membership, and queries already express order. A second
named collection model needs its own event actions, projection, routes, tools,
and editor. That cost does not improve the owner's intended grouping model:
tags, implicit source directories, and query order.

## Membership and order

`tag:holiday` selects a group. `tag:holiday order by date asc` orders it.
There is no separate name, kind, ordered-member record, or manual reorder UI.
Renaming a tag requires retagging its members.

Each directory in `files[].filename` also defines a group through the existing
`path` comparison. It is exact and case-sensitive. A card for `2024/holiday`
does not match `2024/holiday/day1`. Directories are not persisted in `tags` or
the event log, and a tag action cannot remove their membership.

The suggestion route supplies directory counts, covers, and ready queries.
Search shows Tags and Folders groups with covers and counts. Folder chips use
a folder glyph, final path segment, and full-path accessible name. Edit tags
contains mutations; browsing tags and folders keeps photos in viewing mode.
Server visibility filters apply to counts, covers, and the resulting query.
The suggestion limit and prefix filter bound large directory lists.

The browser registers no collection routes. Collection REST paths return 404.
MCP exposes exactly `search`, `get_entry`, `tag`, and `plugins`.
The ordered-items player remains a tested module. Playing any query is the
separate draft contract in [spec 5/3](../5/3-slideshow.md), not a shipped route.

## Event compatibility

HomeGallery tag events keep their persisted shape. The write boundary accepts
only `addTag` and `removeTag`; a new collection action sent to `/api/events`
returns 400 before persistence.

Historical collection records remain readable and preserve raw JSON on read
and append. Collection-only events cannot stamp a photo with a colliding
target ID. Unknown actions are ignored, and valid tag actions after unknown
object values still apply within a mixed record. Unknown-only events keep
their established applied-ID behavior.

Fixture tests cover raw roundtrips, append preservation, server startup,
reload, restart, and accepted tags beside historical records. Directory tests
cover exact case, child membership, visibility, and absence from persisted tags.
MCP protocol tests assert the four-tool surface. These boundaries keep existing
libraries readable without a collection projection or data migration.

## Code pointers

- `go/internal/events/json.go` — raw event preservation and tolerant reading.
- `go/internal/events/accept.go` — validated, idempotent tag writes.
- `go/internal/events/apply.go` — tag replay and collection-only isolation.
- `go/internal/events/history_test.go` — persisted event compatibility.
- `go/internal/events/testdata/historical-events.ndjson` — mixed history fixture.
- `go/cmd/reveries/history_test.go` — startup and retired-route checks.
- `go/cmd/reveries/generation.go` — source directory derivation.
- `go/cmd/reveries/suggest.go` — counts, covers, and exact directory queries.
- `go/cmd/reveries/search_test.go` — case and visibility checks.
- `go/internal/query/cmp_table.go` — exact file-field comparisons.
- `go/cmd/reveries/mcp.go` — the four tools.
- `packages/webapp/src/panels/SearchPanel.tsx` — tag and folder discovery.
- `packages/webapp/src/panels/TagPanel.tsx` — explicit tag edits.
- `packages/webapp/src/collections/CollectionPlayer.tsx` — ordered playback module.
