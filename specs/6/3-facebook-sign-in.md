---
status: draft
---

# Facebook sign-in

Facebook sign-in is a second way for a browser to prove which configured user
it is: a Facebook account whose primary email address equals a user's `email`,
kept in a session cookie the gate accepts as it accepts a Basic header.

## Problem

The server knows a person one way: a Basic `Authorization` header checked
against the configured users (`go/internal/server/auth.go:146-176`, the gate
at `go/internal/server/auth.go:253-286`), or an address the IP rules let
through without credentials. The owner wants "the rights by facebook account
login", if it is easy, with Basic auth kept for now.

Basic auth also serves clients that cannot follow a browser redirect: the MCP
endpoint replays each tool call against the protected routes with the
request's headers (`go/cmd/reveries/mcp.go:49`), the `fetch` and `cast`
commands call the protected routes from a process
(`go/internal/fetch/fetch.go:66`, `go/cmd/reveries/cli_cast.go:28`), and the
e2e flows send credentials with
every request (`tests/e2e/specs/auth.spec.js:33`). Facebook cannot replace
that, so it sits beside it.

## Approach

The OAuth 2.0 authorization-code flow Meta documents for a manually built
login
(https://developers.facebook.com/docs/facebook-login/guides/advanced/manual-flow),
written with net/http, encoding/json, crypto/rand and crypto/hmac: no SDK, no
new Go dependency, no JavaScript. The server redirects the browser to
Facebook's dialog, exchanges the returned code for an access token
server-to-server with the app secret, asks the Graph API for the account's
`id` and `email`, discards the token, and keeps a session.

The identity is the email address. The account's primary address, compared
ASCII case-insensitively with a user's `email`
([spec 6/2](2-user-access.md)), is that user, so the user's filter applies
through `UserFilter` unchanged. An address that matches no user gets one page
saying there is no gallery user for it, naming the address and the app-scoped
`id` so the admin can add the user. The one caveat is Facebook's: `email` "will
not be returned if no valid email address is available"
(https://developers.facebook.com/docs/graph-api/reference/user/), so an
account without one cannot sign in this way and the page says so; that person
gets a password. The app-scoped `id` is not stored: the owner names people by
address, and the admin page has an email field, not an id field.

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
one link, Continue with Facebook, with `return` set to the requested path. A
person in a browser sees the native password dialog over the page; cancelling
it shows the link. The alternative, no challenge on the index page when
Facebook is configured, takes the dialog away from Basic browser users, which
the owner keeps for now.

## Configuration (proposed)

`server.auth.facebook` with `appId` and `appSecret` turns the flow on.
`server.publicUrl` is required with it: the redirect URI is
`<publicUrl>/auth/facebook/callback`, registered at Facebook character for
character, because Strict Mode "requires an exact match from your Valid OAuth
redirect URIs list" and Enforce HTTPS is on for every app created since March
2018 (https://developers.facebook.com/docs/facebook-login/security). The host
of `publicUrl` is also the host RV106 allows (spec 6/2).

`server.auth.users[]` and the users file gain the optional `email`; a user
needs a password or an email. `validateAuth` requires a password today
(`go/cmd/reveries/config.go:355-359`).

## Sign-in flow (proposed)

| Request | Behavior |
| --- | --- |
| `GET /auth/facebook?return=<path>` | Sets a ten-minute `reveries_state` cookie holding 16 random bytes and the return path, then redirects to `https://www.facebook.com/<version>/dialog/oauth` with `client_id`, `redirect_uri`, `state` and `scope=email` |
| `GET /auth/facebook/callback?code=&state=` | Compares `state` with the cookie; gets `https://graph.facebook.com/<version>/oauth/access_token` with `client_id`, `redirect_uri`, `client_secret` and `code`; gets `/<version>/me?fields=id,email` with the token and `appsecret_proof`; matches the address to a user; creates the session; redirects to the return path. Any failure is 400 with one plain sentence and no session |
| `GET /auth/` | One server-rendered page: the signed-in username with a Sign out form and, for an admin, the link to `/admin/`; or the Continue with Facebook link |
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
discarded after `/me`. The Settings menu of the webapp
(`packages/webapp/src/navbar/Menu.tsx:32`) gains one link to `/auth/`.

## Gate behavior (proposed)

The gate exists when `server.auth` names users or a users file; `NewAuth`
returns nil without users (`go/internal/server/auth.go:62-67`). Its order per
request: the IP rules, then the session cookie, then the Basic header. The
username reaches the request only from a verified source, which is RV104's fix
in spec 6/2; a session names its user and the user is looked up per request,
so a user deleted on the admin page is 401 on the next request.

`/auth/facebook` and its callback mount beside `/health`, outside the gate;
`/auth/` and the logout are inside it. `/auth` joins `reservedHTTPPath`
(`go/cmd/reveries/middleware.go:54-63`) so the webapp never serves it. The
`state` cookie, `SameSite=Lax` and the cross-origin protection of spec 6/2
cover the forms.

## The Facebook app

A Meta developer account, a Consumer app with the Facebook Login product, the
redirect URI under Valid OAuth redirect URIs. Who may then sign in is Meta's
rule, not the gallery's. The `email` and `public_profile` permissions start at
Standard Access, which "can only be requested from app users who have a role
on the requesting app"
(https://developers.facebook.com/docs/graph-api/overview/access-levels/). A
Tester is such a role: a regular Facebook account that accepts an invitation,
no developer account needed, and "most apps, not linked, can have up to 50
testers" (https://developers.facebook.com/docs/development/build-and-test/app-roles).
For a family or a club the app stays in Development mode and each person is a
Tester; nothing is reviewed or published. Anyone with a Facebook account can
sign in only once the app is Live and the two permissions are switched to
Advanced Access, for which a Consumer app is "automatically eligible" with a
manual switch; whether that switch asks for Business Verification is
unverified below.

Server side: one outbound HTTPS request pair per sign-in, to
`graph.facebook.com`; the runtime image has `ca-certificates`
(`Dockerfile:36`). golang.org/x/oauth2 is an indirect dependency
(`go/go.mod:17`) and stays indirect.

## What changes for an existing deployment

Nothing until `server.auth.facebook` is set. The live gallery has no
`server.auth`; it gains users through spec 6/2 first. The e2e auth instance
(`tests/e2e/run-local.sh:282`) keeps its Basic users and gains a loopback
Facebook double for the flow test.

## Acceptance

1. A request without credentials gets 401 with the Basic challenge and a body
   holding the Continue with Facebook link; `/health`, `/ready` and assets
   stay open (`go/cmd/reveries/auth_test.go:84-125` extends).
2. A callback with a mismatched `state`, a token endpoint that answers an
   error, or a `/me` without `email` creates no session and answers 400.
3. An address equal to a configured user's `email` queries with that user's
   filter; an address with no user gets the no-user page and no session.
4. Sign out deletes the session; the old cookie is 401 again.
5. The local flow signs in against a loopback double of the dialog, the
   token endpoint and `/me`, switched in through a package variable in the
   test and never through configuration; the Facebook end is checked by hand
   on the live gallery before promotion.

## Unverified

- Advanced Access for `email` and `public_profile` on a Consumer app without
  Business Verification. Probe: switch them on a test app and read what the
  dashboard asks for.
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
  the `facebook` block and the `email` field.
- `schema/server.schema.json` — the `server.auth` schema the keys derive from.
- `go/cmd/reveries/main.go` — `routes()`: `/auth/facebook` mounts beside
  `/health`, outside the gate.
- `go/cmd/reveries/middleware.go` — `reservedHTTPPath`: `/auth` joins it.
- `go/internal/server/webapp.go` — `BrowserBasePath`: the cookie path.
- `packages/webapp/src/navbar/Menu.tsx` — the Settings menu; the link to
  `/auth/`.
- `go/cmd/reveries/auth_test.go` — the gate cases.
- `tests/e2e/run-local.sh`, `tests/fixtures/e2e-media/reveries.auth.config.yml`
  — the auth instance the flows start.
