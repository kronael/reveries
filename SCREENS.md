# Reveries screens and states

The React app renders server search pages, a media viewer, and one shared panel
slot. [Visual design](DESIGN.md) defines its layout and tokens.
[Flows](FLOWS.md) describes user tasks. These references describe source
behavior, not a deployed gallery.

The [route parser](packages/webapp/src/routes.ts) and
[route table](packages/webapp/src/AppRoutes.tsx) define the screens.
[BrowserRouter](packages/webapp/src/Main.tsx) uses the document's base path.
Paths below omit the deployment prefix.

## Route inventory

| Route | Surface | Availability |
| --- | --- | --- |
| `/` | Whole-library stream | Always registered |
| `/search/:term` | Query results | Always registered |
| `/years` | Stream with Search open on year suggestions | Requires the `date` page feature |
| `/years/:year` | Year results with optional `?q=` | Requires the `date` page feature |
| `/tags` | Stream with Search open on tag suggestions | Requires the `tag` page feature |
| `/map` | Standalone map with optional `q`, `lat`, `lng`, and `zoom` | Requires the `map` page feature |
| `/view/:id` | Viewer in the query supplied by `?q=` | Always registered |
| `/share/:id` | Viewer scoped to one visible entry | Always registered |
| `/similar/:id` | Similar-image results with optional `?q=` | Always registered |
| `/faces/:id/:faceIndex` | Face results with optional `?q=` | Always registered |
| Unmatched or disabled route | Redirect to `/` | History replacement |

Videos is a `type:video` search. Search, Edit tags, and viewer-only Details are the
registered panels. Places, Journeys, and Play belong to draft specs 5 and have
no panel or tab. There is no collection, settings, upload, login, plugin-status,
named-person, MCP-control, or administration screen.

## Startup and navigation

HTML supplies browser configuration, `searchPage`, and `searchQuery`.
A matching query uses that page for the first render. Other queries request
`/api/search.json`. The browser does not load the full catalogue or replay the
event log. See [page loading](packages/webapp/src/api/usePage.ts).

The desktop bar contains the gallery title or viewer Back action, one search
field, and Menu. The phone stream places Search and Menu at the bottom.
The phone viewer places Back, Search, and Menu at the top. It has no bottom
bar or query strip. Feature flags hide related controls.

Menu contains contextual actions, not a second route catalogue:

| Surface | Actions in order |
| --- | --- |
| Stream | Select photos; Open map when enabled |
| Map | View photos, with the current query |
| Viewer | Edit tags; Show details; Find similar photos; Download original when available; Copy link |
| Selection | Count, Edit tags, Select all loaded, Clear selection, Done in the bar; no Menu |

Search suggestions use the shared panel slot. Desktop focus stays in the bar's
single input. Phone Search focuses the sheet's input. `/` opens Search unless
a form field has focus or a selection task is active.

A desktop panel occupies 400 px beside the media. A phone panel initially
occupies half the content height. Drag its handle up to expand or down to close.
The handle button expands or collapses it without dragging. Input focus expands the
sheet until collapse or exit to keep controls reachable. Close dismisses Search or Details;
Done closes Edit tags. At most one panel is open.

The stream's status strip names year, video, directory, similar-image, and face
contexts. Similar and face contexts include the seed thumbnail when available.
Desktop plain queries stay in the search field with a Clear search action;
phone queries appear in the strip. Clear search returns to the whole stream.
Selection replaces navigation with task controls. The stream bar hides while
Edit tags owns the count and exit. See [navigation](packages/webapp/src/navbar/NavBar.tsx),
[Menu](packages/webapp/src/navbar/Menu.tsx),
[status strip](packages/webapp/src/navbar/StatusStrip.tsx), and
[panel slot](packages/webapp/src/panels/PanelSlot.tsx).

## Media stream

[List](packages/webapp/src/list/List.tsx) arranges thin items in justified rows.
[VirtualScroll](packages/webapp/src/list/VirtualScroll.tsx) renders nearby rows.
Scrolling near a loaded edge requests the adjacent page. Returning from the
viewer restores the last viewed item's row when it remains loaded.

Tiles show the server's preview and optional placeholder color. Video badges
format the numeric `seconds` value. Clicking a tile opens its viewer with the
current query in the URL. Preview requests use `/files/<artifact>`.

The date pill appears while scrolling and hides after one idle second.
Opening its overview lists server month offsets for date-ordered results.
Other orders use a photo-position slider. A jump resets the loaded window.

Loading has a status message. Request failures show an alert and Retry search.
An empty query result offers Clear search; an empty library offers Refresh.
An image that cannot decode has no dedicated tile recovery action.

### Selection

