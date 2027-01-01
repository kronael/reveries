# Reveries screens and states

Use this page to find a control or see what Back will do. For a task such
as sharing an album, see [User flows](FLOWS.md#user-flows).

## Screens

### Photos, Browse and categories

Opening the gallery (`/`) shows the photo list (`/photos`) containing the photos
you may see.

Browse (`/browse/years`) shows the categories you can open. On this day comes first on Years when
earlier years have photos from today's date, with one card per matching year.
Photos, years and their albums run newest first, a folder before the folders inside it. Without dated photos, Browse opens the first available category or says No photos yet.

Photos, Browse, Search and Settings sit in that order in the top bar on desktop
and at the bottom below 768 px. The viewer,
slideshow and selection have their own controls. Settings and Actions open
from the bottom as sheets on phones. Photos is current on all photos, Browse on
categories and photo groups, Search on search screens.

Each category (`/browse/:category`) has a strip above horizontal rows of
cards. Each card shows a cover, name and count. A year has its
count on the card All of that year. A failed row offers Retry
and leaves the others usable. Empty groups stay out of sight.

- Years, Albums, Trips and Places open [groups of photos](FLOWS.md#browse).
- People (`/browse/people`) is one grid of square faces over all years, three
  in a row on a phone. Each card shows the person's clearest face, its count
  and, when named, the name. Someone in fewer than three photos, or with
  no clear face in any of them, has no card unless you named them. A named person without a found
  face shows one of their photos, and a page without any card says what it
  takes to get one. People
  who appear often with few others come first. A Photos with people line sits
  on top. After a search, the grid holds the people it matches. Everyone is on
  one page, and the pictures load as you scroll to them. A `person/` tag names a group. Editors with
  permission can choose Merge people, pick two cards and tap Merge. The merged
  person's page has Undo merge in Actions.
- Users (`/browse/users`) shows each user's picture, name, count and tag
  cards. Other users have a Show tags checkbox. Admins get Manage users.
- Stories (`/browse/stories`) shows a title, count and sample photos in date
  order for each story, oldest first. Previous stories and Next stories
  page through 48 rows at a time. Open all shows the grid and its actions.

After a search, Stories shows the search notice and only matching photos
and stories. Press × beside the search to see all stories. In the viewer
that button replaces the date and keeps the photo in its full story.

Past the last photo, `/after?q=` offers related stories without the strip.
Each heading gives a reason, such as “Next · May 2025”. If nothing matches,
the page says so. Nothing opens until you choose.

Similar (`/similar/:id`) starts with the photo's album or day. Each row
below starts at a match and continues through that album or day, best
match first. Open all shows the group. Show as list shows all matches together.

### Search, lists and map

Search (`/search/` and `/search/:term`) has a search field. Focus it or open Search
for suggestions. Search and Clear search sit beside the field. Results
start in best match order. A notice explains when search cannot see what is in
the photos. No photos found offers Edit search.

Photos (`/photos?q=`) fills the width with a grid. Its bar shows the server's
title, such as “2024 · Tag summer” or “11 February 2024”, and the count. Sort by
is there except during selection and on album links. Pages below the top tabs
begin with Back; the viewer and slideshow also show Photos. A person's bar also has their clearest face in a circle. A person's title is a button: Name this person, or
their name. It asks for the name, filled with the one they have, and puts it on
all their photos. A name that somebody
has is asked about first, because one name is one card: from then on a new name
renames both. A failure says so under the bar.
A copied link keeps the grid and date range. Paging reaches beyond
1,000 photos.

Every photo list longer than the screen has one quick slider at its right edge. It appears while the
list moves, on pointer hover at the edge and on keyboard focus: a slim track
with the years where they fit, a round thumb and, beside it, the month and
year, or the position in a list of one month or without dates. Dragging the
thumb moves the list at once and shows empty tiles until photos from a distant
place arrive. A held thumb that does not move leaves the list still. On a touch
screen only the thumb takes the finger, so the slider never takes a tap meant
for a photo. With a mouse the slider has a gutter of its own in place of the
scrollbar: a quiet bar shows the position at rest, a click on the track goes
there and the wheel scrolls the list. Up and Down, Page Up and Down, Home and
End move it.

A numbered badge opens a burst of similar shots in place. A long name takes
two lines of a phone's bar at most. Depending on access, the bar offers Play
and Actions. Look there for Select photos, Invite people to these photos (for
admins on the list of a folder, tag, place, date or named person), Download as ZIP, Show on map and, on a
filtered list outside Trash, Show as stories. Map (`/map`) shows photo markers and a status message above
the attribution links. Actions offers Show photos.

### Settings and shortcuts

Settings offers Account, Users, Admin, Plugins (`/plugin-status`) and About
as available. Unsaved tags shows pending writes. Animations and Names under
buttons start on. Turn Names under buttons off for icons alone. The gallery remembers both.

Advanced starts collapsed. Show found faces and objects defaults off, even with an older
preference. Turning it off immediately hides boxes and raw model data and
saves that choice. Ordinary names, trip labels and Text in the photo stay
visible. See [visual design](DESIGN.md) for motion and device limits.

Press `?` for this screen's [shortcuts](packages/webapp/src/keys.ts). A fine pointer also gives you a
Shortcuts button. On top screens, `/` opens Search. The first arrow key focuses
the first visible picture. Left and Right move along a row or the strip.
Up and Down reach other rows, paging buttons and the strip, in a photo list
the rows of photos. Enter opens.
A new page starts at its first row. Tab follows the visual order.

Text fields and native video controls keep their own keys. Gallery shortcuts
ignore Alt and Meta. Only arrows take Ctrl. Escape closes a menu or panel,
then ends selection, returns to the whole photo and finally goes back.
Top screens have nowhere to go back to with Escape.

### Back and reload

The browser owns Back and Forward. Returning restores the query and focus
on the tile. The gallery remembers up to 32 positions in memory by photo,
section and row, with offsets and pixel distances. It keeps visible and
focused rows in place as pages leave memory. If the item disappears, the
saved position stands in. History holds no pages or images.

Scrolling, closing a panel, editing a draft and choosing the active top tab add
no history. Reload, and a phone that dropped the tab, keep the URL, the
positions and the draft of the tab. Back from
a direct viewer or slideshow link opens its list, from a slideshow of all
photos, Photos. Back from a directly opened group opens its category: People for
a person, Albums for a folder or tag, Trips, Places, Stories, Years for a date,
and Photos for Trash. A person link whose face is in another group now says so and
offers Back to People. The Back button and Escape do the same.

### Slideshow

`/play?q=` shows the largest preview against black, a large description
when available and one line for date, place and position. The bar stays
visible with Back, Photos, Previous, Pause or Play, Next, Open and Shortcuts on
non-touch screens. Most photos fade into the next. See [timing and playback](ARCHITECTURE.md#the-slideshow-plays-any-list-the-stream-can-show).

## Viewer

`/view/:id` fits the photo or native video to the screen. A missing or
inaccessible photo says Photo not found. The bar shows Back, Photos, the date
and a position such as “12 of 340”. Hiding it leaves the photo in place.

The toolbox sits at the bottom of the photo. It offers Share, Comment,
Edit tags, Similar and Download where allowed. Several originals open as
a list. Album visitors have no Share. There is no Actions menu. Panels
leave the photo visible beside them or above a phone sheet.

- Use the arrows or swipe sideways, even in Details or Edit tags. The
  editor follows the photo. One result outside a story has no arrows.
  Pan a zoomed photo. Video accepts sideways swipes only.
- Left, `j` and Backspace go back one photo. Right, `k` and Space advance.
  Ctrl with an arrow skips 10, Ctrl+Shift skips 100. Home and End go to
  the first and last photo.
- Press `i` for Details, `s` for Similar, `m` for the map, `c` for Show photos
  around this time or `t` to toggle controls where available.

With a fine pointer the controls fade after two idle seconds. An open panel,
menu or keyboard focus keeps them visible. Tap the photo to restore them.
Hidden controls leave the focus order. Video hides them until you pause.

### Share

Without a link the panel says that anyone with one can see the photo, and
offers Create link. One tap makes a link that works for ever.

With a link it shows the address whole. The last part is a field. A name typed
there changes the address when you leave the field or press Enter: letters are
added after the name, and the old address stops working. Below are Copy link,
Share with an app where the device has it, and the tiles For ever, 1 year,
30 days and 7 days. A tap on a tile sets the end of the link, counted from now,
and the line below says it. Then come WhatsApp, Facebook, X, Email and Stop
sharing, which asks first. An existing link has the shortest tile that reaches
its end.

A visitor without an account gets the gallery address of the photo to copy.

### Details and Trash

Scroll, swipe up or choose Comment to shrink the photo. The tool shows
the comment count when there are comments, and reads Details where nobody can
write one. Swipe down to close a panel,
return to the photo and then go back, one step at a time.

Description and comments come first. A description that a camera wrote, such as
OLYMPUS DIGITAL CAMERA, stays out of Details and the slideshow. Below them look for date, location,
video duration and tags. Date and tag links open matching photos. A photo with a
position offers Show on map. Show photos around this time appears for a query. Trip and person
names omit `journey/trip/` and `person/`. Personal tags read “name · user”.

Expand Technical details for dimensions, the position, known exposure values, files and
finally the ID and type. ISO, aperture and focal length must be positive.
Unknown shutter values stay hidden.

Admins with a writable source find Trash in Settings. It shows the retention
period, how to keep a photo (Put back or Move) and, without photos, Trash is empty. A trashed photo offers Details only, including
the deletion date and read-only comments. In selection mode, Put back comes first
and returns each selected photo to its original folder without asking; Move lets
you choose another folder. Edit tags, Download and another move to Trash are unavailable.

## Selection and tag editing

Select photos, a tile's check circle, Shift-click or a long press starts a
selection. Shift-click selects a range. Browsing alone selects nothing.
The bar shows the count, then Select all, or how many of a longer list are
loaded so far, then Clear selection once something is selected, and Done. After
them, on a phone in a second row, come Edit tags, Move or delete, Download and
Select event as permitted (in Trash, Put back comes first, followed by Move and
Select event).

Edit tags replaces the bar with a count, up to eight thumbnails, Add tag,
Current tags and Recent tags. Fractions show partial matches. Signed-in
users can choose Add to my tags. Add, Enter and comma save distinct names
immediately. Done exits. Success names the tag and number of photos.

Back and leaving the list clear selection. Not saved yet keeps pending and failed edits
in Edit tags or Unsaved tags until reload. Retry resends the same change to
the same photos. Move and Download each show the target count. Close Move
returns to the selection.

## Sign-in and administration

The server renders these [pages](go/internal/server/pages). See [account and sharing tasks](FLOWS.md#sign-in-and-account).

- A private gallery at `/` and `/auth/sign-in` offer a passkey on the public address
  and configured providers. Sign in with a password expands the form. It
  opens by default if it's the only choice and stays open after an error.
  Privacy (`/privacy`) and Terms (`/terms`) are public.
- `/join/:name` shows Join Reveries or, for a sign-in link, Welcome
  back without a name field. A signed-in member sees Add to your account with
  what the invite adds, and can choose I am somebody else. An unrecognised provider account gets the
  provider and account ID, advice to ask for an invite and Back to sign in.
- Account (`/auth/`) leads with Open the gallery. It shows the name and whether
  each way to sign in is on. The username stands in Set a password.
  Where passkeys are on, Add a passkey is there too.
  Users in the users file can edit their profile and password. Sessions
  offer Sign out. Admins get Admin.
- Users (`/admin/`) lists name, role, access and sign-in. A user page
  (`/admin/users/:name`) adds linked accounts, access and password forms,
  sign-in and album links and deletion.
- Invites (`/admin/invites`) lists name, status, uses, access and expiry.
  `/admin/invites/:name` shows the link and summary, and stops the link.
- Links (`/admin/links`) lists each photo by folder and file with the name of its
  link, status, creator and expiry.
  `/admin/links/:name` adds the address and Open the photo in the gallery.
- Access (`/admin/access`) compares visibility in Who sees what. Focus
  the labelled region to scroll sideways. Row names wrap and stay in view.

A public link (`/s/:name`) shows just the photo or playable video with its
date below. An expired or stopped link says sharing has ended.
