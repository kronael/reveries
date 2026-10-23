# Reveries screens and states

The V1 sections of this file are the active release contract.
The later advanced target is a separate scope. Neither description certifies
deployed conformance. FLOWS owns tasks and
DESIGN owns visible composition. The sections below keep the scopes separate.

## V1 release screens

| Surface | Plain composition | Actions |
| --- | --- | --- |
| Home `/` | Labelled category strip, then year rows, newest on top, each a horizontal row of album cards, newest first | Home-only Search, Play, Settings, Years/People/Trips/Albums/Places when real, Users for a signed-in user, All photos |
| Category `/browse/:category` | Category strip, vertical years, horizontal one-cover group cards | Home, Play, category choices, viewport-step rail buttons on a fine pointer when the rail overflows |
| Users `/browse/users` | Category strip, one row per user with their picture, name and count, a Show their tags switch on other users, and a horizontal row of that user's tag cards | Home, Play, category choices, Show their tags |
| Photos `/photos?q=` | Ordinary justified grid, title and count | Home, Play, Select photos when editable, Name this person for a face-group list, Download album when originals are downloadable |
| Home search `/search/:term` | One inline input above its label, its count and ordinary matching photos; suggestions open when the input has focus | Search, Clear search, Home, Play and Select photos when there are results, Edit search when nothing matches |
| Slideshow `/play?q=` | The bar over black, the largest preview contained, the description as a large caption when there is one, one line of date, place and camera | Home, Previous, Pause or Play, Next and Open in the bar; Space while no button or link has focus; arrows and Escape always |
| Viewer | Contained photo or native video, its tools in an open toolbox at the bottom edge; the Tag panel offers Only for me to a signed-in user | Home, the toolbox, tap/swipe/keyboard movement when possible, swipe up or scroll down for Details, swipe down or Escape to close a panel first, then go back, Use as my picture for a signed-in user outside a shared page |
| Settings | Tag changes after a failed tag write, Account for a signed-in user, Animations, off, Tool labels, on, and Debug → Show annotations, off; the user's picture as a 32 px circle on the control | Open Tag changes, open Account, toggle any preference and Close |
| Sign-in `/auth/sign-in`, also the body of a 401 | A dark server page titled Sign in with one Continue with Google or Facebook link per configured provider and Sign in with a password | Open a provider link, raise the browser's Basic dialog |
| No user, after a provider callback | The provider and the account id that no gallery user holds, with a note to ask an admin for an invite | Back to sign in |
| Account `/auth/` | The username, name, picture and whether each provider is linked; a name and picture form and a password form when users live in the users file | Save, Change password, Sign out for a session, Manage users for an admin |
| Admin `/admin/` | One section per user with name, filter, admin flag, provider state, invite link, share link and the count of photos the user sees, then Add a user and a Who sees what table that scrolls sideways | Save, Invite, Cancel the invite, Create share link, Remove share link, Unlink, Delete, Add user |

Without dated photos, or with dates disabled, Home shows the photo stream under Recent photos.

The sign-in, account and admin pages are server-rendered HTML with no script.
They hold one 720 px column at 16 px gutters, with form controls of 48 px
height, and they never scroll the page sideways.

Phone at 390 by 844 uses 16 px gutters, 12 px rail gaps and single covers.
Face covers are square; other covers are 3:2.
Cards use 80 to 85 percent of available width with names/counts below the image.
Desktop at 1440 by 900 has a 1200 px maximum column and 240 to 280 px card covers.
Only designated strips scroll horizontally. A small library stays compact.
V1 has no mosaic hero, shader/canvas, unpack effect or animation machinery.

People shows face groups, named through `person/` tags, and Trips needs supplied journey tags.
Missing groups stay absent.
All queries, totals and covers remain server-owned and visibility-filtered.
Paged groups remain complete beyond 1000. Group streams use `/photos?q=` for
all date scopes. Empty search submits to that All photos stream, not Home.
A copied group link retains its photo-list layout without an in-app marker.

