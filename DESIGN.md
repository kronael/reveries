# Reveries visual design

The V1 sections of this file are the active release contract.
The later advanced target is a separate scope.
These descriptions do not certify source conformance or device accessibility.
SCREENS owns composition and FLOWS owns tasks.

## V1 release graphics

Use ordinary DOM images and CSS layout with the existing dark surfaces,
system font and teal focus/selection treatment. A real group has one cover,
a plain name and a count below it. Face covers are square; other covers are 3:2.
No cover text scrim, decorative depth, blur/glass,
hover lift, animated skeleton, mosaic hero, WebGL/canvas or texture atlas belongs
to V1. Loading reserves image geometry with a static neutral placeholder.

Phone uses 16 px outer gutters and 12 px card gaps. Cards occupy 80 to 85 percent
of available width, exposing the next card edge. Desktop uses 16 px gutters,
a 1200 px maximum column, 240 to 280 px covers and 16 px gaps. Year headings
have 24 px between sections. Do not pad a small library to look larger.
Group cover/title is one target. Category choices are ordinary labelled buttons
in a horizontal strip with a visible active underline/border and focus.

Controls retain at least 44 px hit areas. Home Search is a labelled magnifier
with at least a 48 px target; it expands inline. Home stays in the bar.
Browser Back goes back. Escape also goes back in the viewer and slideshow.
Useful photo actions sit in one open viewer toolbox. There is no generic
route menu.

Bar controls are ghost icon buttons: no border or fill, a 48 px square target,
`--surface-2` on hover and while their menu is open, and the teal focus ring.
Each names itself through `aria-label`: a house is
Home, a magnifier is Search, a gear is Settings, three dots are Actions. A
signed-in user's picture replaces the gear as a 32 px circle. Every
screen orders them Home, title, Search, Settings or Actions; the title
takes the free width, so Settings or Actions sits at the right edge on desktop
and phone alike. The viewer bar has no Actions. Menu items are full-width,
left-aligned 48 px rows in `--ink`. The category strip uses the same ghost buttons:
the current category in `--ink` with a 3 px teal underline, the others in
`--ink-2`. Rail arrows are ghost chevrons, shown only on a fine pointer and
only when the rail overflows. The one filled style, `.primary`, is teal with
`--bg` text and marks the primary action of a panel; other buttons keep the
bordered `--surface` box.

Stream tiles and group covers share `--tile-radius`. Hovering a
stream tile darkens its top-left corner and shows the selection ring; a
selected tile has a 3 px teal outline and a teal check circle. Opened photos use object-fit contain
and native videos keep native controls. Details remains a plain panel/sheet.

Search suggestions are one-line chips, the name and then the count in
`--ink-2`, for tags, years, places and videos. Folders are 144 px group cards,
cover, full relative path and count, in a horizontal rail. A suggestion with a zero count is
not shown. The input's placeholder is Search. On search results the input stays
above the photos, the query heading carries the count, and the bar has no
magnifier; a click outside the input and suggestions closes them. Select photos
appears only when there are results, and no match offers Edit search.

Year and card scrollers use native mandatory snap with normal stops. Travel can
pass intermediate cards, then settle at a discrete reachable position. Buttons
move about a viewport on a fine pointer and swipes move rails on touch, so rails
hide their native scrollbar and keep 8 px under the captions. The folder
suggestion rail has no arrows and keeps a thin scrollbar on a fine pointer. V1 adds no smooth
programmatic animation, spring physics or perpetual RAF. Wheel/touch remain
native and tall sections stay readable. Photo/search grids do not use year snap.

Animations default off. Settings exposes Animations for retained fades
and panel motion. The operating system’s reduced-motion preference overrides
this switch.

Tool labels default on. Settings → Tool labels off shows the viewer toolbox as
icons only. The choice persists through the same preference module.

Annotations default off. Settings then Debug then Show annotations gates boxes
and raw confidence/model rows together. Off immediately removes both. Explicit
V1 consent uses the existing preference module; legacy true does not opt in.
Plain People labels and supplied Trips labels remain separate from diagnostic annotations.

Budgets stay 3500 handwritten lines and 452000 shipped JavaScript bytes.
Acceptance captures at 390 by 844 and 1440 by 900 prove real readable cards,
partial next-card cues, no page-wide horizontal overflow and keyboard/touch
paths. V1 has no WebGL/atlas/frame-interval acceptance.

## Later advanced visual target

The following language includes planned mosaic unpack, genuine WebGL,
fullscreen-scroll details, TV help and basic slideshow. It does not apply those
requirements to V1. Shared neutral tokens remain useful in both scopes.

### Color and type

