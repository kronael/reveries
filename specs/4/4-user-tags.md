---
status: planned
---

# User tags

A user tag is a tag that belongs to one gallery user, which other users see only
after they choose to, on a Users screen that shows each user with their picture
and their tags.

## Problem

The owner wants each family member to tag for themselves, and to see another
member's tags only after opting in: a new screen with the users and their
avatars, then their tags in rows that scroll sideways. A home gallery has a
handful of users, so the design has to stay small.

Today every tag is shared. An event carries targets and actions and nothing else
(`go/internal/events/events.go:10-19`), the write boundary accepts any non-empty
tag name (`go/internal/events/accept.go:80-90`), and every route shows every tag
of a visible entry. The users file already holds each user's name and picture
(`go/cmd/reveries/config.go:86-98`), the account page edits them
(`go/cmd/reveries/account.go:101-134`), and the browse rails already build
year rows of tag cards (`go/cmd/reveries/browse.go:339-349`).

## Approach

A user tag is a tag whose name is `@<username>/<name>`: the owner is in the
name, so the events file, the database, the query language and every tag
surface carry it unchanged. The server refuses a write that names another
owner. A user record gains `follows`, the usernames whose tags the user chose to
see; the server hides other users' tags from search items, entry details,
suggestions and browse rails, and shows them to the owner and to followers.
Users is a browse category whose sections are the users, each with picture,
name, a Show their tags switch and one rail of that user's tag cards. The Tag
panel has an Only for me checkbox that prefixes the user's name.

```text
Tag panel, Only for me ──► addTag "@alice/summer" ──► POST /api/events (owner = user)
                                                            │
                                                     events file, unchanged format
                                                            │
search items, entry, suggestions, browse ──► tag shown when unowned, own or followed
                                                            │
/browse/users ──► one row per user: picture, name, Show their tags, rail of tag cards
                                                            │
                               POST /auth/follow ──► users file: follows
```

### Decisions