Home in the bar reaches category choices and the year rows. Browser Back restores
the prior view/query and photo/section/rail anchors, including numeric offsets
and pixel deltas. Native Back/Forward own history. Saved metadata never contains
full pages or images. Visible/focused row geometry survives photo-page eviction.
Escape goes back from the viewer and slideshow.

Native year/card snap uses mandatory alignment and normal stops. Flings may
pass intermediate cards before settling. Rail buttons move by a viewport and
settle at a reachable card boundary. Tall sections allow interior reading.
Photo/search grids remain unsnapped. Touch, wheel, Tab and ordinary buttons work.

Show annotations is under Settings then Debug. A fresh preference origin is off; legacy
annotation preferences do not opt in. Explicit off persists through the existing
preference module and clears overlays/raw rows immediately. Shared scope and
annotation flags suppress debug. Useful People names remain normal tag labels.
V1 retains the small Details panel/sheet and exact tag editor. It adds no
fullscreen-scroll shrink or TV/help. Acceptance and browser/device
limits are listed in DESIGN.md.

The slideshow plays the list the bar belongs to. Each photo stays for the
search item's `play` seconds; a video shows its poster. The next page loads
when three photos remain, and the show starts over after the last photo. The
bar stays at the top for the whole show. Space pauses or plays, except on a
focused button or link, where the slideshow leaves Space to that control. The arrow keys show the
next or previous photo. Escape leaves the slideshow.

## Later advanced screen target

The following compositions apply to the later advanced target, not the V1
release. Mosaic Home, real WebGL unpack, fullscreen-photo scroll-to-details, TV shortcut help and
basic slideshow remain planned advanced requirements.

### Screen map

| Route or state | Surface | Visible primary actions |
| --- | --- | --- |
| `/` | Photo-mosaic Home | Large Search, Settings, real category tiles, All photos |
| Home Search opened | Inline input in Home content | One input, Search, suggestion tiles, Clear search |
| `/search/:term` | Home search results | Inline search above matching photos, Clear search, Home |
| `/browse/:category` | Vertical years with horizontal group rails | Home, real group tiles, strip arrows where needed |
| `/photos?q=<query>` | Scoped group photos | Home, Select photos when editable |
| `/view/:id?q=<query>` | Photo or video viewer | Home, Play slideshow from this photo, the toolbox, movement when possible, Escape to go back |
| `/similar/:id` and `/faces/:id/:index` | Existing query photos | Home, no Search field |
| `/map?q=<query>` | Existing map | Home, map controls, View photos with query preserved |
| `/share/:id` | Single visible photo | Restricted photo tools, no Home/search/debug/adjacent movement |

All paths respect the configured deployment prefix. Unknown or disabled
category routes replace history with Home. Existing `/years` opens Years
rails. `/tags` opens Albums rails. Existing copied year/group links retain their
query semantics. Copied dated/undated `/photos` links retain their photo-list layout and query. Query URLs never imply extra access.

### Home at desktop and phone widths

Desktop at 1365 by 768 has a centered column, at most 1200 CSS px wide, with
24 px outer padding. The title and large labelled Search icon sit in the
content area. Settings stays quiet at the trailing edge. Up to six real
category tiles form three columns with 16 px gaps. Category order is Years,
Places, People, Trips, Albums, All photos. A category image uses a 16:9 mosaic of up to
four visible member previews. A title and exact photo/video count follow it.
There is no sidebar, bottom tab bar, persistent query field or route menu.

Phone at 390 by 844 has 16 px outer padding, two columns and 12 px gaps. Category
image footprints are square. Titles and counts fit beneath the image. The
whole tile is one activation target. Home scrolls vertically. Search has a
72 px target and a visible Search label. Settings has a 48 px target.
Browser Back restores the previous view after a Home excursion from a deeper view.
The Home root always shows categories, even after leaving a searched photo.

Zero-member or feature-disabled categories stay absent. Years needs valid date
years. Places needs existing city groups. People needs supplied `person/` tags.
Trips needs supplied `journey/` tags. Albums uses exact folders and ordinary
tags. Counts are distinct entries, not summed overlapping groups. No tile
claims automatic people identification, inferred trips or location naming.
An empty library says No photos yet with Refresh. It has no decorative groups.