Menu → Select photos starts a selection task without opening the editor.
A tile check circle, Shift-click, or touch long press also starts selection.
Tile clicks toggle targets only during this task. Browsing tags and folders
keeps tile clicks in viewing mode. Edit tags opens the editor for the selection.
Shift-click selects a range within the loaded window. Moving a touch cancels
its pending long press.

Select all loaded selects only the current window. Clear selection empties it.
Selection lives in memory. Done, a route change, or another panel clears it.
A completed page reset removes IDs absent from the new window. Selected tiles
have a teal outline. The count and editor thumbnails identify the targets.
See [tile interaction](packages/webapp/src/list/FluentList.tsx) and
[selection state](packages/webapp/src/AppContext.tsx).

## Search and suggestions

Enter or Search submits the one search field. Search from the stream, viewer,
year, similar, face, or map surface opens a new result list. It uses the text
shown in the field, with no hidden route filter. Suggestions use an empty `q`
for gallery-wide discovery within the server's user filter. Chips submit the
server's exact query string. The browser does not quote names or parse queries.

Search offers tags, folders, years, places, and videos. Tag and folder chips
show covers and counts. Folder labels show the final segment and a folder glyph;
the accessible name is the full path. A folder opens an exact `path:` query.
The `tag`, `date`, `map`, and `video` flags govern these choices. Menu → Open map
keeps the current query. Menu → View photos returns from the map to that query.

Bare text uses semantic search on `/api/search.json` and `/api/suggest.json`.
Structured terms such as `tag:holiday`, `year:2024`, and `type:video` filter
metadata. All these lists default to descending date order. An explicit order
can select semantic or similar scores. `/api/database.json` keeps bare text
as metadata search. See [QUERIES.md](QUERIES.md).

Go prepares semantic, similar-image, and face queries. Similar images require
compatible embeddings or paired legacy hashes. Face search compares matching
descriptor models with the model's distance threshold. Hidden or missing seeds
yield no matches. An unsupported face seed model produces an error.
These are resemblance queries, not named-person records.

Syntax, unknown comparison, inference, and suggestion failures appear as
alerts. Some stored names cannot be represented by the query grammar; their
suggestion request fails visibly. Entry tag links report those errors per tag.
See [search panel](packages/webapp/src/panels/SearchPanel.tsx) and
[media queries](go/internal/server/media_query.go).

## Edit tags panel

Tag edits target selected loaded items or the open viewer entry. The panel
shows target thumbnails and a count. Add, Enter, or comma commits each trimmed,
distinct name as its own event. Recent chips also
add a tag. Removing a displayed tag targets only selected entries that have
that exact spelling. A partial tag shows its count among the selected items.

Each request has a UUID and fixed target IDs. Sending chips show pending
requests. A failed chip shows Retry and an alert. Retrying sends the same event,
including its ID and targets. Pending and failed requests survive panel changes
in application memory; reloading the page discards them. Successful responses
clear the request chip and show the action and target count for the current
targets. SSE refreshes the projected page and viewer entry.
Done exits the task; writes do not wait for Done.
Menu → Tag changes reopens pending or failed writes after leaving the task.

Tag and folder discovery lives in Search. Directory groups are not stored tags
and have no removal action. The editor contains only tag changes.

Editing flags suppress mutation controls while permitted tag browsing remains
available. See [TagPanel](packages/webapp/src/panels/TagPanel.tsx) and
[request state](packages/webapp/src/panels/useTagWrites.ts).

## Map and popups

Menu → Open map and Details → Show on map reach the standalone
[map](packages/webapp/src/map/Map.tsx). `lat`, `lng`, and `zoom` keep its view in
the URL. Each move requests the current bounds and query from search, with a
maximum of 1,000 items. A subset notice asks the user to zoom in when more
results exist. Empty bounds show a no-location message; request errors show
an alert. Thin items omit zero coordinates, so those entries have no marker.

Leaflet uses OpenStreetMap raster tiles. Tile requests leave the gallery
origin. There is no offline tile download or dedicated tile-failure screen.
Individual markers show previews. Cluster popups show thumbnails and links to
coordinate or date ranges. Those ranges can include entries beyond the exact
cluster membership. See [markers](packages/webapp/src/map/EntryMarker.tsx) and
[clusters](packages/webapp/src/map/ClusterMarker.tsx).

## Image and video viewer

[MediaView](packages/webapp/src/single/MediaView.tsx) uses `around` to load the
page containing a linked ID. It separately fetches `/api/entry/{id}` for Details,
files, tags, and annotations. The entry route omits vector payloads.
Shared links show Single photo and constrain the page to one visible entry.
They expose no global search, Back, adjacent navigation, or query-expanding
links and shortcuts. Details, tags, permitted originals, and Copy link remain.
Tag suggestions use `q=id:<entry>`. Missing entries and request failures have
visible messages.

