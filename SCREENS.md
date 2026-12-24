# Reveries screens and states

The V1 sections of this file are the active release contract.
The later advanced target is a separate scope. Neither description certifies
deployed conformance. FLOWS owns tasks and
DESIGN owns visible composition. The sections below keep the scopes separate.

## V1 release screens

| Surface | Plain composition | Actions |
| --- | --- | --- |
| Home `/` | Labelled category strip, On this day when earlier years have photos of today's month and day, one card per year, then year rows, oldest on top, each a horizontal row of album cards, oldest first | Home-only Search, Play, Settings, Years/People/Trips/Albums/Places when real, All photos |
| Similar `/similar/:id` | The photo's own album or day first, then a lane for each moment that holds a similar photo, best match first; a lane starts at that photo and continues through its album, or through the same day | List for the flat result, Open all for a lane's whole group, open a photo |
| Category `/browse/:category` | Category strip, vertical years, horizontal one-cover group cards | Home, category choices, viewport-step rail buttons on a fine pointer when the rail overflows |
| Users `/browse/users` | One row per user with their picture, name and count, a Show their tags switch on other users, and a horizontal row of that user's tag cards | Home, Show their tags, Manage users for an admin |
| Photos `/photos?q=` | Ordinary justified grid, title and count; near-identical shots of one moment share a tile with their number, which opens them in place | Home, Play, Select photos when editable, Name this person for a face-group list, Download album when originals are downloadable |
| Home search `/search/:term` | One inline input above the title Results for “term”, its count, a line when description search is unavailable, and ordinary matching photos, best match first; suggestions open when the input has focus | Search, Clear search, Home, Play and Select photos when there are results, Edit search when nothing matches |
| Slideshow `/play?q=` | The bar over black, the largest preview contained, the description as a large caption when there is one, one line of date, place and position | Home, Previous, Pause or Play, Next, Open and, except on touch screens, Shortcuts (`?`) in the bar; Space or the remote's play key while no button or link has focus; arrows and Escape always |
| Viewer | Photo or native video filling the screen, its tools in an open toolbox at the bottom edge of the photo; scrolling down shrinks the photo to 45 percent and shows Details in one column below; the Tag panel offers Add to my tags to a signed-in user | Home, Shortcuts (`?`) except on touch screens, the toolbox, tap/swipe/keyboard movement when possible, scroll down, swipe up, `i` or the Details tool for Details; swipe down or Escape closes a panel first, then scrolls back to the photo, then goes back; Use as my picture on a photo for a signed-in user outside a shared page |
| Settings | Tag changes after a failed tag write, Account and Users for a signed-in user, Admin for an admin, Animations, off, Tool labels, on, Shortcuts, and Debug → Show annotations, off; the user's picture as a 32 px circle on the control | Open Tag changes, open Account, open Shortcuts, toggle any preference and Close |
| Sign-in `/auth/sign-in` and private gallery home | Gallery name, configured providers, username and password | Sign in, open Privacy or Terms |
| Share, a sheet over the viewer | Without a link: an optional link name, how long it works and Create link. With one: the link and its end date | Create link, Share with an app where the browser has a share menu, Copy link, WhatsApp, Facebook, X, Email, Stop sharing |
| Shared photo `/s/:name` | One photo or video and its date, for anyone; a stopped or expired name says the photo is no longer shared | Play a video |
| Privacy `/privacy` and Terms `/terms` | Public gallery policies | Read without signing in |
| No user, after a provider callback | The provider and the account id that no gallery user holds, with a note to ask an admin for an invite | Back to sign in |
| Account `/auth/` | The username, name, picture and whether each provider is linked; a name and picture form and a password form when users live in the users file | Save, Change password, Sign out for a session, Admin for an admin |
| Admin Users `/admin/`, a user `/admin/users/:name` | A row per user with name, role, count of visible photos and sign-in; a user's page has a summary, access and password, linked accounts, album share link and deletion | Create user, open a user, Save, Unlink, Create share link, Remove share link, Delete |
| Admin Invites `/admin/invites`, an invite `/admin/invites/:name` | A row per invite with link name, status, uses, access and expiry; an invite's page has its link, a summary and revocation | Create invite, open an invite, Email this invite, Revoke invite |
| Admin Links `/admin/links`, a link `/admin/links/:name` | A row per photo link with name, status, creator and expiry; a link's page adds its address | Open a link, Open the photo in the gallery, Stop sharing |
| Admin Access `/admin/access` | The Who sees what table, which scrolls sideways | Read |

