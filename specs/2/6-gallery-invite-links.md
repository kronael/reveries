---
status: planned
---

# Gallery invite links

A gallery invite link lets its recipient create an account with the access
an admin grants.

## The recipient needs an account of their own

Admin creates a named user before it can issue a link.
`bindInvite` fills in a provider ID on that row.
Account accepts a display name and a photo ID in a text field.
The recipient needs to set up both profile fields after signing in.
See `go/cmd/reveries/admin.go:155`, `go/cmd/reveries/admin.go:236`,
`go/cmd/reveries/oauth.go:282` and `go/internal/server/pages/account.html:19`.

## Where invite links fit

```text
Admin (changed) ── invite writes (new) ──► Users file (changed)
                                               ▲
                                               │ user and use (new)
                                               │
Google / Facebook ── provider ID ──► OAuth callback (changed)
                                               │
                                               │ new user session (new)
                                               ▼
Filtered gallery ◄── picture choices (new) ── Account (changed)

Per-user invite (removed)
```

[Album share links](1-share-links.md) address a different operation.
They open an album as its read-only share user.

## Module map

```yaml
- path: go/cmd/reveries/invites.go (new)
  job: validates invite records and redeems an invite for one provider identity
  names:
    - "inviteConfig(Token, Expires, MaxUses, Used, Filter, Admin)"
    - "Gallery.redeemInvite(token, provider, id) (username, error)"
  never: performs provider HTTP calls or edits an existing user
- path: go/cmd/reveries/users.go (changed)
  job: serializes edits and publishes users and invites from one file write
  names:
    - "usersFile(Users, Invites)"
    - "access.invites"
    - "loadUsers(config) (usersFile, error)"
    - "Gallery.editUsersFile(edit) error"
    - "Gallery.editUsers(edit) error"
  never: interprets a sign-in request
- path: go/cmd/reveries/main.go (changed)
  job: loads the users and invites snapshot at startup
  names: [loadConfiguredGallery]
  never: issues invite links
- path: go/cmd/reveries/config.go (changed)
  job: accepts legacy invite keys as decode-only fields
  names: [userConfig]
  never: uses legacy invite keys to authorize a request
- path: schema/server.schema.json (changed)
  job: describes the users file and marks the legacy inline keys deprecated
  names: [server.auth.usersFile, server.auth.users]
  never: adds an invite setting
- path: go/cmd/reveries/admin.go (changed)
  job: lists invites and handles their creation and revocation
  names:
    - "Gallery.handleAdminInviteCreate"
    - "Gallery.handleAdminInviteRevoke"
    - "POST /admin/invites"
    - "POST /admin/invites/revoke"
  never: creates a user when issuing an invite
- path: go/cmd/reveries/session.go (changed)
  job: presents the invite at the existing sign-in entry point
  names: [Gallery.handleSignIn, Gallery.renderSignIn]
  never: spends a use during password sign-in
- path: go/cmd/reveries/oauth.go (changed)
  job: redeems after the configured provider proves the account ID
  names: [Gallery.handleProviderStart, Gallery.handleProviderCallback, Gallery.refuseInvite]
  never: imports a provider profile
- path: go/cmd/reveries/account.go (changed)
  job: serves eligible picture choices and saves the owner's profile
  names: [Gallery.accountData, Gallery.handleAccountSave, Gallery.pictureName]
  never: changes the username, filter or admin flag from Account
- path: go/internal/server/pages/pages.go (changed)
  job: defines the invite and picture picker view data
  names: [AdminData, AdminInvite, AdminUser, SignInData, AccountData]
  never: makes access decisions
- path: go/internal/server/pages/admin.html (changed)
  job: renders the Invites section above the Users forms
  names: [AdminData.Invites]
  never: renders per-user invite actions
- path: go/internal/server/pages/sign-in.html (changed)
  job: shows configured providers for an invite
  names: [SignInData.Invite, SignInData.Providers]
  never: shows a password form in invite mode
- path: go/internal/server/pages/account.html (changed)
  job: renders display name and picture controls
  names: [AccountData]
  never: exposes a photo ID input
- path: go/internal/server/pages/base.html (changed)
  job: lays out picture thumbnails in a grid that fits phone screens
  names: [base]
  never: selects the photos shown
- path: go/cmd/reveries/admin_test.go (changed)
  job: proves invite management follows the admin gate and validates grants
  names: [TestAdminManagesGalleryInvites]
  never: contacts a real OAuth provider
- path: go/cmd/reveries/oauth_test.go (changed)
  job: proves callback redemption, refusal and race behavior with fake providers
  names: [TestInviteCreatesAnAccountThroughEitherProvider, TestConcurrentInviteRedemption]
  never: consumes a live invite
- path: go/cmd/reveries/users_test.go (changed)
  job: proves legacy decoding and atomic publication of users and invites
  names: [TestUsersFileMigratesLegacyInvites, TestInviteSaveFailureChangesNeitherUsersNorUses]
  never: changes a live users file
- path: go/cmd/reveries/account_test.go (changed)
  job: proves photo visibility and independent name and picture saves
  names: [TestAccountPicturePickerOnlyShowsEligiblePhotos]
  never: substitutes a client-side check for a server access assertion
- path: README.md (changed)
  job: tells a gallery operator how to create and send a link
  names: [Access]
  never: defines the file format
- path: ARCHITECTURE.md (changed)
  job: records the users-file format, routes and redemption transaction
  names: [usersFile, "GET /auth/sign-in", "POST /admin/invites"]
  never: holds test fixtures or live links
```

