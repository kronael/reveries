# Reveries visual design

The V1 sections of this file are the active release contract.
The later advanced target is a separate scope.
These descriptions do not certify source conformance or device accessibility.
SCREENS owns composition and FLOWS owns tasks.

## V1 release graphics

Use DOM images, dark surfaces, locally bundled Source Sans 3 and the sand-colored accent for
focus and selection. A group cover and its caption form one target. Face covers use a square
crop. Other covers use a 3:2 mosaic of up to four member photos with 2 px gaps. Captions place
the name and muted count together below the cover. Loading keeps a static neutral cover.
Text uses at least 4.5:1 contrast. Keep surfaces flat and free of gradients, decorative
shadows and glass effects. The Animations switch controls optional motion.
The [gallery stylesheet](packages/webapp/src/App.css) defines the shared roles and layout.

The justified photo grid spans the full width of its scroll area with 2 px gaps. Browse lanes,
their headings and search controls use 16 px minimum gutters and a 1680 px maximum column.
Desktop cards are 260 px wide with 16 px gaps. Phone cards use 82 percent of the lane with 12 px
gaps so the next card shows. Lane headings use 20 to 24 px type and leave 12 px below each section.
Category choices are labelled buttons in a horizontal strip, with focus and an active underline.

Past the last photo of a story, the viewer opens its end card: the Stories lanes without the
category strip. Each heading gives the reason before the story, as in "Next · May 2025". The card
waits for a tap; nothing starts by itself.

A search result and a filtered list have a Stories button in the bar. It shows the same lanes with
only the stories and photos the search matches, below a button that names the search with an ×; a
tap shows all stories. In the viewer the bar has the same button in place of the date; a tap keeps
the photo and shows its whole story.

On Stories and the end card the arrow keys move between pictures. The focused picture has a 6 px
accent outline, to be seen across a room on a TV.

Controls retain at least 44 px hit areas. Desktop Home Search is a labelled magnifier with a
48 px target. It expands one inline form. Phones use the Search tab.
Browser Back goes back. Escape also goes back in the slideshow, and in the
viewer once it shows the whole photo. `?` and the bar's Shortcuts button open
the Shortcuts panel.
Useful photo actions sit in one open viewer toolbox.

The phone bottom bar uses a 24 px icon over a 13 px name in a target at least 56 px high.
The current tab uses `--ink`. Phone menus fill the width with 16 px top corners and dim
the page behind them. Rows use a thin divider and are at least 52 px high. The fast-scroll
handle is an accent pill at the right edge with a 44 px wide touch target.
Scrolling or keyboard focus reveals the handle.

Bar controls are ghost icon buttons: no border or fill, a 48 px square target,
`--surface-2` on hover and while their menu is open, and the accent focus ring.
Home, Search, Settings and Actions have accessible names. A signed-in user's picture replaces
the gear as a 32 px circle in the top bar and a 24 px circle in the phone tab bar. The title
takes the free width. Screen actions sit to its right. The viewer keeps its tools over the
photo and uses a flat translucent black top bar. Sort by uses a native select over a 48 px
icon with an accent for explicit order and a focus ring. Menu items are full-width,
left-aligned rows in `--ink` and at least 48 px high on desktop. The category
strip uses `--ink` and a text underline for the current category and `--ink-2`
for other choices. Rail arrows use plain chevrons on a fine pointer when the
rail overflows. A panel's primary action uses an accent fill with `--bg` text.

Stream tiles and group covers share `--tile-radius`. Hovering a
stream tile adds a fine inset frame and shows the selection ring; a
selected tile has a 3 px accent outline and a filled check circle. A burst count uses a black
badge at the tile's lower right. Opened photos use object-fit contain and videos keep native
controls. Details is a 720 px column below the photo. Comments use 18 px text with the author
and date below. A native Technical details disclosure holds file and camera information.
Shortcuts is a plain panel: one 44 px row per key, the keys in 14 px monospace
boxes with a 1 px `--line` border on the left and the action on the right. In
the slideshow it sits on the bottom right on desktop and as the sheet on a phone.

Search uses one rounded surface for the input, Search and Clear search. Suggestions show chips
for tags, years, places and videos with positive counts. Folder cards are 144 px wide and show
a cover, the folder name and count. The full relative path names the link. Results keep the
input above the grid. On phones the count and Select photos share one row. The heading
remains accessible and appears when the input contains an unfinished draft so people
can identify the results they are about to select.

