# Reveries screens and states

This file says what each screen shows. FLOWS owns tasks and DESIGN owns visible
composition.

## Screens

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
| Move, a side panel or phone sheet over the selection | The number of selected photos, a new folder named after the day of the first one, Trash and the folders with photos; a selection in Trash has no Trash. The bar then says how many photos moved where. A refused move names the file and keeps the selection. | New folder, Trash, a folder, Close Move to return to the selection |
| Download, a side panel or phone sheet over a list or the selection | The number of photos, a new password in large type and a note that the gallery does not store it | Copy password, Download |
| Map `/map` | Photo markers on the map with a map status message above the attribution links. | Zoom, open a marker, open a photo and switch to View photos from Actions |
| Slideshow `/play?q=` | The bar over black, the largest preview contained, the description as a large caption when there is one, one line of date, place and position | Home, Previous, Pause or Play, Next, Open and, except on touch screens, Shortcuts (`?`) in the bar; Space or the remote's play key while no button or link has focus; arrows and Escape always |
| Viewer | Contained photo or native video with an open toolbox at the photo's lower edge. Scrolling shrinks the photo to 45 percent of viewport height and reveals Details below. | Home, Shortcuts on fine pointers, photo tools and movement when adjacent results exist. Edit tags offers Add to my tags to signed-in users. A photo in Trash offers Details only, shows its comments without a form, and a Trash selection offers Move but no Edit tags or Download. Details of a photo in Trash says after which day it is deleted. The Trash screen says how many days Trash keeps a photo, and an empty one says Trash is empty. In a story, moving past the last photo opens the end of the story, and after a search a button in the bar names it with an × and shows the whole story around the photo. Open Details by scrolling, swiping up, pressing `i` or using the Details tool. A photo that is gone or hidden from the user shows Photo not found. Swipe down or Escape closes a panel, then returns to the photo, then goes back. |
| Details, below the viewer | Description and comments first, then date, location, video duration and tags when present. Technical details starts collapsed and holds dimensions, exposure, files, ID and type. | Post a comment or delete your own when permitted. Read a trip or a person tag by its name, without its `journey/trip/` or `person/` part, and a user's own tag as name · user. Follow date and tag links, show the photo on the map or in all photos, expand Technical details, or choose Use as my picture when available. |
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

Without dated photos, Home shows the photo stream under Recent photos.

The server renders sign-in, account and admin pages as HTML. Sign-in uses a 480 px column
and a full-width submit button. Account uses a 720 px column. Its picture picker uses
square thumbnails with 2 px gaps. Admin uses a 1080 px maximum width and 560 px forms. A detail page
links back to its parent above the heading. Users, Invites, Links, Access and Gallery stay
in a sticky sidebar on desktop and a fixed bottom bar on phone. Phone lists run to the edges
with two columns. Detail summaries also use two columns. Fields such as link addresses take
a full row. The server layouts use 20 px gutters and 48 px form controls. Below 380 px
the server footer uses three columns.

Below 768 px, the gallery uses a bottom bar for Home, Photos, Search and Settings.
The viewer, slideshow and selection use their own controls. Settings
and Actions open as sheets from the bottom edge. When a photo list scrolls or its slider has
keyboard focus, the slider appears at the right edge. Dated lists show the current month.

People shows face groups, named through `person/` tags, and Trips shows derived and supplied journey tags.
Missing groups stay absent. Each People year lane lists Photos with people first, then
the most important people: those much seen, with few others.
All queries, totals, covers and list titles remain server-owned and visibility-filtered.
A list's title in the bar and its filter chip is the search page's `title`, so a
reloaded or copied list reads the same as when it was reached from its card,
for example 2024 · Tag summer. A year, month, day or range of days reads as dates, such as 11 February 2024.
Paged groups remain complete beyond 1000. Group streams use `/photos?q=` for
all date scopes. Empty search submits to that All photos stream, not Home.
A copied group link retains its photo-list layout without an in-app marker.

