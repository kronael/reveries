---
status: draft
---

# Account page

The account page is each signed-in user's own settings: a display name, a
picture, a password change and the way out.

## Problem

The owner: "the person should have their settings page with some picture and
name, and be allowed to change the password", and the gallery itself manages
Basic passwords. Passwords live hashed in the users file and the admin sets
them ([spec 6/2](2-user-access.md)); a user has no page of their own, no
route says who is signed in, and signing out of a Facebook session
([spec 6/3](3-facebook-sign-in.md)) needs a form somewhere.

## Approach

`GET /auth/` is one server-rendered page inside the gate, in the shape of
the admin page: the username, the display name field, the picture, the
password form, whether the account is linked to Facebook, Sign out, which
posts to `/auth/logout` of spec 6/3, and for an admin the link to `/admin/`.
A save writes the users file through the save of spec 6/2, validation, write
and swap, so a changed password holds on the next request without a restart.
Two keys on the user carry it: `name`, free text, and `picture`, an entry id.

**The picture is a gallery photo.** The user picks a photo in the viewer and
the page shows that entry's 128 px preview, the smallest the extractor
writes (`go/internal/extractor/pipeline.go:236`), by its storage name
(`go/internal/storage/storage_path.go:16-20`) under `/files/`, which the gate
and the user's filter already cover (spec 6/2, RV83). An upload needs
multipart parsing, a size cap, type sniffing, a directory beside the users
file, a serving route and its cache header, for a 64 px square; a chosen
photo needs one field. The one caveat: an entry the user's filter later hides
shows no picture, and the user picks another. A person whose face is in no
photo of the gallery has no picture; the upload is the cut, named for the
day that case matters.

**The password change requires the current one** when the user has one; a
user with only a Facebook link sets a first password without it, because the
session is the proof. The new password is stored as `{SHA256-salted}`
(`go/internal/server/auth.go:94-113`). A browser that signed in with the
password keeps the old one in its Basic cache until it restarts and then
asks again; an API client changes its configuration. The admin's reset on
the admin page stays the way back from a forgotten password.

## Routes (proposed)

| Request | Behavior |
| --- | --- |
| `GET /auth/?picture=<id>` | The page; with `picture`, the form is prefilled with that entry, so the viewer's Use as my picture is a link |
| `POST /auth/account` | Saves `name` and `picture`; an id the user's filter does not show is 400 |
| `POST /auth/password` | Saves the new password; a wrong or missing current password, when one is set, is 403 |

Sign out appears when the request carries a session; a browser's Basic
credential is held by the browser, and the server cannot end it.

## Browser (proposed)

The Settings menu of the webapp (`packages/webapp/src/navbar/Menu.tsx:32`)
gains one link, Account, to `auth/`; the viewer's Actions gain Use as my
picture, a link to `auth/?picture=<id>`. Two links, a few hundred bytes of
the 450,000-byte budget at 446,393 (`specs/4/2-server-owned-search.md:135`).

## Acceptance

1. A signed-in user, by password or by Facebook, sees their username, name,
   picture and Facebook state; a request without a user gets the 401
   sign-in page.
2. A saved name shows on the page and in the admin page's user row; a saved
   picture shows as the entry's 128 px preview; an entry the filter hides is
   refused.
3. A wrong current password is 403; after a change the old password is 401
   and the new one signs in, with no restart; a Facebook-only user sets a
   first password without a current one.
4. Sign out ends a Facebook session and is absent for a request that carries
   only a Basic header.

## Code pointers

- `go/cmd/reveries/config.go` — `userConfig`: `name` and `picture`.
- `go/internal/server/auth.go` — `parsePassword` and `Matches`: the
  current-password check and the stored scheme.
- `go/internal/server/webapp.go` — the templates sit beside the index HTML.
- `go/internal/storage/storage_path.go` — the preview name the picture
  renders by.
- `packages/webapp/src/navbar/Menu.tsx` — the Settings menu and the viewer's
  Actions.
- `specs/6/2-user-access.md` — the users file and its save.
- `specs/6/3-facebook-sign-in.md` — the session and the logout.
