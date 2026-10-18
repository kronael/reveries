---
status: planned
---

# Sign-in with Google and Facebook

Sign-in with Google or Facebook is a second way for a browser to prove which
configured user it is: an account at one provider bound to the user once
through an invite link, known afterwards by the id the provider returns, and
kept in a session cookie the gate accepts as it accepts a Basic header.

## Problem

The server knows a person one way: a Basic `Authorization` header checked
against the configured users (`go/internal/server/auth.go:146-176`, the gate
at `go/internal/server/auth.go:253-286`), or an address the IP rules let
through without credentials. The owner wants "the rights by facebook account
login", used "just as an OAuth app, not access Facebook", with the person
reaching the gallery "through an invite URL" and then signing in, and on
2026-10-18 added Google beside Facebook. Basic auth stays: a user may carry a
password, a Google id, a Facebook id, or several, and each reaches the same
user and the same filter.

Basic auth also serves clients that cannot follow a browser redirect: the MCP
endpoint replays each tool call against the protected routes with the
request's headers (`go/cmd/reveries/mcp.go:49`), the `fetch` and `cast`
commands call the protected routes from a process
(`go/internal/fetch/fetch.go:66`, `go/cmd/reveries/cli_cast.go:28`), and the
e2e flows send credentials with every request
(`tests/e2e/specs/auth.spec.js:33`). A provider cannot replace that, so it
sits beside it.

## Approach

The OAuth 2.0 authorization-code flow, written with net/http, encoding/json,
crypto/rand and crypto/hmac: no SDK, no new Go dependency, no JavaScript. The
server redirects the browser to the provider's dialog, exchanges the returned
code for an access token server-to-server with the client secret, asks the
provider for the account's id, discards the token, and keeps a session. The
provider-specific part is one table in one file; the invite binding, the
session store, the sign-in page and the gate see a provider name and an id:

| Provider | Authorize | Token | Identity | Id field | Scope | Proof |
| --- | --- | --- | --- | --- | --- | --- |
| `facebook` | `https://www.facebook.com/v25.0/dialog/oauth` | `https://graph.facebook.com/v25.0/oauth/access_token` | `https://graph.facebook.com/v25.0/me?fields=id` | `id` | none | `appsecret_proof` on the identity call |
| `google` | `https://accounts.google.com/o/oauth2/v2/auth` | `https://oauth2.googleapis.com/token` | `https://openidconnect.googleapis.com/v1/userinfo` | `sub` | `openid` | none |