Only Home and its search results have a search field. Home in the bar reaches category
choices and the year rows, and Home on Home adds no history entry. Browser Back restores
the prior view/query and photo/section/rail anchors, including numeric offsets
and pixel deltas. Native Back/Forward own history. Saved metadata never contains
full pages or images, and at most 32 positions stay in memory. Visible/focused row
geometry survives photo-page eviction. Closing a panel, scrolling and editing a draft add
no history entry. A reload keeps what the URL says, not positions or drafts. Back from a
directly opened viewer opens its photo list, and from a directly opened slideshow, Home.
A missing anchor falls back to the saved position. A row that fails offers Retry and
leaves the other rows usable.
Escape goes back from the slideshow, and from the viewer once it shows the whole photo.
`p` or the remote's play key starts the slideshow wherever the bar shows Play
slideshow. `?` opens Shortcuts, which lists the keys of the current screen.
`/` opens Search on Home. Escape closes a menu or a panel first, then ends the
selection, then scrolls the viewer back to the photo, then goes back. Keys do
nothing in text fields and on native video controls, ignore Alt and Meta, and
take Ctrl only with the arrow keys.
On every screen with lanes the first arrow key puts the focus on the first
picture in view. Left and Right move along the lane or the category strip, Up
and Down to the next lane, paging button or the strip, and Enter opens. Another
page of lanes starts at its first lane. Escape goes back from every screen but
Home. Tab follows the visual order, and focus returns to the tile it came from.

Native year/card snap uses mandatory alignment and normal stops. Flings may
pass intermediate cards before settling. Rail buttons move by a viewport and
settle at a reachable card boundary. Tall sections allow interior reading.
Photo/search grids remain unsnapped. Touch, wheel, Tab and ordinary buttons work.

Show annotations is under Settings then Debug. A fresh preference origin is off; legacy
annotation preferences do not opt in. Explicit off persists through the existing
preference module and clears overlays/raw rows immediately. Useful People names
remain normal tag labels. Recognised text is not a diagnostic: Details lists it
under Text in the photo when a photo has any.
Acceptance and browser/device
limits are listed in DESIGN.md.

The slideshow plays the list the bar belongs to. Each photo stays for the
search item's `play` seconds; a video shows its poster. The next page loads
when three photos remain, and the show starts over after the last photo. The
bar stays at the top for the whole show. Space or the remote's play key pauses or plays; on a
focused button or link, Space belongs to that control. The arrow keys show the
next or previous photo. Escape leaves the slideshow. Most changes of photo are a
quiet fade, and some are a wipe, zoom or other effect.

## Viewer

The toolbox holds Share, Details, Edit tags, Similar and Download for permitted
originals. An album-link visitor gets no Share. A photo with comments names the
Details tool with their count, such as 3 comments. Several originals open as a
list inside Download. The viewer bar has no Actions menu.

The bar names the date and the position in the query, "12 of 340". Hiding it
never moves the photo. An open panel keeps the photo between the bar and the
panel, and on a phone above the sheet. A swipe up scrolls to Details and the
wheel scrolls the viewer. A zoomed photo pans instead, and a video takes
sideways swipes only. Arrows and swipes keep working while Details shows or
Edit tags is open, and the editor follows the current photo. A single result
outside a story has no arrows.

With a fine pointer the controls fade after two idle seconds. An open panel or
menu and keyboard focus keep them visible, and a tap on the photo restores them.
Hidden controls leave the focus order. Video playback hides them and pause
restores them. Show in all photos appears in Details only for a query.

## Selection and tag editing

Select photos, a tile's check circle, Shift-click and a long press start a
selection. Shift-click selects a range. A change reaches only the selected
loaded photos. Opening the tag editor hides the selection bar. The editor shows
the count, up to eight thumbnails, the Add tag field, Current tags and Recent
tags, and no folder or tag browser. A tag that only some photos carry shows a
fraction. Add, Enter and a comma save at once, so Done saves nothing more.
Success names the tag and the number of photos. A change that is still sending or
has failed stays under Not saved yet, and Retry sends the same event to the same
photos. Home or browser Back clears the selection and keeps such changes, which
Edit tags or Tag changes shows again.