[App.css](packages/webapp/src/App.css) owns shared semantic tokens and styles.
[index.html](packages/webapp/index.html) supplies initial color fallbacks.
Use the same language across Home, rails, photos, viewer and editing.

| Token | Value | Role |
| --- | --- | --- |
| `--bg` | `#0a0a0a` | Main page |
| `--viewer` | `#000` | Viewer and video badge |
| `--surface` | `#171717` | Panels and controls |
| `--surface-2` | `#262626` | Hover and empty photo geometry |
| `--line` | `#262626` | Secondary separators |
| `--ink` | `#f5f5f5` | Main text |
| `--ink-2` | `#a3a3a3` | Secondary text |
| `--accent` | `#2dd4bf` | Focus and selected state |
| `--danger` | `#ef4444` | Named errors |
| `--space-1` to `--space-5` | `4`, `8`, `16`, `24`, `32` px | Spacing scale for gaps and padding |
| `--content` | `1200px` | Content width of every screen's column, the photo stream included |
| `--gutter` | `max(16px, (100cqw - 1200px) / 2)` | Inline padding that centres the column inside its screen |
| `--tile-radius` | `4px` | Corner radius of photo tiles and group covers |

`:root` sets `color-scheme: dark`, so native scrollbars and form controls
render dark. Each screen has one vertical scroller that spans the screen and
carries the gutter; the photo stream lays its rows out to that scroller's
content width. One exception: search suggestions opened above results scroll
on their own past 45 percent of the screen height, 60 percent on phone.

Body text uses 16 px system-ui. Screen headings use 24 px at weight 600.
Category and year headings use 20 px at weight 600. Tile titles use 16 px and
counts use 14 px. Group titles wrap to two lines. Full text remains accessible.
Counts never encode magnitude through color or photograph size.

Counts take the plural rule: "1 photo", "203 photos". Dates follow the
reader's locale: the day ("4 Oct 2026") in the viewer bar, slideshow and tile
names, the weekday, day and time in Details, where the date is a text link to
that day's photos. A configured `format` keeps its pattern. Sizes put a space
before the unit, "457.8 KB". Details names a file without its folder and keeps
the full path in the title.

Text on photos requires a tested dark scrim. Plain text below a mosaic is the
default because variable photo brightness must not decide legibility. If a
category label moves onto its lower scrim, test the same ink against the actual
lightest and darkest rendered backgrounds. Every active state has a text or
shape channel as well as teal. Selection uses the outline and filled check
circle. Diagnostic Details uses visible Debug annotations text. Error text states the
failure and Retry; red alone never carries the message.

Measured source-token pairs on `#171717` are main ink 16.44:1 and APCA Lc -100.3,
secondary ink 7.11:1 and Lc -51.4, teal 9.63:1 and Lc -66.9, and error red
4.76:1 and Lc -36.8. APCA is supplementary, not a WCAG certification. Secondary
and error small text require a typography review against real pixels. Border
contrast alone does not establish a usable control boundary.
[WCAG text contrast](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html)
and [use of color](https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html)
define minimum and redundant-channel requirements.

### Photo mosaic Home

The gallery opens on real photo categories, not a control bar. At desktop
widths, a 1200 CSS px maximum content column uses 24 px outer padding, three
columns and 16 px gaps. At phone widths below 768 CSS px, use 16 px outer
padding, two columns and 12 px gaps. At 320 CSS px, all tiles and labels remain
inside the viewport. No fixed bottom toolbar occupies Home.

The Search icon has a 72 px square target, a 32 px magnifier and visible Search
label. It sits in the title/content area. Settings uses a quiet 48 px icon.
No permanent input or navigation Menu competes with the category covers.
Category order is Years, Places, People, Trips, Albums, All photos. Only real
supported categories render. Empty categories do not consume layout cells.

Each category uses a 16:9 mosaic image footprint on desktop and a square one
on phone, with up to four distinct member samples. Two samples split the footprint into two cells. Three use one
half and two quarter cells. Four use four quarters. One sample fills it.
The same rule applies to group mosaics. Empty preview data uses the neutral
surface and a simple photo glyph. Do not fabricate a trip, face crop or stock
cover. All photos uses actual visible library previews. Videos use still images,
with a video badge when a group tile itself represents only videos.

Title and exact count sit below the photo footprint. A whole tile is one link
or button. Visible category borders and gaps make the tiles discrete. Hover
changes the neutral control treatment, not the photograph scale. Focus uses
a 2 px teal outline and never depends on a decorative shadow.

### Year sections and horizontal rails

Category headings retain a small 64 by 48 px selected mosaic identity.
Home is a 48 px control with a destination label. Browser Back restores the previous view. Category
content scrolls vertically through real years. Each heading names the year and
exact category count. There is no year-detail page before the group tile.

