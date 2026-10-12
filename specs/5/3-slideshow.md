---
status: draft
---

# Slideshow

## Problem

A gallery on a television or a tablet on the shelf should play photos. The
collection player does that for one saved album, five seconds per photo, in
the saved order. Collections give way to tags and queries (spec 4/3), so the
player loses its only input. Any list a visitor can see should play: the
whole stream, a search, a tag, a year, a journey.

Five seconds for every photo is wrong in both directions. A burst of eight
near-identical shots takes forty seconds of one scene. The one photo the
visitor marked as a favorite gets the same five seconds as a blurry retake.

## Approach

The server gives each item of a query a play time in seconds. The browser
shows each preview for that many seconds and knows nothing about why.

```text
Play ──► /play?q=<query>
              │ GET /api/search.json?q=<query>&offset=…&limit=…  (spec 4/2)
              ▼
         items in query order, each with `seconds`
              │
              ▼
         largest preview on #000 for `seconds`, next page near the end
```

### Significance

Three signals, each one line of code, each from a field every entry already
carries. The play time in seconds is

```text
seconds = 4 + 4 × favorite + 2 × faces − 3 × duplicate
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

| favorite | faces | duplicate | seconds |
| --- | --- | --- | --- |
| 0 | 0 | 0 | 4 |
| 0 | 1 | 0 | 6 |
| 1 | 0 | 0 | 8 |
| 1 | 1 | 0 | 10 |
| 0 | 0 | 1 | 1 |
| 0 | 1 | 1 | 3 |
| 1 | 0 | 1 | 5 |
| 1 | 1 | 1 | 7 |

One table test in `go/internal/server` pins these eight rows and the 0.9
threshold on both sides.

### Decisions

| Decision | Why | Test |
| --- | --- | --- |
| Every item of `GET /api/search.json` (spec 4/2) carries `seconds`, never omitted. There is no slideshow route | The view stays dumb. The duplicate signal needs the list order, which only the executed query has. One route serves the stream and the slideshow, so bare text, default order, user filters, authentication, and the prefix behave the same. One dot product per item keeps a page inside the latency gate of spec 4/2. `seconds` is a separate field because `duration` is the video length | `go/cmd/reveries/http_routes_test.go`: items carry `seconds` in query order, and a duplicate across a page boundary is demoted, because the server runs the whole query and slices |
| The player shows the last, largest entry of the item's `previews` | The item already carries it; no second projection | `slideshow.browser.test.tsx` beside the player: the largest preview renders |
| The player sends the same `q` and `limit` as the stream and fetches the next page when three items remain; a short last page wraps to offset 0 | One query string, built once by the stream. No rewrite, no second parser | same test: the next page loads before the end and the list wraps |
| Play is one 48 px bar control, the last on both widths: after the tabs on desktop, the fifth control on a phone (spec 4/1) | One click from every stream. The bar is the only fixed tool location; no floating button | `packages/webapp/src/list/gallery.browser.test.tsx`: Play is present on `/`, a search, a tag, and a year |
| `/play?q=<query>` is a full-screen `#000` surface with the preview, a timer per item, and four controls: Pause or Play, Previous, Next, Open | `CollectionPlayer.tsx` is this surface with a fixed timer. It moves to `packages/webapp/src/slideshow/` with a list as input | same test: with fake timers a 1 s item yields to the next after 1 s and a 10 s item after 10 s |
| A video shows its poster for its `seconds` | Playing video needs audio policy and controls; a poster keeps one code path | component test: a video item renders the poster |
| The slideshow loops | A shelf display runs for hours | component test: the last item advances to the first |
| Chrome hides after two seconds, as in the viewer; a tap toggles it | The screen simplification viewer rule | component test |
| Open leaves to `/view/:id` in the stream of the same query | The viewer has zoom, info, and tags; the slideshow does not | component test: Open navigates |
| No MCP tool | `search` returns the same entries; play time is a display concern | none |

| Feature | From | Click 1 | Click 2 |
| --- | --- | --- | --- |
| Play what I see | Stream, search, tag, year, journey | Play | — |
| Pause | Slideshow | Tap toggles chrome | Pause |
| Mark a photo so it plays longer | Viewer | Tag tab | Type `favorite`, Enter |
| Leave | Slideshow | Back or Escape | — |

### What leaves the host

Nothing. The query runs on the gallery server; previews come from `/files/`.

## Non-goals

- Transitions, music, captions, and Ken Burns motion.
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
- A phone bar with Search, Tag, Places, Journeys, and Play is full. A sixth
  feature has no slot.
- The 1920 px preview on a 4K television is soft. The largest preview is a
  storage setting, not a slideshow one.

## Code pointers

- `go/cmd/reveries/query.go` — `gallery.query`, the executor call of the
  search route that computes `seconds`.
- `go/internal/server/semantic.go` — cosine similarity and the embedding
  identity check, reused for the duplicate signal.
- `packages/webapp/src/collections/CollectionPlayer.tsx` — the player
  surface that moves to `packages/webapp/src/slideshow/`; the fixed
  five-second interval becomes the item's `seconds`.
- `packages/webapp/src/collections/collections.browser.test.tsx` — the player
  tests that move with it.
- `packages/webapp/src/navbar/NavBar.tsx` — the Play control.
- `packages/webapp/src/AppRoutes.tsx` — `/play`.
- `packages/webapp/src/single/MediaView.tsx` — the chrome fade rule the
  slideshow copies.
- `specs/4/1-screen-simplification.md` — the bar, the viewer rules, and the
  fifth phone slot.
- `specs/4/2-server-owned-search.md` — the search route, its item, its
  paging, and the `q` the stream builds.
- `specs/4/3-tags-replace-collections.md` — the collection player this spec
  takes over.
- `go/cmd/reveries/http_routes_test.go`,
  `packages/webapp/src/list/gallery.browser.test.tsx` — the tests named
  above.
