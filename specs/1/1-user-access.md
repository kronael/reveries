---
status: planned
---

# User access

A user's access is the filter on their user record: the server ANDs that
query onto everything the user asks for, so a tag, a folder or a source named
in one line is exactly what the user can see.

## Problem

The owner's direction of 2026-10-17: rights follow the account that logs in;
photos are told apart by tags, with the path an automatic tag; a trivial admin
page manages users and folder access and lists who has access to which tags;
three HomeGallery galleries on one host become one Reveries instance.

The model exists. A configured user carries an optional `filter`
(`go/cmd/reveries/config.go:60-64`) and `UserFilter` ANDs it onto the root of
every query that has a request behind it
(`go/internal/server/user_filter.go:84-115`). A folder is the `path`
comparison over each file's directory (`go/internal/query/cmp_table.go:71`,
`go/internal/query/filter_utils.go:117-123`), a source is `index`
(`go/internal/query/cmp_table.go:69`), a tag is `tag:`, and `or`, `and`,
`not` and parentheses combine them (`go/internal/query/grammar.go:33-52`). The
directory and tag counts a user may see are what the suggestion route computes
under that user's filter (`go/cmd/reveries/suggest.go:86-101`).

Three things are missing. The filter is not a boundary: `ARCHITECTURE.md:166`
says so, and six open entries of [BUGS.md](../../BUGS.md) are the gaps. A user
change is a configuration edit and a restart: the gate and the executor are
built once at load (`go/cmd/reveries/main.go:142-150`) and the route table
captures the gate (`go/cmd/reveries/main.go:583`). Nothing lists who sees what.

## Approach

Three decisions.

**The filter is the permission.** There is no grant record, no per-photo
permission and no second model. A photo is visible to a user when it matches
the user's filter; a user without a filter sees everything; a request the IP
rules let through without credentials is `anonymous` and sees what
`server.auth.public.filter` says. Today it sees everything without one:
`go/internal/server/user_filter.go:34-44` gives the anonymous user the public
filter only when one is set, `NewUserFilter` returns nil when nobody has a
filter (`go/internal/server/user_filter.go:45-47`), and `transform` leaves a
query untouched for a name without a filter
(`go/internal/server/user_filter.go:95-98`). Proposed: with users configured
and no public filter, the anonymous user gets a filter that matches no entry,
the parsed contradiction `id:0 and not id:0`, false for every entry whatever
its fields, so the filter stays the permission with no second check. A
gallery with no users has no gate and stays open, which is HomeGallery's
single-user mode and the e2e open instances. The grammar carries every case
the owner named:

| Access to | Filter |
| --- | --- |
| a tag | `tag:family` |
| one folder, exact and case-sensitive, as ARCHITECTURE.md defines it | `path = "2024/holiday"` |
| a folder with its subfolders | `path = holiday or path ~ holiday/` |
| one former gallery | `index = family` |
| two of them | `index = family or index = club` |
| a gallery except a tag | `index = family and not tag:private` |

The one caveat is `~`: it is contains (`go/internal/query/compare.go:104-105`),
so `path ~ holiday/` also matches a folder archive/holiday/day1. An admin who needs
an exact subtree names the folders. The grammar gains nothing.

**Users live in one file the server owns.** `server.auth.usersFile` names a
YAML list in the shape of the `server.auth.users[]` items
(`schema/server.schema.json:62`) with seven more optional keys: `admin`, a
boolean; `google`, `facebook`, `invite` and `invited`, which
[spec 1/2](2-sign-in.md) owns; `name` and `picture`, which
[spec 1/3](3-account-page.md) owns. A username matches
`^[A-Za-z0-9._-]{1,64}$` and is not `anonymous`, the public user's name
(`go/internal/server/user_filter.go:35,41`); a colon would split the Basic
header (`go/internal/server/auth.go:170`). The path
resolves as `events.file` does. The server reads the file at startup and
writes it whole on every admin edit; while it runs it is the only writer, so
a hand edit happens at rest and a comment does not survive a save. Inline
`server.auth.users` stays for a static setup and for the e2e fixture
(`tests/fixtures/e2e-media/reveries.auth.config.yml:27-35`); setting both is a
startup error naming the two keys. Why not write the configuration file back:
it holds comments, environment references and command-line overlays
(`go/internal/cli/arg_mappings.go:125`), and a rewrite destroys them. Why not
a database: there are five to fifty users.