| Decision | Why | Test |
| --- | --- | --- |
| A user tag is `@<username>/<name>`, where the username matches `^[A-Za-z0-9._-]{1,64}$` (`go/cmd/reveries/users.go:19`). The owner of any other tag is nobody: a shared tag | The owner travels with the tag. No event field, no projection change, no second store, and a HomeGallery reader shows `@alice/summer` as a tag, which is true. `person/`, `journey/` and `experience/` already namespace tags this way (`go/cmd/reveries/browse.go:96-117`) | `go/cmd/reveries/users_test.go`: `tagOwner("@alice/summer")` is `alice`; `@alice` and `@al ice/x` and `summer` have no owner |
| `POST /api/events` answers 403 when an action value has an owner other than the signed-in user, or has an owner and no user is signed in. The MCP `tag` tool posts there (`go/cmd/reveries/mcp.go:128-146`) | The server derives ownership from the gate, never from the body. One check in `handlePushEvent` (`go/cmd/reveries/events.go`), before the visibility check | `go/cmd/reveries/access_test.go`: alice adds `@alice/summer` 201 and removes it 201; alice posts `@bob/x` 403; anonymous posts `@alice/x` 403; the MCP `tag` tool gets the same answers |
| A user sees a tag when it has no owner, when the owner is the user, or when the owner is in the user's `follows`. Anonymous sees unowned tags. The rule applies to search items, `GET /api/entry/{id}` (`tags` and `tagQueries`), suggestions with Recent tags, and browse rails | One predicate at four sites covers every surface the browser renders; the browser filters nothing | `access_test.go`: bob's `/api/search.json` items, `/api/entry/{id}`, `/api/suggest.json` and `browse=albums` omit `@alice/summer` until bob follows alice, then carry it; alice always sees it; the Albums card `@alice/summer` opens the same photos for both |
| `GET /api/database.json`, `GET /api/events.json`, `GET /api/events/stream` and MCP `search` carry every tag | These return stored bytes for agents and operators. Rewriting raw entries per request is cost without a reader; a user tag is not a secret | `access_test.go`: bob's `/api/database.json` carries `@alice/summer` |
| The user record gains `follows`, a list of usernames, after `share`, `omitempty`. `POST /auth/follow` with form fields `user` and `show` (`1` or empty) adds or removes one name through `editUsers` and answers 204; an unknown `user`, a share user or oneself is 400. The route sits with the account routes and needs a signed-in user (`go/cmd/reveries/account.go:16-45`) | The users file is where a user's settings live and the server already writes it atomically and swaps access (`go/cmd/reveries/users.go:183-216`). A removed user may stay in a list; the pattern rule still hides nothing from the follower | `go/cmd/reveries/account_test.go`: bob posts `user=alice&show=1`, the file holds `follows: [alice]` and is byte-identical for other users; `show=` removes it; `user=nobody` is 400; a request without a user is 403 |
| The page state `user` gains `follows` (`go/cmd/reveries/account.go:74-90`) | The Users screen reads the switch state from the page it loaded with; a toggle refreshes the loaded pages | `account_test.go`: the page state of `/` carries `follows` |
| `users` is a browse category after `albums` (`browse.go:54-61`), present for a signed-in user, absent and 400 otherwise. Its sections are the users that are not share users, by username: key the username, title the name or the username, count the visible entries with a tag of that user, query `tag ~ "@<username>/"` under the request scope, and `cover` the user's picture as the viewer sees it (`account.go:57-72`). Its groups for `section=<username>` are that user's tag cards: kind `tag`, title the name after the prefix, count, query under the scope without a year, covers as every card | The Users screen is the category layout the gallery already has: vertical rows with horizontal rails, paging and restoration included. One screen answers the users, their pictures and their tags | `go/cmd/reveries/browse_test.go`: sections list alice and bob with counts and covers and leave a share user out; `section=alice` lists `summer` whose query returns its count; `section=nobody` is 400; anonymous gets 400 |
| `browseRow` gains `cover`, omitted when absent (`browse.go:23-28`) | A section row carries the picture; group covers stay as they are | `browse_test.go`: a user without a picture has no `cover` |
| The Users screen `/browse/users` renders through the category page. A row heading shows the picture as a 32 px circle, the name, the count and, for another user, a checkbox Show <name>'s tags whose change posts `/auth/follow` and refreshes the loaded pages. The rail shows the user's tag cards; an empty rail reads No tags yet | No new React component; the rail and its heading exist (`packages/webapp/src/browse/Browse.tsx:74-194`) | `browse.browser.test.tsx`: the Users page shows two rows with pictures, the checkbox posts `user=bob&show=1`, the own row has no checkbox |
| The Tag panel has a checkbox Only for me for a signed-in user, remembered with the other preferences (`packages/webapp/src/store/single-view-store.ts:3-23`), off by default. When on, a committed name without an owner is sent as `@<username>/<name>`; Recent tags and Current tags keep the names they show | One switch, the default is today's behaviour, and the Recent tags a user owns already carry the prefix | `packages/webapp/src/gallery.browser.test.tsx`: with Only for me on, Add `summer` sends `@alice/summer`; a Recent tag `@alice/beach` is sent unchanged; off sends `summer` |
| Tag names show as stored everywhere: `@bob/fishing` in Albums, Details, the Tag panel and search; `fishing` only in bob's own Users row | One rule. The prefix says whose tag it is, which is the information a follower wants | `browse_test.go`: the Albums card for bob's tag is titled `@bob/fishing`; the Users row card is titled `fishing` |
| An owned tag is kind `tag` whatever follows the prefix: `@alice/person/Bob` names no person and no journey | People and Trips are shared facts (`3-people.md`); a personal note about a person stays a note | `browse_test.go`: `@alice/person/Bob` is an Albums card, not a People card |

### Proposed Users screen

```text
┌ Users ──────────────────────────────────────────────────────────┐
│ (●) Alice · 42 photos                                            │
│ [summer 30] [print these 12]                        → sideways   │
│ (●) Bob · 7 photos                [x] Show Bob's tags            │
│ [fishing 7]                                                      │
│ (●) Carol · 0 photos              [ ] Show Carol's tags          │
│ No tags yet                                                      │
└──────────────────────────────────────────────────────────────────┘
```

