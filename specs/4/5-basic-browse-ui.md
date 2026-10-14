---
status: shipped
---

# Basic browse UI for V1

## Release scope

V1 prioritizes usable mobile browsing with plain photos and clear controls.
The gallery opens with horizontal category choices. A choice opens vertical
year sections containing horizontal group cards. A group opens its photos.
Annotations are off by default and can be disabled from Settings.
Animations also default off. Settings exposes a plain Enable animations
switch for retained control fades and panel motion. The operating system's
reduced-motion setting overrides it. This switch adds no graphics engine.

This is the active release contract for the V1 sections of
[SCREENS.md](../../SCREENS.md), [FLOWS.md](../../FLOWS.md) and
[DESIGN.md](../../DESIGN.md). [Spec 4/1](1-screen-simplification.md) retains
media and editing mechanisms. [Spec 4/4](4-photo-browse-home.md) remains planned
for the later advanced redesign. Its graphics and interaction requirements
are not V1 acceptance gates.

V1 uses ordinary DOM images, links and CSS layout. It contains no WebGL,
canvas effects, texture atlas, unpack transition, graphics dependency, animated
skeleton, hover lift or custom scrolling physics. Fullscreen-photo scroll/shrink,
TV shortcut help and basic slideshow belong to spec 4/4. Automatic trip,
place and face grouping remain the drafts in phase 5. No cache, new share
scheme, htmx implementation or collection storage belongs to this release.

## Real groups and hierarchy

| Level | Visible content | Activation |
| --- | --- | --- |
| Home | Category button strip and up to six recent photo previews | A category opens its year sections; a photo opens its viewer |
| Category | Vertical year headings with horizontal group cards | A group opens its scoped photos |
| Group | Ordinary justified photo grid | A photo opens its viewer in the exact group query |
| Viewer | Contained photo or native video | Return restores the originating photos and anchor |

Home choices are Years, People, Trips, Albums, Places, All photos in that order.
Only real, feature-enabled categories appear. All photos is present for a
nonempty visible library. Category buttons have labels, not decorative images.
An active category on the category surface has an underline or border and
`aria-current`, not color alone. The strip remains horizontally scrollable on
category surfaces so another real category is reachable without a route menu.
Changing category clears selection and saves the departed category's positions.

Years contains All photos in each valid year, exact source folders and ordinary
tags. Albums contains folders and ordinary tags in each year. Places contains
existing city groups. People requires supplied `person/<name>` tags. Trips
requires supplied `journey/<type>/<title>` tags. People/Trips never claim inferred
identity or automatic travel detection. Ordinary names and captions describe
real stored facts. A supplied trip across years appears in each relevant year
with that year's exact count. Existing `experience/` tags remain searchable and
editable, without an extra experience hierarchy in V1.

Reserved person, journey and experience tags are not ordinary album cards.
Incomplete reserved names remain ordinary searchable tags but create no named
People/Trips group. Tag/city equivalence follows existing case-insensitive query
semantics. Folder identity is exact and case-sensitive, and excludes descendants.
Folder and Tag captions distinguish album kinds. Equal visible names do not
merge different folder/tag identities.

Category and section counts deduplicate member IDs. A group's count equals its
complete query result. Overlapping tags/folders are never summed into totals.
Counts include videos and read photos and videos. Covers come only from those
visible members. Videos use genuine still-preview artifacts. Missing previews
show a static neutral placeholder and real title/count, not a stock photograph.

Years omits undated entries, which remain available in All photos. Other
categories append Without a date when eligible members lack a valid year.
When the date feature is disabled, enabled non-year categories use one All dates
section. No empty, disabled or promotional People/Trips tile fills a gap.

## Exact plain composition

At 390 by 844 CSS px, Home has 16 px outer gutters. One compact heading holds
the gallery title, a labelled Search magnifier and Settings. Search has a
minimum 48 px target. The category strip sits below it and scrolls horizontally.
Up to six real Recent photos previews sit below the strip. All photos opens
the complete paged stream at `/photos?q=`. The Home preview is bounded, not
a second complete library result view. There is no second bottom
bar, sidebar, mosaic hero or general navigation menu.

Category surfaces group Return and Home with a short category heading. They
have the same category strip, then year sections. Search remains absent there.
Year headings sit above their horizontal group rails. There is 24 px between
sections and 12 px between phone cards. Phone covers use a 3:2 footprint and
cards occupy 80 to 85 percent of the available width, exposing the next edge.
Do not stretch a single group or pad a small library to imitate a larger one.
A card title and one count line sit below its single cover. The cover and title
are one activation target. Long names wrap; full names remain accessible.

