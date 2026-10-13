---
status: shipped
---

# Screen simplification

## Acceptance

The scoped screens pass 52 component tests and three local browser flows.
The browser flows cover authentication, URL prefixes, phone controls, video
durations, tag writes, restart, and source watching.

## Delivery scope

Milestone 2 connects the existing Search, Tag, and Info panels to server pages.
Milestone 4 finishes their responsive layout and visual behavior. Places,
Journeys, and Play panels are outside this change and belong to specs 5.
The existing `/map` route remains a standalone map, reached through Search →
Open map. This action respects the `map` flag and adds no panel or tab.

Search suggestions use the shared slot on both widths; desktop field focus
stays in the bar, while the phone Search tab focuses the sheet field.
Primary controls use the target table's 48 px minimum. The bar is 56 px.
An expanded phone viewer sheet leaves the top scrim visible.

Selection applies to the loaded result window. The action says "Select all
loaded". A completed reset removes selected IDs absent from that window.

## Problem

The gallery exists to see, browse, and stream photos. Search, tagging, and
search by tag come second. Everything else comes third. The screens do not
show that order.

The navigation bar gives seven equal buttons to Collections, Show All, Years,
Videos, Edit, Tags, and Map. On a phone the bar shows seven unlabeled 36 × 32
icons. Nothing on the screen says what to click. Search collapses to an icon
below 1280 px. Edit is a mode that swaps the bar for six selection controls
and keeps the selection in local storage across visits.

Tagging one photo takes four taps and a scroll: tile, info, Edit tags, type,
Save. The viewer puts a near-invisible close control at the top right and four
unlabeled icons at the bottom. On a phone the details panel shrinks the photo
to half height. Years, Tags, and Collections are three text lists with three
different styles. Collections render in black text on a dark background.

[DESIGN.md](../../DESIGN.md) records the visual language and its
inconsistencies. [SCREENS.md](../../SCREENS.md) records every control.
Every control there works. The problem is the number of controls, their
weight, and where they sit.

## Principles

1. Photos dominate. Chrome is one bar and one panel slot. Nothing else.
2. One click to a feature, two at most. The first click opens that
   feature's panel in the slot. The second click acts inside the panel.
3. The bar is in the same place on every screen, including the viewer.
4. Every control shows a label on desktop and an icon with a visible label
   on a phone. Every control is at least 44 × 44 CSS px.
5. Conventions users know from Google Photos, Apple Photos, Immich, and
   PhotoPrism win over new ideas.

## Prior art

| Pattern | Source | Why it fits |
| --- | --- | --- |
| Bottom tab bar on a phone, top bar on desktop | Google Photos, Immich, YouTube | Thumb reach on a phone. One fixed place per device |
| Search field as the dominant element of the bar | Google Photos, Unsplash | Search is the second priority and the only text affordance |
| Tag and year suggestion chips under the search field | Google Photos, PhotoPrism | Makes tags and years discoverable without their own pages |
| Right side panel on desktop, bottom sheet on a phone | Google Photos info, Immich info, Apple Maps sheet | The photo stays visible while a tool is open |
| Keyword field that commits on Enter | Lightroom web, Apple Photos info | Tagging without a dialog or a Save button |
| Cover cards for tags and directories | PhotoPrism labels, Ente albums, Apple albums | A photo is a better target than a text row |
| Hover check circle, long press to select | Google Photos | Selection without a mode button |
| Black viewer with chrome that fades on idle | Apple Photos, Google Photos, Flickr | The photo is the only bright thing |
| Justified rows with 4 px gaps | Flickr, Google Photos | Already in the fluent layout. Smaller gaps give more photo |
| Date scrubber at the right edge | Immich, Google Photos | Already present. Keep it, hide it when idle |

## The bar

The bar is the only fixed tool location. It holds the search field and the
panel tabs. It renders on the stream, on every filtered stream, and in the
viewer.

Desktop at `md` and wider. A 56 px top bar:

```text
┌──────────────────────────────────────────────────────────────────┐
│ ◇ Reveries  [ Search photos, tags, places     ]  Tag Places       │ 56 px
├──────────────────────────────────────────────────────────────────┤
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│▌│ scrubber
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│ │
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│ │
└──────────────────────────────────────────────────────────────────┘
```

