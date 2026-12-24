---
status: shipped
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

Tags use `@<username>/<name>` to identify their owner. The write boundary
accepts owned tags only from that owner. Search items, entry details,
suggestions and ordinary browse rails show shared tags, the viewer's tags and
followed users' tags. Users rows show each user's tags for discovery. The
database and events API retain all tags on visible photos; ownership controls
editing and display, not access to stored tags (`go/cmd/reveries/users.go`,
`go/cmd/reveries/events.go`, `go/cmd/reveries/browse_users.go`).

## Approach

A user tag is a tag whose name is `@<username>/<name>`: the owner is in the
name, so the events file, the database, the query language and every tag
surface carry it unchanged. The server refuses a write that names another
owner. A user record gains `follows`, the usernames whose tags the user chose to
see; the server hides other users' tags from search items, entry details,
suggestions and browse rails, and shows them to the owner and to followers.
Users is a browse category whose sections are the users, each with picture,
name, a Show their tags switch and one rail of that user's tag cards. The Tag
panel has an Add to my tags checkbox that prefixes the user's name.

```text
Tag panel, Add to my tags ──► addTag "@alice/summer" ──► POST /api/events (owner = user)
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

1. A user tag is `@<username>/<name>`. The username matches
   `^[A-Za-z0-9._-]{1,64}$` (`go/cmd/reveries/users.go:19`). Any other tag has
   no owner and is shared.

   The owner travels with the tag. Ownership needs no event field, projection
   change or second store. A HomeGallery reader shows `@alice/summer` as a tag.
   `person/`, `journey/` and `experience/` use the same namespace mechanism
   (`browseTag` in `go/cmd/reveries/browse_groups.go`).

   `go/cmd/reveries/users_test.go` checks that `tagOwner("@alice/summer")` is
   `alice`. `@alice`, `@al ice/x` and `summer` have no owner.

2. When an action value belongs to another user, `POST /api/events` answers 403.
   An owned action value with no signed-in user also gets 403. The MCP `tag`
   tool posts to that route (`go/cmd/reveries/mcp.go:128-146`).

   The server derives ownership from the gate, never from the body.
   `handlePushEvent` checks ownership before visibility
   (`go/cmd/reveries/events.go`).

   `go/cmd/reveries/access_test.go` checks alice's add and remove of
   `@alice/summer`, both 201. Alice posting `@bob/x` gets 403. Anonymous
   posting `@alice/x` gets 403. The MCP `tag` tool gets the same answers.

3. A user sees tags with no owner, their own tags, and tags whose owner appears
   in their `follows`. Anonymous sees unowned tags. The rule applies to search
   items, `GET /api/entry/{id}` fields `tags` and `tagQueries`, suggestions,
   Recent tags and browse rails.

   One predicate at four sites covers every surface the browser renders.
   The browser filters nothing.

   `access_test.go` checks that bob's search items, entry, suggestions and
   Albums omit `@alice/summer` until bob follows alice. Alice always sees
   the tag. The Albums card opens the same photos for both users.

4. `GET /api/database.json`, `GET /api/events.json`, `GET /api/events/stream`
   and MCP `search` carry every tag.

   These return stored bytes for agents and operators. Rewriting raw entries
   per request adds cost without a reader. A user tag is not a secret.

   `access_test.go` checks that bob's `/api/database.json` carries `@alice/summer`.

5. The user record has `follows`, a username list after `share`, with
   `omitempty`. `POST /auth/follow` accepts form fields `user` and `show`.
   `show=1` adds a name and empty `show` removes it through `editUsers`.
   Success answers 204. An unknown user, a share user or oneself gets 400.
   The route needs a signed-in user (`go/cmd/reveries/account.go:16-45`).

   The users file holds user settings. The server writes the file atomically
   and swaps access (`go/cmd/reveries/users.go:183-216`). A removed user may
   stay in a follows list. The pattern rule still shows that user's tags
   to the follower.

   `go/cmd/reveries/account_test.go` checks bob's `user=alice&show=1` write.
   The file holds `follows: [alice]` and keeps other users byte-identical.
   Empty `show` removes alice. `user=nobody` gets 400. An unsigned request
   gets 403.

6. The page state `user` contains `follows` (`go/cmd/reveries/account.go:74-90`).

   The Users screen reads its switch state from the loaded page. A toggle
   refreshes loaded pages.

   `account_test.go` checks `follows` in the page state of `/`.

7. `users` is a browse category after `albums` (`browse.go:54-61`). The category
   exists for a signed-in user. Otherwise the category is absent and returns
   400. Sections list non-share users by username. Each section has the
   username as key, the name or username as title, no query, and a count of
   visible entries with that user's tags. `cover` holds the user's picture
   as the viewer sees it (`account.go:57-72`).

   For `section=<username>`, groups are that user's tag cards. Each has kind
   `tag`, the name after the prefix as title, a count, a query under the scope
   without a year, and covers as every card.

   The category layout provides vertical rows, horizontal rails, paging and
   restoration. One screen shows the users, their pictures and their tags.

   `go/cmd/reveries/browse_test.go` checks sections for alice and bob with
   counts, covers and no query. Share users are absent. `section=alice`
   lists `summer` with a query matching its count. `section=nobody` and
   anonymous requests get 400.

8. `browseRow` has `cover`, omitted when absent (`browse.go:23-28`).

   A section row carries the picture. Group covers keep their shape.

   `browse_test.go` checks that a user without a picture has no `cover`.

9. `/browse/users` renders through the category page. A row heading shows
   the picture as a 32 px circle, the name and the count. Another user's
   row adds a Show <name>'s tags checkbox. A change posts `/auth/follow`
   and refreshes loaded pages. The rail shows tag cards. An empty rail
   reads No tags yet.

   The rail and heading provide the component
   (`packages/webapp/src/browse/Browse.tsx:74-194`).

   `browse.browser.test.tsx` checks two rows with pictures and a checkbox
   posting `user=bob&show=1`. The user's own row has no checkbox.

10. The Tag panel shows Add to my tags to a signed-in user. The checkbox is off
    by default and stays with the other preferences
    (`packages/webapp/src/store/single-view-store.ts:3-23`). When on, a
    committed name without an owner is sent as `@<username>/<name>`.
    Recent tags and Current tags keep their displayed names.

    One switch keeps shared tags as the default. Recent tags owned by a user
    already carry the prefix.

    `packages/webapp/src/gallery.browser.test.tsx` checks that Add to my tags
    sends `summer` as `@alice/summer` and keeps `@alice/beach` unchanged.
    With the checkbox off, Add sends `summer`.

11. Tag names show as stored in Albums, Details, the Tag panel and search.
    Bob's tag reads `@bob/fishing` there and `fishing` in bob's Users row.

    The prefix identifies the owner to followers.

    `browse_test.go` checks both card titles.

12. An owned tag has kind `tag` whatever follows the prefix.
    `@alice/person/Bob` names no person and no journey.

    People and Trips are shared facts (`3-people.md`). A personal note about
    a person stays a note.

    `browse_test.go` checks that `@alice/person/Bob` appears in Albums and
    not in People.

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
| sections | one user | `key` username, `title`, `count`, `query` empty, `cover` preview name or absent |
| groups, `section=alice` | one tag of alice | `key` `tag:@alice/summer`, `kind` `tag`, `title` `summer`, `count`, `query` `tag:"@alice/summer"`, `covers` |

### Screens

- Home and category strip: Users after Albums for a signed-in user.
- Users `/browse/users`: the rows above. The checkbox is absent on the viewer's
  own row. The row for a user without tags reads No tags yet.
- Photos of a tag card: `/photos?q=tag:"@alice/summer"`, heading `summer`.
- Tag panel: Add to my tags under Add tag for a signed-in user; the chips show the
  stored names.
- Account `/auth/`: unchanged; `follows` has no form there.

### What leaves the host

Nothing.

## Contract changes this spec authorizes

- Usernames are unique ignoring case in inline configuration and the users file.
  Startup and saves reject a collision such as `alice` and `Alice`, because tag
  queries compare names ignoring case. The stored username keeps its spelling.
- Tag names of the form `@<username>/<name>` carry an owner. The event format,
  `addTag` and `removeTag` are unchanged.
- The users file gains `follows` (`go/cmd/reveries/config.go:86-97`).
- `POST /auth/follow` joins the account routes (`go/cmd/reveries/account.go:16-35`).
- `browseRow` gains `cover` and `browseCategories` gains `users`
  (`go/cmd/reveries/browse.go`, `go/cmd/reveries/browse_home.go`).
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

- `go/cmd/reveries/users.go` — the username pattern; `tagOwner` and `canShowTag`
  live beside it; `validateUsers` checks `follows`.
- `go/cmd/reveries/events.go` — `handlePushEvent` refuses another owner's tag.
- `go/cmd/reveries/search.go`, `go/cmd/reveries/entry.go` — items and the entry route apply `canShowTag`.
- `go/cmd/reveries/suggest.go` — tags and Recent tags apply `canShowTag`.
- `go/cmd/reveries/browse_groups.go` — tag templates apply `canShowTag`.
- `go/cmd/reveries/browse_users.go` — the `users` category.
- `go/cmd/reveries/account.go` — `POST /auth/follow`; `webappUser.Follows`.
- `go/cmd/reveries/config.go` — `userConfig.Follows`.
- `packages/webapp/src/routes.ts`, `packages/webapp/src/AppRoutes.tsx` — the
  `users` category.
- `packages/webapp/src/browse/Browse.tsx` — the row heading's picture and switch.
- `packages/webapp/src/panels/TagPanel.tsx` — Add to my tags.
- `packages/webapp/src/store/single-view-store.ts` — the remembered checkbox.
- `tests/e2e/specs/users.spec.js` — two users, one personal tag, follow, see.
- `SCREENS.md`, `FLOWS.md`, `ARCHITECTURE.md`, `QUERIES.md` — the Users row, the
  tag flow and the `@` rule.