`admin: true` says who opens the admin page. The first admin is written by
hand. The gallery manages its passwords: one typed on the admin page, or on
the account page of spec 1/3, is stored as `{SHA256-salted}`, the scheme
`parsePassword` reads (`go/internal/server/auth.go:94-113`), with no
configuration edit and no restart. A user signs in with the password, with a
Google or Facebook account, or with any of them when several are set; each
reaches the same user and the same filter, and Basic auth stays a login of
the gallery. A user with no password, no provider id and no pending invite
cannot sign in, and the user's form says so.

**The admin page is server HTML.** `/admin/` sits under the gate with the API
routes; a request whose verified user is not an admin is 403. It is rendered
with Go's html/template package beside `go/internal/server/webapp.go`, forms
only, no script: zero bytes of the webapp's 450,000-byte budget, which stands
at 446,393 (`specs/2/5-server-owned-search.md:135`). The owner's later server
HTML of [spec 4/2](../4/2-html-fragments.md) renders the same way.

The page has two parts. Users: one stacked form per user, not a table row,
so it fits a phone, with username, display name (spec 1/3), filter, admin,
the sign-in state of spec 1/2 per provider (none, invited with the invite
link shown, or linked) and the count of entries the filter shows; the form
changes filter, admin and password, Invite and Unlink buttons change the
sign-in state, one form adds a user, one button deletes a user. With inline
`server.auth.users` the forms are absent and one sentence
says users live in the configuration file. Who sees what: a table with a row
per source, per directory and per tag, a column per user and one for
`anonymous`, and in each cell the count of entries that user sees in that
row; it sits in a wrapper that scrolls sideways so the page does not. It is
the suggestion route's directory and tag counting run once per user, with
sources counted the same way, on request and uncached: ten users over
100,000 entries are ten passes.

Cut: a checkbox folder picker. A filter is text, validated on save, and the
second table shows its effect; a filter an admin could not type could not be
read back into checkboxes either.

## Configuration and routes (proposed)

| Item | Behavior |
| --- | --- |
| `server.auth.usersFile` | The YAML list of users; exclusive with `server.auth.users`; resolved as `events.file` is |
| `admin`, `google`, `facebook`, `invite`, `invited`, `name`, `picture` on a user | Optional; `admin` opens `/admin/`; `google` and `facebook` are the provider ids and `invite` and `invited` the pending invite of spec 1/2; `name` and `picture` are the account page of spec 1/3 |
| `server.auth.trustedProxies` | IPv4 networks whose `X-Forwarded-For` is believed; the client is then the rightmost address not in the list. Default none: the peer address is the client |
| `server.publicUrl` | Its host, `localhost` and an IP literal are the only `Host` values the server answers, port stripped; any other is 421 |
| `GET /admin/` | The two parts; 403 for a verified user who is not an admin |
| `POST /admin/users` | Adds or replaces one user from `username`, `filter`, `admin` and an optional `password`; a failed check, the username rule and a save that would leave no admin included, is 400 naming it |
| `POST /admin/users/{name}/delete` | Removes the user |
| `POST /admin/users/{name}/invite`, `POST /admin/users/{name}/unlink` | The invite and the unlink of spec 1/2 |

## An edit takes effect at once (proposed)

A save parses the filter and runs it once against no entries, the two checks
`NewQueryExecutor` runs at startup (`go/internal/server/user_filter.go:51-62`,
`go/internal/server/query_executor.go:57-66`); with RV92 fixed this refuses a
filter with any expression nothing serves. A failure is 400 naming the user
and the error, and nothing is written. On success the server writes the file
through a temporary name and a rename, builds a new `*server.Auth` and a new
executor from the list, and swaps them under `stateMutex`
(`go/cmd/reveries/main.go:83`), the lock a database reload already takes
(`go/cmd/reveries/state.go:49-53`). The gate and `executeQuery`
(`go/cmd/reveries/query.go:43`) read the current pair per request. A removed
user is 401 on their next request, a changed filter applies to their next
query, and a session of spec 1/2 carries the username only, so it follows. A
save that would leave no user or no admin is 400, and a users file that is
missing at startup is an error, because an empty list turns the gate off
(`go/internal/server/auth.go:62-67`) and opens the gallery.