Desktop with the Tag panel open and three photos selected:

```text
│ ◇ Reveries  [ Search photos, tags, places     ] [Tag] Places       │
├───────────────────────────────────────┬──────────────────────────┤
│▒▒▒▒○▒▒▒▒▒▒○▒▒▒▒▒▒●▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│ 3 selected  Select all  Clear │
│▒▒▒▒▒▒▒▒▒●▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒●▒▒▒▒▒▒▒▒▒▒│ [beach 2/3 ×] [2024 ×]  │
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│ [ Add tag              ] │
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│ Recent  holiday  alps    │
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│ All tags                 │
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│ [img] beach 24 [img] alps 9 │
```

- Home mark: logo and gallery title. Click opens `/` and clears the query.
- Search field: fills the remaining width, 44 px tall. `/` focuses it.
- Panel tabs: icon and label, 44 px tall, 48 px minimum width each.

Phone below `md`. A 56 px bottom bar plus the safe-area inset:

```text
┌──────────────────────────┐
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│  photos edge to edge, 2 px gaps
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│▌│  date scrubber, shown while scrolling
│▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒│
├──────────────────────────┤
│ tag:beach · 24         × │  status strip, only when a filter is active
├──────────────────────────┤
│ Search   Tag   Places    │  bottom bar, icon above label
└──────────────────────────┘
```

- Search is a tab. It opens the search sheet with the field focused.
- The bar has no home tab. A second tap on the active tab closes its panel.
  The status strip clears a filter. The viewer's back arrow returns to the
  stream.
- The phone bar holds at most five controls. This spec uses three. Journeys
  (spec 5/1) takes the fourth and Play (spec 5/3) the fifth.

The status strip sits under the top bar on desktop and above the bottom bar
on a phone. It renders only when a filter or a selection exists. It shows one
chip for the filter and one count for the selection, each with a clear
control. The chip names the context: the query text, a year, "Similar to"
with a thumbnail, "Faces like" with a thumbnail, "Videos", or a directory.

## The panel slot

A panel is a feature's work surface. One slot shows one panel at a time.

| Width | Slot | Stream behavior |
| --- | --- | --- |
| Desktop | Right side, 400 px, full height under the bar | Rows reflow to the remaining width. Photos stay visible and clickable |
| Phone | Bottom sheet, 50 dvh, drag handle | The sheet expands to full height on drag up and closes on drag down. Photos above it stay clickable |

The viewer uses the same slot. On desktop the photo area gives up the panel
width. On a phone the sheet covers the lower half of the photo and the photo
does not shrink.

Panels live in one ordered registry. Each entry declares an id, a label, an
icon, the routes it owns, whether it turns on select mode, and whether the
viewer shows it. The bar renders its tabs from the registry. The slot renders
the active entry. A config flag in `pages.disabled` removes an entry by id. A
new feature adds one entry and one panel component. It adds no chrome.

| Panel | Opens select mode | In the viewer acts on | Routes it owns |
| --- | --- | --- | --- |
| Search | No | The query. A submitted query returns to the stream | `/search/:term`, `/years`, `/years/:year` |
| Tag | Yes | The current photo | `/tags` |
| Places | No | The current photo's location | `/map` |
| Info | No | The current photo | None. Viewer only, opened from the top scrim |

Journeys (spec 5/1) is one more registry entry. Spec 5/4 adds a People row
at the top of the Journeys panel. Spec 5/2 adds a chip row of place names to
the Places panel. Play (spec 5/3) is a bar control after the
tabs, not a panel.

Select mode is stream state. It turns on when a panel that acts on photos
opens from the stream. Tiles show a check circle. A tap toggles a tile. Shift
and click, or a long press, toggles a range from the last toggled tile. The
selection carries over when the user switches from one such panel to another.
Closing the panel clears the selection. The selection is never written to
local storage.

### Click paths

The rule holds on each screen. A feature that acts on one photo counts from
the viewer, because the photo is the first click from the stream.