Year and card scrollers use native mandatory snap with normal stops. Travel can
pass intermediate cards, then settle at a discrete reachable position. Buttons
move about a viewport on a fine pointer and swipes move rails on touch, so rails
hide their native scrollbar and keep 8 px under the captions. The desktop footer sits at
the end of the last page of lanes. The phone tab layout collapses the footer while it
remains a snap target. The folder suggestion rail keeps a thin scrollbar on a fine pointer.
Wheel and touch stay native. Tall sections allow reading between snap points.
Photo and search grids scroll freely.

Animations default on. Settings exposes Animations for retained fades,
panel motion and the viewer's photo resize. The operating system’s reduced-motion preference overrides
this switch.

Tool labels default on. Settings → Tool labels off shows the viewer toolbox as
icons only. The choice persists through the same preference module.

Annotations default off. Settings opens with Debug collapsed. Show annotations gates boxes
and raw confidence/model rows together. Off immediately removes both. Explicit
V1 consent uses the existing preference module; legacy true does not opt in.
Plain People labels and supplied Trips labels remain separate from diagnostic annotations.

Share uses a 400 px side panel on desktop and a full-width sheet at half the viewport height
on phones. The sheet has 16 px top corners and a handle that expands it. Copy link and the
available device share button span the panel. Direct destinations use a two-column grid.

Budgets are 4413 handwritten lines and 463000 shipped JavaScript bytes.
Acceptance uses 320 and 390 px portrait phones, an 844 by 390 px landscape phone,
and 1440 by 900 and 1920 by 1080 px desktop views. Check readable cards, the partial
next card, horizontal overflow, and keyboard and touch paths.

## Later advanced visual target

This target defines further layout changes, WebGL transitions and slideshow effects.
Shared neutral tokens apply in both scopes.

### Color and type

[App.css](packages/webapp/src/App.css) owns shared semantic tokens and styles.
[index.html](packages/webapp/index.html) supplies initial color fallbacks.
Use the same language across Home, rails, photos, viewer and editing.

| Token | Value | Role |
| --- | --- | --- |
| `--bg` | `#171715` | Main page |
| `--viewer` | `#000` | Viewer and video badge |
| `--surface` | `#21211e` | Panels and controls |
| `--surface-2` | `#353531` | Hover and empty photo geometry |
| `--line` | `#494943` | Secondary separators |
| `--ink` | `#f3f0e9` | Main text |
| `--ink-2` | `#bebbb2` | Secondary text |
| `--accent` | `#dfc99e` | Focus and selected state |
| `--danger` | `#ff9b8e` | Named errors |
| `--space-1` to `--space-5` | `4`, `8`, `16`, `24`, `32` px | Spacing scale for gaps and padding |
| `--content` | `1680px` | Shared content width in the gallery stylesheet |
| `--gutter` | `max(16px, (100cqw - 1680px) / 2)` | Inline padding that centres the column inside its screen |
| `--tile-radius` | `0` | Corner radius of photo tiles and group covers |

`:root` sets `color-scheme: dark`, so native scrollbars and form controls
render dark. Each screen has one vertical scroller that spans the screen and
carries the gutter; the photo stream lays its rows out to that scroller's
content width. One exception: search suggestions opened above results scroll
on their own past 45 percent of the screen height, 60 percent on phone.

Body text uses 16 px Source Sans 3. Year headings scale from 24 to 34 px.
Tile titles use 16 px and counts use 14 px. Group titles wrap to two lines. Full text remains accessible.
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
shape channel as well as color. Selection uses the outline and filled check
circle. Diagnostic Details uses visible Debug annotations text. Error text states the
failure and Retry; red alone never carries the message.

On the panel surface, main text has a contrast ratio of 14.18:1, secondary text
8.41:1, the accent 9.98:1 and error text 7.94:1.
[WCAG text contrast](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html)
and [use of color](https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html)
define minimum and redundant-channel requirements.

### Group mosaics

Home keeps the bar, the category strip and year rows of album cards. It has no
mosaic category tiles. An ordinary group cover holds one to four distinct
member photos. One photo fills the cover. Two use equal columns. Three use a
left half and two right quarters. Four use equal quarters. People covers stay
one square face crop.

Cells keep their positions while images load, and a missing image leaves a
neutral cell. Title, full folder path and exact count sit below the cover. The
whole card is one link with one accessible name. Hover changes the neutral
control treatment, not the photograph scale. Focus uses a 2 px accent outline.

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
Desktop editing uses a 400 px side panel. Phone uses a sheet with a
sticky heading. Add and Done target reachability above the phone keyboard. Browser acceptance
checks focused inputs and reduced visual-viewport height. Physical keyboard
behavior remains unverified without device access. Sheet drag has an equivalent handle button.
Success names the tag and target count. Sending and Retry name pending events.
No tag browser lives inside the editor.