Facebook follows Meta's manually built login
(https://developers.facebook.com/docs/facebook-login/guides/advanced/manual-flow).
The dialog is requested without a `scope`, so the app holds only
`public_profile`, which Meta "automatically granted to all apps"
(https://developers.facebook.com/docs/permissions/reference/public_profile)
and calls "always required"
(https://developers.facebook.com/docs/facebook-login/guides/permissions). The
one Graph call is `/me?fields=id`; `id` is "the app user's App-Scoped User
ID", unique to this app
(https://developers.facebook.com/docs/graph-api/reference/user/). Google
follows its OAuth 2.0 flow for web servers
(https://developers.google.com/identity/protocols/oauth2/web-server) with the
scope `openid` alone; `sub` is the account's identifier, which Google's
OpenID Connect page describes as unique among all Google accounts and never
reused (https://developers.google.com/identity/openid-connect/openid-connect).
No name, no address, no picture, nothing else of the account is read or
stored.

The identity is a binding the admin starts. One invite link, made on the
admin page of [spec 1/1](1-user-access.md) for one user, opens the sign-in
page; the person picks a provider, and the id that comes back is written on
that user as `facebook` or `google`, so from then on an account with that id
at that provider is that user, and the user's filter applies through
`UserFilter` unchanged. The alternative, matching an address, reads data the
owner does not want read and fails for an account without one; the id costs
one link per person instead. An id that is bound to no user, and arrives
without an invite, gets one page saying there is no gallery user for this
account, naming the provider and the id, so an operator with inline
`server.auth.users` can write it into the user's key by hand.

The session store is memory: sessions, 32 random bytes in unpadded base64url
mapped to a username and an expiry, and pending sign-ins, kept under the
`state` value for ten minutes. A restart signs every browser out and the next
request shows the sign-in page again; the provider remembers the account, so
coming back is one click. A session value is always freshly drawn; a value
arriving in a cookie is never adopted. The cookie is `reveries_session` with
`HttpOnly`, `Secure`, `SameSite=Lax`, a 30-day life and `Path` equal to the
path of `server.publicUrl`, which a configured provider requires. Without
`publicUrl` the path is the browser base path (`BrowserBasePath`,
`go/internal/server/webapp.go:41-53`), which on the live gallery is `/`
(`basePath: /` and no `publicUrl`,
`deploy/ansible/roles/reveries/templates/reveries.config.yml.j2:16-22`),
shared with every other site on krons.cx; `publicUrl` carries the `/reveries/`
prefix the browser sees and the prefix-stripping proxy removes.

The 401 body is the sign-in page, which also answers `GET /auth/sign-in`
outside the gate. Every refused request keeps the Basic challenge header it
sends today (`go/internal/server/auth.go:281`), so Basic clients, `curl -u`
and the e2e credentials are unchanged, and the body gains one link per
configured provider, Continue with Google and Continue with Facebook, with
`return` set to the requested path, and Sign in with a password, a link to
the requested path itself, which raises the browser's dialog again. A person
in a browser sees the native password dialog over the page; cancelling it
shows the links. The alternative, no challenge on the index page when a
provider is configured, takes the dialog away from Basic browser users, and
Basic stays a login of the gallery.

## Instagram

Instagram sign-in is not offered. Meta turned off the Instagram Basic Display
API on 2024-12-04
(https://developers.facebook.com/docs/instagram-platform/changelog), and the
Instagram API that replaces it needs a business or creator account
(https://developers.facebook.com/docs/instagram-platform/overview/), so a
personal account cannot sign in.

## The invite (proposed)

Invite on a user's form writes two keys on that user in the users file:
`invite`, 16 random bytes in unpadded base64url, and `invited`, the time in
RFC 3339. The form then shows the link
`<publicUrl>auth/sign-in?invite=<token>` for the admin to copy: one link,
whichever provider the person chooses. The link is valid for seven days from
`invited` and once: the binding that succeeds deletes both keys, so the
second opening of a used link, and the first opening of a stale one, is 400
with one plain sentence and no binding. Seven days is the only expiry
mechanism, one comparison, because the whole risk of a bearer link is a copy
left in a chat.

Unlink on a provider deletes that provider's id; cancelling an invite deletes
`invite` and `invited`; both sign that user's sessions out through the
per-request lookup of spec 1/1. Invite is offered while the user has a
provider left to link; invited again, a user gets a new token and the old
link is 400. One id binds to one user per provider: a callback whose id
already sits on another user is 400 and binds nothing. Why the users file and
not memory: the admin sees pending invites after a restart, and the server
already owns that file.

## Configuration (proposed)

`server.auth.google` and `server.auth.facebook`, each `{clientId,
clientSecret}`, turn a provider on; a provider is offered only when both of
its values are set. `server.publicUrl` is required with either: the redirect
URI is `<publicUrl>auth/<provider>/callback`, registered at the provider
character for character, because Facebook's Strict Mode "requires an exact
match from your Valid OAuth redirect URIs list" and Enforce HTTPS is on for
every app created since March 2018
(https://developers.facebook.com/docs/facebook-login/security), and Google
matches its authorized redirect URIs the same way. The host of `publicUrl` is
also the host RV106 allows (spec 1/1).

`server.auth.users[]` and the users file carry the optional `google`,
`facebook`, `invite` and `invited` of a user. `validateAuth` requires a
password today (`go/cmd/reveries/config.go:355-361`); a user without one is
allowed, and spec 1/1 says what the admin page shows for a user nobody can
sign in as.

## Sign-in flow (proposed)

| Request | Behavior |
| --- | --- |
| `GET /auth/sign-in?return=<path>&invite=<token>` | The sign-in page: one link per configured provider to `/auth/<provider>` with the same `return` and `invite`, and Sign in with a password, a link to `return`, which raises the Basic dialog. It is also the 401 body |
| `GET /auth/{provider}?return=<path>&invite=<token>` | An unknown or unconfigured provider is 404. With `invite`, finds the user whose unexpired `invite` equals the token, else 400. Keeps a pending sign-in, the provider, the return path and the invite, for ten minutes under a fresh 32-byte `state` in the session store; sets the `reveries_state` cookie to the state alone; redirects to the authorize URL with `client_id`, `redirect_uri`, `response_type=code`, `state` and the scope when the table names one |
| `GET /auth/{provider}/callback?code=&state=` | Takes and deletes the pending sign-in under the cookie's state; the query `state` has to equal it and the provider has to match, else 400. Posts the code to the token URL with `client_id`, `redirect_uri`, `client_secret` and `code`; gets the identity URL with the token as `Authorization: Bearer`, plus `appsecret_proof` where the table says so; reads the id field as a non-empty string. With an invite: binds the id to the invited user if the invite is still on that user and unexpired and the id is on no user for that provider, writing the users file and deleting `invite` and `invited`. Then finds the user by the provider's key, creates the session, clears the state cookie and redirects to the return path; an id with no user gets the no-user page. Any failure is 400 with one plain sentence, no session and no binding |
| `GET /auth/` | The account page of [spec 1/3](3-account-page.md); it shows which providers the account is linked to and carries the Sign out form |
| `POST /auth/logout` | Deletes the session, clears the cookie, redirects to the base path |

`v25.0` is one constant in the table, from Meta's manual-flow document read
2026-10-17. The return path has to be a path under the public base, start
with one `/`, hold no `\` and no `//`; anything else becomes the base path,
so a redirect cannot leave the gallery. `appsecret_proof` is the HMAC-SHA256
of the access token keyed with the app secret, which Meta asks of server
calls (https://developers.facebook.com/docs/graph-api/guides/secure-requests/).
The token came from the provider's token endpoint over TLS with the client
secret, so the `debug_token` inspection the manual flow describes for tokens
handed in by clients is not needed. The token endpoint is posted for both
providers, as RFC 6749 defines it
(https://www.rfc-editor.org/rfc/rfc6749#section-3.2); Meta's manual-flow page
shows a GET, so the Facebook post is unverified below. There is no refresh
token and the access token is discarded after the identity call.

## Gate behavior (proposed)

The gate exists when `server.auth` names users or a users file; `NewAuth`
returns nil without users (`go/internal/server/auth.go:62-67`). Its order per
request, inside the `Host` check and the prefix stripping: the session
cookie, when the session exists, has not expired and its user still exists;
else the Basic header, when `Matches` accepts it; else the IP rules, which
admit `anonymous`; else 401 with the Basic challenge and the sign-in page as
the body. Today the IP rules come first and a whitelisted address skips the
credentials (`go/internal/server/auth.go:258-266`); credentials first keep a
signed-in person on a whitelisted network their own user instead of
`anonymous`. A cookie that names no live session is never a user; the request
falls through to the next step. The username reaches the request only from a
verified source, which is RV104's fix in spec 1/1; a session names its user
and the user is looked up per request, so a user deleted or unlinked on the
admin page is 401 on the next request.

`/auth/sign-in`, `/auth/{provider}` and its callback mount beside `/health`,
outside the gate; `/auth/` and the logout are inside it. `/auth` joins
`reservedHTTPPath` (`go/cmd/reveries/middleware.go:54-63`) so the webapp never
serves it. The `state` cookie, `SameSite=Lax` and the cross-origin protection
of spec 1/1 cover the forms.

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
unverified below. The id is scoped to the app, so a new app orphans every
bound user and each is invited again.

## The Google client

A Google Cloud project with an OAuth client of the Web application type, the
redirect URI under Authorized redirect URIs, and a consent screen. Who may
sign in while the consent screen is in Testing, and what publishing it asks
for when the only scope is `openid`, is unverified below.

Server side: one outbound HTTPS request pair per sign-in, to
`graph.facebook.com` or to Google's token and userinfo hosts; the runtime
image has `ca-certificates` (`Dockerfile:36`). golang.org/x/oauth2 is an
indirect dependency (`go/go.mod:17`) and stays indirect.

## What changes for an existing deployment

Nothing until `server.auth.google` or `server.auth.facebook` is set. The live
gallery has no `server.auth`; it gains users through spec 1/1 first. The e2e
auth instance (`tests/e2e/run-local.sh:282`) keeps its Basic users and gains a
loopback provider double for the flow test.

## Acceptance

1. A request without credentials gets 401 with the Basic challenge and a body
   holding one Continue link per configured provider and Sign in with a
   password; an unconfigured provider has no link and its `/auth/<provider>`
   is 404; `/health`, `/ready` and assets stay open
   (`go/cmd/reveries/auth_test.go:84-125` extends).
2. An invite link opens the sign-in page; through either provider the
   callback writes the id on the invited user, deletes `invite` and
   `invited`, and creates a session. The same link again is 400; a link
   whose `invited` is eight days old is 400; after Unlink and Invite the old
   link is 400 and the new one binds.
3. A bound id signs in without an invite and queries with that user's
   filter; an unbound id gets the no-user page and no session; an id bound to
   one user does not bind to a second; a session cookie carried into the
   callback is replaced, never adopted.
4. A callback with a mismatched or replayed `state`, a token endpoint that
   answers an error, or an identity answer without the id field creates no
   session and no binding. Google's authorize request carries `scope=openid`
   and Facebook's carries no `scope`; Facebook's identity call carries the
   `appsecret_proof` the double recomputes.
5. Sign out deletes the session; the old cookie is 401 again. Unlink makes
   the linked user's next request 401.
6. The local flow runs against a loopback double of the dialog, the token
   endpoint and the identity URL for both providers, switched in through a
   package variable in the test and never through configuration; each
   provider's end is checked by hand on the live gallery when its keys
   exist.

## Unverified

- Facebook accepts a POST to its token endpoint and `Authorization: Bearer`
  on `/me`; Meta's manual-flow page shows a GET with the token in the query.
  Probe: the first sign-in with real keys; the fallback is a GET with the same
  parameters for Facebook alone.
- The dialog asks the person for the public profile only when no `scope` is
  sent. Probe: open the flow with the test app and read the consent screen.
- Advanced Access for `public_profile` on a Consumer app without Business
  Verification, and what the Live switch requires beyond it. Probe: switch
  the test app and read what the dashboard asks for.
- A Tester invitation reaches an account that is not a developer and is
  accepted from Facebook's settings. Probe: invite one such account.
- Google's consent screen in Testing admits only listed test users, and
  `openid` alone asks for no app verification when it is published. Probe:
  create the client and read the consent screen page.
- A cookie whose `Path` is the path of `publicUrl` reaches the server through
  the prefix-stripping proxy at krons.cx/reveries/ on every request the page
  makes. Probe: the local flow's prefix instance
  (`tests/e2e/prefix-proxy.mjs`) with a session.
- Facebook accepts an `http://localhost` redirect URI for a Development-mode
  app. Probe: register one; the tests do not depend on it.

## Code pointers

- `go/internal/server/auth.go` — the gate, `Credentials`, `WithUser`,
  `RequestUser`; the session read and the gate order extend these.
- `go/cmd/reveries/config.go` — `authConfig`, `userConfig`, `validateAuth`;
  the `google` and `facebook` blocks and the four user keys.
- `schema/server.schema.json` — the `server.auth` schema the keys derive from.
- `go/cmd/reveries/main.go` — `routes()`: `/auth/sign-in`, `/auth/{provider}`
  and its callback mount beside `/health`, outside the gate.
- `go/cmd/reveries/middleware.go` — `reservedHTTPPath`: `/auth` joins it.
- `go/internal/server/webapp.go` — `BrowserBasePath`: the cookie path without
  `publicUrl`.
- `deploy/ansible/roles/reveries/templates/reveries.config.yml.j2` — the live
  `basePath` and the `publicUrl` the deploy adds.
- `go/cmd/reveries/auth_test.go` — the gate cases.
- `tests/e2e/run-local.sh`, `tests/fixtures/e2e-media/reveries.auth.config.yml`
  — the auth instance the flows start.
