---
status: planned
---

# Facebook sign-in

Facebook sign-in is a second way for a browser to prove which configured user
it is: a Facebook account bound to the user once through an invite link, known
afterwards by its app-scoped user id, and kept in a session cookie the gate
accepts as it accepts a Basic header.

## Problem

The server knows a person one way: a Basic `Authorization` header checked
against the configured users (`go/internal/server/auth.go:146-176`, the gate
at `go/internal/server/auth.go:253-286`), or an address the IP rules let
through without credentials. The owner wants "the rights by facebook account
login", used "just as an OAuth app, not access Facebook", with the person
reaching the gallery "through an invite URL" and then signing in with
Facebook. Basic auth stays: a user may carry a password, a Facebook id, or
both, and either reaches the same user and the same filter.

Basic auth also serves clients that cannot follow a browser redirect: the MCP
endpoint replays each tool call against the protected routes with the
request's headers (`go/cmd/reveries/mcp.go:49`), the `fetch` and `cast`
commands call the protected routes from a process
(`go/internal/fetch/fetch.go:66`, `go/cmd/reveries/cli_cast.go:28`), and the
e2e flows send credentials with every request
(`tests/e2e/specs/auth.spec.js:33`). Facebook cannot replace that, so it sits
beside it.

## Approach

The OAuth 2.0 authorization-code flow Meta documents for a manually built
login
(https://developers.facebook.com/docs/facebook-login/guides/advanced/manual-flow),
written with net/http, encoding/json, crypto/rand and crypto/hmac: no SDK, no
new Go dependency, no JavaScript. The server redirects the browser to
Facebook's dialog, exchanges the returned code for an access token
server-to-server with the app secret, asks the Graph API for the account's
`id`, discards the token, and keeps a session.

The gallery reads one value from Facebook. The dialog is requested without a
`scope`, so the app holds only `public_profile`, which Meta "automatically
granted to all apps"
(https://developers.facebook.com/docs/permissions/reference/public_profile)
and calls "always required"
(https://developers.facebook.com/docs/facebook-login/guides/permissions). The
one Graph call is `/me?fields=id`; `id` is "the app user's App-Scoped User
ID", unique to this app
(https://developers.facebook.com/docs/graph-api/reference/user/). No name, no
address, no picture, nothing else of the account is read or stored.

The identity is a binding the admin starts. An invite link, made on the admin
page of [spec 1/1](1-user-access.md) for one user, opens the Facebook flow;
the id that comes back is written on that user as `facebook`, and from then
on an account with that id is that user, so the user's filter applies through
`UserFilter` unchanged. The alternative, matching an address, reads data the
owner does not want read and fails for an account without one; the id costs
one link per person instead. An id that is bound to no user, and arrives
without an invite, gets one page saying there is no gallery user for this
Facebook account, naming the id, so an operator with inline
`server.auth.users` can write it into `facebook` by hand.

The session store is memory: 32 random bytes in unpadded base64url, mapped to
a username and an expiry. A restart signs every browser out and the next
request shows the sign-in page again; Facebook remembers the account, so
coming back is one click. The cookie is `reveries_session` with `HttpOnly`,
`Secure`, `SameSite=Lax`, a 30-day life and `Path` equal to the browser base
path (`BrowserBasePath`, `go/internal/server/webapp.go:41`), because behind
the prefix-stripping proxy the browser sees `/reveries/` while the router sees
`/`.

The 401 body is the sign-in page. Every refused request keeps the Basic
challenge header it sends today (`go/internal/server/auth.go:281`), so Basic
clients, `curl -u` and the e2e credentials are unchanged, and the body gains
two choices: Continue with Facebook, with `return` set to the requested
path, and Sign in with a password, a link to the requested path itself,
which raises the browser's dialog again. A person in a browser sees the
native password dialog over the page; cancelling it shows the two choices.
The alternative, no challenge on the index page when Facebook is configured,
takes the dialog away from Basic browser users, and Basic stays a login of
the gallery.

The Facebook-specific part is one value in one file: the dialog URL, the
token URL, the identity URL and the name of the id field. The invite
binding, the session store, the sign-in page and the gate see a provider
name and an id. Google OAuth is deferred to a later spec: it is the same
value with Google's three endpoints and `sub` as the id, a `google` key
beside `facebook` on the user and one more link on the sign-in page, about
80 lines and a Google Cloud OAuth client. It follows only if Facebook turns
out not to be enough.

## The invite (proposed)

Invite on a user's row writes two keys on that user in the users file:
`invite`, 16 random bytes in unpadded base64url, and `invited`, the time in
RFC 3339. The row then shows the link
`<publicUrl>/auth/facebook?invite=<token>` for the admin to copy. The link is
valid for seven days from `invited` and once: the binding that succeeds
deletes both keys, so the second opening of a used link, and the first
opening of a stale one, is 400 with one plain sentence and no binding. Seven
days is the only expiry mechanism, one comparison, because the whole risk of
a bearer link is a copy left in a chat.

Unlink deletes `facebook`, `invite` and `invited`; it is the cancel of a
pending invite and the removal of a linked account, and it signs that user's
sessions out through the per-request lookup of spec 1/1. Invite is offered
while the user has no `facebook`; invited again, a user gets a new token and
the old link is 400. One id binds to one user: a callback whose id already
sits on another user is 400 and binds nothing. Why the users file and not
memory: the admin sees pending invites after a restart, and the server
already owns that file.

## Configuration (proposed)

`server.auth.facebook` with `appId` and `appSecret` turns the flow on.
`server.publicUrl` is required with it: the redirect URI is
`<publicUrl>/auth/facebook/callback`, registered at Facebook character for
character, because Strict Mode "requires an exact match from your Valid OAuth
redirect URIs list" and Enforce HTTPS is on for every app created since March
2018 (https://developers.facebook.com/docs/facebook-login/security). The host
of `publicUrl` is also the host RV106 allows (spec 1/1).

`server.auth.users[]` and the users file carry the optional `facebook`,
`invite` and `invited` of a user. `validateAuth` requires a password today
(`go/cmd/reveries/config.go:355-359`); a user without one is allowed, and
spec 1/1 says what the admin page shows for a user nobody can sign in as.

## Sign-in flow (proposed)

| Request | Behavior |
| --- | --- |
| `GET /auth/facebook?return=<path>&invite=<token>` | With `invite`, finds the user whose unexpired `invite` equals the token, else 400. Sets a ten-minute `reveries_state` cookie holding 16 random bytes, the return path and the invited username, then redirects to `https://www.facebook.com/<version>/dialog/oauth` with `client_id`, `redirect_uri` and `state`, and no `scope` |
| `GET /auth/facebook/callback?code=&state=` | Compares `state` with the cookie; gets `https://graph.facebook.com/<version>/oauth/access_token` with `client_id`, `redirect_uri`, `client_secret` and `code`; gets `/<version>/me?fields=id` with the token and `appsecret_proof`. With an invited username in the cookie: binds the id to that user if the invite is still valid and the id is bound nowhere else, writing the users file. Then finds the user by `facebook`, creates the session and redirects to the return path; an id with no user gets the no-user page. Any failure is 400 with one plain sentence and no session |
| `GET /auth/` | The account page of [spec 1/3](3-account-page.md); it shows whether the account is linked to Facebook and carries the Sign out form |
| `POST /auth/logout` | Deletes the session, clears the cookie, redirects to the base path |

`<version>` is one constant in the code, `v25.0` in Meta's manual-flow
document read 2026-10-17. The return path has to be relative and under the
browser base path; anything else becomes the base path, so a redirect cannot
leave the gallery. `appsecret_proof` is the HMAC-SHA256 of the access token
keyed with the app secret, which Meta asks of server calls
(https://developers.facebook.com/docs/graph-api/guides/secure-requests/). The
token came from Facebook's token endpoint over TLS with the app secret, so
the `debug_token` inspection the manual flow describes for tokens handed in by
clients is not needed. There is no refresh token and the access token is
discarded after `/me`.

## Gate behavior (proposed)

The gate exists when `server.auth` names users or a users file; `NewAuth`
returns nil without users (`go/internal/server/auth.go:62-67`). Its order per
request: the IP rules, then the session cookie, then the Basic header. The
username reaches the request only from a verified source, which is RV104's fix
in spec 1/1; a session names its user and the user is looked up per request,
so a user deleted or unlinked on the admin page is 401 on the next request.

`/auth/facebook` and its callback mount beside `/health`, outside the gate;
`/auth/` and the logout are inside it. `/auth` joins `reservedHTTPPath`
(`go/cmd/reveries/middleware.go:54-63`) so the webapp never serves it. The
`state` cookie, `SameSite=Lax` and the cross-origin protection of spec 1/1
cover the forms.

## The Facebook app

A Meta developer account, a Consumer app with the Facebook Login product, the
redirect URI under Valid OAuth redirect URIs. Who may then sign in is Meta's
rule, not the gallery's. `public_profile` starts at Standard Access, which
"can only be requested from app users who have a role on the requesting app"
(https://developers.facebook.com/docs/graph-api/overview/access-levels/). A
Tester is such a role: a regular Facebook account that accepts an invitation,
no developer account needed, and "most apps, not linked, can have up to 50
testers" (https://developers.facebook.com/docs/development/build-and-test/app-roles).
For a family or a club the app stays in Development mode and each person is a
Tester at Facebook as well as invited at the gallery; nothing is reviewed or
published. For people who are not Testers the app has to be in Live mode,
since "Apps in Development mode can only request permissions from role users"
(https://developers.facebook.com/docs/development/build-and-test/app-modes),
with `public_profile` switched to Advanced Access, for which a Consumer app
is "automatically eligible" with a manual switch; whether that switch asks
for Business Verification, and what else the Live switch asks for, is
unverified below.

Server side: one outbound HTTPS request pair per sign-in, to
`graph.facebook.com`; the runtime image has `ca-certificates`
(`Dockerfile:36`). golang.org/x/oauth2 is an indirect dependency
(`go/go.mod:17`) and stays indirect.

## What changes for an existing deployment

Nothing until `server.auth.facebook` is set. The live gallery has no
`server.auth`; it gains users through spec 1/1 first. The e2e auth instance
(`tests/e2e/run-local.sh:282`) keeps its Basic users and gains a loopback
Facebook double for the flow test.

## Acceptance

1. A request without credentials gets 401 with the Basic challenge and a body
   holding the Continue with Facebook and Sign in with a password links;
   `/health`, `/ready` and assets
   stay open (`go/cmd/reveries/auth_test.go:84-125` extends).
2. An invite link opens the flow; the callback writes the id on the invited
   user, deletes `invite` and `invited`, and creates a session. The same link
   again is 400; a link whose `invited` is eight days old is 400; after
   Unlink and Invite the old link is 400 and the new one binds.
3. A bound id signs in without an invite and queries with that user's
   filter; an unbound id gets the no-user page and no session; an id bound to
   one user does not bind to a second.
4. A callback with a mismatched `state`, a token endpoint that answers an
   error, or a `/me` without `id` creates no session and no binding.
5. Sign out deletes the session; the old cookie is 401 again. Unlink makes
   the linked user's next request 401.
6. The local flow runs against a loopback double of the dialog, the token
   endpoint and `/me`, switched in through a package variable in the test
   and never through configuration; the Facebook end is checked by hand on
   the live gallery before promotion.

## Unverified

- The dialog asks the person for the public profile only when no `scope` is
  sent. Probe: open the flow with the test app and read the consent screen.
- Advanced Access for `public_profile` on a Consumer app without Business
  Verification, and what the Live switch requires beyond it. Probe: switch
  the test app and read what the dashboard asks for.
- A Tester invitation reaches an account that is not a developer and is
  accepted from Facebook's settings. Probe: invite one such account.
- A cookie whose `Path` is the browser base path reaches the server through
  the prefix-stripping proxy at krons.cx/reveries/ on every request the page
  makes. Probe: the local flow's prefix instance with a session.
- Facebook accepts an `http://localhost` redirect URI for a Development-mode
  app. Probe: register one; the tests do not depend on it.

## Code pointers

- `go/internal/server/auth.go` — the gate, `Credentials`, `WithUser`,
  `RequestUser`; the session read and the gate order extend these.
- `go/cmd/reveries/config.go` — `authConfig`, `userConfig`, `validateAuth`;
  the `facebook` block and the three user keys.
- `schema/server.schema.json` — the `server.auth` schema the keys derive from.
- `go/cmd/reveries/main.go` — `routes()`: `/auth/facebook` mounts beside
  `/health`, outside the gate.
- `go/cmd/reveries/middleware.go` — `reservedHTTPPath`: `/auth` joins it.
- `go/internal/server/webapp.go` — `BrowserBasePath`: the cookie path.
- `go/cmd/reveries/auth_test.go` — the gate cases.
- `tests/e2e/run-local.sh`, `tests/fixtures/e2e-media/reveries.auth.config.yml`
  — the auth instance the flows start.
