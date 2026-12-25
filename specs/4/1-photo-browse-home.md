---
status: partial
---

# Photo browse home

## Problem

People browse the library through year rows, albums, categories and search. Home shows years with horizontal album rows. A group opens its scoped photo stream. A photo opens the viewer.

This contract adds mosaics and photo transitions to those surfaces. It also adds server-chosen effects to the existing slideshow. Navigation, image loading and controls work without graphics.

The advanced target sections in SCREENS.md, FLOWS.md and DESIGN.md describe this contract. The retained media, editing and access rules still apply. One key table serves the keyboard and TV remotes, and Shortcuts lists its keys.

## Design basis and scope

Home uses year rows with horizontal groups. Categories use the existing category strip. Ordinary group cards gain mosaics of up to four photos.

People uses automatic face groups and shared person names under [People](3-people.md). Personal tags and the Users category follow [User tags](4-user-tags.md). Trips uses `journey/<type>/<title>` tags, supplied or derived ([Journeys](../3/2-journeys.md)). This contract adds no trip inference.

The graphics work uses existing previews and server queries. It adds no dependency, browser catalogue, query cache, persisted collection or inference call.

The slideshow uses its existing ordered query and server-computed `play` durations. Go also computes each returned photo's transition before returning a slideshow page. The browser receives effect IDs, parameters and seeds.

## Hierarchy and group meaning

| Surface | Content | Selecting an item |
| --- | --- | --- |
| Home | Year rows with horizontal album groups and the category strip | Opens a group or category |
| Category | Year rows, or user rows in Users | Opens a scoped group |
| Photos | Justified photo stream | Opens the photo in the same ordered query |
| Viewer | Photo or video with the open toolbox | Uses the existing viewer actions |
| Slideshow | Photos from the ordered query | Uses Previous, Next, Pause and Open |

Home uses Recent photos when dated year rows are unavailable. All photos opens the unfiltered stream within the user's access scope.

| Category | Membership |
| --- | --- |
| Years | Dated photos, with an All of <year> card and its album groups |
| Albums | Exact folders and eligible tags |
| Places | Existing city metadata |
| People | Automatic face groups and shared person tags |
| Trips | Valid shared journey tags |
| Users | User rows and their personal tag groups |
| All photos | All visible media in the current scope |

Folder cards show their full paths. Exact folder queries exclude descendants. Tags and folders remain distinct groups even when their titles match.

Reserved shared person, journey and experience tags do not become ordinary album groups. Personal tags follow spec 4/4. An owned tag does not name a person or journey.

Counts measure distinct visible media entries. Overlapping groups do not inflate section or category counts. Videos count as media and use still previews in covers.

Undated entries remain reachable through All photos and the existing undated sections. Feature flags control presentation. Server visibility controls every count, cover and query.

## Exact screen compositions

### Home

Home keeps the current bar, category strip and year rows. It does not use mosaic category tiles.

Each year contains a horizontal row of album cards. Ordinary album covers contain one to four photos. Titles, full folder paths and counts remain below the cover.

Search uses the existing inline Home search surface. Search drafts and submitted queries remain separate. Home opens the year rows or Recent photos.

### Category

Categories retain their existing row layout, paging and native scrolling. Users uses user rows with pictures and follow controls. People uses one face cover per card.

Ordinary group covers retain their current footprint. Desktop cards are 260 CSS px wide. Phone cards occupy 82 percent of their rail. Ordinary covers use a 3:2 ratio. People covers remain square.

One photo fills the cover. Two photos use equal columns. Three use a left half and two right quarters. Four use equal quarters.

Cells retain their positions while images load. Missing images use neutral cells. The card remains one link with one accessible name.

Previous groups and Next groups move the rail. Touch and keyboard scrolling remain native. A rail never advances automatically.

### Photos and Home search results

Photo groups and search results retain the justified stream and exact server query. Graphics do not change selection, paging, search submission or result counts.

A mosaic opens the stream immediately. Only matching, visible destination photos can receive the unpack transition. A heading badge is not a destination.

Browser Back restores the prior surface and position. Returning from a viewer preserves the submitted search, draft and photo anchor.

### Viewer, editor and Settings

The viewer keeps Home and its open toolbox. Tool labels controls the toolbox labels. The bar has no Return button.

Browser Back goes back. Escape scrolls back to the photo, then goes back. Swipe up scrolls to Details and the wheel scrolls the viewer. Swipe down scrolls back to the photo, then goes back. Zoom and native video controls retain their behavior.

