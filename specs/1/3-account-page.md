---
status: planned
---

# Account page

The account page is each signed-in user's own settings: a display name, a
picture, a password change and the way out.

## Problem

The owner: "the person should have their settings page with some picture and
name, and be allowed to change the password", and the gallery itself manages
Basic passwords. Passwords live hashed in the users file and the admin sets
them ([spec 1/1](1-user-access.md)); a user has no page of their own, no
route says who is signed in, and signing out of a provider session
([spec 1/2](2-sign-in.md)) needs a form somewhere.

## Approach

`GET /auth/` is one server-rendered page inside the gate, in the shape of
the admin page: the username, the display name field, the picture, the
password form, which providers of spec 1/2 the account is linked to, Sign
out, which posts to `/auth/logout` of spec 1/2, and for an admin the link to
`/admin/`.
A save writes the users file through the save of spec 1/1, validation, write
and swap, so a changed password holds on the next request without a restart.
Two keys on the user carry it: `name`, free text, and `picture`, an entry id.

**The picture is a gallery photo.** The user picks a photo in the viewer and
the page shows that entry's 128 px preview, the smallest the extractor
writes (`go/internal/extractor/pipeline.go:236`), by its storage name
(`go/internal/storage/storage_path.go:16-20`) under `/files/`, which the gate
and the user's filter already cover (spec 1/1, RV83). An upload needs
multipart parsing, a size cap, type sniffing, a directory beside the users
file, a serving route and its cache header, for a 64 px square; a chosen
photo needs one field. The one caveat: an entry the user's filter later hides
shows no picture, and the user picks another. A person whose face is in no
photo of the gallery has no picture; the upload is the cut, named for the
day that case matters.

**The password change requires the current one** when the user has one; a
user signed in through a provider and without a password sets a first one
without it, because the session is the proof. The new password is stored as
`{SHA256-salted}` (`go/internal/server/auth.go:94-113`). A browser that
signed in with the password keeps the old one in its Basic cache until it
restarts and then asks again; an API client changes its configuration. The
admin's reset on the admin page stays the way back from a forgotten password.

## Routes (proposed)

| Request | Behavior |
| --- | --- |
| `GET /auth/?picture=<id>` | The page; with `picture`, the form is prefilled with that entry only when the user's filter shows it, so the viewer's Use as my picture is a link and a hidden id prefills nothing |
| `POST /auth/account` | Saves `name` and `picture`; an id the user's filter does not show is 400 |
| `POST /auth/password` | Saves the new password; a wrong or missing current password, when one is set, is 403 |

Sign out appears when the request carries a session; a browser's Basic
credential is held by the browser, and the server cannot end it.

## Browser (proposed)

The Settings menu of the webapp (`packages/webapp/src/navbar/Menu.tsx:32`)
gains one link, Account, to `auth/`; the viewer's Actions gain Use as my
picture, a link to `auth/?picture=<id>`, absent on a shared page. The webapp
learns who is signed in from the page state: `handleWebapp` builds it from
the webapp configuration plus `searchPage` and `searchQuery`
(`go/cmd/reveries/main.go:655-658`, typed at
`packages/webapp/src/env.d.ts:6`) and gains `user: {username, name?,
picture?}` for a verified user, where `picture` is the storage name of the
128 px preview of the chosen entry, present only while the user's filter
shows it. The Settings control shows that picture as a 32 px circle. Page
state is not configuration, so no schema changes. Two links, one field and
one image: a few hundred bytes of the 450,000-byte budget at 446,393
(`specs/2/5-server-owned-search.md:135`).

## Acceptance

1. A signed-in user, by password or through a provider, sees their username,
   name, picture and linked providers; the page state carries `user` and the
   Settings control shows the picture; a request without a user gets the 401
   sign-in page and a page state without `user`.
2. A saved name shows on the page and in the admin page's user row; a saved
   picture shows as the entry's 128 px preview; an entry the filter hides is
   refused.
3. A wrong current password is 403; after a change the old password is 401
   and the new one signs in, with no restart; a user signed in through a
   provider with no password sets a first one without a current one.
4. Sign out ends a provider session and is absent for a request that carries
   only a Basic header.

## Code pointers

- `go/cmd/reveries/config.go` — `userConfig`: `name` and `picture`.
- `go/internal/server/auth.go` — `parsePassword` and `Matches`: the
  current-password check and the stored scheme.
- `go/internal/server/webapp.go` — the templates sit beside the index HTML.
- `go/cmd/reveries/main.go` — `handleWebapp`: the page state `user`.
- `packages/webapp/src/env.d.ts` — the page-state type the webapp reads.
- `go/internal/storage/storage_path.go` — the preview name the picture
  renders by.
- `packages/webapp/src/navbar/Menu.tsx` — the Settings menu and the viewer's
  Actions.
- `specs/1/1-user-access.md` — the users file and its save.
- `specs/1/2-sign-in.md` — the session and the logout.