Desktop group covers use 240 by 160 CSS px with 16 px gaps. Phone uses 156 by
120 px with 12 px gaps. Card widths stay fixed inside a rail. A tile boundary stays visible even when
neighboring covers share similar colors. The next partial
card signals continuation. Phone shows about 12 to 18 percent of that next
card when width permits. Desktop shows about 25 percent when width permits.
These are cues, not reasons to stretch or clip the first real card.

A phone section targets roughly 75 to 85 percent of available height only when
its real content occupies that space. The next heading can remain visible.
Short sections and one-year libraries gain no invented whitespace. Desktop
can show several short sections. Tall headings and long labels remain readable.
A folder has a Folder caption and glyph. An ordinary tag has a Tag caption.
Counts stay outside uncertain image regions.

[Native scroll snap](https://drafts.csswg.org/css-scroll-snap-1/) gives smooth
travel with discrete stops. Category containers use y mandatory snap on whole
year sections, with
start alignment and normal stops. A section taller than the viewport permits
interior rests while its snap area covers the viewport. Entry and exit remain
discrete. Absolute focus/history jumps can skip intervening stops. Horizontal
rails use x mandatory snap, start-aligned cards and normal stops. Scroll padding protects headings beneath the navigation controls.
Arrow buttons move one viewport and settle at a reachable card boundary.
Native touch and wheel physics remain unchanged.
Vertical wheel movement over a rail still moves the page. No wheel-axis mapping,
custom gesture recognizer, autoplay strip or canvas scrolling is permitted.
Programmatic smooth scrolling respects reduced motion. Focus can reveal every
card and oversized section. Loading preserves cover geometry and the current
section/card identity. Static placeholders do not shimmer.

### Photo streams and tasks

The stream retains justified rows and existing preview choice. Images use
object-fit cover. Desktop gaps are 4 px and phone gaps 2 px. Desktop row fitting
uses the existing 150 to 260 px height guidance and 320 px portrait target.
Phone uses 90 to 150 px guidance and a 200 px portrait target.

A group header contains Home, a 64 by 48 px selected cover identity,
group title and exact count. The media stays the main surface. Search is absent
from category photos, viewer and map. Home search expands inline and puts its
results below one input. Draft and submitted query remain visibly distinct.

Selection outlines tiles and shows one count, Edit tags and Done. Opening the
editor hides that strip. The editor owns its thumbnails, count, Add and Done.
Desktop editing/Details uses a 400 px side panel. Phone uses a sheet with a
sticky heading. Add and Done target reachability above the phone keyboard. Browser acceptance
checks focused inputs and reduced visual-viewport height. Physical keyboard
behavior remains unverified without device access. Sheet drag has an equivalent handle button.
Success names the tag and target count. Sending and Retry name pending events.
No tag browser lives inside the editor.

### Actual WebGL photo and level transitions

A real WebGL enhancement unpacks mosaic thumbnails into the next level.
Up to four already-decoded visible photo cells separate from the selected tile
and settle into exact matching destination covers/photos. Every cell keeps its
real photo ID and crop. One temporary pointer-transparent, aria-hidden canvas
uses an RGBA texture atlas and shaders. Destination headings, controls and
accessible images remain in DOM. CSS-only transforms do not satisfy WebGL.

Route, request and destination controls commit in the activation task. The first
available frame uses ready source cells. Warm one small context/program when
Home covers are ready and motion is enabled, without an idle RAF or pre-uploaded
photo catalogue. Early clicks do not wait for compilation. Missing decoded
cells never hold the ready cells or destination actions. Only matched endpoint
images animate; no match produces direct DOM reveal. Instant response does not
mean zero animation duration or a timing guarantee across hardware.

| Transition | Duration | Spatial behavior |
| --- | --- | --- |
| Mosaic level unpack | 200 ms | Up to four cells separate, then settle into matching destination covers/photos |
| Reverse mosaic pack | 180 ms | Matching cells return to restored tile positions |
| Photo to viewer | 240 ms | Selected photo resolves to destination bounds/crop |
| Viewer exit through browser Back or Escape | 180 ms | Same photo resolves into restored tile |
| Previous or next photo | 160 ms | Texture crossfade with at most 20 CSS px directional travel |
| Destination labels | 120 ms | Opacity only |

The first 40 ms of unpack gives at most 8 CSS px outward separation and 1.025
scale. The remaining time settles exact endpoints. All cells start and settle
together. Use cubic-bezier .2, .8, .2, 1 without stagger, bounce, spring, spin
or endless zoom. Source cells use actual rectangles, not a full-interface
screenshot or virtual camera. No new preview/original fetch delays activation.
A second click cancels current RAF/resources and immediately selects its route.
Resize, orientation change and backgrounding reveal the current destination DOM.
The section/tile anchor remains authoritative. No queued effect changes levels
later, and no unpack runs on each scroll tick.

Reduced motion disables spatial effects and smooth programmatic scrolling.
Missing decoded images, unavailable WebGL, shader failure or context loss reveal
the same usable DOM destination immediately. Canvas never owns navigation or
receives focus. Context restoration permits a later effect but does not replay
an interrupted one. Graphics failure appears only in Debug settings and logs,
since normal gallery navigation still succeeds.

One warmed context and program use at most two textures. The current atlas is
at most 1024 by 1024 RGBA pixels and holds at most four bounded cells. A small
gutter and UV clamping prevent bleed. The optional adjacent-photo crossfade
texture has at most a 1024 px long edge. Canvas ratio is at most 1.5 and its
backbuffer at most 2000000 pixels. Known owned allocations stay within 24 MiB,
computed from textures and buffer dimensions. Avoid depth/stencil and unneeded
multisampling. This does not claim browser/driver overhead is measurable VRAM.
Delete effect textures and buffers and cancel RAF at completion/interruption.
A warm context/program can remain, but idle has zero textures, queued RAF or
overlay. Do not upload originals or offscreen photos. Do not call GPU readback
or blocking status queries every frame. [WebGL best practices](https://developer.mozilla.org/en-US/docs/Web/API/WebGL_API/WebGL_best_practices)
support explicit deletion and bounded resource use. Exact limits are design
choices that require runtime verification.

### Viewer, metadata and diagnostics

The viewer uses pure black and object-fit contain. Home stays in the bar; browser Back or Escape goes back.
One toolbox at the bottom edge provides photo tasks: 48 px targets on the
arrows' translucent black, each a 24 px icon over its 14 px name, or the icon
alone with Tool labels off. It wraps to a second row when the width runs out,
sits 72 px up over a video so the native controls stay free, stays above the
phone sheet and beside the desktop panel, and hides with the chrome. The bar overlays the
photo on a top scrim, black at 70 percent fading out below the bar, with the
date and position in 14 px `--ink`. Multi-result arrows are 24 px chevrons on a
48 px translucent black circle at the media's vertical centre, shown with the
chrome. One result has
no arrows. Swipes and keyboard movement share the same query. At fit a vertical
swipe uses the sideways thresholds, over 40 px, 1.5 times the other axis and
under 700 ms: up opens Details, down closes an open panel or goes back.
Wheel down at fit opens Details; wheel up does nothing. Native video
controls and existing zoom/pan remain usable beneath the optional canvas.

Fine-pointer chrome fades after two idle seconds. Focus and open panels
keep it visible. A media tap restores it. Hidden chrome leaves the focus
order. Reduced motion disables those opacity transitions as well as spatial
motion. Normal Details omits empty camera fields and negative sentinel values.
It leads with useful date, location, files and dimensions. Technical ID is last.

Settings belongs to Home. For a signed-in user it includes Account, a link to
`auth/`. It contains Debug → Show annotations, off by default. Raw object/face boxes, classes, model labels, confidence and
age/gender estimates appear only after explicit consent; Details labels them Debug annotations.
Legacy annotation preference does not count as consent. The explicit choice persists across reloads.
The annotation feature flag and shared scope suppress debug. People uses
supplied named tags, not diagnostic face rectangles. Normal user-facing views
contain no raw detection output.

### Verification

Real captures cover Home, rails, Home search, selected group, viewer and editor
at desktop and phone widths. Measure text contrast against rendered images and
scrims. Check keyboard/touch equivalence, discrete resting positions and focus.
Reduced visual-viewport and keyboard-focus tests name their browser limits.
Physical keyboard behavior remains unverified without device access. It does
not create a separate approval gate.

WebGL acceptance includes first/intermediate frames proving a real atlas, shader
draw and up to four correctly mapped photo cells. Endpoints match within 2 CSS
px and show no crop jump. Report observed response/draw timings on the named
test environment. Hold destination requests and some decodes pending to prove
ready cells and controls do not wait. Interrupt during lift with a second click.
Force context loss mid-effect, disable WebGL, resize and enable reduced motion.
Each case retains route, anchors and usable actions. Twenty open/close cycles
leave zero effect textures and no idle RAF, with at most one context/canvas.
Test instrumentation belongs in the existing browser projects and native
Playwright flows, not an exposed product control or a new runner.
Browser line/byte budgets remain 3500 and 452000. No shader, carousel or gesture
dependency is justified by this contract. A budget miss is an explicit design
constraint to resolve, not permission to silently substitute CSS for WebGL.