| Feature | From | Click 1 | Click 2 |
| --- | --- | --- | --- |
| See a photo | Stream | Tile opens the viewer | Swipe or arrow for the next photo |
| Search | Stream | Field on desktop. Search tab on a phone | Type and press Enter |
| Search by tag | Stream | Field or Search tab | A tag chip in the suggestions |
| Browse all tags | Stream | Tag tab | A tag card filters the stream |
| Tag photos | Stream | Tag tab | Tap photos, then type a tag and press Enter |
| Photos by year | Stream | Field or Search tab | A year chip |
| Videos | Stream | Field or Search tab | The Videos chip |
| Places | Stream | Places tab | A marker or a cluster |
| Browse a directory | Stream | Field or Search tab | A directory chip |
| Tag this photo | Viewer | Tag tab | Type a tag and press Enter |
| Play the results | Stream | Play, specified in spec 5/3 | None |
| This photo on the map | Viewer | Places tab | A marker |
| Photo details | Viewer | Info | A link in the panel |
| Similar photos, faces, link, download | Viewer | More | The named row |

## Stream

The stream is the home screen and every filtered list: `/`, `/search/:term`,
`/years/:year`, `/similar/:id`, and `/faces/:id/:faceIndex`. Every list is
one page of `/api/search.json` at a time (spec 4/2).

- Justified rows from `fluent.ts`. Gap 4 px on desktop and 2 px on a phone.
  No row padding and no page margin.
- Row heights in CSS px. Desktop: minimum 150, maximum 260, portrait maximum
  320. Phone: minimum 90, maximum 150, portrait maximum 200. A phone tile is
  never shorter than 90 px.
- Tile placeholder is the photo's second vibrant color, or the surface color
  when the entry has none.
- Video tiles keep the play icon and duration badge.
- The primary action is the tile. A tap opens `/view/:id`. On desktop a
  check circle appears on hover at the top left of a tile. A click on the
  circle starts select mode and opens the Tag panel. On a phone a long press
  does the same.
- The date scrubber stays at the right edge. The handle is a 44 px pill with
  the date. It appears on scroll and hides after one second of rest. A drag
  shows the date overview. The pill has no page buttons.
- Empty states are one sentence and one 44 px button. No photos: "No photos
  yet." No matches: "No photos match <term>." with "Clear search".

The stream has no mode toggle, no Show All, no Years, Videos, Tags, or Map
buttons, and no selection toolbar with Reset all, All, invert, or View
selected.

## Viewer

`/view/:id` and `/share/:id` render the same screen on a `#000` background.

```text
desktop                                         phone, Tag sheet open
┌───────────────────────────────────────────┐   ┌────────────────────────┐
│ ← Back  [ Search ]  Tag Places        i ⋯ │   │ ←                 i  ⋯ │
│                                           │   │                        │
│ ‹          (photo on #000)              › │   │        (photo)         │
│                                           │   │                        │
│                                           │   ├────────────────────────┤
└───────────────────────────────────────────┘   │ ── handle ──           │
                                                │ [beach ×] [ Add tag  ] │
                                                │ Recent  holiday  alps  │
                                                ├────────────────────────┤
                                                │ Search Tag Places      │
                                                └────────────────────────┘
```

- The bar renders as a top scrim on desktop. The home mark becomes "Back".
  The search field stays. A submitted query leaves the viewer for the
  results. Info and More sit at the right end of the scrim.
- On a phone the top scrim holds Back at the left and Info and More at the
  right. The bottom bar is the same bar as the stream.
- Previous and next are 48 px arrows at the vertical center of each edge.
  They render for pointer devices only. Touch devices swipe.
- Chrome fades after two seconds without pointer movement on desktop. A tap
  on the photo toggles chrome on a phone. `t` toggles it on both. The
  visibility is session state and is not persisted.
- Info opens the Info panel in the slot: date with search links, files with
  size and download, location with a Show on map action, camera, description,
  tags as chips that search, faces and objects. A face row has a Find similar
  face action.
- More is one menu with labeled rows: Similar photos, Faces and objects,
  Copy link, Download original, Show in all photos. Each row keeps its
  keyboard shortcut from `useMediaViewHotkeys.ts`.
