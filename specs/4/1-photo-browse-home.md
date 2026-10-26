---
status: planned
---

# Photo browse home

## Problem

People need recognizable photo groups before they need a query field or an
editing tool. Reveries serves a library's photos, dates, cities, folders and
tags. Those facts support a home made from photos and a second level of
horizontal groups inside vertical year sections.

The purpose is to browse a library, find media and tag useful groups. A person
selects a category, then a group, to reach photos. Home search belongs in the
same photo space. Search state survives a visit to a photo or another category.

This planned contract owns the later advanced target sections in
[SCREENS.md](../../SCREENS.md), [FLOWS.md](../../FLOWS.md) and
[DESIGN.md](../../DESIGN.md). Their V1 sections govern the active V1 release
with plain photos and layout. The advanced graphics and interaction
requirements here do not gate V1. Source conformance and acceptance are
separate. The retained media and editing behavior in
[SCREENS.md](../../SCREENS.md) and [ARCHITECTURE.md](../../ARCHITECTURE.md)
stays. This contract owns home, category organization, navigation, search
placement and detection visibility when those contracts differ.

## Design basis and scope

[Apple's collections](https://support.apple.com/guide/iphone/browse-your-photo-collections-iph4f36c4148/27/ios/27)
use vertically arranged groups and horizontally browsed collections.
[Netflix's category hub](https://about.netflix.com/en/news/a-one-stop-shop-to-find-all-your-favorite-categories-on-netflix)
provides categories as an entry to grouped content.
[Netflix's TV design](https://about.netflix.com/en/news/unveiling-our-innovative-new-tv-experience)
prioritizes content discovery through recognizable imagery.
These sources support the browsing pattern. The hierarchy, dimensions and
labels below are design judgments for Reveries, not findings from a user study.

[Apple's Trips](https://support.apple.com/guide/iphone/find-your-travel-photos-and-videos-iph7cce5d7a2/26/ios/26)
illustrates a useful travel grouping. Reveries does not infer trips in this
contract. [Journeys](../3/2-journeys.md) and [Places](../3/1-places.md) retain
draft status. [People](3-people.md) groups faces automatically and supports
names through `person/<name>` tags. Places uses GPS address metadata.
Automatic trip derivation and the proposed journey panels are not active.

The first pass uses existing dates, city metadata, source folders and tags.
People lists named people and unnamed face groups. Trips requires supplied
`journey/<type>/<title>` tags. Automatic trip derivation is outside this contract
and requires a separate scope decision and amendments to the Journeys draft.
No page cache, new share scheme, htmx surface or collection model belongs here.
Basic user-triggered slideshow is part of this later target. The
server-computed adaptive slideshow of ARCHITECTURE.md (Events and tags) ships in V1.

## Hierarchy and group meaning

| Depth | Surface | What selecting a tile does |
| --- | --- | --- |
| Home | Mosaic category tiles | Opens that category's year sections |
| Category | Vertical years containing horizontal group tiles | Opens the selected group's scoped photos |
| Photos | Justified photo stream with one group heading | Opens a photo in the same ordered query |
| Photo | Viewer | Return restores the photos and anchor |

Home also contains an All photos tile. It opens the unfiltered stream directly.
Two selections means category then group. Opening a photo is a separate action.
There is no required year-detail screen between category and group.

| Home category | Year-row contents | Membership and visible label |
| --- | --- | --- |
| Years | All photos in the year, then folders and ordinary tags | Real date years, newest first |
| Albums | Folders and ordinary tags for the year | Albums are query groups, not persisted collections |
| Places | City groups for the year | Existing `city` metadata only |
| People | Named people and unnamed face groups for the year | `person/Anna` reads Anna |
| Trips | Supplied journey tags for the year | `journey/beach/Lisbon June 2024` reads Lisbon June 2024, with beach as optional subtitle |

Albums and Years distinguish folder groups with a folder icon and the caption
Folder. Tags use the caption Tag. A shared title does not merge distinct groups.
Exact folders exclude descendants. A group can overlap another group. Selecting
a group applies its query, not a deduplicated union inferred by the browser.
The special All photos in 2024 tile includes every visible item in that year,
including items without an album.

`person/`, `journey/` and `experience/` tags do not appear as ordinary album
tiles. Supplied experience tags remain searchable and editable. They do not
produce a third level of trip organization in this cut. An incomplete reserved
tag stays an ordinary searchable tag but creates no named category tile.
Names keep stored spelling. Tag matching keeps the query executor's semantics.
Malformed or unrepresentable names cause a visible request error, not a query
that silently matches other photos.

Years, Places, People, Trips and Albums appear only when eligible visible
members exist and the related feature is enabled. No zero-count, disabled or
promotional category occupies Home. All photos remains available for a nonempty
library. Undated photos stay in All photos. Albums, Places, People and Trips
append a Without a date section when such members exist. The server generates
that scope using the existing negated valid-year range and verifies roundtrip
membership. The Years category contains valid years only.

Every category count is the distinct number of visible member entries. A
section count is the distinct number of category members in its year. A group
count is the exact number of entries its complete query returns. Never sum
folder, tag, city or person counts to obtain a library or category count.
Counts include videos. Caption the count as photos and videos. Categories can
cover different subsets of the library, so their counts need not agree.
Trips spanning two years appear in both sections with year-scoped counts.

## Exact screen compositions

### Home

Desktop at 1365 by 768 uses a centered content column with a 1200 CSS px maximum
width and 24 px outer padding. A compact leading title establishes the gallery.
The home-only Search control is a 72 px square with a 32 px magnifier and visible
Search label. Settings is a 48 px icon control with an accessible label. Neither
control occupies a navigation toolbar. Mosaic categories form three columns
with 16 px gaps. Desktop category images use a 16:9 footprint with four mosaic
cells above the title and count.
The two-row arrangement can show six supported categories without a sidebar.

Phone at 390 by 844 uses 16 px outer padding, two category columns and 12 px
gaps. Search has the same large target beside the title area. Category images
use a square footprint. Titles and counts remain below the image. Home scrolls
vertically and has no bottom tab bar. One available category occupies one tile,
not a stretched full-screen feature card. All photos is always a real photo
tile, not a text-only navigation button.

The fixed category order is Years, Places, People, Trips, Albums, All photos.
Omitting an unavailable category closes the gap. Home owns no selected photos
and no persistent action menu. A Return control appears only for a known
in-app origin, such as a Home excursion from a photo.

### Category

The leading edge contains Return and Home as distinct 48 px icon controls.
The heading names the category. There is no Search control or Menu catalogue.
The content area scrolls vertically through years, newest first. Each year
heading names the year and the category's distinct photo/video count.
Each year has one horizontal strip of group tiles. Desktop group covers use
240 by 160 CSS px at the reference width. Phone uses 156 by 120 px and reveals
part of the next tile. The cover is a mosaic of up to four matching photos. Horizontal gaps are 16 px
on desktop and 12 px on phone. A partial next tile signals another discrete
group. The category heading includes a 64 by 48 px mosaic identity image
from the selected Home tile, not a separate hero section. This small identity
is not a valid destination for the required mosaic unpack effect.
Title, group kind where needed, and scoped count sit below the mosaic.
Long titles occupy at most two visual lines. The full title remains accessible.

Desktop strips expose Previous groups and Next groups buttons only when hidden
groups exist in that direction. Phone supports horizontal touch scrolling and
keyboard focus. Keyboard and pointer users have the same button path. The
buttons move the strip, not the category or the photo query. No strip advances
automatically. The year heading is not another required navigation step.

### Photos and Home search results

A category group's photos use the retained justified stream. A compact heading
shows Return, Home, group title and exact result count. Select photos is a
contextual editing action when enabled. There is no permanent search field,
Tag tab, Info tab or general navigation menu.

Home Search is an inline Home mode, not a modal over the library. Activating
the large icon reveals one input and Search submit button in the content area.
The input label is Search photos. The hint reads Describe a photo, or choose a
tag, folder or date. Suggestions occupy the same content column and use photo
covers with readable labels. Submitting shows matching photos below the input.
The route `/search/:term` represents this Home search-results mode. The input
therefore belongs to Home search, not to every result surface.

During editing, the last submitted photos remain visible with their submitted
query heading. A changed input does not relabel those photos as new results.
Enter or Search submits the draft. A suggestion submits its exact server query.
A visible Clear search returns to Home categories without discarding the draft.
Return from a photo restores the Home results, input and photo position.
Category, album, viewer and map surfaces expose no search icon or input.
Home always opens the category mosaic root. The retained search draft and
submitted query stay separate from the Home destination. Activating Search on
Home restores the draft and can resume its submitted results. Return on Home
restores the exact preceding deeper view, including a search-opened photo.

### Viewer, editor and Settings

Viewer chrome contains Return and Home on the leading edge. Contextual photo
actions use one compact Actions control at the trailing edge. Actions contains
Edit tags, Details, Find similar photos, permitted originals and Copy link.
It is not a catalogue of screens. Phone and desktop use the same meanings.
A one-result viewer shows no movement arrows. A multi-result viewer supports
tap arrows, keyboard movement and swipes. Zoom and native video controls stay.
Panels preserve the current photo target. Playback hides optional chrome.

Selection shows one count, Edit tags and Done. Opening the editor hides that
selection strip because the editor owns the count and Done. The editor has
selected thumbnails, count, current tags, Add tag and Add, optional Recent tags,
and named Sending, success or Retry state. No album navigation lives there.
Only loaded selected IDs receive a write. Home or Return clears selection but
retains exact pending events and retries in application memory.

Settings is a small Home panel with one relevant switch: Debug detection,
off by default. It is a local session preference, not server administration.
Closing Settings returns to the same Home position and search draft. Enabling
Debug detection explicitly opts into raw face/object overlays, model labels,
estimates and confidence values in viewer Details. The active diagnostic view
states Debug detection. Disabling the switch removes both overlays and raw
rows. The legacy annotation preference does not grant this opt-in. The switch
is absent when annotations are disabled, and shared viewers never show debug.
User-facing People consists of named supplied tags and remains independent of
Debug detection. Normal Details shows useful date, location, filename,
dimensions and available camera values, with technical ID last. Raw object
classes, face age/gender estimates and confidence numbers are diagnostic only.

## Navigation and restoration

The URL owns category, selected group query, submitted search and photo ID.
The current group heading carries a 64 by 48 px matching cover sample beside
the title. That identity gives a level transition a real photo endpoint.
Use `/browse/:category` for category rails and `/photos?q=<complete-query>`
for All photos and every dated/undated group stream. Nonempty Home search uses
`/search/:term`. An empty search submission opens All photos at `/photos?q=`.
Viewer, similar, face and map keep their existing query semantics. A copied
photo-list link keeps its layout and query without a hidden in-app origin marker.
Without saved group title metadata, its heading reads Photos with the query.
No new query key or persisted album record is introduced.

Home and Return are different operations. Home enters the category mosaic root
with its retained vertical position. It never redirects to saved search results.
Return visits the preceding in-app surface. Return pops a known browser entry
rather than pushing another copy of its destination. Home on Home is a no-op.
A Home excursion from a photo creates at most one Home entry. Returning from
that Home restores the photo without creating a Home/photo history loop.
Panel open/close, row scrolling and draft input do not push history entries.
Ordinary category, group and photo selections do push meaningful entries.
Browser Back and Forward restore the same snapshots as Return.

Each saved view contains only route, query, submitted search, search draft,
search expansion, focused control key, photo anchor ID with numeric result offset and pixel delta, vertical category
anchor with numeric section offset, and up to eight nearby rail group anchors
with numeric offsets and pixel deltas.
A rail anchor uses group identity, not only its array index. Snapshots contain
no Page objects, entries, covers, descriptors, event copies or whole catalogue.
Native browser history owns Back and Forward. There is no parallel navigation
stack. At most 32 keyed position snapshots remain in memory. Eviction discards position
metadata only. URL semantics remain usable. The retained Home mosaic state,
search draft and current view survive eviction. Reload preserves URL meaning
but not unsubmitted drafts
or exact positions. No session storage or browser catalogue cache is added.

Restoring photos requests the existing `around` page for the anchor. Restoring
a rail requests the page containing its stable group key. A server reply
supplies that page's offset. Deleted or hidden anchors use the nearest valid
saved offset, then the first available item. No hidden photo is substituted.
The UI states that the group is empty when its members disappear.
SSE invalidates counts and visible rails and refetches current anchors.
Selection never survives a route change. Pending tag events keep their original
IDs and target lists. A bootstrap, authentication failure or shared-scope entry
clears ordinary navigation snapshots. Every refetch applies server visibility.

A direct deep link has no external-history Return. Its Return icon uses a
known internal parent: photo to its query photos, group photos to category when
an origin exists, otherwise Home. The tooltip and accessible name state the
actual destination. Home and Return never navigate outside the gallery.
Shared viewers expose neither Home nor query-expanding Return, category links,
search, similar/face destinations nor debug. Permitted originals, single-photo
tag edits and ordinary copy-link behavior retain the server's access limits.

## Server browse projection

The current suggestion response is not a complete browse index. It has no
paging offset or total. Lists stop at 1000 groups. Year covers are erased.
Single smallest previews cannot guarantee a useful mosaic. A small additive
browse projection on `/api/suggest.json` resolves these limits. It reuses the
existing generation metadata, visibility executor and group aggregation.
It adds no grouping engine, inference call, result cache or browser catalogue.

Requests without `browse` retain the suggestion contract of spec 2/5.
Requests with `browse` return a `browse` object with exactly one requested
level. Unknown categories, incompatible parameters and invalid group anchors
return a visible 400. Feature-disabled categories are rejected, not expanded
into a broader library query.

| Request | Parameters | Browse object |
| --- | --- | --- |
| Home categories | `browse=home`, optional `q` | Visible categories in fixed order, library distinct count |
| Category sections | `browse=years|albums|places|people|trips`, optional `q`, `offset`, `limit`, optional `around` section key | Section rows, total section count, actual offset and limit |
| Section groups | Same category plus `section=<server-section-key>`, optional `q`, `offset`, `limit`, optional `around` group key | Group rows, total group count, actual offset and limit |

The `q` parameter constrains visible members through the shared executor. Home
uses empty `q` within the user's server filter. No client-supplied scope changes
that access boundary. Section keys are stable identifiers for a year or the
undated partition. Group keys combine kind and exact source identity. They are
not numeric array offsets. `around` resolves a key after visibility filtering.
A missing key returns 404, allowing the caller's explicit position fallback.

A category row contains `key`, `title`, `count`, `covers` and a bounded `seed`.
The seed names its first section and at most four first group rows, each with
one decoded-candidate cover sample. A category mosaic uses these destination
member samples when available, avoiding duplicate IDs. This handoff fixes real first-rail cover slots while the category request is
pending. Source and destination sample layouts remain frozen through the effect.
A one-cover seed must not turn into a four-cell mosaic during or after settling. It is current-view
data, not a reusable query-result cache. Later pages replace seed metadata
through the usual request/SSE checks. All photos also
contains its complete `query`. A section row contains `key`, `title`, `count`
and its complete `query`. The seed section supplies its total group count,
actual offset and limit so its provisional payload does not imply completeness. Case-insensitive tag/city equivalents form one group under the existing
comparison rules. Their display spelling is the bytewise-smallest stored spelling.
Folder identity stays exact and case-sensitive. A group row contains `key`, `kind`, `title`, optional
`subtitle`, `count`, `query` and `covers`. Folder rows include the full path for
accessible disambiguation. Count means matching media entries, never groups.
`total` at a paged level means the number of section or group rows.

At every level, the browse object names `level` as home, sections or groups,
its `category`, normalized `scope`, and `count` of distinct eligible entries.
Home contains `categories`. Section pages contain `sections`. Group pages
contain `groups`. Paged objects also contain `offset`, `limit` and row `total`.
No standard suggestion list is required in an opt-in browse response.

`covers` contains up to four distinct member samples. Each sample contains its
entry ID, type, dimensions and size-sorted image-preview paths. Members sort by
date descending and full ID ascending for equal dates. Choose the first four
members with valid image previews. Videos use existing still-image preview
artifacts, never the playable file as an image source. Missing previews reduce
the mosaic cells. With no previews, show the neutral photo placeholder and
text; do not use a stock photograph. Samples expose no hidden members, original
paths, vectors or descriptors. The browser chooses preview size for the cell
and device pixel ratio through the existing preview utility.

Sections sort by year descending with Without a date last. Years puts All
photos in the year first. Remaining groups sort by their newest member's date
descending, then key ascending. Category sections and group pages use a default
limit of 12, maximum 48, and nonnegative offset. A request retains one generation
for counts, covers, ordering and queries. Pages can shift between generations.
SSE refresh and key-based restoration handle that change without a page cache.

The server constructs complete ready queries including `q`, year or undated
scope and the group predicate. It composes parsed expressions using the existing
query mechanism and validates membership. A scoped request's standalone tag
query is not sufficient. The browser submits the returned query unchanged.
Place labels reflect actual city fields; country hierarchy and personal-place
derivation remain outside scope. A person tag is a named tag group, not evidence
of face recognition. A journey tag is supplied membership, not an inferred trip.

The projection remains complete above 1000 groups through offset paging.
Each visible rail has at most one current and one adjacent page loaded.
Offscreen rails retain anchors, not group payloads. At most eight rails and
768 group rows remain in memory, with at most four group requests in flight.
Only visible and next-to-visible sections request group payloads. Home issues
one category request and requests no per-tile entry details. A selected group
uses normal paged thin search responses. At most three 200-item photo pages
remain loaded; older pages are evicted while visible/focused row geometry and anchor position
stay stable. Eviction never drops the visible/focused page. When a new page
cannot fit safely, refetch/reset around the captured anchor and numeric offset.
DOM virtualization alone does not satisfy this memory bound.

## Search boundary and extension

The Home input, suggestion selection and result submission use one existing
AppContext submit boundary. Search has a draft distinct from its submitted
query. Server queries and ready suggestions remain authoritative. The browser
does not infer quoted names, reimplement query parsing or compute similarity.
Search still supports semantic text, structured filters and explicit order.
Date-descending remains the server default. Search by meaning does not promise
similarity ranking without an explicit score order.

Search suggestions keep the existing response and small default limit. New
supported search groups extend the existing server response and the existing
Home renderer. They do not create global toolbars or a plugin/action registry.
Browse projection uses explicit category requests, not text-prefix sampling of
unpaged suggestions. New automatic grouping requires its own accepted data
contract before any category claims that capability.

## Discrete scroll and real photo transitions

Native category scrolling uses mandatory snap at whole year-section starts.
Each section has start alignment and a normal stop. Native
horizontal rails use mandatory card-start snap and normal stops. Native flings
can pass intermediate cards and sections before settling at a defined stop. Scroll
padding keeps a settled heading below the navigation controls. Programmatic
rail arrows advance one viewport and align to a reachable card boundary. Smooth travel ends at a discrete position, but wheel
and touch momentum remain browser-owned. Vertical wheel motion over a rail
still scrolls the page. No wheel-axis remapping or custom gesture framework is
introduced. A section taller than the scroll viewport permits native interior rests while
its snap area covers that viewport. Its entry and exit remain discrete.
Absolute jumps such as Tab, a scrollbar drag or history restoration can skip
intervening stops. No contract promises one section per wheel event. A short library gains no
empty padding that pretends more sections exist. Interrupted loading keeps the
current section and tile anchor stable, not an obsolete numeric offset.

Actual WebGL unpacks the clicked mosaic into the next level. One temporary
canvas is pointer-transparent and hidden from the accessibility tree. Up to
four already-decoded visible source cells separate and settle into matching
destination covers or photos. Each cell keeps its actual member ID, source
crop and destination crop. A shader samples one bounded texture atlas. A CSS
transform alone does not satisfy the WebGL contract. Destination labels and
controls remain DOM content throughout.

The activation task commits the route, query request and destination controls.
The effect starts at the next available frame from already-ready images.
Instant means immediate acknowledgement and effect start, not a zero-duration
animation or a hardware-independent latency promise. Warm one small context
and program when Home covers are ready and motion is enabled. There is no idle
RAF, pre-uploaded texture catalogue or wait for shader compilation on activation.
An activation before warm-up reveals the destination DOM directly.

Level unpack takes 200 ms and reverse pack 180 ms. The first 40 ms separates
matching cells by at most 8 CSS px and scales them at most 1.025. The remaining
time settles the cells into their exact rectangles and crops. All cells start
and settle together. There is no sequential stagger, spring or oscillation.
Photo open takes 240 ms, close 180 ms and adjacent-photo crossfade 160 ms with
at most 20 CSS px directional travel. Labels reveal over 120 ms. The easing is
cubic-bezier .2, .8, .2, 1. These values are design judgments. Cell endpoints,
not a virtual camera, communicate the change of level.

Only ready cells with matching destination positions animate. Tiny heading
identity badges do not satisfy unpack success. Cold group pages need a bounded
first-row handoff with stable photo IDs, layout dimensions and crops before
any matched cell animates. An API wait cannot manufacture a known endpoint. Two ready cells
never wait for two pending decodes. No matching endpoint means direct DOM
reveal. No original, new preview fetch or destination request blocks navigation.
A second activation cancels the effect and discards its resources immediately.
It does not queue another animation. Loading below uses fixed geometry and
static neutral placeholders. The effect is not applied on every scroll tick.

Reduced motion disables spatial WebGL effects and smooth programmatic scrolling.
The same DOM actions, route changes and focus restoration remain. WebGL failure,
unsupported contexts or context loss immediately reveal the destination DOM.
Graphics failure is logged and appears only in Debug settings. Navigation still
succeeds, so there is no user-facing error that implies the photo failed.
A restored context can serve a later transition but never replays an old one.
Resize, orientation change, backgrounding and unmount cancel animation and
restore the current DOM anchor. No queued animation chain survives interruption.

One warmed context and one shader program serve at most two textures. One
RGBA atlas is at most 1024 by 1024 px and contains at most four decoded preview
cells. Insets and UV clamping prevent bleeding between cells. A second texture,
at most 1024 px on its long edge, is reserved for adjacent-photo crossfade.
Canvas pixel ratio is at most 1.5 and its backbuffer at most 2000000 pixels.
Known owned allocations have a 24 MiB budget, computed from atlas, textures and
rendering-buffer sizes. Depth/stencil and unneeded multisampling are disabled.
Browser/driver overhead is not measurable through WebGL and is not claimed as
a proven process-wide GPU cap. Textures and per-effect buffers are deleted on
completion. The warmed program/context can remain, but idle state has zero
textures, queued RAF, upload or overlay. No originals, offscreen-photo catalogue
or per-frame GPU readback/query is permitted.
[WebGL best practices](https://developer.mozilla.org/en-US/docs/Web/API/WebGL_API/WebGL_best_practices)
support bounded resources and explicit deletion. Native snap semantics follow
[CSS scroll snap](https://drafts.csswg.org/css-scroll-snap-1/). Exact allocations,
timings and geometry above are the chosen Reveries contract.

## Empty, failure, privacy and input states

| State | Surface behavior |
| --- | --- |
| Empty library | Home says No photos yet; Refresh retries loading; no fake category tiles |
| Category has no members | Heading remains; No photos in this category; Home and Return stay available |
| Empty search | No matching photos; Edit search and Clear search remain in Home search |
| Category or rail request fails | Named inline error and Retry for that request; loaded independent rails remain usable |
| Stale request finishes | Sequence/cancellation checks prevent it replacing the current route or draft |
| Write fails | Named error and exact Retry remain reachable in tag editing; no false saved message |
| Photo disappears | Photo not available; Return restores the origin without substituting a hidden member |
| No preview | Neutral placeholder, real name and count; tile still opens the real query |

`date` hides Years. `tag` hides People, Trips and tag-based albums.
`people` and `journey` suppress their corresponding supplied-tag categories.
`map` hides Places and map actions. `edit` removes selection and tag mutation.
`search` removes the Home Search control and input. `annotation` suppresses
Debug detection even when local debug is on. `nav` suppresses viewer navigation
and query-expanding links. Category flags affect presentation, not authorization.
Unknown flags retain existing semantics. Empty filtered libraries cannot leak
category counts, people names, trip titles, folder paths or mosaic samples.
A disabled date feature uses a single All dates section for enabled non-year
categories, without exposing hidden date headings.

Tiles are buttons or links with category/group name and count. Enter or Space
activates a focused button. Tab order follows vertical sections and visual
left-to-right tiles. Focusing an offscreen tile scrolls only the necessary rail.
Touch horizontal movement never activates a tile or starts photo selection.
Normal arrow keys scroll a focused rail; viewer movement shortcuts stay in the
viewer. `/` opens or focuses Home search only on Home. Escape closes the active
panel first, then exits selection, then returns from the viewer. It never
silently clears the search draft. Return restores focus to the selected tile
when it exists. Drag-only controls have button or keyboard alternatives.

No photos leave the gallery for browsing or debug. Semantic text follows the
configured inference boundary. OpenStreetMap requests retain their existing
external behavior only when the map is explicitly opened. Debug consent is
session-local and resets on reload. It changes display, not extraction or
server access. Browser preferences do not grant access to another user.

## Budgets and acceptance

The runtime gallery limit remains 512 MiB. Browser production code stays within
3500 handwritten TS/TSX lines and 452000 shipped JavaScript bytes. Browse adds
no dependency. Home contains at most six category tiles, 24 cover samples and 24 seed group
rows. Seed rows reuse the mosaic samples; they do not multiply image payloads.
Paged browse responses contain at most 48 rows and 192 samples. The client
loads at most four browse requests concurrently and never requests the full
catalogue, descriptors or all historical pages. The retained 100000-entry
latency gate records browse projection p95 at a target of 200 ms for each
level. A miss blocks an unqualified performance claim; it does not authorize a
cache or weaker assertion. RV169 and spec 2/5's separate latency gaps stay named.

Acceptance examples cover real responses and actual rendered output:

1. A library with years, cities and folder albums shows real Home mosaics. Years
   then a folder in 2024 reaches exactly that folder's 2024 photos in two selections.
2. A parent folder excludes child-folder members. Overlapping tags do not inflate
   section/category counts. Every mosaic entry belongs to the target query.
3. A library with no supplied person/journey tags shows no People or Trips tile.
   Adding a supplied person tag exposes only that tag's visible members.
4. A category with 1201 groups reaches its final group through paging. Equal counts
   have stable tie ordering. No caption claims that a truncated sample is complete.
5. Home Search submits sunset at beach, opens a photo, and returns to the same
   result anchor, query and draft. Home from that photo shows category mosaics.
   Return restores the photo.
6. Years is scrolled to 2019 and its rail is scrolled sideways. A group, photo,
   Home excursion and Return restore both positions without a navigation loop.
7. A missing or newly hidden anchor produces the documented fallback. API counts,
   mosaic samples and restored pages reveal no hidden user-filtered member.
8. Normal Details contains no raw detection labels or object/face boxes, including
   when a legacy annotation preference is true. Explicit Debug detection exposes
   diagnostics, marks the mode and resets on reload. Shared scope never exposes it.
9. Three selected photos receive one exact tag event. The editor shows one target
   count and one Done exit. Failed writes retain targets after a Home excursion.
10. Desktop at 1365 by 768 and phone at 390 by 844 match SCREENS. At 320 CSS px,
    titles, Home, Return, Search and editor Add/Done remain usable without page overflow.
11. Keyboard-only category/rail/stream/viewer/search/editing paths work. Browser
    tests exercise reduced visual-viewport height, focused inputs, scrolling and
    resize events to keep Search, Add and Done reachable. Record tested browsers
    and viewport limits. Those checks do not certify a physical phone keyboard.
    Physical-device access is unavailable and remains a stated verification limit,
    not an invented approval gate.
12. A four-ready-cell fixture proves a real atlas, shader draw and member-ID mapping.
    First/intermediate frames show mosaic separation and unpacking into matching
    covers. Final rectangles/crops match within 2 CSS px, without a stuck duplicate.
    Click-to-route/control response and first draw use one test clock, with observed
    timings reported for the named environment. A held destination request does not
    delay route/actions or ready-cell motion. Two ready cells do not wait for two
    pending images. A second click during the lift ends on the second route.
    Reduced motion has no spatial effect. Forced context loss and disabled WebGL
    preserve the same tasks. Twenty opens/closes leave no transition textures or
    idle RAF. Resize during a transition leaves no blank or stuck layer.
13. Horizontal rails settle within 2 CSS px of a tile stop. With enough real year
    sections to overflow, category scrolling settles within 2 CSS px of a year
    start or clamped final position. A tall section at 200 percent text remains
    readable at interior rests. Entry/exit reach adjacent sections. Tab can reach
    later years directly. Vertical wheel over a rail still scrolls the page.
    Focus and Return restore the same tile/section after loading and SSE.
    Search-results and photo-grid scrollers have no mandatory year snap.
14. Native local Playwright flows cover prefix, auth, share restrictions, history,
    paging, video still covers, SSE and exact writes. Vitest checks state transitions,
    memory bounds and flags. Spec lint, typecheck, build and size gates pass.

No acceptance claim exists until those checks run on the implementation.

## Later fullscreen, TV and slideshow interactions

The later viewer initially gives the contained photo the available viewport.
Ordinary vertical scrolling crosses the photo-to-details boundary and shrinks
the photo into a stable visible region while useful Details continue below.
Scrolling back restores the photo presentation. The boundary follows actual
layout geometry and preserves photo ID, query, focus and scroll position. Raw
detection output remains debug-only. Native scroll and reduced motion remain
usable without a GPU or a gesture framework. V1 keeps its simple panel viewer.

The later target includes documented TV/keyboard photo navigation and visible
shortcut help, with equivalent buttons and no keyboard interception while
editing text or operating native video controls. A basic slideshow has both a
shortcut and a visible start/pause button, operates the current ordered query,
and pauses for user interaction. It adds no inference, adaptive duration engine,
new collection model or automatic soundtrack. Useful top photo actions stay
contextual; a generic route menu is not introduced. Those capabilities are not
V1 implementation requirements.

The advanced target must prove budget fit before graphics implementation. The
verified source baseline leaves only 5607 shipped JavaScript bytes under the
452000-byte cap. An advanced change needs an inspectable byte/line allocation
and measured savings from displaced source paths, including the bounded
first-row handoff and renderer. A dependency or relaxed cap is not implied.
An unpack effect without correct endpoint geometry is not an accepted fallback.
Direct usable DOM remains the unsupported-context behavior, not proof that the
advanced visual contract is complete.

## Code pointers

- `go/cmd/reveries/generation.go` — generation-owned group metadata and thin previews.
- `go/cmd/reveries/suggest.go` — shared visibility filtering, aggregation and additive browse projection.
- `go/cmd/reveries/search.go` — thin photo pages and anchor lookup.
- `go/internal/server/query_executor.go` — server query composition and visibility.
- `packages/webapp/src/AppContext.tsx` — submit, route transitions and bounded view snapshots.
- `packages/webapp/src/api/usePage.ts` — contiguous photo window and anchor refetch.
- `packages/webapp/src/api/models.ts` — explicit response types without vectors.
- `packages/webapp/src/navbar/NavBar.tsx` — surface-owned Home and Return controls.
- `packages/webapp/src/panels/SearchPanel.tsx` — Home search discovery.
- `packages/webapp/src/panels/TagPanel.tsx` — target ownership and exact writes.
- `packages/webapp/src/single/Details.tsx` — useful metadata and gated diagnostics.
- `packages/webapp/src/single/MediaAnnotations.tsx` — debug-only overlays.
- `packages/webapp/src/store/single-view-store.ts` — legacy preference boundary, not debug consent.
- `packages/webapp/src/App.css` — mosaic, section, rail and retained media styles.
- `tests/e2e/specs/local-flow.spec.js` — existing native browser-flow harness.