## Folding three galleries

One configuration with three `sources[]` entries, each with its own index
name, and one `storage.dir`, `database.file` and `events.file`. One user per
former gallery with `filter: index = <name>`, and the admin without a filter.
The entry id is the SHA-1 of the file (`go/internal/database/build.go:385`,
`go/internal/database/build.go:910`), the same in HomeGallery, so the three
events files concatenate line by line, and a photo present in two galleries is
one entry with two files. One import rebuilds the storage and the database.
Nothing here is new mechanism; the shape is three sources and three filters.

## Defects that are part of the work

The filter is a boundary only once these are fixed. Each has a test in
`go/cmd/reveries/auth_test.go:202-321` or the file BUGS.md names, skipped with
its RV number (`go/cmd/reveries/auth_test.go:203`); the fix removes the skip.

| Entry | Why it blocks | Fix |
| --- | --- | --- |
| RV92 | a filter such as `tag in (x)` shows that user every entry | both `HandleError` paths (`go/internal/server/query_context.go:72-86`) return an error for every node type nothing serves |
| RV104 | a name in an unchecked Basic header escapes the public filter and any filter | the request carries a username only after `Matches` or a session accepts it |
| RV83 | a hidden entry's previews, originals, tags and tag history are reachable by hash, filename or id | below |
| RV89 | a spoofed `X-Forwarded-For` passes the IP rules | `ClientIP` believes the header only from a peer in `server.auth.trustedProxies` and takes the rightmost address not in that list; without the key the peer address is the client |
| RV91 | a page on another site reads the database and posts tags with cached Basic credentials | drop `Access-Control-Allow-Origin: *` and the preflight, wrap the protected routes in `http.NewCrossOriginProtection` as `/mcp` is (`go/cmd/reveries/mcp.go:158`), require `Content-Type: application/json` on `/api/events` |
| RV94 | `reveries server --user owner:pw` cannot start | `splitPairs` returns `map[string]any` |

RV83's fix is one rule on every route that does not run a query: resolve the
request to its entry, then run the requesting user's filter over that one
entry with `executeQuery`. `/files/<name>` reassembles the id from the storage
name, the two directory segments plus the prefix before the suffix
(`go/internal/storage/storage_path.go:22-29`); `/api/sources/<index>/<file>`
finds the entry by index and filename; `POST /api/events`
(`go/cmd/reveries/events.go:99`) and the MCP `tag` tool
(`go/cmd/reveries/mcp.go:128`) answer 403 unless every target id is visible;
`GET /api/events.json` (`go/cmd/reveries/events.go:82`) and the stream
(`go/cmd/reveries/events.go:147`) hand a user only the events all of whose
target ids the filter shows, so an event with one hidden target is left out.
The webapp reads the stream as a refresh signal only
(`packages/webapp/src/api/api.ts:41-49`).

Shipped with the same change because each is a few lines on the same files:
RV106, a request whose `Host`, port stripped, is not the host of
`server.publicUrl`, not `localhost` and not an IP literal is 421; the bind
address is no test, because the live bind is `0.0.0.0`
(`deploy/ansible/roles/reveries/templates/reveries.config.yml.j2:17`) and the
container healthcheck calls `127.0.0.1`
(`deploy/ansible/roles/reveries/templates/docker-compose.yml.j2:62`), while
DNS rebinding puts the attacker's domain name in `Host`, which the rule
refuses. RV105, the sources route (`go/cmd/reveries/sources.go:21-49`) sends
`X-Content-Type-Options: nosniff` and `Content-Disposition: attachment` with
the file it resolved; RV130, `Cache-Control: private` on `/files` and
`/api/sources` when auth is configured (`go/cmd/reveries/main.go:502-504`,
`go/cmd/reveries/sources.go:48`); RV132, `strings.Cut` on the first colon.
RV89, RV91 and RV106 are marked needs sign-off in BUGS.md; the owner decided
them on 2026-10-17 as this table and the configuration table state.

