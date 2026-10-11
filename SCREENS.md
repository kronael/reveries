# Reveries screens and states

The React app is a media browser with route-based lists and a full-screen viewer.
This reference describes the main checkout at `3f964db2cbc353d2b92387340afb271804cbcad1`, reviewed on 2026-10-11.
It describes source behavior, not a particular deployed gallery or a screenshot acceptance test.

The [route table](packages/webapp/src/AppRoutes.tsx) is the screen inventory.
The app uses a [BrowserRouter](packages/webapp/src/Main.tsx) beneath the document's `<base>` path.
Paths below omit any deployment prefix. Data and settings supplied by the selected server affect what appears.
The [Node/Go comparison](ARCHITECTURE.md#http-boundaries) is part of each screen's operating context.

## Route inventory

| Route | User story | Main surface | Availability |
| --- | --- | --- | --- |
| `/` | Browse the whole loaded library | Media stream | Always registered |
| `/search/:term` | Find media using a query | Filtered media stream and search input | Always registered |
| `/years` | Choose a year or media type within a year | Year counts and links | Omitted when `pages.disabled` contains `date` |
| `/years/:year` | Browse one year | Media stream, optional `?q=` filter | Same date flag |
| `/tags` | Find media by an existing tag | Tag names and counts | Omitted when `pages.disabled` contains `tag` |
| `/map` | Browse loaded media by location | Map, markers, and popups | Omitted when `pages.disabled` contains `map` |
| `/view/:id` | Inspect one media entry | Image or video viewer | Always registered |
| `/share/:id` | Open a copied link to an entry | Same viewer component | Always registered |
| `/similar/:id` | Find images resembling an entry | Ranked media stream, optional `?q=` | Always registered |
| `/faces/:id/:faceIndex` | Find media containing a similar face | Ranked media stream, optional `?q=` | Always registered |
| Any unmatched path | Recover from an unknown URL | Redirect to `/` with history replacement | Includes optional routes disabled by config |

Videos is a navigation shortcut to `/search/type:video`. It is not a separate route.
Edit mode, search expansion, details, annotations, tag dialogs, and map popups are states or overlays.
There is no React settings, upload, login, plugin-status, named-person, collection, or administration route.
Collections and MCP controls belong to [proposed work](ARCHITECTURE.md#proposed-work).

## Startup and shared navigation

[AppContext](packages/webapp/src/AppContext.tsx) loads browser query plugins before showing routes.
During that work, [AppLoading](packages/webapp/src/init/AppLoading.tsx) shows animated dots and the upstream "Home Gallery" loader label.
The installation examples set `webapp.title: Reveries` for the browser tab. The loader label is hardcoded separately.
A rejected plugin-load promise shows "The app could not be loaded". There is no retry button in that component.
Reloading the page starts initialization again.

After initialization, routes can render injected entries before the full catalogue arrives.
[Database loading](packages/webapp/src/init/useLoadDatabase.ts) tries IndexedDB tree sync, then falls back to paged JSON.
[Event loading](packages/webapp/src/init/useLoadEvents.ts) runs separately.
A missing initial event log is logged to the console. Paged database failure is also logged without a blocking error screen.
An empty stream can therefore mean no entries, no matches, no selection, or incomplete loading.

The shared [navigation bar](packages/webapp/src/navbar/ViewNavBar.tsx) offers:

| Control | Result | Conditions |
| --- | --- | --- |
| Show All | Navigate to `/` and clear the active query | Always present in view mode |
| Years | Open `/years` | Hidden by the `date` page flag |
| Videos | Open `/search/type:video` | Hidden by the `video` page flag |
| Edit | Toggle selection mode | Hidden by edit flags. Disabled on years, tags, and map overview pages |
| Tags | Open `/tags` | Hidden by the `tag` page flag |
| Map | Open `/map` with the current list location in router state | Hidden by the `map` page flag |
| Search | Submit the input with the search button or Enter | Error text can appear below the input |

The [device helper](packages/webapp/src/utils/useDeviceType.ts) selects the mobile navigation layout below 1280 CSS pixels.
That differs from Tailwind's `md` breakpoint used to hide many button labels.
At narrow widths, the search button replaces the input. Tapping it expands a focused input and a back control.
The back control collapses search without submitting. Desktop navigation keeps the input visible.
See [NavBar](packages/webapp/src/navbar/NavBar.tsx) and [NavItem](packages/webapp/src/navbar/NavItem.tsx).

## Media stream

The [shared List](packages/webapp/src/list/List.tsx) backs the all, search, year, similar, and face routes.
Rows use varying image widths and bounded heights. The mobile layout uses smaller rows.
[VirtualScroll](packages/webapp/src/list/VirtualScroll.tsx) renders rows around the viewport.
The [date scrollbar](packages/webapp/src/list/scrollbar/index.tsx) provides a draggable position control and a date overview.
Video tiles show a play icon and duration. Preview requests use `/files/<artifact>`.

In view mode, tap or click a tile to open `/view/<shortId>`.
The router records the current list and item index. Returning from the viewer tries to scroll to the last viewed entry.
[FluentList](packages/webapp/src/list/FluentList.tsx) uses the first 12 characters of entry IDs through browser mapping.
A missing preview leaves an image that cannot decode. The tile component has no explanatory replacement or retry action.

### Selection mode

Edit mode replaces the navigation actions with [selection controls](packages/webapp/src/navbar/EditNavBar.tsx):

| Control | Behavior |
| --- | --- |
| Back | Return to view mode. Does not reset selected IDs or View selected |
| Reset all | Clear selection, last selection anchor, and View selected |
| All | Select every entry in the current filtered result set |
| invert | Toggle selection for current result entries. Other selected IDs remain |
| View selected | Show only selected entries within the current results |
| Edit N media | Open the bulk tag dialog for all selected IDs |

Click or tap a tile to toggle selection. Selected tiles receive an outline and color changes.
Shift-click selects a range from the last anchor. A long press uses the same range action on touch devices.
The range adopts the anchor's selected or unselected state.
The handler ignores taps after more than ten pixels of vertical scrolling.

Selection persists in local storage. A new search does not automatically clear it.
The bulk dialog's count can include IDs outside the visible results.
There is no dedicated zero-selection guard in the Edit N action.
Use Reset all when starting a new selection task.
Sources: [selection store](packages/webapp/src/store/edit-mode-store.ts), [tile gestures](packages/webapp/src/list/FluentList.tsx).

## Search and ranked lists

The [search input](packages/webapp/src/navbar/SearchInput.tsx) submits on Enter or search-button click.
An empty input navigates to `/`.
On a year, similar, or face route, nonempty input becomes `?q=` and retains that route's context.
On ordinary browsing, it becomes `/search/:term`.
There is no separate search mode selector or visible result-progress indicator.

| Example | Browser meaning | Dependencies |
| --- | --- | --- |
| `tag:holiday` | Filter loaded tags | Catalogue and replayed events |
| `type:video` | Filter loaded media types | Catalogue |
| `year:2024` | Filter dates | Catalogue |
| `sunset at beach` | Semantic text-to-image query | Compatible vectors and working gallery `/text-embed` |
| `semantic:"sunset at beach"` | Explicit semantic query | Same vector and endpoint requirements |

Free text is semantic in the browser. Bare text in the Node database API is a metadata search.
The Go executable lacks the text-embedding proxy and ignores API `q=`.
Do not use successful browser metadata filtering to infer server query support.
Use the [query language reference](QUERIES.md) for fields, operators, quoting, functions, ordering, and error behavior.
See [query paths](ARCHITECTURE.md#query-paths) for runtime boundaries.

[useSearchFilter](packages/webapp/src/init/useSearchFilter.ts) replaces results only for the active query operation.
A rejected operation empties results and puts an error beside the search field with `role="alert"`.
The message follows the deepest error cause. A successful zero-match query shows a blank list without a dedicated empty-state message.
Valid but unsupported expressions become match-all clauses and are logged as skipped.
A parser or semantic-preparation failure produces the visible error state. Check that results satisfy the intended filter.

### Similar images

`/similar/:id` selects a seed from loaded entries by ID prefix.
The [similarity plugin](packages/webapp/src/plugin/similarQueryPlugin.ts) first compares compatible semantic vectors.
If that is unavailable for a pair, it can compare legacy `similarityHash` values.
It keeps scores of at least `0.5` and defaults to descending similarity.
The seed is not explicitly excluded. Additional `?q=` terms narrow the result set.
No usable seed representation means no matches. The page provides no special "missing embedding" explanation.

### Similar faces

`/faces/:id/:faceIndex` identifies an entry and its zero-based face index.
The [face plugin](packages/webapp/src/plugin/faceQueryPlugin.ts) compares descriptors from the same `descriptorModel`.
Missing model names mean `face-api`. It orders accepted matches by ascending distance below `0.55`.
This is resemblance search, not a named-person identity record.
A missing seed face or missing descriptors yields no matches without a special message.

## Years and tags

The [Years screen](packages/webapp/src/year/Years.tsx) groups all loaded entries by the date's first four characters.
It lists years newest first, with total, image, and video counts.
Image counts include `image` and `rawImage`. Separate image/video links add `?q=type:image` or `?q=type:video`.
The year detail route combines that filter with the year and defaults to ascending date order.
An empty year index has its heading and navigation but no rows.

The [Tags screen](packages/webapp/src/tags/Tags.tsx) counts tags across all loaded entries.
Case variants share a count and one displayed spelling. Tags sort by their lowercase names.
A tag opens a `tag:` search. Values containing spaces or plus signs receive query quotes.
The screen offers navigation and search, but no tag rename, global delete, or tag-management dialog.
An untagged library leaves the list empty.

## Map and popups

The [map](packages/webapp/src/map/Map.tsx) uses the current filtered entries, not necessarily the whole catalogue.
Its location filter requires truthy latitude and longitude. Entries on a zero coordinate are omitted by this implementation.
The map uses Leaflet navigation and OpenStreetMap raster tiles. Tile requests leave the gallery origin.
There is no offline tile download flow.

`?lat=<latitude>&lng=<longitude>&zoom=<level>` sets the initial view.
Without those parameters, [FitBounds](packages/webapp/src/map/FitBounds.ts) fits the media bounds.
Panning or zooming replaces the URL parameters while retaining the list location.
There is no dedicated no-location state. Empty bounds can leave an unusable map rather than an explanation.

[Individual markers](packages/webapp/src/map/EntryMarker.tsx) use thumbnail icons.
Opening a marker shows a larger preview, source filename, and date.
Click the popup image to enter the viewer. Popups do not add their own close button.

[Clusters](packages/webapp/src/map/ClusterMarker.tsx) group nearby entries based on viewport scale.
Groups smaller than five remain individual markers. A cluster popup shows up to 16 thumbnails.
"and view N more..." opens a latitude/longitude range query when there are more entries.
The date link opens a date-range query for the cluster's earliest and latest dates.
These links search coordinate or date bounds, so their results can include entries beyond the popup's exact membership.

Edit is disabled in the map navbar. Shared search still navigates according to the current search context.
A failed tile request has no gallery-specific error banner or retry button.

## Image and video viewer

[MediaView](packages/webapp/src/single/MediaView.tsx) resolves `:id` by prefix in the current result list.
It does not fetch an individual entry from the server.
An entry outside that list is not guaranteed to open on a copied URL while a saved search remains active.

The viewer supports `image`, `rawImage`, and `video`.
An unknown type or unresolved entry uses the [unsupported-media component](packages/webapp/src/single/MediaViewUnknownType.tsx).
If a current entry disappears and a last index exists, navigation selects the nearest remaining index.
If the list becomes empty after viewing, navigation returns to the list.

[Viewer controls](packages/webapp/src/single/MediaNav.tsx) overlay the media:

| Control | Action and visibility |
| --- | --- |
| X and grid | Return to the stored list location. Hidden by the `nav` flag |
| Left and right arrows | Move within current results. The corresponding arrow is absent at each end |
| Map | Open a centered map at zoom 14. Requires nonzero coordinates and enabled map control |
| Similar images | Open the similar route. Requires `semanticEmbedding` or `similarityHash` |
| Chronology | Clear the query and open `/`. Appears for an active query when date navigation is enabled |
| Annotations | Toggle detected objects/faces. Appears when either collection is nonempty |
| Details | Toggle metadata panel |

Desktop controls become more opaque on hover. Mobile controls stay visible when navigation is enabled.
`t` toggles the navigation overlay. Video playback temporarily hides it.
Viewer preferences persist, so hidden navigation can remain hidden on a later visit.
The `t` shortcut restores it.

### Image gestures and loading

[Image rendering](packages/webapp/src/single/MediaViewImage.tsx) starts with a small preview and requests a larger image for the viewport and zoom.
A permitted downloadable original can join the preview candidates for ordinary images.
Failed larger-image loads retain the current image. There is no dedicated error message for that request.
Adjacent previews are prefetched.

[Zoomable](packages/webapp/src/single/Zoomable.tsx) implements the following gestures:

| Gesture | Result |
| --- | --- |
| Swipe left/right at scale 1 | Next/previous media |
| Pinch | Zoom between 1 and 10 |
| Drag while enlarged | Pan within clamped image bounds |
| Double tap/click | Zoom to 4, or reset if already above 1.5 |
| Shift plus mouse wheel at scale 1 | Start wheel zoom |
| Mouse wheel while enlarged | Adjust zoom, clamped between 1 and 5 for wheel input |

Swipes do not change media while enlarged. A different media entry resets its zoom component.
There is no persistent image transform or original-file edit.

### Video behavior

[Video rendering](packages/webapp/src/single/MediaViewVideo.tsx) selects a `video-preview` artifact and a preview poster.
The native video element provides play/pause, seeking, volume, and browser-dependent fullscreen controls.
A tap on the paused overlay starts playback. A swipe on that overlay moves to adjacent media.
While playing, the overlay hides and native video interaction takes over.
Pausing restores the overlay and gallery navigation.
A missing preview or unsupported codec follows native media failure behavior. The gallery has no separate transcoding-status screen.

### Details panel

[Details](packages/webapp/src/single/Details.tsx) shows the main filename, type, short identity, dimensions, duration, date, and source files.
Available metadata adds address, coordinates, description, tags, camera make/model, exposure values, detected objects, and face attributes.
Missing metadata can leave individual labels or values sparse.

Date parts link to year/month/day queries. Source folders and names link to path or filename queries.
Type, tags, camera fields, and address fields also create searches.
Object class links submit bare text, so they take the browser semantic path.
A location link opens the map. Edit tags opens the single-entry tag dialog.
An original download link appears only for a source marked downloadable by injected app config.
The Go executable injects an empty source list, so it does not expose that control.

On wider layouts, the panel sits beside the media. On narrower layouts, it sits below a media area reduced to half height.
The close control or `i` hides it. The chosen details state persists.

"Share media" copies a `/share/<shortId>` URL through the Clipboard API.
It does not create an access token, public permission, snapshot, or collection.
The link still depends on server access and browser entry state.
There is no copy-success message or clipboard-failure handler in the component.

### Annotations overlay

[MediaAnnotations](packages/webapp/src/single/MediaAnnotations.tsx) draws normalized face and object rectangles over the image.
Objects show class labels. Faces show gender and approximate age fields.
Clicking a face opens the similar-face route. Object boxes do not provide a separate editor.
The current Python face adapter supplies compatibility values `unknown` and age zero.
Those labels do not establish age or gender inference. See [face adapter](inference-api/faces.py) and RV33 in [BUGS.md](BUGS.md).

## Tag dialogs

Both dialogs are fixed overlays with a dimmed backdrop, title, collapse control, close control, input, help, and submit/cancel actions.
The input receives focus. The backdrop itself has no close handler.
Collapsing hides the body and footer without discarding the draft.
The source does not implement an explicit dialog focus trap or `aria-modal` contract.
See [dialogs](packages/webapp/src/dialog/tag-dialog.tsx) and [providers](packages/webapp/src/dialog/tag-dialog-provider.tsx).

| Dialog | Entry point | Draft and submit behavior |
| --- | --- | --- |
| Edit media tags | Viewer details, Edit tags | Starts with current tags. Save Tags computes additions and removals against that entry |
| Edit tags of N selected media | Selection navbar, Edit N media | Applies each add/remove operation to all selected IDs. Add Tags is the submit label |

[Tag input](packages/webapp/src/dialog/tag-input.tsx) offers suggestions from known tags.
Click a suggestion, a recent tag, or a used tag to add a chip.
The bulk dialog also shows tags of selected media. "show more..." doubles the visible count in each suggestion group.
Recent tags come from added-tag events, not a separate named collection.

| Input action | Result |
| --- | --- |
| Enter with text | Add the trimmed text or active suggestion as a chip |
| Comma after a name | Add the preceding text as a chip and retain the following text |
| Enter with empty input | Submit the dialog |
| Up/down arrows | Move the active suggestion |
| Backspace with empty input | Remove the last chip |
| Escape with text | Hide suggestions and clear the active suggestion. Input text remains |
| Escape with empty input | Cancel the dialog |
| Chip X | Remove that chip from the draft |
| Bulk chip name | Toggle the operation between add and remove |
| Bulk `-tag` prefix | Create a removal operation when added through input |

The help control expands inline instructions for either single or bulk editing.
The single dialog edits the final set. It does not display the bulk add/remove toggle.
On submit, leftover input is appended as an add operation. Finish a bulk `-tag` with Enter or comma before submitting.
Sources: [input](packages/webapp/src/dialog/tag-input.tsx), [draft reducer](packages/webapp/src/dialog/tag-dialog-store.ts), [help](packages/webapp/src/dialog/tag-dialog-help.tsx).

### Save and failure states

The [tag service](packages/webapp/src/api/ApiService.ts) creates a `userAction` event with a UUID, target IDs, and tag actions.
It applies the event locally before the request finishes. The dialog closes when the POST promise resolves.
A single-entry edit with no changes closes without sending an event.

The [POST client](packages/webapp/src/api/api.ts) does not reject HTTP 4xx/5xx responses.
A server rejection can therefore appear saved and close the dialog. A network rejection leaves the dialog open and logs a failure.
Neither path supplies a dedicated save-error banner or rolls back the optimistic tags.
Unsaved events live only in memory and can be lost on reload. There is no durable offline write queue.
Verify important edits by reloading and reading the event log or another client.

## Keyboard reference

These [viewer shortcuts](packages/webapp/src/single/useMediaViewHotkeys.ts) act on the current result list.
Form focus and browser key handling can affect delivery.

| Key | Action |
| --- | --- |
| Home / End | First / last entry |
| Left, `j`, Backspace | Previous entry |
| Right, `k`, Space | Next entry |
| Ctrl+Left / Ctrl+Right | Move by ten entries |
| Ctrl+Shift+Left / Ctrl+Shift+Right | Move by one hundred entries |
| Escape | Return to list |
| `i` | Toggle details |
| `a` | Toggle annotations |
| `s` | Similar images |
| `c` | Clear search and return to chronology |
| `t` | Toggle navigation controls |
| `m` | Map at the entry location |

Movement clamps to the first or last entry. The `nav` flag disables Escape and chronology shortcuts, but does not remove every movement shortcut.
Other viewer flags disable their named shortcut. Flags hide or suppress UI behavior. They are not server authorization rules.

The app does not provide complete keyboard equivalents for all pointer controls.
Many navbar and viewer actions are `<a>` elements without `href`; media tiles use gesture-bound `<div>` elements.
Do not describe this source as fully keyboard-accessible. The table documents implemented shortcuts, not a full accessibility certification.

## Persistence and recovery

| State | Storage | Reload behavior |
| --- | --- | --- |
| Search context | `gallery-search` local storage | Restored, then list routes can replace it from their URL |
| Edit mode and selected IDs | `gallery-edit-mode` local storage | Restored, including View selected |
| Details, annotations, navigation | `gallery-single-view` local storage | Restored |
| Last viewer ID/index | In-memory viewer store | Excluded from persisted state |
| Catalogue trees | IndexedDB database `gallery`, store `trees` | Used during sync, then reconciled with the server |
| Loaded entries and event projection | In-memory Zustand stores | Rebuilt from injection, server/cache data, and events |
| Tag dialog draft and map popup | Component state | Not a durable draft |
| Accepted tag edits | Server event file | Replayed on later loads |
| Unsent tag edits | In-memory unsaved-event list | Lost when that session ends |

Sources: [stores](packages/webapp/src/store), [offline database](packages/webapp/src/offline/index.ts),
[unsaved-event handler](packages/webapp/src/api/UnsavedEventHandler.ts).
Local storage and IndexedDB belong to the browser origin. These names do not include a per-user or gallery namespace.
Use separate origins or clear site data deliberately when switching identities or galleries on a shared origin.
Clearing site data also removes local preferences and cached entries.

The production [PWA setup](packages/webapp/vite/pwa-conditional-plugin.ts) registers a service worker when supported, except on localhost or when disabled.
Node disables PWA in injected state for requests carrying a username.
The [Vite cache configuration](packages/webapp/vite.config.ts) does not define an offline download of all media or map tiles.
Cached catalogue metadata and app assets do not guarantee offline photos, videos, search inference, or saved edits.

## Live screen captures

These captures show the development gallery at `https://krons.cx/reveries/` on 2026-10-11.
The deployed image was not compared with the source baseline. The captures document observed presentation only.
The walkthrough used read-only actions. It opened the tag dialog without submitting an edit.

| Capture | Viewport | Observation |
| --- | --- | --- |
| [Desktop stream](docs/images/gallery-desktop.png) | 1440 × 900 | Navigation, search input, media rows, and date scrollbar |
| [Viewer and details](docs/images/gallery-viewer.png) | 1440 × 900 | Selected image, navigation controls, metadata, and tag action |
| [Mobile stream](docs/images/gallery-mobile.png) | 390 × 844 | Compact navigation and media rows |
| [Semantic search error](docs/images/gallery-search.png) | Desktop | The UI reports an invalid inference response |

![Desktop gallery stream with navigation and media previews](docs/images/gallery-desktop.png)

The live `/text-embed` POST returned `200 text/html`. The browser reported "Semantic search failed: invalid ML API response".
That observation does not prove which source revision the deployment uses.
Photos in these captures retain their individual credits and licenses in [credits.json](docs/images/credits.json).
