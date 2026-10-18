---
status: draft
---

# Share links

A share link is a bearer URL that shows one query result of the gallery, a
photo or a section, to whoever opens it or only to named users, and never
more than the user who made it may see.

## Problem

Visibility has one mechanism, the user filter
([ARCHITECTURE.md](../../ARCHITECTURE.md#the-users-filter-is-the-permission-on-every-route)),
and with users configured nothing is public without it. A share link today is `/share/<entry id>` (`SharePath`,
`go/internal/server/social_meta_tags.go:137`; `IsShareID`,
`go/internal/server/social_meta_tags.go:16`) and carries no permission: the
page runs `id:<id>` through the requesting user's filter
(`go/cmd/reveries/query.go:73-89`), and the webapp says so when it copies one
("The recipient needs gallery access", `packages/webapp/src/navbar/Menu.tsx:28`).

The owner wants a stable short link per photo, nothing public by default, a
share that anyone with the link can open or only named people, and the same
for a section's zip ([spec 2/2](2-zip-export.md)).

## Approach

Three decisions.

**A share is a query with an audience.** A share holds one query, the
username that made it and a list of usernames that is empty for anyone with
the link. A photo share's query is `id:<full 40-character id>`: the id
comparison is a prefix match (`go/internal/query/cmp_table.go:144-145`) and a
full id is exact. A section share's query is the complete query the browse
projection hands the browser (`go/cmd/reveries/suggest.go:19`; ARCHITECTURE.md,
Query paths). One shape serves both, the executor that runs it
exists, and a 10,000-photo section is one line. A query is live: photos that
match later join a section share; a photo share cannot grow. The effective
query is the share's query AND the creator's current filter, so a link shows
at most what its creator can see, and a creator removed on the admin page
takes their links with them.

**The named people are gallery users.** A share with usernames opens for a
request whose verified user is in the list, signed in with a password or
through Google or Facebook
([ARCHITECTURE.md](../../ARCHITECTURE.md#one-provider-table-drives-google-and-facebook-sign-in));
a request without a user gets the sign-in page with `return` set to the link,
and a signed-in user outside the list gets 403. The audience is usernames, not
addresses: the people the owner names are gallery users, bound by an invite,
and the providers hand the gallery no address. A share with an empty list
is the bearer link, and the token is the whole secret.

**The token is the link, kept in clear.** Sixteen characters of the lowercase
base32 alphabet, 80 random bits:
`https://krons.cx/reveries/share/k7mq2x3bzt4p5wva`. Eighty bits against a
404 that says nothing are not guessable. The record stores the token, not a
hash, because the owner copies a link again months later from the share page
and a hash cannot give it back; the file sits beside `database.db`, which a
reader of the file already has. Making the same share twice, same creator,
query and users, returns the same link, so a photo has one link until it is
revoked. That is what stable means: a link lives until revoked, with no
expiry. A recipient can keep any file they download, so a link controls
only future access. A signed token such as a JWT is rejected: it needs key
storage and rotation, and it cannot revoke one link without a server-side list
anyway.

## The record (proposed)

`shares.jsonl` in the directory of `events.file`, one JSON object per line,
append only. A share line is
`{"id":"k7mq2x3bzt4p5wva","query":"id:<40 hex>","users":["ana"],"user":"owner","created":"2026-10-17T08:00:00Z"}`;
a revocation line is `{"id":"k7mq2x3bzt4p5wva","revoked":"2026-11-01T09:00:00Z"}`.
The server reads the file at startup, holds the active set in memory and is
the only writer, appending under one lock as the events file does
(`go/internal/events/accept.go`). Why not the event log or a tag: `events.db`
accepts only `addTag` and `removeTag` (`go/internal/events/accept.go:41`), and
a tag is visible to everyone who sees the entry and means nothing for a
section. Why not the users file: a share is made by any user in the viewer,
not by the admin.

## Routes (proposed)

| Request | Behavior |
| --- | --- |
| `GET /shares/?q=<query>` | Server HTML inside the gate: the caller's active shares with link, query, users and a Revoke form, and a form that makes a share from `q` with a field for usernames. A request without a user is 401 |
| `POST /shares` | Makes the share or returns the existing one; a query that does not parse, or a username no user has, is 400 |
| `POST /shares/{id}/revoke` | Revokes the caller's share; another user's is 404 |
| `/share/{token}` and `/share/{token}/...` | The share surface below. An unknown or revoked token is 404 without detail. A 40-character entry id in that place is 404 too: `/view/<id>` is the link for someone who has gallery access |

Under `/share/{token}/` the share is the request's principal. The inner
routes run with the effective query where they run the user filter today;
the page's `<base>` is the token prefix, so every relative URL resolves under
it (`RelativeBase` and `InjectWebapp`, `go/internal/server/webapp.go:68-82`);
and only the index page, `/api/search.json`, `/api/entry/{id}`, `/files/`,
`/api/sources/` and `/api/zip` answer. Everything else under the prefix is
404. Responses under the prefix carry `Cache-Control: private`. `SharePath`
accepts further segments after the id
(`go/internal/server/social_meta_tags.go:138`), so the shape exists.

The page of a photo share keeps the V1 contract of ARCHITECTURE.md (Browser state): one visible
entry, the disabled set of `ShareWebappState`
(`go/internal/server/social_meta_tags.go:154`), the social meta tags, no Home,
search, adjacent movement or query-expanding link. A section share renders
the photo list and viewer of `/photos` under the prefix with the same
disabled set except `nav`, because moving between the shared photos is the
point of sharing a section, and its Actions hold Download zip (spec 2/2);
movement stays inside the share's query.

Why server HTML and no JSON route: the share page is three forms, the admin
and account pages of specs 1/1 and 1/3 render the same way, and the webapp
stands at 446,393 of 450,000 bytes (`specs/2/5-server-owned-search.md:135`).
An MCP share tool is the case that would force a JSON route; nobody asked
for one.

## Browser (proposed)

Share takes the place of Copy link in the viewer's Actions
(`packages/webapp/src/navbar/Menu.tsx:47`) and joins the Actions of a
`/photos?q=` list: a link to `shares/?q=id:<id>` or `shares/?q=<query>`, a
few hundred bytes.

## Cost at library size

Resolving a share page is one query over the generation, as the share page
runs today (`go/cmd/reveries/query.go:89`): a prefix compare per entry for
`id:`; a section costs what its browse rail costs, and the cache of
[spec 2/4](4-page-view-cache.md) keys on the token. The record is about
150 bytes per share.

## What changes for an existing deployment

- Every copied `/share/<entry id>` link answers 404. Those links granted
  nothing, so nobody loses access, but a link saved in a chat is dead, and
  Share makes the new one. The smoke flow opens one
  (`tests/e2e/specs/smoke.spec.js:56`) and changes with the route.

## Acceptance

1. A filtered user shares an entry their filter shows; the link opens for a
   browser with no session, serves the entry's previews and original under
   the prefix, and answers 404 for `/api/events.json`, `/mcp` and a file of
   another entry under the prefix.
2. A share for an entry the creator cannot see shows nothing; removing the
   creator on the admin page makes their link show nothing.
3. The same user sharing the same photo twice gets the same token; after
   revocation the old link is 404 and a new share gets a new token.
4. A share with users: no session gives the sign-in page; a signed-in user
   outside the list is 403; a listed user opens it with a password or with
   Facebook.
5. A section share lists its photos, moves between them, never shows a photo
   outside the query, and its Download zip holds exactly those photos.
6. Every response under the prefix carries `Cache-Control: private`.

## Unverified

- The webapp's routes under a `<base>` of `/share/{token}/`: `routeOf` reads
  the location path (`packages/webapp/src/routes.ts:1`), which then begins
  with `share`. Probe: the mounted browser test with that base.
- The cost of `id:<id>` and of a section query at 100,000 entries against
  the 50 ms bound. Probe: `go/cmd/reveries/search_latency_linux_test.go` with
  both queries.
- Every entry id is 40 lowercase hex characters
  (`go/internal/database/build.go:385`), so `id:<id>` is exact. Probe: count
  the ids of `database.db` that do not match.

## Code pointers

- `go/internal/server/user_filter.go` — the mechanism the share principal
  joins.
- `go/internal/server/social_meta_tags.go` — `SharePath`, `IsShareID`,
  `ShareWebappState`, the meta tags.
- `go/cmd/reveries/query.go` — `sharePage`: the lookup through the filter.
- `go/cmd/reveries/bootstrap.go` — the share page's first entries.
- `go/cmd/reveries/main.go` — `routes()` and `handleWebapp`: the token prefix
  and the inner routes.
- `go/cmd/reveries/events.go`, `go/internal/events/accept.go` — the
  append-under-lock shape the record copies.
- `packages/webapp/src/navbar/Menu.tsx` — Copy link; Share takes its place.
- `ARCHITECTURE.md` — the V1 share scope kept for photo shares (Browser state).
- `specs/2/2-zip-export.md` — the zip under the prefix.