## What changes for an existing deployment

Nothing for a gallery without users. A gallery with inline users keeps
working and its admin page is read-only; where its IP rules let an address
through without credentials, that address sees nothing until
`server.auth.public.filter` names what it may see. A gallery behind a proxy that relied on `X-Forwarded-For` to allow a network
without passwords names the proxy in `trustedProxies` or sets `deny: all`.
`ARCHITECTURE.md:155-170` describes the filters as not an access-control
list; that paragraph changes with the code.

## Acceptance

1. A filtered user asking for a hidden entry's preview under `/files/`, its
   original under `/api/sources/`, or posting a tag event naming its id, alone
   or beside a visible id, gets 404, 404 and 403; `/api/events.json` and the
   stream carry no event naming that id.
2. Saving a user whose filter is `tag in (x)` answers 400 naming the user; a
   configuration with that filter does not start.
3. On the admin page a non-admin is 403. Adding a user with `index = club`
   makes that user's next request see only that source without a restart;
   changing the filter applies to the next query; deleting the user makes
   the next request 401.
4. The counts in the second table equal the suggestion route's counts for
   each user, `anonymous` included.
5. A configuration with three sources and one user per index shows each user
   only its source and the admin everything; a tag event written in one
   former gallery's file applies after the files are concatenated.
6. The six skipped tests in `go/cmd/reveries/auth_test.go` run and pass. A
   remote peer sending `X-Forwarded-For: 127.0.0.1` is 401 without
   `trustedProxies`; with the peer listed, the rightmost address not in the
   list is the client. A request with a foreign `Host` is 421; `localhost`
   and an IP literal pass.
7. `reveries server --user owner:pw` starts and the user can log in.
8. With users and no public filter, a whitelisted request without
   credentials gets zero entries; with a public filter it gets what the
   filter names.

## Unverified

- The second table at 100,000 entries and ten users against the memory cap
  of 512 MiB. Probe: the admin handler in
  `go/cmd/reveries/search_latency_linux_test.go`'s fixture.
- The three HomeGallery events files on the owner's host concatenate without
  an id that is not a SHA-1. Probe: concatenate them into a copy and start
  the server on it.
- A users file written by yaml.v3 reads back through the configuration
  loader's YAML path with identical values for every password scheme. Probe:
  a round-trip test over the three schemes `parsePassword` reads.

## Code pointers

- `go/internal/server/user_filter.go` — the one visibility mechanism.
- `go/internal/server/auth.go` — `NewAuth`, `Matches`, `WithUser`,
  `Middleware`, `ClientIP`; RV104, RV89 and RV132 land here.
- `go/internal/server/query_context.go` — `HandleError`; RV92 lands here.
- `go/internal/server/query_executor.go` — the startup check a save reuses.
- `go/cmd/reveries/config.go` — `authConfig`, `userConfig`, `validateAuth`;
  `usersFile`, `admin` and the relaxed password rule.
- `schema/server.schema.json` — the `server.auth` keys derive from here.
- `go/cmd/reveries/main.go` — `routes()`, `handleFiles`; the per-request gate
  and `/admin/`.
- `go/cmd/reveries/state.go` — the lock the swap joins.
- `go/cmd/reveries/suggest.go` — the counting the second table runs per user.
- `go/cmd/reveries/generation.go` — directories and tags per entry.
- `go/cmd/reveries/events.go`, `go/cmd/reveries/sources.go`,
  `go/cmd/reveries/mcp.go` — the routes RV83 closes.
- `go/internal/server/http_middleware.go` — `CORS`; RV91 lands here.
- `go/internal/cli/map_config.go` — `splitPairs`; RV94 lands here.
- `go/cmd/reveries/auth_test.go` — the skipped tests.
- `tests/e2e/specs/auth.spec.js` — the access flow that extends.