Without dated photos, or with dates disabled, Home shows the photo stream under Recent photos.

The sign-in, account and admin pages are server-rendered HTML with no script.
Admin has Users, Invites, Links, Access and Gallery beside the page, and in a bar at the bottom edge
of a phone; its lists show two-column rows there. Admin uses a 1080 px maximum width, its forms 560 px,
and Account 720 px. Sign-in and status pages
use 480 px. Both layouts use 20 px gutters and 48 px controls.

Below 768 px a bar at the bottom edge holds Home, Photos, Search and Settings on every screen
except the viewer, the slideshow and photo selection. The top bar then keeps the title and this
screen's own controls. Settings and Actions open as sheets from the bottom edge. While a photo list
scrolls, a handle at its right edge scrolls fast and names the month.

Phone at 390 by 844 uses 16 px gutters, 12 px rail gaps and single covers.
Face covers are square; other covers are 3:2.
Cards use 80 to 85 percent of available width with names/counts below the image.
Desktop at 1440 by 900 has a 1200 px maximum column and 240 to 280 px card covers.
Only designated strips scroll horizontally. A small library stays compact.
V1 has no mosaic hero, shader/canvas, unpack effect or animation machinery.

People shows face groups, named through `person/` tags, and Trips shows derived and supplied journey tags.
Missing groups stay absent.
All queries, totals, covers and list titles remain server-owned and visibility-filtered.
A list's title in the bar and its filter chip is the search page's `title`, so a
reloaded or copied list reads the same as when it was reached from its card,
for example Year 2024 · Tag summer.
Paged groups remain complete beyond 1000. Group streams use `/photos?q=` for
all date scopes. Empty search submits to that All photos stream, not Home.
A copied group link retains its photo-list layout without an in-app marker.

Home in the bar reaches category choices and the year rows. Browser Back restores
the prior view/query and photo/section/rail anchors, including numeric offsets
and pixel deltas. Native Back/Forward own history. Saved metadata never contains
full pages or images. Visible/focused row geometry survives photo-page eviction.
Escape goes back from the slideshow, and from the viewer once it shows the whole photo.
`p` or the remote's play key starts the slideshow wherever the bar shows Play
slideshow. `?` opens Shortcuts, which lists the keys of the current screen;
Escape closes it.

Native year/card snap uses mandatory alignment and normal stops. Flings may
pass intermediate cards before settling. Rail buttons move by a viewport and
settle at a reachable card boundary. Tall sections allow interior reading.
Photo/search grids remain unsnapped. Touch, wheel, Tab and ordinary buttons work.

Show annotations is under Settings then Debug. A fresh preference origin is off; legacy
annotation preferences do not opt in. Explicit off persists through the existing
preference module and clears overlays/raw rows immediately. Annotation flags
suppress debug. Useful People names remain normal tag labels.
V1 shows Details in a column below the photo and keeps the exact tag editor.
Acceptance and browser/device
limits are listed in DESIGN.md.

The slideshow plays the list the bar belongs to. Each photo stays for the
search item's `play` seconds; a video shows its poster. The next page loads
when three photos remain, and the show starts over after the last photo. The
bar stays at the top for the whole show. Space or the remote's play key pauses or plays; on a
focused button or link, Space belongs to that control. The arrow keys show the
next or previous photo. Escape leaves the slideshow.

## Later advanced screen target

This target adds group mosaics, WebGL photo transitions and server-chosen
slideshow effects to the V1 screens. [Photo browse home](specs/4/1-photo-browse-home.md)
owns its timings and limits.