- Zoom, pan, swipe, and video playback behavior in `Zoomable.tsx` and
  `MediaViewVideo.tsx` do not change. Video playback hides the chrome.

The viewer has no bottom icon row, no grid button, no clock button, and no
seedling button.

## Search

The search field accepts the query language in [QUERIES.md](../../QUERIES.md)
unchanged. Bare text stays a semantic query. The server runs every query: the
field submits to `/api/search.json` and the suggestions come from
`/api/suggest.json` (spec 4/2). The browser renders what they return.

A focused field shows suggestions. On desktop they drop down under the field.
On a phone the Search sheet holds the field at its top and the suggestions
below it.

```text
│ [ beach|                                  ] │
│ Tags    beach 24   family 12   alps 9   All tags │
│ People  (Anna) (Ben) (Eva)                      │
│ Directories holiday 61   alps 9                 │
│ Years   2026 172   2023 1   2014 1              │
│ Places  Lisbon 312   Brno 1 203                 │
│ Videos  3                                       │
│ Search "beach" by meaning                       │
```

- Tags: up to twelve chips by count, then "All tags", which opens the Tag
  panel. The server narrows the chips by prefix as the user types.
- People: up to twelve named persons by count, each a pill with the face
  picture and the name. Each submits the `query` the server gives it and
  opens the Journeys panel on the person (spec 5/4).
- Directories: up to twelve directory chips by count, labeled by the last
  path segment with a folder glyph. Each submits the `path:` query the
  server gives it (spec 4/3).
- Years: up to eight chips, newest first, with counts. Each opens
  `/years/:year`.
- Places: up to twelve place chips by count. Each submits the `query` the
  server gives it.
- Videos: one chip that opens `/search/type:video`.
- The last row submits the typed text.
- Chips are 44 px tall pills.

Results render in the stream with the status strip chip. An error renders
under the field with `role="alert"`. `/years` opens the
suggestions with the Years row expanded to every year.

## Tag panel

The Tag panel is the work surface for priority two. From a photo to tagged
takes two taps and a tag name: Tag, then type and press Enter. From a tag to
its photos takes one tap on any tag chip or card. The panel has two zones.

Top zone, Add tags. It renders when editing is enabled.

- From the stream: "Select photos to tag" until the selection is nonempty.
  Then "N selected", Select all loaded, and Clear.
- Chips show the tags the selected photos have. A chip with a partial count
  shows "beach 3/5". The viewer shows the current photo's tags.
- The input is the chip input from `tag-input.tsx`. Enter or a comma commits
  the typed name or the active suggestion. A committed chip sends one
  `addTag` event for every selected photo at once. A chip's remove control
  sends one `removeTag` event for every selected photo that has the tag.
- Recent tags render as chips under the input. A tap commits that tag.
- A failed event marks its chip with the danger color and shows the error
  under the input. A tap on the chip retries that event.

Bottom zone, All tags. It always renders.

- A grid of cover cards: the tag's newest photo as a square cover, the name,
  and the count. Cards are at least 120 px square. Directory cards follow
  the tag cards with a folder glyph and no remove control (spec 4/3).
- A tap filters the stream to `tag:<name>` and keeps the panel open. The
  stream beside the panel updates in place.
- Empty: "No tags yet. Select photos and type a tag."

`/tags` opens the stream with the Tag panel. The tag dialogs, the help panel,
the collapse control, the add or remove toggle on a chip, and the `-tag`
prefix do not exist in this design. The remove control on a chip replaces
them.

## Places panel

`/map` opens the Places panel. The map fills the panel: 400 px wide on
desktop and the sheet on a phone. The sheet expands to full height on drag.

- Markers, clusters, and popups keep their behavior from `ClusterMarker.tsx`.
  Cluster pills are 44 px tall.
- A marker opens the photo. A cluster filters the stream to its bounds. The
  stream beside the panel updates in place.
- In the viewer the panel centers on the current photo at zoom 14. A photo
  without coordinates shows "No location".
- Empty: "No photos have a location." over the dimmed map.