## Admin grants access without creating a user

```text
Admin ── filter, admin, expiry and limit (new) ──► Invite record (new)
Admin ◄── link and uses left (new) ─────────────── Invite record (new)
Admin ── revoke (new) ───────────────────────────► Users file (changed)
         Per-user create and cancel (removed)
```

Current routes in `go/cmd/reveries/admin.go:36-41`.

```go
"/admin/users/{name}/invite": methods(
	http.HandlerFunc(gallery.handleAdminInvite), http.MethodPost,
),
"/admin/users/{name}/cancel-invite": methods(
	http.HandlerFunc(gallery.handleAdminCancelInvite), http.MethodPost,
),
```

Proposed routes in the same admin gate.

```go
"/admin/invites": methods(
	http.HandlerFunc(gallery.handleAdminInviteCreate), http.MethodPost,
),
"/admin/invites/revoke": methods(
	http.HandlerFunc(gallery.handleAdminInviteRevoke), http.MethodPost,
),
```

On `GET /admin/`, Invites has one create form and one list.
Creation needs a writable `server.auth.usersFile` and at least one configured provider.
The form takes `filter`, `admin`, `expires` and `maxUses`.
A blank filter grants all photos. Admin access is off by default.
Show that an admin can manage all users and issue invites.
Use the same filter validation as a user edit, including the query dry run in
`go/internal/server/query_executor.go:36`. A filter controls media access even
when the user has admin access.

The form defaults to one use and an expiry seven days ahead.
It labels the expiry in UTC and requires a future time and a positive integer limit.
Invalid input returns 400 and changes nothing.
The admin gate and cross-origin checks cover both POST routes.
Recheck the acting admin in the write transaction so a stale request cannot
grant or revoke access after demotion.
Success returns 303 to the Invites section.

Show each record's grant, expiry, uses left and status.
While active, show a copyable `<publicUrl>/auth/sign-in?invite=<token>` link.
Use zero redeemable uses for expired or exhausted links.
Revocation submits `token` in the form body and removes the record.
Revoking a missing token has the same result as revoking it twice.
Revocation leaves accounts and sessions already created in place.
The list keeps expired and exhausted records until an admin removes them.

The grant copies `filter` and `admin` into each new user.
The ordinary account also has identity and sign-in fields
`username`, `password`, `google` and `facebook`, profile fields `name` and
`picture`, and `follows` for personal tag visibility.
A new user starts with one provider ID and empty profile, password and follows.
`share` identifies a read-only share user and stays empty on an invited account.
Address rules and public access remain gallery configuration.
See `go/cmd/reveries/config.go:86` and `ARCHITECTURE.md:271`.

## One save creates the user and spends a use

```text
Invitee ── link (changed) ──► Sign-in page (changed) ── OAuth ──► Provider
Invitee ◄── Account (new) ── OAuth callback (changed) ◄── ID ─── Provider
                                     │
                                     │ append user and count one use (new)
                                     ▼
                              Users file (changed)
```