### Home, categories and photos

Home keeps the bar, the category strip and the year rows of album cards. It
has no mosaic category tiles. Categories keep their rows, paging and native
scrolling; Users keeps user rows with pictures and follow controls.

An ordinary group cover holds one to four member photos: one fills it, two
split it into columns, three use a left half and two right quarters, four use
quarters. People covers stay one square face crop. Cells keep their positions
while images load. The card stays one link with one accessible name.

Photo groups and search results keep the justified stream and the exact server
query. A mosaic opens its stream at once. Only matching, visible destination
photos receive the unpack transition; a heading badge is not a destination.

### Viewer and photo tools

The viewer uses black behind a contained image. Home stays in the bar; browser Back or Escape goes back.
An open toolbox at the bottom edge of the photo holds only Share, Details, Edit tags,
Similar and Download for permitted originals. An album-link visitor gets no Share. A photo
with comments names the Details tool with their count, such as 3 comments. Details starts with
the description and the comments and ends with Use as my picture (`auth/?picture=<id>`) for
a signed-in user. Each tool shows
its icon over its name; Settings → Tool labels off shows icons only. It has no
category catalogue or Search. Multiple originals expand inside Download. The
viewer bar has no Actions menu. Details owns the location link and useful
metadata. Show in all photos appears only for a limiting query.

The bar overlays the photo on a dark top scrim and names the date and the
position in the query, "12 of 340"; hiding it never moves the photo. An open
panel keeps the photo between the bar and the panel; on phone the photo
re-centres above the sheet. Multi-result viewers have arrows,
swipes and keyboard movement. At fit, a swipe up scrolls to Details and the
wheel scrolls the viewer. A swipe down closes an open panel, then scrolls back
to the photo, otherwise goes back like Escape.
A zoomed photo pans instead. Videos keep sideways swipes only.
Arrows and swipes keep working while Details shows or Edit tags is open, and
keep the scroll position; the editor follows the current photo. One result
has no arrows. Loading and failed movement keep the current target explicit.
Zoom and pan keep their established semantics. Native video controls remain.
Optional chrome fades after two idle seconds on a fine pointer. Panels and
keyboard focus keep controls visible. Hidden chrome leaves the focus order.
A media tap restores it. Playback hides optional chrome; pause restores it.

Opening and closing the viewer resolves the photo between its tile and the
painted image rectangle with WebGL when Animations is on. Route and controls
respond at once; pending images never delay ready cells. DOM content remains
authoritative and actionable. Interrupted animation yields the destination.
Reduced motion, missing decoded previews or unsupported graphics use the same
DOM task without spatial motion. Details on this effect belong in DESIGN.

The slideshow plays the transition the server names for each change: mostly a
quiet fade, rarely a crossfade, wipe or zoom. Captions and controls stay in the
DOM, and an unknown or failed effect falls back to a plain change.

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
Text in the photo lists the recognised lines there, only when a photo has any.
People cards show automatic face groups and person names, with no dependency on debug overlays.

Source flags govern downloads. UI flags never substitute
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
`/` opens Search only on Home, and `p` plays the list wherever the bar shows
Play slideshow. Escape closes the menu or a panel first, then selection, then
scrolls the viewer back to the photo, then returns from the viewer. `?` lists
the keys of the current screen. Keys stay inactive during text input and on
native video controls, ignore Alt and Meta, take Ctrl only on the arrow keys,
and obey feature flags.
Focus returns to the origin tile when it still exists.

### Verification scope

Acceptance requires real desktop and phone captures, native browser flows,
keyboard paths, paging, visibility and bounded state checks. Browser tests cover focused inputs and reduced visual-viewport height.
Physical phone keyboard behavior remains an explicit unverified limit, not
a separate approval gate. Real intermediate
WebGL frames and context-loss tests distinguish graphics behavior from a CSS
transition. Reference captures under [docs/images](docs/images) are not acceptance evidence
for this target. Their credits remain in [credits.json](docs/images/credits.json).
