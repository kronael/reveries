---
status: planned
---

# Slideshow

## Problem

A gallery on a television or a tablet on the shelf should play photos. The
ordered-items player advances every five seconds. Tags and queries define
grouping and order (ARCHITECTURE.md, Events and tags); the player has no gallery route. Any list a visitor can see should play: the
whole stream, a search, a tag, a year, a journey.

Five seconds for every photo is wrong in both directions. A burst of eight
near-identical shots takes forty seconds of one scene. The one photo the
visitor marked as a favorite gets the same five seconds as a blurry retake.

## Approach

`seconds` on a search item is video length, omitted for a photo
(`go/cmd/reveries/search.go:27`, `go/cmd/reveries/search.go:147-163`), and
stays so. The play time is a second field, `play`, an integer in seconds on
every item, filled where the page copies its items
(`go/cmd/reveries/search.go:118-122`) against the entry before it in the
whole result, so a page boundary changes nothing.

The server gives each item of a query a play time in seconds. The browser
shows each preview for that many seconds and knows nothing about why.

```text
Play ──► /play?q=<query>
              │ GET /api/search.json?q=<query>&offset=…&limit=…  (spec 2/5)
              ▼
         items in query order, each with `play`
              │
              ▼
         largest preview on #000 for `play` seconds, next page near the end
```

### Significance

Three signals, each one line of code, each from a field every entry already
carries. The play time in seconds is

```text
play = 4 + 4 × favorite + 2 × faces − 3 × duplicate
```

| Signal | Value | Why it is in | Why the others are out |
| --- | --- | --- | --- |
| `favorite` | 1 when the entry has the tag `favorite`, case-insensitive | The only explicit statement of worth a visitor can make. A tag, so the Tag panel and the MCP `tag` tool already set it | A star rating field does not exist in the database; adding one is a mapper change this spec does not need |
| `faces` | 1 when `faces` is not empty | People hold the eye longer than scenery. The array exists on every detected entry | Object counts measure clutter, not worth |
| `duplicate` | 1 when the cosine similarity of the SigLIP embedding to the previous item in the list is at least 0.9 and both embeddings share model, version, and dimensions | Bursts and retakes are why slideshows feel slow. Each repeat drops to one second. 0.9 is far above the 0.5 the similar-photo search calls "similar", so only near-identical frames qualify | Tag counts are inflated by derived journey and place tags and by EXIF keywords; they measure bookkeeping |

The eight combinations give 1, 3, 4, 5, 6, 7, 8, and 10 seconds. The range
is exactly 1 to 10, so there is no clamp. The first item has no previous item
and is never a duplicate. An entry without a compatible embedding is never a
duplicate.

| favorite | faces | duplicate | play |
| --- | --- | --- | --- |
| 0 | 0 | 0 | 4 |
| 0 | 1 | 0 | 6 |
| 1 | 0 | 0 | 8 |
| 1 | 1 | 0 | 10 |
| 0 | 0 | 1 | 1 |
| 0 | 1 | 1 | 3 |
| 1 | 0 | 1 | 5 |
| 1 | 1 | 1 | 7 |

One table test beside `go/cmd/reveries/search.go` pins these eight rows and
the 0.9 threshold on both sides.

### The slide

The slide shows the preview, a caption in large type under it, and the
photo's details: the date, the place and the camera. The caption is the
entry's `description`, which the database maps from EXIF `ImageDescription`
(`go/internal/database/build.go:645-648`) and the webapp model carries
(`packages/webapp/src/api/models.ts:59`; Details shows it at
`packages/webapp/src/single/Details.tsx:40`). The slide fetches it per item
through the entry route the Details panel uses
(`packages/webapp/src/api/api.ts:27`): one small request every few seconds.
The search item stays thin, because a description can be long once
descriptions are generated, and 200 of them on every stream page would weigh
on every scroll. A photo without a description shows no caption line.

The bar with its Actions control stays at the top of the slide for the whole
show, as the owner asked; nothing hides and nothing toggles.

### Decisions