`GET /api/suggest.json?browse=users` answers the browse object of
`1-photo-browse-home.md` (Server browse projection) with these rows:

| Level | Row | Fields |
| --- | --- | --- |
| sections | one user | `key` username, `title`, `count`, `query` `tag ~ "@alice/"`, `cover` preview name or absent |
| groups, `section=alice` | one tag of alice | `key` `tag:@alice/summer`, `kind` `tag`, `title` `summer`, `count`, `query` `tag:"@alice/summer"`, `covers` |

### Screens

- Home and category strip: Users after Albums for a signed-in user.
- Users `/browse/users`: the rows above. The checkbox is absent on the viewer's
  own row. The row for a user without tags reads No tags yet.
- Photos of a tag card: `/photos?q=tag:"@alice/summer"`, heading `summer`.
- Tag panel: Only for me under Add tag for a signed-in user; the chips show the
  stored names.
- Account `/auth/`: unchanged; `follows` has no form there.

### What leaves the host

Nothing.

## Contract changes this spec authorizes

- Tag names of the form `@<username>/<name>` carry an owner. The event format,
  `addTag` and `removeTag` are unchanged.
- The users file gains `follows` (`go/cmd/reveries/config.go:86-97`).
- `POST /auth/follow` joins the account routes (`go/cmd/reveries/account.go:16-35`).
- `browseRow` gains `cover` and `browseCategories` gains `users`
  (`go/cmd/reveries/browse.go:23-28`, `:54-61`).
- The page state `user` gains `follows` (`go/cmd/reveries/account.go:74-78`).
- `ARCHITECTURE.md:299-310` lists the user fields and `:446-465` the tag rules;
  both state the rules above.

## Non-goals

- Private tags. A user tag is hidden by default and visible by choice; the
  stored data is open to every API client who sees the photo.
- Per-photo permissions, approval, notifications or a feed.
- An owner field on the event, a subscriptions file, an owner-qualified query
  predicate, a users API route or a selection aggregation route.
- Shared tags editable by admins only; anyone who sees a photo tags it, as today.
- A second user tags screen; the Users rows are the screen.
- Renaming or transferring a user's tags; a deleted user's tags stay with the
  prefix and stay visible to followers.

## Risks

- A library with tags that already start with `@<word>/` reads them as owned by
  `<word>` and hides them from users who do not follow that name. `tag ~ "@"`
  lists them; retagging removes the prefix.
- `export meta` writes user tags with their prefix into XMP sidecars, as it
  writes every tag (`go/internal/export/meta.go:43`).
- The Users rows are one per user; the users file holds five to fifty users
  (`ARCHITECTURE.md:335`), which the sections paging of 48 covers.
- A follow toggle refreshes the loaded pages; a second open tab shows the change
  on its next request.

## Code pointers

- `go/cmd/reveries/users.go` — the username pattern; `tagOwner` and `showsTag`
  live beside it; `validateUsers` checks `follows`.
- `go/cmd/reveries/events.go` — `handlePushEvent` refuses another owner's tag.
- `go/cmd/reveries/search.go` — items and the entry route apply `showsTag`.
- `go/cmd/reveries/suggest.go` — tags and Recent tags apply `showsTag`.
- `go/cmd/reveries/browse.go` — tag templates apply `showsTag`; the `users` category.
- `go/cmd/reveries/account.go` — `POST /auth/follow`; `webappUser.Follows`.
- `go/cmd/reveries/config.go` — `userConfig.Follows`.
- `packages/webapp/src/routes.ts`, `packages/webapp/src/AppRoutes.tsx` — the
  `users` category.
- `packages/webapp/src/browse/Browse.tsx` — the row heading's picture and switch.
- `packages/webapp/src/panels/TagPanel.tsx` — Only for me.
- `packages/webapp/src/store/single-view-store.ts` — the remembered checkbox.
- `tests/e2e/specs/users.spec.js` — two users, one personal tag, follow, see.
- `SCREENS.md`, `FLOWS.md`, `ARCHITECTURE.md`, `QUERIES.md` — the Users row, the
  tag flow and the `@` rule.