Desktop arrows and keyboard movement navigate the query, fetching adjacent
pages as needed. Phone arrows provide tap navigation; swipes are shortcuts.
A one-result viewer has no navigation arrows.
Back returns to the originating list or query URL. Search from a viewer opens
results; a photo opened there returns to those results. Browser Back from the
new results returns to the starting viewer. SSE refreshes around the current ID.

Menu owns Edit tags, Show details, Find similar photos, allowed original
downloads, and Copy link. Multiple originals expand within the same menu.
Details owns Faces and objects, Show in all photos for filtered viewers,
and Show on map.
Feature flags govern related actions. Copy link uses `/share/:id`, preserves
the deployment base, and reports success or clipboard errors. It creates no
token or permission grant.

On a fine pointer, chrome hides after two idle seconds. Mouse movement restores
it. A media tap toggles chrome. Open panels, the menu, and keyboard focus keep
controls visible. Hidden controls leave the focus order. Video playback hides
chrome; pause restores it.

### Image gestures

[Image rendering](packages/webapp/src/single/MediaViewImage.tsx) starts with a
small preview and requests a suitable larger image for the viewport and zoom.
A permitted downloadable original can join the candidates. A failed larger
request retains the current image. Adjacent previews are prefetched.

| Gesture | Result |
| --- | --- |
| Swipe left/right at scale 1 | Next/previous entry |
| Pinch | Zoom between 1 and 10 |
| Drag while enlarged | Pan within image bounds |
| Double tap/click | Zoom to 4, or reset above 1.5 |
| Shift plus mouse wheel at scale 1 | Start wheel zoom |
| Mouse wheel while enlarged | Adjust zoom between 1 and 5 |

Swipes do not navigate while enlarged. Opening another entry resets zoom.
[Zoomable](packages/webapp/src/single/Zoomable.tsx) changes only the display.

### Video

[Video rendering](packages/webapp/src/single/MediaViewVideo.tsx) selects a video
preview and poster. Native controls provide playback, seeking, volume, and
browser-dependent fullscreen. The paused overlay supports play and swipe.
Native video interaction takes over during playback. Missing previews or
unsupported codecs follow native media failure behavior.

### Details and annotations

[Details](packages/webapp/src/single/Details.tsx) leads with date, location,
files, dimensions, video duration, tags, and available camera values. Empty
location and camera sections and unknown or negative camera values stay hidden.
Technical details holds identity and type at the end. Date and server-provided
tag queries open searches in ordinary viewers. Download choices live in Menu.

[Annotations](packages/webapp/src/single/MediaAnnotations.tsx) draw normalized
face and object rectangles. Face actions open the matching face query.
The Python SFace adapter omits age and gender because it does not measure them.
Legacy face records can contain those fields.

## Keyboard reference

Viewer shortcuts are inactive while a panel is open or an interactive element
has focus. Feature flags suppress their named actions.

| Key | Action |
| --- | --- |
| Home / End | First / last query result |
| Left, `j`, Backspace | Previous entry |
| Right, `k`, Space | Next entry |
| Ctrl with a movement key | Move by ten entries |
| Ctrl+Shift with a movement key | Move by one hundred entries |
| Escape | Back to the list |
| `i` | Open Details |
| `a` | Toggle annotations |
| `s` | Similar photos |
| `c` | Show current entry in all photos |
| `t` | Toggle chrome |
| `m` | Show on map |

Movement clamps to query bounds. The `nav` flag disables movement, Back, and
chronology actions. Flags control the UI; they do not authorize server access.

## Persistence and recovery

| State | Owner | Lifetime |
| --- | --- | --- |
| Query and viewer ID | URL | Copied links and reloads |
| Loaded pages, selection, last viewed item | Application memory | Current page session |
| Open panel and search input | Application memory | Current page session |
| Pending or failed tag event | Application memory | Retained across panel changes |
| Annotation preference | `gallery-single-view` local storage | Browser origin until cleared |
| Accepted tags | Server event file | Replayed after reload and restart |

There is no browser catalogue cache, service worker, or offline write queue.
Local preferences are not scoped to an authenticated user on a shared origin.
See [application context](packages/webapp/src/AppContext.tsx) and
[viewer preference](packages/webapp/src/store/single-view-store.ts).

## Reference screen captures

The captures under [docs/images](docs/images) are visual reference material.
They are not proof of the current layout, deployment, or release acceptance.

| Capture | Viewport |
| --- | --- |
| [Desktop stream](docs/images/gallery-desktop.png) | 1440 × 900 |
| [Viewer and details](docs/images/gallery-viewer.png) | 1440 × 900 |
| [Mobile stream](docs/images/gallery-mobile.png) | 390 × 844 |
| [Semantic search error](docs/images/gallery-search.png) | Desktop |

Photos retain their individual credits and licenses in
[credits.json](docs/images/credits.json).