| Decision | Why | Test |
| --- | --- | --- |
| Every item of `GET /api/search.json` carries `play`. There is no slideshow route | The view stays dumb. The duplicate signal needs the list order, which only the executed query has. One route serves the stream and the slideshow, so bare text, default order, user filters, authentication, and the prefix behave the same. One dot product per item keeps a page inside the latency gate of spec 2/5. `seconds` stays video length | `go/cmd/reveries/http_routes_test.go`: items carry `play` in query order, and a duplicate across a page boundary is demoted, because the server runs the whole query and slices |
| The player shows the last, largest entry of the item's `previews` | The item already carries it; no second projection | `slideshow.browser.test.tsx` beside the player: the largest preview renders |
| The player reuses the stream's page window, `page`, `more` and `reset` of `usePage` (`packages/webapp/src/api/usePage.ts:7`, `packages/webapp/src/api/usePage.ts:119`, held by the context at `packages/webapp/src/AppContext.tsx:37`); it calls `more()` when three items remain and `reset(0)` after the last item | One query string and one window, built once by the stream. No rewrite, no second parser, no second fetch path | same test: the next page loads before the end and the list wraps |
| Play is one icon control in the bar (`packages/webapp/src/navbar/NavBar.tsx:28-34`), `aria-label="Play slideshow"`, on Home, Photos, search results and the category screens, before Settings or Actions | One click from every stream. The bar is the only fixed tool location; no floating button | `packages/webapp/src/gallery.browser.test.tsx`: Play is present on `/`, a search, a tag group and a year group |
| `/play?q=<query>` is a full-screen `#000` surface with the bar at the top, the preview, the caption and details under it, a timer per item, and four Actions: Pause or Play, Previous, Next, Open | `CollectionPlayer.tsx` is this surface with a fixed timer. It moves to `packages/webapp/src/slideshow/` with a list as input | same test: with fake timers a 1 s item yields to the next after 1 s and a 10 s item after 10 s |
| The caption and details come from `GET /api/entry/{id}` per item, not from the search item | The field is on the entry; the search item stays thin | component test: the slide shows `description`, date and place from the entry response, and no caption line for an entry without one |
| A video shows its poster for its `play` time | Playing video needs audio policy and controls; a poster keeps one code path | component test: a video item renders the poster |
| The slideshow loops | A shelf display runs for hours | component test: the last item advances to the first |
| The bar with Actions stays at the top of the slide; nothing hides | The owner wants Actions and the tools pinned always; a television has no tap to bring hidden chrome back | component test: the bar is present after 10 s |
| Open leaves to `/view/:id` in the stream of the same query | The viewer has zoom, info, and tags; the slideshow does not | component test: Open navigates |
| No MCP tool | `search` returns the same entries; play time is a display concern | none |

| Feature | From | Click 1 | Click 2 |
| --- | --- | --- | --- |
| Play what I see | Stream, search, tag, year, journey | Play | — |
| Pause | Slideshow | Actions | Pause |
| Mark a photo so it plays longer | Viewer | Tag tab | Type `favorite`, Enter |
| Leave | Slideshow | Back or Escape | — |

### What leaves the host

Nothing. The query runs on the gallery server; previews come from `/files/`.

## Non-goals

- Transitions, music, and Ken Burns motion.
- Video playback inside the slideshow.
- A rating field or an EXIF `Rating` mapping.
- Per-user or per-query play time settings. The formula is a constant.
- Casting. `reveries cast` stays as it is.

## Risks

- The favorite tag is a convention. A library tagged `fav` or `★` plays at
  base speed until the visitor retags.
- Bare text needs the embeddings service; a Play on such a search fails with
  the same alert as the search itself.
- A loop re-runs the query at every wrap. A changed library changes the
  list between loops, which is intended, not a defect.
- The duplicate rule compares with the previous item only. A burst
  interleaved with other photos is not demoted.
- The 1920 px preview on a 4K television is soft. The largest preview is a
  storage setting, not a slideshow one.
- A library without EXIF descriptions plays without captions until
  descriptions are written or generated.

## Code pointers

These existing modules are extension points for the draft. They do not imply
that the proposed feature or its checks are implemented.

- `go/cmd/reveries/search.go` — the search page projection that gains
  `play`.
- `go/cmd/reveries/query.go` — shared query execution.
- `go/internal/query/vectors.go` — cosine similarity and embedding identity
  for the proposed duplicate signal.
- `packages/webapp/src/collections/CollectionPlayer.tsx` — the player
  surface that moves to `packages/webapp/src/slideshow/`; the fixed
  five-second interval
  (`packages/webapp/src/collections/CollectionPlayer.tsx:19`) becomes the
  item's `play`.
- `packages/webapp/src/collections/collections.browser.test.tsx` — the player
  tests that move with it.
- `packages/webapp/src/api/usePage.ts` — the page window the player reuses.
- `packages/webapp/src/navbar/NavBar.tsx` — host for the proposed Play control.
- `packages/webapp/src/AppRoutes.tsx` — host for the proposed `/play` route.
- `packages/webapp/src/single/Details.tsx` — the description and details
  rendering the slide reuses.
- `packages/webapp/src/api/api.ts` — the entry fetch the slide calls per
  item.
- `SCREENS.md` — the V1 screens and viewer rules.
- `specs/2/5-server-owned-search.md` — the search route, its item, its
  paging, and the `q` the stream builds.
- `ARCHITECTURE.md` — the ordered-items player this spec takes over (Events
  and tags).
- `go/cmd/reveries/http_routes_test.go`,
  `packages/webapp/src/gallery.browser.test.tsx` — the tests named
  above.