Selection and tag editing retain their current targets, pending events and retry behavior. Graphics never own editing state.

Animations defaults on. The saved preference can turn these effects off. Reduced motion overrides the preference and uses cuts.

Debug → Show annotations controls detection diagnostics. Graphics failures appear only in Debug and the console. They do not appear as photo-loading failures.

## Navigation and restoration

Routes retain the existing category, query, search and photo meanings. Group cards submit the complete server query unchanged.

Home opens the Home surface. Browser history owns Back and Forward. Escape retains the viewer and slideshow back behavior. A direct viewer or slideshow link uses the existing internal parent.

Graphics do not push history entries or keep a second navigation stack. The existing bounded position snapshots retain focus and scroll anchors. They do not retain images, entries, pages or graphics resources.

Photo restoration uses the existing `around` request. Rail restoration uses the stable group key. Missing anchors use the existing saved-offset fallback.

SSE refresh, authentication changes and shared-scope entry cancel graphics. Every refreshed response applies server visibility. Selection and pending writes retain their existing lifecycle.

Shared viewers keep their access restrictions. Graphics add no query-expanding destination.

## Server browse projection

`GET /api/suggest.json` retains its suggestion and opt-in browse modes.

Browse modes are `home`, `years`, `albums`, `places`, `people`, `trips` and `users`. Their existing visibility checks, feature flags, scopes, ordering and paging remain authoritative.

Home returns category controls. It supplies no category mosaic or provisional first-row seed.

Section pages describe years, undated sections or users. Group pages contain the existing keys, titles, kinds, counts and complete queries. Folder titles contain the full path. People retains its `face` crop. Users retains its section pictures and follow behavior.

Ordinary group `covers` contains up to four distinct visible members with valid still previews, chosen from its eight best eligible members: highest score, then newest, then full ID. The score is one linear layer on the stored SigLIP embedding; a photo without an embedding of the default model and revision scores 0. A card takes first the members no earlier card in the section shows, then members an earlier card shows but does not lead with, then the rest. Within each of these ranks the same score order holds. A member near-identical to one already chosen, by the same test search uses, comes after all other candidates.

People retains one cover and its face crop. Category controls and user pictures do not become mosaics.

A sample contains its full entry ID, media type, dimensions and sorted preview paths. Videos use existing still previews. Samples contain no vectors, descriptors or original-file paths.

Each response uses one database generation. Counts, covers and queries refer to that generation. The browser submits each returned query unchanged.

Existing limits remain: 48 rows per page, four concurrent browse requests, eight retained rails and 768 retained group rows. A group page has at most 192 cover samples. The photo window retains at most 600 items.

No result cache, provisional query result or additional endpoint is introduced.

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

Native year and rail snapping remain unchanged. Vertical wheel movement over a rail scrolls the page. Tall sections permit native interior rests. Photo streams and search results do not gain year snapping.

An ordinary group mosaic can unpack into matching photos in its stream. The transition uses up to four decoded source cells. Each cell keeps its full member ID and its actual source and destination crop.

The activation task commits the route, starts the query and exposes destination controls. One pending attempt can wait up to 120 ms for accepted destination data, layout and decoded images.

The attempt uses only the current route's accepted query response. Old results, guessed rectangles and offscreen destinations are ineligible.

Start as soon as any matching cells are ready. Ready cells do not wait for other cells. After 120 ms, reveal the destination DOM and discard the attempt. A later response does not replay it.

Unpack takes 200 ms. During the first 40 ms, separation is at most 8 CSS px and scale is at most 1.025. Cells then settle together into their measured destinations.

Viewer open takes 240 ms. Viewer close takes 180 ms. Both use the same renderer with one photo. The destination uses the painted image rectangle, including its contained aspect ratio.

Geometry uses `1 - (1 - t)^3` easing. There is no spring, stagger, gesture framework or virtual camera.

Reverse mosaic packing and adjacent-photo effects in the ordinary viewer remain deferred. Slideshow transitions follow the separate contract below.

One temporary overlay is pointer-transparent and hidden from accessibility APIs. Labels, controls and accessible images remain in the DOM.

The DOM remains visible until the first successful graphics frame. Only participating image pixels are hidden during the effect. Cleanup restores those pixels before removing the overlay.

A second navigation cancels the current attempt or effect. Scrolling, resize, orientation change, backgrounding, relevant panel changes and unmount also cancel it. Cancellation leaves the current DOM usable.

