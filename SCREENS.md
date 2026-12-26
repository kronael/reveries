# Reveries screens and states

The V1 sections of this file are the active release contract.
The later advanced target is a separate scope. Neither description certifies
deployed conformance. FLOWS owns tasks and
DESIGN owns visible composition. The sections below keep the scopes separate.

## V1 release screens

| Surface | Plain composition | Actions |
| --- | --- | --- |
| Home `/` | Category strip. On this day comes first when earlier years have photos from today's month and day, with one card per matching year. Year lanes and their album cards run oldest first. | Search, Play and Settings where available. Choose Years, People, Stories, Trips, Albums or Places when present. All photos is in the desktop strip and the Photos tab on phone. |
| Similar `/similar/:id` | The photo's own album or day first, then a lane for each moment that holds a similar photo, best match first; a lane starts at that photo and continues through its album, or through the same day | List for the flat result, Open all for a lane's whole group, open a photo |
| Category `/browse/:category` | Category strip above year lanes. Each lane holds horizontal group cards with a cover, name and count. | Home, category choices and viewport-step arrows on overflowing lanes with a fine pointer. People also offers Merge people to eligible editors. |
| Stories `/browse/stories` | Category strip above one lane per story, oldest first, each with its title, count and a few of its pictures in date order. After a search, only the stories and photos it matches, below a button that names the search with an ×, and the search notice. | Open a picture inside its story, Open all for the whole story as a grid with its actions, the × button for all stories, arrow keys between pictures and lanes, Previous stories and Next stories past 48 lanes |
| End of a story `/after?q=` | The Stories lanes without the category strip. Each heading gives the reason before the story, as in Next · May 2025. With no related story it says so. | Open a picture to start that story, arrow keys, Back to the last photo |
| Users `/browse/users` | One row per user with their picture, name, count and a lane of their tag cards. Other users have a Show tags checkbox. | Home, Show tags, Manage users for an admin |
| Photos `/photos?q=` | Full-width justified grid with 2 px gaps. The bar shows the title, count and Sort by icon. Near-identical shots share a numbered burst badge that opens them in place. | Home, Sort by outside album-share sessions, Stories for a filtered list outside Trash, Play and Actions where available. Actions includes Select photos, Name this person, Download as ZIP and Open map when permitted. |
| Home search `/search/:term` | One inline input and suggestions on focus. Matching photos default to best match first. The result count stays visible on phone and the result heading stays accessible. The availability notice appears when description search is unavailable. | Search and Clear search beside the input. Home for categories. Sort by, Stories, Play and Select photos where available. Edit search after No photos found. |
| Photo selection | The photo grid with marked targets and a bar that wraps on phone. The bar shows the selected count and highlights Done. | Edit tags, Move for an admin of a writable source, Download, Same moment, Clear selection or Select all loaded, Done |
| Move, a side panel or phone sheet over the selection | The number of selected photos, a new folder named after the day of the first one, Trash and the folders with photos. The bar then says how many photos moved where. A refused move names the file and keeps the selection. | New folder, Trash, a folder, Close Move to return to the selection |
| Download, a side panel or phone sheet over a list or the selection | The number of photos, a new password in large type and a note that the gallery does not store it | Copy password, Download |
| Map `/map` | Photo markers on the map with a map status message above the attribution links. | Zoom, open a marker, open a photo and switch to View photos from Actions |
| Slideshow `/play?q=` | The bar over black, the largest preview contained, the description as a large caption when there is one, one line of date, place and position | Home, Previous, Pause or Play, Next, Open and, except on touch screens, Shortcuts (`?`) in the bar; Space or the remote's play key while no button or link has focus; arrows and Escape always |
| Viewer | Contained photo or native video with an open toolbox at the photo's lower edge. Scrolling shrinks the photo to 45 percent of viewport height and reveals Details below. | Home, Shortcuts on fine pointers, photo tools and movement when adjacent results exist. Edit tags offers Add to my tags to signed-in users. A photo in Trash offers Details and Download only, shows its comments without a form, and a Trash selection offers Move but no Edit tags or Download. Details of a photo in Trash says after which day it is deleted. The Trash screen says how many days Trash keeps a photo, and an empty one says Trash is empty. In a story, moving past the last photo opens the end of the story, and after a search a button in the bar names it with an × and shows the whole story around the photo. Open Details by scrolling, swiping up, pressing `i` or using the Details tool. A photo that is gone or hidden from the user shows Photo not found. Swipe down or Escape closes a panel, then returns to the photo, then goes back. |
| Details, below the viewer | Description and comments first, then date, location, video duration and tags when present. Technical details starts collapsed and holds dimensions, exposure, files, ID and type. | Post a comment or delete your own when permitted. Read each tag by its name, without its `journey/`, `person/` or `@user/` part unless two would read the same. Follow date and tag links, show the photo on the map or in all photos, expand Technical details, or choose Use as my picture when available. |
| Settings | Account, Users and Admin by permission, Trash for an admin of a writable source. Animations and Tool labels default on. Debug starts collapsed when annotations are available. | Open Tag changes for pending writes, Account, Users, Admin, Trash, Shortcuts except on touch screens, Plugins or About when available. Expand Debug to reach Show annotations. |
| Sign-in `/auth/sign-in` and private gallery home | Sign in with a passkey on the public address, configured providers and a Sign in with a password disclosure. A sign-in without passkeys and providers shows the password form directly. A password error leaves the form open. | Use a passkey, choose a provider or submit username and password. Open Privacy or Terms. |
| Join `/join/:name` | A valid invite opens the Join Reveries page with a name field, Create a passkey and the configured providers. A sign-in link opens Welcome back without the name field. | Create a passkey or choose a provider. |
| Share, a side panel or phone sheet over the viewer | Optional link name and lifetime before creation. The link state shows the address and, for public photo links, the expiry. The phone sheet starts at half height. | Create link, Share with an app when supported, Copy link and direct links to WhatsApp, Facebook, X and Email. Stop sharing for an active photo link. |
| Shared photo `/s/:name` | One photo or video across the page, contained to the viewport with its date below. A stopped or expired name says the photo is no longer shared. | Play a video |
| Privacy `/privacy` and Terms `/terms` | Public gallery policies | Read without signing in |
| No user, after a provider callback | The provider and the account id that no gallery user holds, with a note to ask an admin for an invite | Back to sign in |
| Account `/auth/` | The username, name, picture and whether each provider is linked; a name and picture form and a password form when users live in the users file | Add a passkey, Save, Change password, Sign out for a session, Admin for an admin |
| Admin Users `/admin/`, a user `/admin/users/:name` | A row per user with name, role, count of visible photos and sign-in; a user's page has a summary, access and password, linked accounts, sign-in link, album share link and deletion | Create user, open a user, Save, Unlink, Create sign-in link, Create share link, Remove share link, Delete |
| Admin Invites `/admin/invites`, an invite `/admin/invites/:name` | A row per invite with link name, status, uses, access and expiry; an invite's page has its link, a summary and revocation | Create invite, open an invite, Email this invite, Revoke invite |
| Admin Links `/admin/links`, a link `/admin/links/:name` | A row per photo link with name, status, creator and expiry; a link's page adds its address | Open a link, Open the photo in the gallery, Stop sharing |
| Admin Access `/admin/access` | Who sees what table in a labelled, focusable scroll region. Row names wrap in the sticky first column. | Scroll the table horizontally. |