Desktop at 1440 by 900 uses a centered column at most 1200 CSS px wide, with
16 px outer gutters. Cards have a 240 to 280 px cover width and 3:2 aspect.
Desktop gaps are 16 px. Overflowing rails expose Previous groups and Next groups
buttons. Rail paging buttons remain keyboard reachable on phone as well as
desktop. Touch has native swipe, and keyboard never depends on a flick gesture.
There is no new navigation palette or floating toolbar.

Group photos use retained justified rows with a compact Return, Home, title
and count heading. Select photos appears when editing is enabled. Viewer uses
object-fit contain on black with Return, Home and one contextual Actions
control. Actions contains existing Edit tags, Details, similar photos, permitted
originals and Copy link. A one-result viewer has no movement arrows. Multiple
results retain tap arrows, swipes, ordinary keyboard movement, zoom and native
video controls. V1 Details uses the retained side panel or phone sheet. It does
not appear below a scroll-shrinking fullscreen photo.

Selection owns one count, Edit tags and Done. The editor hides that strip and
owns the same count, thumbnails, current tags, Add tag, Add, optional Recent tags
and Done. Enter/comma remain shortcuts. Pending writes and exact-event Retry
remain visible. Browsing categories or groups never activates selection.

## Search and Home versus Return

Search is a Home mode. The magnifier expands one inline input and Search action
above ordinary suggestions/results. `/search/:term` represents submitted Home
search results. Typing changes the draft, not the caption of submitted photos.
Submitting an empty draft opens All photos at `/photos?q=` rather than mapping
that photo-list request to Home. Enter, Search or a ready server suggestion
submits through the existing common boundary. Bare text, metadata filters and explicit ordering retain spec 4/2
semantics. There is no search parser, face matcher or ranking engine in React.

Category, group, viewer and map have no Search input or icon. Home always shows
the category strip and bounded unfiltered Recent photos preview. Home never
silently restores old submitted results. Search draft and submitted results remain separate saved
state. Reopening Search restores the draft and refetches its last submitted
results below the input. The submitted caption remains distinct from edits to
the draft. An empty saved query opens the input without submitted results.
Clear search returns to Home without losing the draft.

Return restores the exact known in-app preceding view. From Home reached by a
photo excursion, Return restores that photo and query. From a viewer, Return
restores the photo grid's anchor. From a group, Return restores its year and
horizontal group position. Browser Back/Forward use the same native history
entries. Return pops rather than pushing another destination copy. Home on Home
adds no entry. Scrolling, input edits and panel open/close add no history entries.
Direct links use a labelled internal parent and never escape to external history.

Use `/photos?q=<complete-query>` for All photos and every group stream.
Use `/search/:term` only for nonempty Home search results, existing viewer,
similar, face and map paths, and `/browse/:category` for category rails.
A dated group's complete query includes its year. Undated groups use the same
photo-list route with their complete predicate. No in-app origin marker decides
whether a search result is actually a group page. A copied `/photos` link keeps
its query and photo-list layout. Without saved title metadata its heading reads
Photos and shows the submitted query, without guessing album membership.
All paths respect the deployment prefix. Unknown/disabled categories replace
history with Home. `/years` opens Years and `/tags` opens Albums. Existing copied
year links retain their scoped query meaning and canonical photo-list layout.

Native history owns navigation. A bounded map keeps at most 32 position snapshots,
not a parallel stack. Snapshots contain route/query, Home search draft/submission,
focus key, photo anchor ID, numeric photo offset and pixel delta, section key and
numeric section offset, and up to eight nearby rail keys with numeric group
offsets and pixel deltas. They contain no Page objects, photo payloads, covers,
GPU state or catalogue copies. Current/Home/search state survives position
metadata eviction. Reload retains URL meaning but not an unsent draft or exact
positions. Authentication failure, fresh bootstrap and shared-scope entry clear
ordinary navigation snapshots.

Photos refetch with existing `around`. Group rails page around a stable group
key. Missing/hidden anchors use the nearest valid saved offset, then the first
available item. SSE refreshes visible counts and payloads around those anchors.
Route changes clear selection, not exact pending tag events. Every request
applies the server's user filter. UI snapshots never grant access.

## Native sliding with discrete stops

Category scrolling uses native vertical mandatory snap on whole year sections.
Section start alignment and normal stops create discrete resting positions.
Horizontal rails use mandatory card-start snap with normal stops. Flings can
pass intermediate stops. The contract controls where scrolling rests, not how
many cards a gesture can traverse. Scroll padding keeps headings below actual
controls. Buttons advance about one rail viewport and align the result to a
reachable card boundary. Native scrollbar jumps can reach distant pages. A 1201-card rail
must not require 1200 one-card activations. V1 uses direct programmatic position
changes. It adds no animated spring or unpack sequence.