### WebGL photo transitions

[Photo browse home](specs/4/1-photo-browse-home.md) owns the timings, the
120 ms readiness deadline and the resource limits. A mosaic unpacks up to four
decoded cells into the matching photos of its stream in 200 ms. Viewer open
takes 240 ms and viewer close 180 ms. Each cell keeps its photo ID and crop.
Ready cells never wait for pending ones, and a destination not ready within
120 ms appears as plain DOM.

One temporary pointer-transparent, aria-hidden canvas draws the effect.
Headings, controls and accessible images stay in the DOM. One warmed context
and program serve browse and slideshow effects with one atlas of at most 1024
by 1024 RGBA pixels. Idle graphics hold no texture, RAF or overlay.

Animations defaults on. Reduced motion, missing images, unavailable WebGL,
shader failure and context loss show the destination without the effect.
Reverse mosaic packing and adjacent-photo effects in the ordinary viewer stay
deferred.

The server chooses each slideshow transition. Most changes use a quiet fade;
a rare crossfade, wipe or zoom marks a scene change. The browser draws the
named effect and keeps captions and controls in the DOM.

### Viewer, metadata and diagnostics

The viewer uses pure black and object-fit contain. Home and Shortcuts (`?`) stay in the bar; browser Back or Escape goes back.
One toolbox at the bottom edge provides photo tasks: 48 px targets on the
arrows' translucent black, each a 24 px icon over its 14 px name, or the icon
alone with Tool labels off. It wraps to a second row when the width runs out,
sits 72 px up over a video so the native controls stay free, stays above the
phone sheet and beside the desktop panel, and hides with the chrome.
The viewer is one vertical scroller. The photo sticks to the top at full
height; past 64 px of scroll it shrinks to 45dvh in 200 ms, or at once with
Animations off, and the toolbox follows its bottom edge. Details follows in a
720 px column with 96 px of top padding, at least one viewport high. The bar overlays the
photo on a top scrim, black at 70 percent fading out below the bar, with the
date and position in 14 px `--ink`. Multi-result arrows are 24 px chevrons on a
48 px translucent black circle at the media's vertical centre, shown with the
chrome. One result has
no arrows. Swipes and keyboard movement share the same query. At fit a vertical
swipe uses the sideways thresholds, over 40 px, 1.5 times the other axis and
under 700 ms: up scrolls to Details, down closes an open panel, then scrolls
back to the photo, then goes back. At fit the wheel scrolls the viewer; a
zoomed photo takes the wheel for zoom and the viewer stays still. Native video
controls and existing zoom/pan remain usable beneath the optional canvas.

Fine-pointer chrome fades after two idle seconds. Focus and open panels
keep it visible. A media tap restores it. Hidden chrome leaves the focus
order. Reduced motion disables those opacity transitions as well as spatial
motion. Normal Details shows recorded exposure settings.
It leads with useful date, location, files and dimensions. Technical ID is last.

Settings belongs to Home. For a signed-in user it includes Account and the Users tag directory. It contains Debug → Show annotations, off by default. Raw object/face boxes, classes, model labels, confidence and
age/gender estimates appear only after explicit consent; Details labels them Debug annotations.
Legacy annotation preference does not count as consent. The explicit choice persists across reloads.
The annotation feature flag and shared scope suppress debug. People shows
automatic face groups and person names, not diagnostic face rectangles. Normal user-facing views
contain no raw detection output.

### Verification

Real captures cover Home, rails, Home search, selected group, viewer and editor
at desktop and phone widths. Measure text contrast against rendered images and
scrims. Check keyboard/touch equivalence, discrete resting positions and focus.
Reduced visual-viewport and keyboard-focus tests name their browser limits.
Physical keyboard behavior remains unverified without device access. It does
not create a separate approval gate.

WebGL acceptance follows [Photo browse home](specs/4/1-photo-browse-home.md)
§ Budgets and acceptance: real atlas uploads and shader draws, endpoints within
2 CSS px, held responses that fall back to DOM, context loss, and twenty
open/close cycles that leave no texture or idle RAF. Test instrumentation
belongs in the existing browser projects and native Playwright flows. The
browser limits are 4413 handwritten lines and 463000 shipped JavaScript bytes.
A budget miss is a design constraint to resolve, not permission to substitute
CSS for WebGL.