Without dated photos, or with dates disabled, Home shows the photo stream under Recent photos.

The server renders sign-in, account and admin pages as HTML. Sign-in uses a 480 px column
and a full-width submit button. Account uses a 720 px column. Its picture picker uses
square thumbnails with 2 px gaps. Admin uses a 1080 px maximum width and 560 px forms. A detail page
links back to its parent above the heading. Users, Invites, Links, Access and Gallery stay
in a sticky sidebar on desktop and a fixed bottom bar on phone. Phone lists run to the edges
with two columns. Detail summaries also use two columns. Fields such as link addresses take
a full row. The server layouts use 20 px gutters and 48 px form controls. Below 380 px
the server footer uses three columns.

Below 768 px, the gallery uses a bottom bar for Home, Photos, Search and Settings where
navigation is enabled. The viewer, slideshow and selection use their own controls. Settings
and Actions open as sheets from the bottom edge. When a photo list scrolls or its slider has
keyboard focus, the slider appears at the right edge. Dated lists show the current month.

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
On every screen with lanes the first arrow key puts the focus on the first
picture in view. Left and Right move along the lane or the category strip, Up
and Down to the next lane, paging button or the strip, and Enter opens. Another
page of lanes starts at its first lane. Escape goes back from every screen but
Home.

Native year/card snap uses mandatory alignment and normal stops. Flings may
pass intermediate cards before settling. Rail buttons move by a viewport and
settle at a reachable card boundary. Tall sections allow interior reading.
Photo/search grids remain unsnapped. Touch, wheel, Tab and ordinary buttons work.

Show annotations is under Settings then Debug. A fresh preference origin is off; legacy
annotation preferences do not opt in. Explicit off persists through the existing
preference module and clears overlays/raw rows immediately. Annotation flags
suppress debug. Useful People names remain normal tag labels.
Acceptance and browser/device
limits are listed in DESIGN.md.

The slideshow plays the list the bar belongs to. Each photo stays for the
search item's `play` seconds; a video shows its poster. The next page loads
when three photos remain, and the show starts over after the last photo. The
bar stays at the top for the whole show. Space or the remote's play key pauses or plays; on a
focused button or link, Space belongs to that control. The arrow keys show the
next or previous photo. Escape leaves the slideshow.

## Later advanced screen target

This target uses group mosaics in WebGL photo transitions and adds server-chosen
slideshow effects. [Photo browse home](specs/4/1-photo-browse-home.md)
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
Each year lane lists Photos with people first, then the most important people: much seen, with few others.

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