Normal wheel and touch physics remain native. Vertical wheel movement over a
rail still moves the page. Horizontal gestures move cards. No wheel handler
remaps axes or promises one year per wheel event. Absolute Tab, scrollbar or
history jumps can skip intervening stops. Sections taller than the viewport
permit interior rests while their snap area covers it. Their first and final
cards remain reachable. Photo grids and search results have no mandatory year
snap. Loading reserves cover geometry and preserves the section/group anchor.
Resize restores identity in the new layout, not an obsolete pixel coordinate.

## Annotation opt-out and diagnostic boundary

Settings on Home contains a Debug section with one Show annotations switch,
off by default. Explicitly enabling it permits supported face/object boxes and
raw detection rows in diagnostic viewer Details. The view states Debug
annotations. Normal thumbnails, covers, People titles and Details expose no
object classes, model confidence or age/gender estimates.

Turning Show annotations off immediately removes existing boxes and raw rows.
It does not clear detection artifacts or change a query's results. Only an
explicit V1 debug-consent preference can restore an on choice. Legacy
`showAnnotations: true` does not grant consent. Save the explicit choice through
the existing preference module; a fresh origin defaults off and an off choice
survives reload. Local display preference is not user authorization.

The annotation feature flag overrides the switch. Shared viewers expose no
Settings, diagnostic annotations, Home/search, adjacent navigation or
query-expanding face/similar links. Permitted single-photo edits, originals and
copy-link behavior retain their existing access rules. User-facing People
comes from supplied names, not from diagnostic face labels.

## Minimal paged browse response

The shared data boundary is the existing immutable generation, query executor
and suggestion aggregation. Add opt-in browse projection to `/api/suggest.json`.
Requests without `browse` keep their existing response. No parallel grouping
engine, new inference request, full-catalogue fetch or result cache is introduced.
V1 requires complete paging, not sampling the existing top-1000 suggestions.

| Request | Parameters | Required browse content |
| --- | --- | --- |
| Category strip | `browse=home`, optional `q` | Category keys, titles, distinct counts and All photos query |
| Year sections | `browse=<category>`, optional `q`, `offset`, `limit`, optional `around` section key | Section keys/titles/counts/queries and exact paging totals |
| Group rail | Same category plus `section=<key>`, optional `q`, `offset`, `limit`, optional `around` group key | Group identity/kind/title/count/full query, cover sample and paging |

The object contains `level`, `category`, normalized `scope` and distinct entry
`count`. Home contains `categories`, section pages contain `sections`, and group
pages contain `groups`. Paged levels supply actual `offset`, `limit` and row
`total`. Default limit is 12 and maximum 48. Offset is nonnegative. A missing
anchor returns 404; invalid category/parameters return 400. Feature-disabled
categories do not expand into a broader query.

Group keys are stable kind/source identities. Tag/city case equivalents merge
under existing comparison semantics, with deterministic stored display spelling.
Folder keys stay exact. Sections sort newest year first, with Without a date
last. Years puts All photos in that year first. Other groups sort by count
descending, then kind and exact identity. The undated predicate uses the
existing negated valid-year range, validated against the same executor.

The server returns a complete ready `query` including request scope, section
and group. The browser submits it unchanged. It must not take a scoped tag's
standalone query and accidentally discard the year. Counts and covers retain
one generation per response and the same user filter. Between generations,
SSE and key-based restoration handle changing positions.

The shared `covers` shape is an array of visible entry samples with ID, type,
dimensions and size-sorted image previews. V1 returns at most one sample per
row. Choose the newest matching member with a valid still image, breaking equal
dates by full ID. Missing previews yield an empty array. The existing preview
utility selects a useful size. V1 adds no mosaic seed, destination seed groups,
atlas metadata or per-transition sample request. Spec 4/4's later four-sample
projection extends this same boundary; it is not required for V1.

Home loads one category-strip response and at most six recent thin items.
Photo lists use normal bounded thin pages.
Only visible/adjacent year sections request group rows. At most eight rail
payloads remain loaded, each with a current and adjacent page. The upper bound
is 768 group rows and four concurrent browse requests. Offscreen rails retain
anchors only. Photos retain at most three 200-item pages, not every appended
page. Eviction preserves visible and focused row geometry and the saved anchor
delta. Do not evict a page containing the visible/focused row to satisfy the
limit. If another page cannot fit safely, retain the current bounded window.
Explicit position jumps reset around the requested anchor.
DOM virtualization alone does not satisfy this bound. Historical view
snapshots retain no row payloads. Original files and vectors are never fetched
for browse covers.

## Flags, errors and keyboard

`date` hides Years and date headings. `tag` hides People/Trips and ordinary tag
albums. `people` and `journey` hide their categories. `map` hides Places and
map actions. `edit` hides mutations. `search` hides Home Search. `annotation`
overrides annotation consent. Existing `nav` and share restrictions remain.
Flags affect presentation and never authorize access to an entry.

