# Reveries visual design

These descriptions do not certify device accessibility.
SCREENS owns composition and FLOWS owns tasks.

## Graphics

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

The arrow keys walk the lanes of every screen that has them, and the category strip. The focused
picture has a 6 px accent outline, to be seen across a room on a TV.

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
panel motion, the viewer's photo resize and the slideshow effects. The operating system’s reduced-motion preference overrides
this switch.

Tool labels default on. Settings → Tool labels off shows the viewer toolbox as
icons only. The choice persists through the same preference module.

Annotations default off. Settings opens with Debug collapsed. Show annotations gates boxes
and raw confidence/model rows together. Off immediately removes both. Explicit
Consent uses the existing preference module; legacy true does not opt in.
Plain People labels and Trips labels remain separate from diagnostic annotations.

Share uses a 400 px side panel on desktop and a full-width sheet at half the viewport height
on phones. The sheet has 16 px top corners and a handle that expands it. Copy link and the
available device share button span the panel. Direct destinations use a two-column grid.
The other panels use the same sizes. Dragging a sheet's handle down closes it.

A group cover holds one to four photos: one fills it, two split it into columns, three use
a left half and two right quarters, four use quarters. Cells keep their positions while
images load, and a missing image leaves a neutral cell. The card is one link with one
accessible name. Hover underlines the title and does not scale the photo. A folder card
says Folder and a tag card says Tag before its count.

The photo grid fits its rows to 150 to 260 px of height on desktop and 90 to 150 px on a
phone. A row of mostly portrait photos may reach 320 px on desktop and 200 px on a phone.

The viewer toolbox is black at 80 percent. It wraps to a second row when the width runs
out, stays above the phone sheet and beside the desktop panel, and hides with the other
controls. The viewer is one vertical scroller. The photo sticks to the top at full height;
past 64 px of scroll it shrinks to 45dvh in 200 ms, or at once with Animations off, and the
toolbox follows its bottom edge. Details has 96 px of top padding and is at least one
viewport high. The bar shows the date and position in 14 px `--ink`. The arrows are 24 px
chevrons on a 48 px translucent black circle at the photo's vertical centre. A swipe
counts at fit when it moves over 40 px, 1.5 times the other axis, in under 700 ms: up
scrolls to Details; down closes an open panel, then scrolls back to the photo, then goes
back.

Budgets are 4413 handwritten lines and 463000 shipped JavaScript bytes.
Acceptance uses 320 and 390 px portrait phones, an 844 by 390 px landscape phone,
and 1440 by 900 and 1920 by 1080 px desktop views. Check readable cards, the partial
next card, horizontal overflow, and keyboard and touch paths.

## Colour and type

[App.css](packages/webapp/src/App.css) owns the shared tokens;
[index.html](packages/webapp/index.html) supplies the first colour fallbacks.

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
on their own past 45 percent of the screen height, 75 percent on a phone.

Body text uses 16 px Source Sans 3. Counts use 14 px. Counts never encode
magnitude through colour or photograph size.

Counts take the plural rule: "1 photo", "203 photos". Dates and months are
written in English whatever the browser's language: the day ("12 February 2024")
in the viewer bar, slideshow and tile names, the month ("March 2022") beside the
photo stream, and the weekday, day and time in Details, where the date is a text
link to that day's photos. Sizes put a space
before the unit, "457.8 KB". Details names a file without its folder and keeps
the full path in the title.

Every active state has a text or shape channel as well as colour. An error
states the failure and Retry; red alone never carries the message. Text on a
photo needs a dark scrim, measured against the lightest picture behind it.

On the panel surface, main text has a contrast ratio of 14.18:1, secondary text
8.41:1, the accent 9.98:1 and error text 7.94:1.
[WCAG text contrast](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html)
and [use of color](https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html)
define the minimum and redundant-channel requirements.

## WebGL draws the slideshow transitions

The gallery has no browse or viewer animation beyond CSS: WebGL serves only the
slideshow. One pointer-transparent, aria-hidden canvas draws the effect over the
page, and captions and controls stay in the DOM. One context and one shader
program serve every effect. One RGBA atlas is at most 1024 by 1024 pixels, the
canvas pixel ratio at most 1.5 and the drawing buffer at most 2,000,000 pixels,
without depth, stencil or antialiasing. After an effect the textures and buffers
are deleted and the canvas leaves the page, so an idle gallery holds none. The
accounted allocations stay below 24 MiB: the atlas and its staging canvas 4 MiB
each, two drawing surfaces 16,000,000 bytes and under 1 KiB of geometry.
Reduced motion or Animations off gives a plain cut. Without WebGL, or after a
lost context, the photos crossfade.
