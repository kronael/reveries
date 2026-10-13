---
status: shipped
---

# Tags replace collections

## Implementation status

Tags and exact source directories supply grouping. The browser uses server-ready
queries and directory cards; its ordered-items player remains for spec 5/3.
Collection REST routes and MCP tools, typed actions and generation projection
are removed. MCP exposes search, get_entry, tag and plugins.

Historical event bytes remain readable and unchanged on append. Collection-only
events do not mark a photo with a colliding ID. Mixed records still replay valid
tag actions after unknown object values. New collection writes return 400.
The fixture is `go/internal/events/testdata/historical-events.ndjson`.

## Problem

Collections are a second way to group photos beside tags. An album or
slideshow has its own event actions, `putCollection` and `deleteCollection`,
its own projection in the server generation, four REST routes, four MCP tools,
six React files with an ordered member editor and a player, and its own tests.
The live gallery has zero collections.

Tags already express membership. The query language already expresses order
through `order by`. The owner's direction: everything works on tags, presence
in a directory is an implicit tag, and the order follows tags and queries.

## Delivery order

Milestone 2 removes the collection browser routes and editor because they
import the stores retired by spec 4/2. The retained player accepts ordered
items and keeps its playback test. Milestone 3 removes the Go, MCP, and event
collection surfaces. The Play control and route remain in spec 5/3.

## Approach

### Membership is a tag, order is the query

An album is a tag. `tag:holiday` is the album. There is no name, kind, or
member list record, and no hand-picked order. `tag:holiday order by date asc`
orders it. A stored order needs its own event type, editor, and projection,
which is the whole collection subsystem, while a query orders any list.

A slideshow is Play on any result list, in its query order. Nothing is
stored. Spec 5/3 owns the player: its control, its route, and its timing.

An agent composes a slideshow with the `tag` tool and the user plays
`tag:trip-2024 order by date asc`. MCP gains no tool.

### A directory is an implicit tag

Each directory of an entry's source files is an implicit tag of that entry.
The server derives it from `files[].filename` with the `Dirname` rule that the
`path` comparison already uses. It is not written to the event log, not listed
in `tags`, and not removable.

- Query: `path:"2024/holiday"`. The existing `path` field, exact and
  case-sensitive on the directory, as [QUERIES.md](../../QUERIES.md) states.
  No new key. A card for `2024/holiday` does not match `2024/holiday/day1`,
  which has its own card. A prefix rule would be a second mechanism and
  ambiguous between `2024` and `2024-old`.
- Suggestions: the `directories` rows of `/api/suggest.json` in spec 4/2, with
  the count, the cover, and the ready `query`. The search box shows them as
  a Directories row under Tags.
- Cards: the Tag panel's All tags grid shows directory cards after the tag
  cards. A directory card shows the last path segment, a folder glyph, and
  the count, with the full path as its accessible name. It has no remove
  control, because the server owns it.

### Collection events in the log

`putCollection` and `deleteCollection` are Reveries actions. HomeGallery's
`addTag` and `removeTag` events do not change, so the HomeGallery event format
stays compatible.

- Reading: `Action.Value` decodes a string. Any other JSON value leaves it
  empty. The decoder continues through subsequent actions. `apply.go` skips
  unknown actions and collection-only records; valid tag actions in mixed
  records still apply. Raw event JSON is preserved on read and append.
  A fixture test proves that a log with collection events starts the server.
- Writing: `Validate` has two actions, `addTag` and `removeTag`. A new
  `putCollection` or `deleteCollection` is an unknown action and `POST
  api/events` answers 400.
- The live log has zero collection events, so there is no migration.

### Removed

Routes: `/collections`, `/collections/new`, `/collections/:id`.

REST: `GET api/collections.json`, `GET api/collections/{id}`,
`PUT api/collections/{id}`, `DELETE api/collections/{id}`.

MCP: `put_collection`, `delete_collection`, `list_collections`,
`get_collection`. Spec 3/4 names them; this spec supersedes that part of its
tool surface. The tool list is `search`, `get_entry`, `tag`, and `plugins`.

Server code: `go/cmd/reveries/collections.go`, `collections_test.go`; the
`Collection` type, `ProjectCollections`, `validateCollectionAction`, and the
`putCollection` branches of `UnmarshalJSON` and `MarshalJSON` in
`go/internal/events/collections.go` and `go/internal/events/collections_test.go`;
the `collections` field of `galleryGeneration` in `go/cmd/reveries/state.go`;
the `/api/collections.json` output in `go/internal/export/static.go` and its
assertions in `go/internal/export/static_test.go`; the collection rows in
`go/cmd/reveries/mcp_test.go` and `go/cmd/reveries/auth_test.go`.

Browser code: `packages/webapp/src/collections/`, except `CollectionPlayer.tsx`
and the player part of its test, which spec 5/3 moves to
`packages/webapp/src/slideshow/`; the Collections entry in
`packages/webapp/src/navbar/ViewNavBar.tsx`; the two routes in
`packages/webapp/src/AppRoutes.tsx`. Spec 4/2 deletes `event-store.ts` with
its collection filter.

Tests: `tests/e2e/specs/collections.spec.js`; the collection half of
`tests/e2e/specs/mcp.spec.js`.

Milestone 5 updates the collection sections of `ARCHITECTURE.md`, `README.md`,
`SCREENS.md`, and `DESIGN.md`.

## Risks

- A hand-picked order and a named set with a kind are gone. Nobody has one.
- A tag name is the album name. There is no tag rename, so a rename is a
  retag of the members.
- A deep source tree makes many directory cards. The `limit` and the prefix
  narrowing of `/api/suggest.json` bound what the panel shows.
- An implicit tag looks like a tag but has no remove control. The folder
  glyph and the missing control make the difference visible.
- The `go/internal/events` reader must keep reading a log with collection
  events. The fixture test is the proof.

## Code pointers

- `go/internal/events/accept.go` — `Validate` with the two tag actions; the
  write boundary.
- `go/internal/events/apply.go` — skips an action it does not know; the read
  tolerance.
- `go/internal/events/history_test.go` — raw event and tag replay coverage.
- `go/cmd/reveries/history_test.go` — startup, reload and retired route coverage.
- `go/internal/query/cmp_table.go`, `go/internal/query/filter_utils.go` —
  `path` and `Dirname`, the directory tag's query and derivation.
- `go/cmd/reveries/mcp.go` — the tool list.
- `packages/webapp/src/collections/CollectionPlayer.tsx` — the surface spec
  5/3 moves and turns into the slideshow.
- `packages/webapp/src/panels/TagPanel.tsx` — the Tag panel grid that shows
  directory cards.
- `specs/4/2-server-owned-search.md` — the `directories` and `recent`
  suggestion rows.
- `specs/3/4-mcp-gallery-server.md` — the tool surface this spec shrinks.
- `specs/5/3-slideshow.md` — the player that replaces the collection player.