An empty library shows No photos yet and Refresh. Missing category members show
No photos in this category with Home/Return. A rail failure reports its reason
and Retry without disabling independently loaded rails. Empty searches retain
Edit search and Clear search. A photo disappearance reports Photo not available.
No request error substitutes an unrelated photograph or broadens its query.
Stale responses cannot replace a newer route. Write failures retain exact targets.

Tab follows visible category/section/card order. Focused offscreen cards scroll
into view. Enter/Space activate buttons. Rail arrows are non-drag alternatives.
`/` focuses or opens Search only on Home. Escape closes a panel, then selection,
then returns from the viewer. Existing viewer keys obey feature/debug limits.
New TV shortcuts, TV help and slideshow controls are not added to V1.

## V1 acceptance and budgets

V1 stays within 3500 handwritten TS/TSX lines, 450000 shipped JavaScript bytes
and the 512 MiB gallery runtime limit. V1 reuses existing controls, page utilities and
preview selection; displaced toolbar/annotation paths provide measured savings.
Build output must prove budget fit before release. A concrete budget miss is
reported with its bytes and affected code; it does not silently relax the cap.
No graphics, carousel or gesture
dependency is added. The server browse p95 target is 200 ms at 100000 entries.
RV169 and the existing search latency gaps remain named. A measured miss does
not authorize a cache or a weaker performance claim.

Acceptance uses the existing mounted browser projects and native Playwright
flows, without a new runner:

1. At 390 by 844 and 1440 by 900, category choices and one-cover rails show real
   groups, plain readable names/counts and a next-card edge when overflow exists.
   At 320 CSS px, only designated rails scroll horizontally.
2. Years then a 2024 folder opens its exact 2024 members. People/Trips appear
   only with supplied visible tags. A trip across years has exact scoped counts.
   Case-equivalent tags and overlapping albums do not inflate totals.
3. A 1201-group category reaches its last card through paging. Every cover is
   in the returned complete query. Videos have valid still covers. Missing
   previews retain usable plain cards.
4. Home search, result, photo, Home and Return preserve query/draft/photo anchor.
   Home visibly shows the category root and bounded Recent photos. Returning to a group restores its
   section and horizontal card position without a growing history loop.
5. Native category/rail scrolling settles within 2 CSS px of a defined reachable
   stop without forcing every intermediate stop. Viewport-step rail buttons and
   scrollbar jumps reach distant pages. Tall sections at 200 percent text permit
   interior reading and exit.
   Wheel motion over a rail remains vertical. Tab can reach later groups directly.
6. A fresh preference session and a legacy true annotation preference expose
   no boxes or raw rows. Explicit debug on/off applies consistently. Off remains
   off after reload. Shared scope never exposes diagnostics or expanded navigation.
7. Three selected loaded photos receive the exact tag event. The editor has one
   count and Done. Failed events survive panel/Home changes with the same retry ID.
8. Tests exercise focus and reduced visual-viewport height for Search, Add and
   Done. Record actual browsers and viewport limits. Physical phone keyboard
   behavior remains unverified without device access, not an approval gate.
9. Long scrolling retains the specified page/rail limits. Back refetches around
   anchors. Hidden/deleted members and SSE do not leak covers/counts or lose the
   query. Prefix, auth, share, zoom, video and downloads retain existing checks.
10. V1 has no canvas/WebGL/atlas, transition RAF or new graphic dependency.
    Spec lint, typecheck, build, size checks and native browser flows pass on the
    implementation before source conformance or release readiness is claimed.

## Release state

Plain V1 passes its browser, native flow, build, size and image checks.
The public gallery passes smoke checks before and after restart. Runtime images
identify source commit `3f43cac`; the release also includes the Home Search
smoke-flow correction. Advanced spec 4/4 and deferred specs retain their status.

## Code pointers

- `go/cmd/reveries/generation.go` — existing visible group metadata and thin samples.
- `go/cmd/reveries/suggest.go` — shared query filtering and paged browse projection.
- `go/cmd/reveries/search.go` — bounded thin pages and anchor lookup.
- `packages/webapp/src/AppContext.tsx` — search, selection and route restoration.
- `packages/webapp/src/api/usePage.ts` — bounded photo window.
- `packages/webapp/src/api/models.ts` — explicit browse response types.
- `packages/webapp/src/App.css` — plain card/rail geometry and native snap.
- `packages/webapp/src/navbar/NavBar.tsx` — surface-owned ordinary controls.
- `packages/webapp/src/panels/TagPanel.tsx` — existing exact target editor.
- `packages/webapp/src/single/Details.tsx` — useful metadata and diagnostic gate.
- `packages/webapp/src/single/MediaAnnotations.tsx` — supported opt-in boxes.
- `packages/webapp/src/store/single-view-store.ts` — explicit local display consent.
- `tests/e2e/specs/local-flow.spec.js` — existing native browser-flow harness.