## Similar and faces

`/similar/:id` and `/faces/:id/:faceIndex` are filtered streams. The status
strip chip shows the seed thumbnail. The server's similar and face query
plugins answer them (spec 4/2). The screens have no dedicated chrome.

## Visual language

One token set in `App.css`. Every component uses only these tokens.

| Token | Value | Use |
| --- | --- | --- |
| `bg` | neutral-950 `#0a0a0a` | Page, panels, loader |
| `viewer` | `#000` | Viewer background |
| `surface` | neutral-900 | Bar, sheet, cards, chips |
| `surface-2` | neutral-800 | Hover, pressed, tile placeholder |
| `line` | neutral-800 | Hairlines |
| `ink` | neutral-100 | Text, icons |
| `ink-2` | neutral-400 | Secondary text, idle tabs, object boxes |
| `accent` | teal-400 | Selection, focus ring, primary button, face boxes |
| `danger` | red-500 | Errors, failed chips |

- `<body>` sets `bg`, `ink`, and `font-sans`. `font-sans` is
  `system-ui, sans-serif`. No web font loads.
- The meta theme color, the manifest theme and background colors, and the
  loader background are all `#0a0a0a`.
- Type: 16 px body, 14 px labels and chips, 20 px semibold headings. No
  other sizes.
- Shape: 8 px radius for cards, sheets, and buttons. Pills for chips. One
  1 px hairline. No shadows.
- Motion: chrome fades in 150 ms and the sheet slides in 200 ms. Both honor
  `prefers-reduced-motion`.
- One breakpoint, `md` at 768 px. Row heights, the bar position, and the
  slot shape all switch there. The 1280 px device check does not exist.
- The bar height is a CSS variable. The stream and the scrubber read it.

Targets in CSS px:

| Control | Size |
| --- | --- |
| Search field, tab, Back, Info, More, primary button | 48 × 48 minimum |
| Chip, card, scrubber pill, cluster pill, status strip control | 44 × 44 minimum |
| Viewer arrows | 48 × 48 |
| Phone tile | 90 px tall minimum |
| Tag cover card | 120 × 120 minimum |

Every size meets WCAG 2.2 SC 2.5.5.

## Resolved inconsistencies