### Category and horizontal rails

Home sits at the leading edge above the category heading. Its
accessible name states the destination. The heading retains a small mosaic
identity from the selected Home tile. Vertically stacked year sections sort
newest first. Eligible non-year categories append Without a date when needed.
When dates are disabled, those categories use one All dates section.

Each year contains one horizontal group strip. Years puts All photos in 2024
first, followed by folders and ordinary tags. Albums contains those album
groups. Places contains cities. People contains supplied named person groups.
Trips contains supplied journeys. Each tile's query includes the displayed
year and request scope. Titles never hide that a group is only a year's subset.
A journey spanning years can appear twice with different scoped counts.

Desktop covers are 240 by 160 CSS px with 16 px gaps. Phone covers are 156 by
120 px with 12 px gaps. A partial next tile signals horizontal continuation.
All photo fragments belong to the tile query. Folder/Tag captions distinguish
album kinds. A folder's full path remains available to assistive technology.
Long titles wrap to two visible lines. The complete name remains accessible.

Scrolling travels smoothly and rests at discrete positions. Vertical snap is
mandatory on whole year sections with start alignment and normal stops. Horizontal
snap is mandatory at card starts. Oversized sections permit interior rests.
Horizontal buttons move one viewport and settle at a reachable card boundary. Normal wheel motion remains vertical over a
rail. Touch gestures use native scrolling. Tall sections remain reachable.
No section or strip advances automatically. Photo-grid and search-result
scrollers do not use mandatory year snap. Loading retains tile geometry.
Paging reaches every real group, including those beyond 1000. Group payloads
load only for visible and adjacent sections; offscreen rows retain anchors.

### Group photos and Home search

Group photos use the justified stream. A compact heading carries Home,
selected cover identity, group name and count. Select photos appears when edits
are enabled. The filter chip names a group query by its terms, "Year 2026 ·
Folder cars", and keeps the query text in its title; any other query shows as
typed. A tile is named "Open photo from 4 Oct 2026, tagged summer", and opens
its viewer inside the exact query. Photo paging has a bounded contiguous
window. Browser Back or viewer Escape restores the anchor photo and pixel delta.
There is no Search control in group photos, categories, viewer or map.

Search expands inline on Home. One input and Search action sit above suggestions
or results in the same content column. The hint reads Describe a photo, or
choose a tag, folder or date. Enter or Search submits the current draft.
Choosing a suggestion submits the server's complete query. Photos appear below
the input on `/search/:term`, a Home search variant. During input edits, the
submitted result heading remains distinct from the draft. A failed search
shows the error and Retry. No matches shows Edit search and Clear search.

Clear search returns to Home mosaics and retains the draft separately. Home
from a searched photo also reaches mosaics. Browser Back on that Home restores the
photo, query and exact origin. Reopening Search restores its draft and allows
resuming submitted results. Search and browsing never enable selection.
Structured filters, semantic descriptions and explicit query order remain
server-owned. Date-descending remains the default, not relevance ranking.

### Viewer and photo tools

The viewer uses black behind a contained image. Home stays in the bar; browser Back or Escape goes back.
An open toolbox at the bottom edge of the photo holds only Edit tags, Details,
Similar, Download for permitted originals and Copy link, plus Use as my picture
(`auth/?picture=<id>`) for a signed-in user outside a shared page. Each tool shows
its icon over its name; Settings → Tool labels off shows icons only. It has no
category catalogue or Search. Multiple originals expand inside Download. The
viewer bar has no Actions menu. Details owns the location link and useful
metadata. Show in all photos appears only for a limiting query.

The bar overlays the photo on a dark top scrim and names the date and the
position in the query, "12 of 340"; hiding it never moves the photo. An open
panel keeps the photo between the bar and the panel; on phone the photo
re-centres above the sheet. Multi-result viewers have arrows,
swipes and keyboard movement. At fit, a swipe up or a wheel scroll down opens
Details. A swipe down closes an open panel, otherwise goes back like Escape.
A zoomed photo pans instead. Videos keep sideways swipes only.
Arrows and swipes keep working while Details or
Edit tags is open, and the editor follows the current photo. One result
has no arrows. Loading and failed movement keep the current target explicit.
Zoom and pan keep their established semantics. Native video controls remain.
Optional chrome fades after two idle seconds on a fine pointer. Panels and
keyboard focus keep controls visible. Hidden chrome leaves the focus order.
A media tap restores it. Playback hides optional chrome; pause restores it.