Current callback branch in `go/cmd/reveries/oauth.go:172-178`.

```go
if pending.invite != "" {
	if err := gallery.bindInvite(pending.invite, name, id); err != nil {
		gallery.errorf("Failed to bind a %s account: %s", name, server.ErrorChain(err))
		gallery.refuseInvite(writer, request)
		return
	}
}
```

Proposed callback contract.

```go
// Invite branch after fetching the provider ID.
username, err := gallery.redeemInvite(pending.invite, name, id)
// Success starts the session for username and redirects to Account.
```

Opening a valid link shows the configured Google and Facebook choices.
The sign-in page and provider start validate expiry and available uses.
Neither reserves a place.
If the gallery has no configured provider, the invite shows the refusal page.
A password can be set on Account after sign-in.
Ordinary sign-in without an invite keeps its current behavior.
Use the existing provider state, cookie, timeout and pending limit in
`go/cmd/reveries/session.go:17` and `go/cmd/reveries/oauth.go:122`.
The gallery keeps the invite token in its pending state and sends only the
ordinary OAuth parameters to the provider.
Responses that carry an invite link or handle redemption use
`Cache-Control: no-store` and `Referrer-Policy: no-referrer`.
Keep tokens out of application logs, error text and success redirects.

After the provider returns an ID, take the users mutex and read the current
access snapshot.
At that point an invite is usable if its token exists, the current time precedes
`expires` and `used < maxUses`.
An ID already linked for that provider returns 400 with a link to ordinary sign-in.
It leaves the existing user, session and invite count intact.
The check uses the provider and account ID together.
The gallery does not infer a shared identity across different providers.

Allocate a stable username as `u-` and a lowercase `rand.Text()` value.
Retry a collision under the same mutex using the case-insensitive username rule.
The gallery assigns the username because it identifies sessions, follows
and personal tags.
The invitee chooses a display name, which can change and need not be unique.

Append the user and increment `used` in one users-file commit.
Concurrent callbacks for the final use create exactly one account.
If revocation acquires the mutex and commits first, redemption fails.
Creation counts even if the invitee closes the browser before setting up their profile.
Deleting the account does not refund the use.
An invalid, expired, exhausted or revoked link returns 400 with the existing
invite refusal.
A file write failure returns 500 and changes neither the account nor the use
count. It starts no session.
Only a committed redemption starts a fresh session and redirects to `<publicUrl>/auth/`.
Check that the newly created user still owns the provider ID under the users
mutex when issuing the session.
If the redirect or cookie never reaches the browser, the invitee can recover
the account through ordinary sign-in.

## One users file holds the user and the invite count

```text
Legacy user list ── decode (changed) ─────────► Users and invites snapshot (new)
                                                       │
                                               one rename (changed)
                                                       ▼
                                               Users file (changed)
```

Current transaction in `go/cmd/reveries/users.go:234-249`.

```go
gallery.usersMutex.Lock()
defer gallery.usersMutex.Unlock()
before := gallery.access().users
next, err := edit(slices.Clone(before))
if err != nil {
	return err
}
if err := validateUsers(next); err != nil {
	return err
}
built, err := gallery.newAccess(next)
if err != nil {
	return err
}
if err := writeUsersFile(file, next); err != nil {
	return fmt.Errorf("write %s: %w", file, err)
}
```

Proposed users-file shape when it contains invite records.

```yaml
users:
  - username: owner
    admin: true
    google: "1000001"
invites:
  - token: "AAAAAAAAAAAAAAAAAAAAAAAAAA"
    expires: "2027-01-03T18:00:00Z"
    maxUses: 2
    used: 0
    filter: "tag:wedding"
```

Each record stores a unique opaque token from `rand.Text()`, an RFC 3339 UTC
expiry, `maxUses` and `used`. The latter starts at zero and cannot exceed
`maxUses`. The optional `filter` and `admin` fields use the same defaults as
a user row. The users file stays mode 0600 so Admin can show the complete link
again without a second token or ID.

The reader accepts the legacy YAML sequence and the mapping with `users` and
`invites`. The writer emits the legacy sequence when there are no invite
records. It preserves user field names, types, order and omission rules.
`editUsers` keeps the invite records when a user edit succeeds.
Invite writes use the same validation, temporary file, rename and access
publication as user writes. The server remains the sole writer while running.
A failure before rename leaves the original file and live state intact.
One file makes account creation and the use count recover together on restart.

