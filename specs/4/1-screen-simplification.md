---
status: shipped
---

# Screen simplification

## Problem

The gallery's first purpose is to browse and view photos. Search and tagging
need direct access without competing with the media. Independent bars, dialogs,
and selection modes increase the number of controls a visitor must learn.

One bar and one panel slot keep tools in a predictable place. Task ownership
also matters: finding media must not activate selection, and tag changes need
visible targets and a clear exit. [SCREENS.md](../../SCREENS.md) owns the screen
reference and [DESIGN.md](../../DESIGN.md) owns visual values.

## Scope and choices

The stream and viewer are the main surfaces. Desktop uses a 56 px top bar with
one search input and Menu. Phone puts Search and Menu below the stream and
Back, Search, and Menu above the viewer. The viewer has no bottom bar or query
strip. Menu lists actions for the current surface, not a route catalogue.

Search, Edit tags, and viewer-only Details share a plain panel table and one
slot. Desktop uses a 400 px side panel. Phone uses a half-height sheet with a
handle that expands or closes by drag and expands or collapses by click.
Input focus expands the sheet; expansion persists until collapse or exit.
The sticky heading keeps Close or Done reachable while content scrolls.

Search uses the bar's input on desktop and the sheet's input on phone. Tags,
folders, years, places, and videos use server suggestions. Search from an
ordinary viewer or map opens results through the same AppContext submit path.
It submits visible text without hidden route context. Viewer Back returns to
the result list that opened the photo. Browser Back from new results restores
the starting viewer. Menu → Open map and View photos preserve the query.
Shared viewers expose no global search or query-expanding links, so their
single-photo scope stays intact. Their tag suggestions use the current ID.

Menu → Select photos, tile checks, Shift-click, and long press start selection
without opening the editor. Edit tags opens the selected targets. Selection
applies only to the loaded window. The editor contains thumbnails, target
count, current tags, Add, recent tags, and write status. The stream bar hides
while the editor is open because its count and exit live in the panel.
Done and route changes clear selection. A completed page reset drops absent IDs. Selection
is not stored across visits.

Add, Enter, or comma commits each distinct tag name immediately. Success names
the action and target count. Pending and failed events remain in memory across
panel changes. Menu → Tag changes reopens them. Retry keeps the event ID and
targets. SSE supplies projected changes; the browser does not replay events.
Tag and folder discovery belongs in Search and never enters selection.

The viewer uses black behind the photo. Menu owns Edit tags, Show details,
Find similar photos, downloadable originals, and Copy link. Multiple originals
expand in that menu. Details leads with date, files, location, dimensions, and
available camera values; technical identity is last. Details owns the location
link, chronology action, and face actions. Unknown and negative camera values
stay hidden. Feature flags hide their related actions.

Fine pointers get arrows and chrome that fades after two idle seconds. Phone
arrows provide tap navigation alongside swipes. Panels, menus, and keyboard
focus keep chrome visible. A one-result viewer has no arrows.
Tag editing holds the current viewer target.
A media tap toggles chrome; hidden controls leave the focus order. Zoom,
annotations, video controls, downloads, and prefix-safe links remain available.
Copy link creates no new access permission. Shared viewers expose only their
photo, Details, tag edits, permitted originals, and Copy link.

The date pill appears during scroll and opens server month offsets. Other
orders expose a position slider. Loading, empty results, and failures have
explicit states. Primary controls use 48 px targets; secondary controls use
44 px. Annotation rectangles and native video controls keep their image or
browser geometry. Neutral, teal, and danger tokens apply across the app.
Reduced-motion preference disables layout animations. Cache, sharing, phase 5,
and htmx work remain outside this cut.

## Acceptance

The named Vitest browser project passes its mounted component checks. These
cover global search, flags, panel geometry, Back to the viewed row, phone drag,
selection, exact-event retries, shared scope, and retained media controls.
The named unit project passes five checks. Typecheck, production build, and
browser size gates pass. Measurements are recorded in
[spec 4/2](2-server-owned-search.md#acceptance-and-gaps).

Three native Playwright flows pass through the existing local harness. They
cover authentication, prefixes, viewer search and Back, exact three-photo tag
writes, source watching, video, SSE, and restart. Desktop and phone pixels from
five captures were inspected. Reduced viewport checks keep Add and Done visible;
a physical phone keyboard and WebKit remain unverified. No model or image gate
is part of this screen-only verification.

## Code pointers

- `packages/webapp/src/App.css` — tokens, targets, responsive layout, and motion.
- `packages/webapp/index.html` — loader, initial colors, and safe-area viewport.
- `packages/webapp/src/navbar/NavBar.tsx` — the shared bar and global search access.
- `packages/webapp/src/navbar/Menu.tsx` — contextual actions.
- `packages/webapp/src/navbar/SearchInput.tsx` — search focus and submission.
- `packages/webapp/src/navbar/StatusStrip.tsx` — active query context.
- `packages/webapp/src/panels/registry.ts` — panel ownership and feature flags.
- `packages/webapp/src/panels/PanelSlot.tsx` — desktop panel and phone sheet.
- `packages/webapp/src/panels/TagPanel.tsx` — explicit tag edits and targets.
- `packages/webapp/src/panels/useTagWrites.ts` — per-event retries.
- `packages/webapp/src/list/List.tsx` — stream states and date overview.
- `packages/webapp/src/list/FluentList.tsx` — selection and tile gestures.
- `packages/webapp/src/single/MediaView.tsx` — viewer controls and navigation.
- `packages/webapp/src/gallery.browser.test.tsx` — shared interaction checks.
- `packages/webapp/src/minimization.browser.test.tsx` — task and scope checks.
- `packages/webapp/src/screens.browser.test.tsx` — responsive geometry and chrome.
- `packages/webapp/src/single/media.browser.test.tsx` — viewer checks.
- `tests/e2e/specs/local-flow.spec.js` — browser flows against the native server.
