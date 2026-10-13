---
status: shipped
---

# Media and editing screen contracts

## Problem and governing surface

Media viewing and tag edits need clear targets, a clear exit and predictable
server-owned results. Shared panels and one editing mechanism keep those tasks
small. Finding a group must not activate selection.

[Spec 4/5](5-basic-browse-ui.md) governs the active planned V1 release.
[Spec 4/4](4-photo-browse-home.md) is the later advanced contract for Home,
category/year rails, search placement, navigation restoration, discrete scroll,
WebGL transitions and debug visibility. Its target descriptions live in
[SCREENS.md](../../SCREENS.md), [FLOWS.md](../../FLOWS.md) and
[DESIGN.md](../../DESIGN.md). Those targets are not implementation evidence.
This shipped spec owns the retained media, event and editing mechanisms below.
V1 screen placement and annotation opt-out follow spec 4/5. Advanced
placement, graphics and interactions follow spec 4/4 only for that later target.

## Retained media behavior

The stream renders server thin pages in justified rows. A photo opens in the
current query. The viewer uses black behind contained media. Zoom, pan, native
video controls, permitted originals and prefix-safe copied links remain useful
photo tasks. Copy link grants no permission. Shared viewers keep one visible
entry and no adjacent navigation or query-expanding destinations.

Fine pointers get movement arrows and chrome that fades after two idle seconds.
Phone tap arrows and swipes provide movement when multiple results exist.
One result has no arrows. Panels and keyboard focus keep chrome visible.
Playback hides optional chrome; pause restores it. Hidden controls leave the
focus order. Viewer shortcuts respect text input and feature limits.
Detection display is gated by the active release's explicit debug consent.
V1 defaults annotations off and persists only an explicit V1 choice.

Details prioritizes useful date, location, files, dimensions and available
camera values. Unknown and negative camera values stay hidden. Technical ID
appears last. Feature flags suppress related actions. Server visibility remains
the authorization boundary, not the presence of a button.

## Retained editing behavior

Select photos, tile checks, Shift-click and long press enter selection without
opening the editor. Selection applies only to loaded IDs. Edit tags shows
thumbnails, target count, current tags, Add, optional recent tags and write
status. The stream selection strip hides while the editor owns its count and
Done. Tag/folder discovery belongs to browsing, not the editor.

Add, Enter and comma commit distinct names immediately. Done exits without a
second save. Success names the action and target count. Pending and failed
events stay in application memory across panels. Retry keeps the event ID and
target list. SSE supplies projected changes. The browser does not replay events
or keep an offline write queue. Reload discards pending state. A route change
clears selection, not the exact request state.

The desktop editor/Details slot is 400 px wide. Phone uses a sheet with a handle,
button alternative and sticky heading. Input focus can expand the sheet.
Primary actions use 48 px targets and secondary controls 44 px. Reduced motion
suppresses transitions. Source-window bounding and precise navigation anchors
are governed by spec 4/5 for V1 and spec 4/4 for the later target, not inferred from DOM virtualization.

## Evidence boundary

Existing mounted browser checks and native local flows cover retained editing,
media, flags and share behavior. Their measurements belong to
[spec 4/2](2-server-owned-search.md#acceptance-and-gaps). They do not establish
acceptance of the planned Home hierarchy, restoration or graphics contract.
The V1 target acceptance examples live in spec 4/5. Advanced graphics and
interaction acceptance examples belong to spec 4/4.

## Code pointers

- `packages/webapp/src/App.css` — shared tokens, media layout, panels and targets.
- `packages/webapp/src/AppContext.tsx` — entry, selection and server-event state.
- `packages/webapp/src/panels/PanelSlot.tsx` — editor and Details slot.
- `packages/webapp/src/panels/TagPanel.tsx` — target ownership and immediate edits.
- `packages/webapp/src/panels/useTagWrites.ts` — exact-event requests and retries.
- `packages/webapp/src/list/List.tsx` — stream states and date overview.
- `packages/webapp/src/list/FluentList.tsx` — justified tiles and selection gestures.
- `packages/webapp/src/single/MediaView.tsx` — retained viewer behavior.
- `packages/webapp/src/single/Details.tsx` — useful metadata and diagnostic boundary.
- `packages/webapp/src/gallery.browser.test.tsx` — shared interaction checks.
- `packages/webapp/src/minimization.browser.test.tsx` — target and scope checks.
- `packages/webapp/src/screens.browser.test.tsx` — geometry and chrome checks.
- `packages/webapp/src/single/media.browser.test.tsx` — viewer checks.
- `tests/e2e/specs/local-flow.spec.js` — existing native browser-flow harness.