The reader accepts legacy `invite` and `invited` keys. The writer drops them
on the next save.
The gallery refuses all old per-user tokens from startup.
It preserves the pre-created rows, provider bindings, passwords, share links
and follows.
A row without credentials remains visible in Admin as unable to sign in.
The admin can set its password to keep that exact username.
A new gallery invite always creates a new account.
Inline users remain read-only and accept the old keys without using them.
The invite mapping belongs to the Reveries auth file.
HomeGallery index, database, events and storage formats stay as in `ARCHITECTURE.md:103`.
An older Reveries binary can read sequence files. A file with invite records
requires the new reader.

## Account shows a picker for photos the user can see

```text
Account (changed) ── photo choices (new) ──► Filtered query
Account (changed) ── profile save (changed) ──► Users file (changed)
                     Photo ID field (removed)
```

Start of the current profile form in `go/internal/server/pages/account.html:21-25`.

```gotemplate
<form method="post" action="account">
  <label>Name<input name="name" value="{{.Name}}" autocomplete="name"></label>
```

Proposed form contract. The picker supplies the photo ID in the POST body.

```text
GET  /auth/?pick=1&offset=0    Account picture choices
POST /auth/account name=...   Save display name
POST /auth/account picture=...  Set or clear picture
```

Account shows the assigned username, editable display name, and a Choose
picture link. Profile setup is optional. Before a name is saved, the gallery
displays the username. An empty name restores that fallback.
The picker shows up to 24 choices per page in gallery order.
It uses the signed-in user's existing query and includes only photos with a
128 px picture preview. Filter the candidates before paging.
If there are no choices, the user can keep the default picture.
Choose a thumbnail to set the picture. Remove picture clears it.
The viewer's existing Use as my picture link still opens Account with a
candidate to confirm. GET requests leave the profile alone.

A profile POST changes only the fields it supplies.
Requests with both fields save both together. The server rechecks a submitted
photo ID with the current gallery visibility and the picture preview rule in
`go/cmd/reveries/account.go:65`. A missing, hidden or ineligible photo returns
400 and changes neither field. Thumbnails use the protected files route.
The saved picture uses the current entry ID and falls back when the photo
becomes unavailable to the viewer. Account keeps its existing password,
read-only inline-user and share-user rules.

## Acceptance checks

- Admin tests cover create, list, revoke, future expiry, positive limits,
  invalid filters, prefix-safe links and the admin and cross-origin gates.
- Fake provider tests cover both providers, ordinary sign-in, callback replay,
  expiry at the boundary, revoke while away, duplicate provider IDs and
  concurrent callbacks for the last use. Test a two-use link through two
  distinct IDs and refuse a third.
  Check the user count, remaining uses and session cookie on each outcome.
- Users-file tests cover legacy records with and without invites, signed-in
  edits that preserve invite records, restart after redemption, and strict
  rejection of malformed records. Force a write failure and check that both
  the live snapshot and file retain their user and use counts. Test that
  legacy provider credentials and share links still work.
- Account tests cover visible thumbnails, paging, an empty picker, a forged
  or newly hidden picture ID, the viewer link and independent profile saves.
- Run `make -C go test` and `make e2e-local` for the implementation. Run
  `go test -race ./cmd/reveries -run TestConcurrentInviteRedemption` from
  `go/`. Regenerate the schema with `pnpm build:config`.

### Browser walkthrough

Use a disposable HTTPS gallery under a URL prefix, a fake OAuth provider,
and two photos in different albums. Sign in as an admin. Create a one-use
invite with a filter for one album and leave admin access off.
Copy the link. Open it in a separate signed-out browser context and sign in
with an unlinked Google ID. Account opens with an assigned username.
Save a display name and pick a picture. The picker shows only the allowed
album's photo. The gallery shows that album and Admin opens only for the
admin. Sign out and sign in without the invite. Account shows the same
username, display name and picture.

Reload Admin. The first link shows zero uses left. A fresh context opening it
gets the refusal page. Create and revoke another link, then verify the same
refusal. Verify the first user can still sign in. Repeat the grant with the
admin flag selected and confirm the new user can open Admin.