Up to four ready mosaic cells visibly unpack and settle into matching covers
between hierarchy levels using an actual WebGL atlas when supported. A single
photo uses its own matching rectangle/crop transition. Route and controls
respond immediately; pending images never delay ready cells. DOM content remains authoritative and actionable.
Interrupted animation immediately yields the destination. Reduced motion,
missing decoded previews or unsupported graphics use the same DOM task without
spatial motion. Details on this effect belong in DESIGN.

### Selection and tag editor

Select photos, tile check controls, Shift-click and long press enter selection.
Selection shows one count, Edit tags and Done. Opening the editor hides that
strip. The editor owns one count, thumbnails, Add tag and Add, current tags,
optional Recent tags, write state and Done. Partial membership displays a
fraction. It contains no All tags or folder navigation.

Add, Enter and comma commit distinct names immediately. Sending names the
pending tag. Success names the tag and target count. Failure exposes its reason
and exact Retry. A retry keeps the event ID and target IDs. Done exits the task
without implying another save. Home or browser Back clears selection, not pending
requests. Reopening Edit tags or Tag changes exposes retained failed requests.
Only selected loaded photos receive a bulk mutation. A share edit targets its
single visible photo and scopes suggestions to that ID.

### Settings and detection

Home Settings offers Debug → Show annotations, off by default.
The explicit choice persists across reloads. A legacy annotation preference
does not enable debug. The annotation feature flag overrides local consent.
Show annotations gates both overlays and raw face/object rows. Diagnostic Details
states Debug annotations. Model labels, age/gender estimates, confidence and
object classes appear only there. Normal Details contains none of those rows.
People tiles use named supplied tags and have no dependency on debug overlays.

Shared viewers expose neither Settings nor debug, Home, search, category links,
face/similar destinations or adjacent navigation. A copied photo link grants
no new access. Source flags still govern downloads. UI flags never substitute
for server authorization.

### Restoration, keyboard and failure states

Native history owns Back/Forward. Escape in the viewer or slideshow pops a known in-app entry. Home opens
the root once; pressing Home on Home adds no entry. Closing panels, scrolling
and editing drafts do not push history. Escape from a direct viewer or slideshow link uses a named internal
parent. Browser Back follows browser history. Reload keeps URL meaning but
not exact positions or drafts. At most 32 keyed position snapshots remain in
memory. Snapshots hold route/query, focus keys, stable anchors, numeric offsets and
pixel deltas, not entries or pages. Eviction preserves visible/focused rows.

Photo restoration uses server `around`. Rail restoration uses group identity.
SSE refreshes visible counts and payloads around those anchors. A deleted anchor
falls back to the nearest visible offset. Missing group members show an empty
state. Independent failed rails offer Retry without disabling loaded rails.
Sequence checks prevent stale results replacing a newer route.

Tab follows the visual order. Offscreen focused cards scroll into view. Enter
or Space activates buttons. Strip arrow buttons provide a non-drag path.
`/` opens Search only on Home. Escape closes a panel first, then selection,
then returns from the viewer. Existing viewer shortcuts stay inactive during
text input and obey feature flags. Detection shortcuts require explicit debug.
Focus returns to the origin tile when it still exists.

### Verification scope

Acceptance requires real desktop and phone captures, native browser flows,
keyboard paths, paging, visibility and bounded state checks. Browser tests cover focused inputs and reduced visual-viewport height.
Physical phone keyboard behavior remains an explicit unverified limit, not
a separate approval gate. Real intermediate
WebGL frames and context-loss tests distinguish graphics behavior from a CSS
transition. Reference captures under [docs/images](docs/images) are not acceptance evidence
for this target. Their credits remain in [credits.json](docs/images/credits.json).
