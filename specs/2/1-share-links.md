---
status: planned
---

# Share links

An album link is an admin-made bearer URL that signs its opener in as a read-only gallery user filtered to one album.

## Problem

The owner wants to send one album to someone without an account. The user's
filter already limits visibility on every route
([ARCHITECTURE.md](../../ARCHITECTURE.md#the-users-filter-is-the-permission-on-every-route));
file access checks the same filter (`go/cmd/reveries/query.go:57-80`).
The admin page creates filtered users (`go/cmd/reveries/admin.go:88-118`)
and issues invite tokens (`go/cmd/reveries/admin.go:156-162`).

The existing `/share/<entry id>` page grants no access
(`go/cmd/reveries/bootstrap.go:16-23`). Searching `go/cmd/reveries` and
`go/internal/server` for `/auth/share` finds no album sign-in route.

## Approach

Reuse the user, its filter and its session. The admin page already edits users
and tokens, and credential removal already ends sessions
(`go/cmd/reveries/users.go:183-230`). One user per link keeps the existing
visibility mechanism responsible for search, browse, entries and files.

An album's query is live: photos added to its folder or tag join the album.
Downloads use [Zip export](2-zip-export.md) under that same user's filter.

## Grant and admin routes (proposed)

Album links require `server.auth.usersFile`, because admin edits require a
users file (`go/cmd/reveries/users.go:186-189`). No new configuration key is
needed. An admin creates a user with the album query as its filter, for example
`tag:wedding` or `year:2024 path = "Trips/Lisbon"`, then selects Create share link.

The proposed `share` field on `userConfig` (`go/cmd/reveries/config.go:86-97`)
holds a `rand.Text()` token, as the invite field does. It is omitted from YAML
when empty, so saving users without a share token preserves their file bytes.
A share user must have a filter and cannot be an admin; validation rejects
either violation and names the user before writing the users file.

- `POST /admin/users/{name}/share` sets the token. The admin page shows
  `<publicUrl>/auth/share/<token>` and Remove share link for that user.
- `POST /admin/users/{name}/cancel-share` clears the token.

These routes use the admin gate and users-file edit path beside the invite
routes (`go/cmd/reveries/admin.go:21-46`). The buttons appear only for filtered,
non-admin users.

## Sign-in route (proposed)

`GET /auth/share/{token}` sits outside the gate beside `/auth/sign-in`
(`go/cmd/reveries/main.go:622-633`). A known token starts a session for its user
and sets the session cookie, using the existing session store
(`go/cmd/reveries/session.go:63-71`). The response is 303 to
`photos?q=<URL-encoded filter>` under the public base. The recipient needs no
password or provider sign-in. An unknown token returns 404 with
"This share link is not valid" and sets no session cookie.

The token has no expiry. The session keeps the existing 30-day lifetime
(`go/cmd/reveries/session.go:17-23`); opening a valid link starts a session again.

## Read-only access and revocation (proposed)

A user with `share` set can view and download only:

- `POST /api/events` returns 403 with "A share link cannot change tags" before
  parsing the body (`go/cmd/reveries/events.go:118`). MCP tag writes use this
  endpoint too (`go/cmd/reveries/mcp.go:128-146`).
- The page state omits `user` and adds `edit` to its top-level `disabled` list
  (`go/cmd/reveries/main.go:724-736`), so Account and Use as my picture are absent
  and editing is disabled (`packages/webapp/src/AppContext.tsx:200`).
- The account gate refuses share users with 403 (`go/cmd/reveries/account.go:37-45`).

Remove share link clears the token; deleting the user also revokes access.
Clearing or replacing `share` counts as losing a credential in
`go/cmd/reveries/users.go:218-230`, ending the user's sessions on the next request.
Revocation cannot remove files the recipient already downloaded.

## Acceptance

1. An admin creates a link for a non-admin user filtered to `tag:wedding`.
   The users file holds a 26-character token and the admin page shows its
   `/auth/share/<token>` URL. A create request for an admin or unfiltered user
   returns 400 and writes nothing. Users without `share` save byte-identically.
2. With anonymous access denied, opening the token returns 303 to
   `photos?q=tag%3Awedding` with a session cookie. An unknown token returns 404
   without a cookie. The session sees only wedding entries in search and gets
   404 for another entry's file.
3. That session gets 403 for event writes and account pages. Its webapp state
   has no `user` and includes `edit` in `disabled`.
4. Removing the link clears the token and challenges the old session cookie.
   The old link is invalid; deleting the share user also ends access.