The design resolves every row of the table in
[DESIGN.md](../../DESIGN.md#inconsistencies) by construction:

- One token set with no `info` palette. The help panel does not exist.
- `<body>` sets the text color. Every screen inherits it.
- Errors use `danger`. Annotations use `accent` and `ink-2`.
- The loader and the theme colors use the `bg` value. Unused loader classes
  do not exist.
- The scrubber has one visibility rule: shown on scroll, hidden after rest.
- The bar height is one CSS variable, so the stream cannot drift from it.
- The tile placeholder falls back to `surface-2`.
- The rewritten components use existing Tailwind classes only.
- One breakpoint.
- `dvh` units replace the `--vh` variable.
- The map lives in the slot, so it cannot extend below the viewport.
- Panel close controls use `ink-2` on `surface`.
- Labels use sentence case everywhere.

## Unchanged

- Routes and URL parameters, including `?q=`, `?lat=`, `?lng=`, and
  `?zoom=`. Unknown paths redirect to `/`.
- The query language. The server runs it (spec 4/2).
- `/share/:id` and the server's social meta tags.
- Events, the database, and previews under `/files/`. Server routes follow
  spec 4/2. One tag chip equals one `userAction` event.
- The `pages` config. `pages.disabled` and `pages.mediaView.disabled` keep
  their names and hide the same features in their new places.
- Viewer gestures, zoom, video playback, and keyboard shortcuts.
- Local storage key `gallery-single-view`. The query lives in the URL. The
  selection and the chrome visibility stop persisting.

| Flag | Effect |
| --- | --- |
| `edit` | Tag panel shows All tags only. Select mode is off |
| `tag` | Tag tab, tag chips, and tags in Info are hidden |
| `map` | Places tab and Show on map are hidden |
| `date` | Year chips and `/years` are hidden |
| `video` | The Videos chip is hidden |
| `mediaView.nav` | Back, arrows, and Escape are hidden |
| `mediaView.detail`, `similar`, `annotation`, `map`, `tag`, `edit` | The matching Info, More, or tab entry is hidden |

## Risks

- Browser tests pin labels and flows: `Show All`, `Search`, `Edit tags`,
  `Save Tags`, `Retry`, `Show next media`, `Show similar images`, and
  `Show media details`. They change with the components in the same commit.
- Per-chip events create one event per committed chip. SSE and MCP consumers
  see several events for one tagging session.
- A desktop panel reflows the stream. The row heights change and the scroll
  anchor can move. `FluentList.tsx` already scrolls to the last viewed id
  and must keep that anchor on reflow.
- The desktop map is 400 px wide. Cluster popups must fit that width.
- Invert, View selected, the `-tag` prefix, and the help panel are gone.
  The query language covers exclusion with `not tag:`.
- On a phone the bottom bar sits above the browser's own bottom toolbar.
  The safe-area inset keeps it clear.
- A shared page with editing enabled shows the Tag tab to the visitor.
  Authorization does not change.

## Code pointers

- `packages/webapp/src/navbar/NavBar.tsx` — one bar for both widths. The
  bar renders tabs from the panel registry and owns the bar height variable.
- `packages/webapp/src/navbar/ViewNavBar.tsx`,
  `packages/webapp/src/navbar/EditNavBar.tsx`,
  `packages/webapp/src/navbar/NavItem.tsx` — the seven-button bar and the
  selection toolbar. Replaced by the tabs and the status strip.
- `packages/webapp/src/navbar/SearchInput.tsx` — the field plus the
  suggestion rows. The route logic for year, similar, and faces contexts
  stays.
- `packages/webapp/src/utils/useDeviceType.ts` — the 1280 px check.
  Removed in favor of `md`.
- `packages/webapp/src/list/List.tsx` — row heights, the bar height
  variable, the slot-aware width.
- `packages/webapp/src/list/FluentList.tsx` — gaps, the hover check circle,
  the long press, the placeholder color.
- `packages/webapp/src/list/scrollbar/ScrollbarHandle.tsx` — the pill and
  its visibility.
- `packages/webapp/src/store/edit-mode-store.ts` — select mode as
  in-memory state tied to the open panel.
- `packages/webapp/src/single/MediaView.tsx` — the slot layout and the
  chrome fade.
- `packages/webapp/src/single/MediaNav.tsx` — the top scrim, the arrows,
  and the More menu.
- `packages/webapp/src/single/Details.tsx` — the Info panel content.
- `packages/webapp/src/store/single-view-store.ts` — chrome visibility
  leaves the persisted partial.
- `packages/webapp/src/dialog/tag-input.tsx`,
  `packages/webapp/src/dialog/suggestion-list.tsx`,
  `packages/webapp/src/dialog/recent-tags.tsx`,
  `packages/webapp/src/dialog/tag-dialog-store.ts` — reused inside the Tag
  panel.
- `packages/webapp/src/dialog/tag-dialog.tsx`,
  `packages/webapp/src/dialog/tag-dialog-help.tsx`,
  `packages/webapp/src/dialog/tag-dialog-provider.tsx`,
  `packages/webapp/src/dialog/use-tag-dialog.ts` — the dialogs. Removed.
- `packages/webapp/src/tags/Tags.tsx` — the Tag panel with the cover cards.
  The counts come from `/api/suggest.json`.
- `packages/webapp/src/year/Years.tsx` — the list page is gone. The Years
  suggestion row reads `/api/suggest.json`.
- `packages/webapp/src/map/Map.tsx` — the Places panel inside the slot.
- `packages/webapp/src/App.css`, `packages/webapp/index.html`,
  `packages/webapp/vite.config.ts` — the token set, the body defaults, and
  one theme color.
- `packages/webapp/src/list/gallery.browser.test.tsx`,
  `packages/webapp/src/init/search.browser.test.tsx`,
  `packages/webapp/src/dialog/tag-persistence.browser.test.tsx`,
  `packages/webapp/src/single/media.browser.test.tsx` — the tests that pin
  the labels and flows above.