Reduced motion or disabled Animations uses a cut. Missing images, unavailable WebGL, shader failure and context loss use the DOM fallback. A restored context serves only later effects.

One warmed WebGL context and one linked shader program serve browsing and slideshow effects. The program contains one vertex shader and one fragment shader.

One RGBA atlas is at most 1024 by 1024 pixels. Browse effects use up to four regions. Slideshow effects use two. The atlas contains complete downscaled images so crop interpolation remains possible. Gutters and clamped coordinates prevent bleeding. There are no mipmaps or additional effect textures.

The staging canvas is also at most 1024 by 1024 pixels. Canvas pixel ratio is at most 1.5. The drawing buffer contains at most 2,000,000 pixels. Depth, stencil, antialiasing and preserved drawing buffers are disabled.

Accounted allocations remain below 24 MiB:

| Allocation | Maximum |
| --- | ---: |
| RGBA atlas | 4 MiB |
| RGBA staging canvas | 4 MiB |
| Two accounted RGBA drawing surfaces | 16,000,000 bytes |
| Geometry buffer | 1 KiB |
| Total | Less than 23.27 MiB |

This is an allocation budget, not a process-wide GPU-memory claim. Browser image decodes and driver allocations remain outside that accounting.

Warm the context after a visible image decodes and Animations is enabled. An activation never waits for compilation. Explicit resource deletion and bounded drawing buffers follow [WebGL best practices](https://developer.mozilla.org/en-US/docs/Web/API/WebGL_API/WebGL_best_practices).

Completion deletes the atlas and effect buffers, releases image references and reduces canvas dimensions to one pixel. The context and program may remain warm.

Idle graphics code has no RAF, timer, texture upload or visible overlay. The slideshow retains its single dwell timer. Production code performs no per-frame GPU readback or status query.

## Empty, failure, privacy and input states

Empty libraries, empty groups, missing photos and request failures retain their existing messages and actions. Graphics do not delay errors or retries.

Missing previews use neutral placeholders. A failed effect reveals the destination DOM. It does not turn successful navigation into an error.

Feature flags retain their current behavior. People and personal tags follow specs 4/3 and 4/4. Graphics cannot expose a hidden member through a cover, transition endpoint or slideshow predecessor.

Group cards remain links. Keyboard activation, focus restoration, native scrolling and viewer controls work without graphics. Text inputs and native video controls retain their keyboard behavior.

Browse graphics send no photos outside the gallery. Slideshow planning makes no inference request. Existing semantic search and explicit map requests retain their boundaries.

## Budgets and acceptance

The gallery retains its 512 MiB runtime limit. Graphics add no dependency.

The browser limits are 463,000 shipped JavaScript bytes and 3,800 handwritten TS/TSX lines.

Browse retains its paging, concurrency and memory bounds. Record browse projection p95 against the existing 100,000-entry fixture and 200 ms target.

Measure complete slideshow scheduling on 100,000 entries. Include a related sequence with compatible 768-dimensional embeddings. Record incremental latency, allocations and gallery RSS. The initial incremental p95 target is 200 ms on the named test host.

A missed target requires a reported scope or budget decision. It does not authorize a cache or an unqualified performance claim.

Acceptance covers these cases:

1. Home shows year rows and album groups. Without dated rows, Home shows Recent photos.
2. Exact folders exclude descendants. Overlapping groups preserve distinct counts.
3. Automatic People and personal tags retain the contracts of specs 4/3 and 4/4.
4. More than 1,000 groups remain reachable through paging.
5. Search, viewer visits and Back preserve query, draft and photo position.
6. Category and rail restoration preserve stable anchors through paging and resize.
7. Hidden or deleted members never appear as covers, endpoints or slideshow predecessors.
8. Detection diagnostics remain separate from ordinary Details.
9. Selection, tag writes and exact retries retain their current targets.
10. Desktop, phone and 320 CSS px layouts keep controls and full folder paths usable.
11. Keyboard navigation and reduced viewport height retain usable search and editing controls.
12. Four ready mosaic cells produce real atlas uploads and shader draws. Intermediate frames prove member-ID mapping and crop interpolation. Final geometry differs by at most 2 CSS px. Two ready cells do not wait for pending images. A held response beyond 120 ms uses DOM fallback. A second activation ends on the second destination. Context loss, resize and twenty open/close cycles leave no stuck image, texture or idle RAF.
13. Native rails and year sections settle within 2 CSS px of their valid snap positions. Tall sections remain readable at 200 percent text. Wheel, focus, Back and SSE restoration retain their behavior.
14. Native local browser flows cover prefixes, authentication, shares, history, paging, videos, SSE and writes. Component tests, spec lint, typecheck, build and size checks pass.
15. The same seed and photo facts produce the same slideshow plan. Page boundaries and `around` requests preserve that plan. Unrelated pairs use the default distribution. Similar related pairs use a quiet fade.
16. Slideshow frames prove crossfade, wipe, zoom, aperture and dip output. Unknown effects, disabled effects, reduced motion and WebGL failure retain playback and controls. Repeated browse/slideshow switches preserve the single-context resource limits.

Record browser, viewport, device scale, graphics backend and build hash with visual results. Software-rendered browser tests do not prove physical-phone GPU performance.

No implementation acceptance claim exists until these checks run.

## Slideshow and key interactions

### The server chooses slideshow transitions

The slideshow retains its ordered query, controls, captions, video posters, page window and server-computed `play` durations.

Go computes transitions after visibility filtering and ordering. Each incoming item carries its predecessor ID and transition plan.

The effects are:

| ID | Appearance | Default duration | Strong duration |
| --- | --- | ---: | ---: |
| `fade` | Full-resolution DOM crossfade | 300 ms | 300 ms |
| `wipe` | Soft diagonal reveal | 450 ms | 550 ms |
| `zoom` | Short zoom dissolve | 500 ms | 600 ms |
| `aperture` | Centre-out or edges-in reveal | 500 ms | 600 ms |
| `dip` | Dissolve through a dim midpoint | 450 ms | 550 ms |

Zoom reaches at most four percent scale change normally and eight percent for a strong transition. Effects use no flash, particles, displacement map or additional texture.

The normal distribution is 90 percent fade, four percent wipe, two percent zoom, two percent aperture and two percent dip. These are selection weights, not quotas.

Content changes affect the choice only for related consecutive photos in date order. Date order can ascend or descend. Other orders use the normal distribution.

A pair is related when both timestamps are valid and one condition holds:

- The photos share a UTC day and are at most two hours apart.
- The photos share a valid shared journey tag and are at most 36 hours apart.
- The photos cross one UTC day boundary, are at most 18 hours apart, and share a place.

A shared place means GPS positions within two kilometres. If either GPS position is unavailable, matching nonempty city and country values can establish the place.

Within a related pair, compatible SigLIP similarity of at least 0.9 always chooses a 160 ms fade.

Otherwise, a UTC day boundary, GPS movement of at least ten kilometres, or SigLIP similarity of at most 0.55 is a strong change. Strong changes use weights of 60 percent fade, 12 percent wipe, eight percent zoom, 12 percent aperture and eight percent dip.

Other related pairs use the normal distribution. Missing facts do not imply a strong change.

SigLIP comparisons require equal model, version, revision and dimensions. Empty, zero-length, zero-norm or invalid vectors provide no similarity fact. Face vectors and legacy similarity hashes do not substitute for SigLIP.

The chooser uses timestamps, shared journey tags, GPS, city, country and existing SigLIP vectors. It adds no extraction field.

Brightness is outside this cut. The existing palette colour is not a measured brightness value. The chooser does not claim to recognize night, day, indoors or outdoors. Embedding distance provides a rough signal for scene and lighting changes.

The seed is a deterministic 32-bit hash of policy `slideshow/2` and both full photo IDs. Go selects the effect, duration, strength and direction. It uses no wall clock or global random state.

The last-to-first loop edge uses the normal distribution. Initial entry into the slideshow has no outgoing photo and uses a cut.

### Slideshow pages carry the chosen plan

Slideshow requests add `slideshow=1` to `GET /api/search.json`. Other search requests retain their existing response.

A slideshow page adds `slideshow: true`, including an empty page. Each item can contain:

```text
transition:
  from: full predecessor photo ID
  id: effect ID
  ms: duration in milliseconds
  seed: unsigned 32-bit integer
  amount: strength from 0 to 1
  direction: -1 or 1
```

The destination is the item's own ID. These fields belong to the response only. Database, event, preview and configuration formats do not change.

A plan depends only on its photo and its predecessor in the whole ordered result, so the server computes the plans of the requested slice alone. Every page size gives the same plans. This keeps the existing browser window and avoids a query cache or playback session.

Direct `/play` bootstrap, paging, retries and loop restart use the same request mode. Switching from Photos to Play cannot reuse an unscheduled page.

One isolated Go package owns fact extraction, sequence detection, weights, seeds and the chooser. Its effect table is plain data. One package-local switch makes every plan a fade.

### The browser plays the named effect

One isolated webapp module contains the effect renderers keyed by ID. Slideshow and browse code do not name individual effects.

The module receives the server plan and two image elements. It uses the shared graphics surface and returns a completion outcome. The player cancels through the surface and the outgoing image's DOM animations. Effects do not compile programs or create contexts.

The browser does not compare photo facts, choose weights or generate random effects. An unknown ID, invalid plan or mismatched predecessor uses a 200 ms DOM crossfade.

Reduced motion or disabled Animations uses a cut. Unavailable WebGL or context loss uses the plain crossfade when motion is enabled.

The player prepares only the next preview. During a transition, it retains only the outgoing and incoming images. It prepares the following image after cleanup.

A late image keeps the current photo visible. Controls remain usable. A failed image uses the destination's error or placeholder state and retains playback.

The incoming photo's `play` period starts when that photo is first presented. The transition occupies the start of that period. Transition durations never exceed 600 ms.

With motion enabled and a valid server plan, dwell slowly scales the full-resolution DOM photo from 100 to 97.5 percent toward a point selected by the server direction. The complete photo stays in frame. Motion starts after transition cleanup and stops at navigation. A finite Web Animation performs the drift without a JavaScript frame loop or another timer. The outgoing photo preserves its current transform at the next transition.

Pause during an effect settles the destination and pauses its dwell timer. Navigation, visibility changes and unmount cancel effects. Backgrounding pauses playback and prevents catch-up bursts.

Normal forward movement plays the server plan when the predecessor matches. Previous, jumps and stale pages use the plain fallback when it does not match.

### Keys and Shortcuts

One table holds every key, its label, its screen and the `aria-label` of the button that does the same thing; one `keydown` listener reads it. `p` and the remote's play key start the slideshow wherever the bar shows Play slideshow. `?`, Settings → Shortcuts and the `?` button in the viewer and slideshow bars open Shortcuts, which lists the keys active on the current screen. Keys never act in text fields or on native video controls.

Reverse mosaic packing and adjacent-photo effects in the ordinary viewer remain deferred. Slideshow effects are part of this implementation.

## Code pointers

- `packages/webapp/src/keys.ts` — the key table and the one `keydown` listener.
- `go/cmd/reveries/generation.go` — generation-owned group metadata and thin previews.
- `go/cmd/reveries/suggest.go` — shared visibility filtering and suggestion aggregation.
- `go/cmd/reveries/browse.go` — browse validation and page selection.
- `go/cmd/reveries/search.go` — thin photo pages and anchor lookup.
- `go/internal/server/query_executor.go` — server query composition and visibility.
- `packages/webapp/src/AppContext.tsx` — submit, route transitions and bounded view snapshots.
- `packages/webapp/src/api/usePage.ts` — contiguous photo window and anchor refetch.
- `packages/webapp/src/api/models.ts` — explicit response types without vectors.
- `packages/webapp/src/navbar/NavBar.tsx` — surface controls and the open viewer toolbox.
- `packages/webapp/src/panels/SearchPanel.tsx` — Home search discovery.
- `packages/webapp/src/panels/TagPanel.tsx` — target ownership and exact writes.
- `packages/webapp/src/single/Details.tsx` — useful metadata and gated diagnostics.
- `packages/webapp/src/single/MediaAnnotations.tsx` — debug-only overlays.
- `packages/webapp/src/store/single-view-store.ts` — legacy preference boundary, not debug consent.
- `packages/webapp/src/App.css` — mosaic, section, rail and retained media styles.
- `tests/e2e/specs/local-flow.spec.js` — existing native browser-flow harness.
- `packages/webapp/src/graphics/transition.ts` — shared WebGL context, atlas and drawing.
- `go/internal/slideshow/effects.go` — deterministic effect table and chooser.
- `go/internal/slideshow/schedule.go` — pair facts and the plan between two photos.
- `packages/webapp/src/slideshow/effects.ts` — wipe, zoom, aperture and dip paints on the shared surface; bounded DOM dwell motion.
- `packages/webapp/src/slideshow/Slideshow.tsx` — outgoing photo, plan playback and DOM crossfade.
