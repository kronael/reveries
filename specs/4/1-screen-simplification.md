---
status: shipped
---

# Screen simplification

## Problem

The gallery's first purpose is to browse and view photos. Search and tagging
need direct access without competing with the media. Independent bars, dialogs,
and selection modes increase the number of controls a visitor must learn.

One bar and one panel slot keep tools in a predictable place. Cover cards make
groups recognizable. Selection near the photo keeps the tag target visible.
[SCREENS.md](../../SCREENS.md) owns the screen reference and
[DESIGN.md](../../DESIGN.md) owns the visual values.

## Scope and choices

Search, Tag, and viewer-only Info share a registry and one slot. Desktop uses a
56 px top bar and a 400 px side panel. Phone uses a 56 px bottom bar plus safe
area and a half-height sheet. The sheet expands or closes by drag and has a
keyboard-operable handle. An expanded viewer sheet leaves top controls visible.

Search suggestions use the shared slot at both widths. Desktop focus stays in
the bar; the phone Search tab focuses the sheet. Tags, directories, years,
places, and videos use server-provided suggestions. Search → Open map reaches
the standalone map and respects its feature flag. Places, Journeys, People,
and Play feature work remains in the draft specs 5.

Selection applies to the loaded window. Tile check circles, Shift-click, and
touch long press enter Tag selection. Select all loaded states its scope.
Closing Tag clears selection. A completed page reset drops IDs absent from the
new window. Selection is not stored across visits.

Enter or comma commits each tag name immediately. Pending and failed events
remain in application memory across panel changes. Retry keeps the same event
ID and targets. The browser waits for server projection and SSE; it does not
replay events locally. Directory cards cannot remove their implicit membership.

The viewer uses black behind the photo. More holds secondary actions. Fine
pointers get arrows and chrome that hides after two idle seconds; coarse
pointers use swipes. A tap toggles chrome. Panels, menus, and keyboard focus
keep controls visible. Hidden controls leave the focus order. Zoom, annotations,
video playback, downloads, and prefix-safe share links remain available.

The date pill appears during scroll and opens server month offsets. Other
orders expose a position slider. Loading, empty results, and request failures
have explicit states. Primary controls use 48 px targets; secondary controls
use 44 px. These minimums apply to bar, panel, chip, and date controls.
Annotation rectangles and native video controls keep image or browser geometry.
The neutral, teal, and danger tokens apply to the loader, panels,
viewer, and map. Reduced-motion preference disables layout animations.

## Acceptance

Component checks cover the registry, flags, target geometry, panel focus,
phone drag, loaded selection, tag retries, viewer controls, and date offsets.
Local browser flows cover authentication, prefixes, phone controls, source
watching, tags, video durations, and restart. Desktop and phone captures from
those flows were inspected. Current gate results and size measurements are
recorded once in [spec 4/2](2-server-owned-search.md#acceptance-and-gaps).

## Code pointers

- `packages/webapp/src/App.css` — tokens, targets, responsive layout, and motion.
- `packages/webapp/index.html` — loader, initial colors, and safe-area viewport.
- `packages/webapp/src/navbar/NavBar.tsx` — the shared bar.
- `packages/webapp/src/navbar/SearchInput.tsx` — search focus and submission.
- `packages/webapp/src/navbar/StatusStrip.tsx` — active query and selection.
- `packages/webapp/src/panels/registry.ts` — panel ownership and feature flags.
- `packages/webapp/src/panels/PanelSlot.tsx` — desktop panel and phone sheet.
- `packages/webapp/src/panels/TagPanel.tsx` — immediate tags and cover cards.
- `packages/webapp/src/panels/useTagWrites.ts` — per-event retries.
- `packages/webapp/src/list/List.tsx` — stream states and date overview.
- `packages/webapp/src/list/FluentList.tsx` — selection and tile gestures.
- `packages/webapp/src/single/MediaView.tsx` — viewer controls and navigation.
- `packages/webapp/src/gallery.browser.test.tsx` — shared interaction checks.
- `packages/webapp/src/screens.browser.test.tsx` — responsive geometry and chrome.
- `packages/webapp/src/single/media.browser.test.tsx` — viewer checks.
- `tests/e2e/specs/local-flow.spec.js` — browser flows against the native server.
