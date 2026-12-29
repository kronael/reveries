# Reveries visual design

The gallery gives photos the full width of the screen. Text and controls
stay in a centred column so you can still read a row on a wide display.
See [Screens](SCREENS.md) for what each control does.

## Graphics

Use DOM images, flat dark surfaces and a sand accent for focus and selection.
Avoid gradients, decorative shadows and glass effects.

### Cards and scrolling

Browse rows, headings and search controls use the shared gutter. Headings
range from 20 to 24 px. Leave 12 px below each section. Desktop cards are
260 px wide with 16 px gaps. Phone cards take 82% of a row with 12 px gaps,
leaving part of the next card in sight. User tag cards are 192 px wide.

A cover and caption form one link with one accessible name. A face is a small
square picture the server cuts, and a 32 px circle in a list's bar. Other covers use a 3:2 frame with 2 px gaps. One photo fills it,
two share it side by side, three split the right half again and four take
a quarter each. Keep empty cells in place with a neutral background.

Put the name below the cover and the muted count on a line of its own. The
count of a heading or a list's title stands right beside it. Folder and tag
cards say Folder or Tag before the count. Hover underlines the name without enlarging
the photo. A 6 px accent outline makes keyboard focus visible across a room.

People is a grid with 8 px column gaps, three columns below 768 px and columns
of at least 144 px above. The name is bold and only there when the person has
one. The count is 14 px `--ink-2`. On a phone a list's count sits under its
title.

Year sections and cards use native mandatory snap with normal stops. A
fling can skip cards. Tall sections allow reading between stops. On a fine
pointer, chevrons move an overflowing row about one viewport to a reachable
card edge. A vertical wheel scrolls between years. Swipe across on touch.
Hide the row scrollbar and keep 8 px below captions. The desktop footer
ends the last page. On phones the collapsed footer remains a snap target.

Photo and search grids scroll freely. Justify rows with 2 px gaps. Aim for
150 to 260 px high on desktop and 90 to 150 px on phones. Mostly portrait
rows can reach 320 and 200 px respectively. A last row that is nearly full
fills the width too, up to a quarter higher. Tiles and covers share
`--tile-radius`. Hover adds a fine inset frame and a selection ring. A
selected tile has a filled check circle and a 3 px accent outline. A black
badge at bottom right counts the shots in a burst.

### Navigation and search

Give controls at least 44 px of space. The title takes the space before the
actions on its right. Bar icons have accessible names and 48 px square
targets without borders or fill. The first sign or word of a bar stands 16 px
from the edge, and on Browse and Search at the edge of the column. The
bar stays at the top of every category, so the strip never moves. Use `--surface-2` on hover and for an open
menu, and accent rings on focus. Sort by places a native select over the
icon and uses the accent for explicit order. The category strip underlines
the current choice in `--ink` and shows other labels in `--ink-2`.

The desktop bar and phone tab bar both put Photos, Browse, Search and Settings
in that order. The desktop bar shows the first three as words, after a line that
parts them from the actions of the page. The phone bar puts a 24 px icon above a 13 px label in a target at least
56 px high. The current tab uses `--ink` and bold text. A profile picture replaces the
gear in a 32 px circle up top or 24 px in the tab bar.

The quick slider at the right edge is a 2 px translucent line in a 44 px wide
column, with year labels on black chips, a 28 px accent thumb in a 44 px
target and the date on a `--surface` pill beside it. The thumb grows to 36 px
while dragged. With a mouse the slider rests as an 8 px `--ink-2` bar, without
track or labels.

Search shows one rounded field with Search and Clear
search. Suggestions show chips for tags, years, places and videos with
positive counts. Folder cards show a cover, name and count at 144 px wide.
The link uses the full relative path. Keep a thin scrollbar for folder
suggestions on a fine pointer.

Keep the field above results. On phones the count and Select photos share
a row. Keep the results heading accessible. Show it during an unfinished
edit so people can see which results they would select.

### Panels and menus

Desktop panels are 400 px wide. Phone sheets span the width, start at
half height and round the top corners by 16 px. The heading sticks to
the top. Use the handle to expand the sheet or drag it down to close it.
Focusing an input can expand the sheet. Primary actions use `--bg` on
the accent. In Share, the address stands in a monospace face with its last
part in a field, Copy link and the device share button span the panel and two
columns of destinations follow the tiles.

Tiles are one row of radio choices at least 48 px high, one always chosen with
an `--accent` border and text. Share and the Create invite page use them.

Desktop menus use full-width left-aligned rows at least 48 px high in
`--ink`. Phone menus dim the page behind them. They fill the width with
16 px top corners and thin dividers between rows at least 52 px high.

Shortcuts puts a key on the left and its action on the right in a 44 px row.
Use 14 px monospace keys in boxes with a 1 px `--line` border. In a slideshow,
put this panel at bottom right on desktop and in a sheet on phones.

### Viewer

Fit media against black. Keep native video controls. The translucent black
bar shows date and position in 14 px `--ink`. Centre 24 px chevrons on
48 px translucent black circles halfway up the photo. The toolbox uses
80% black, wraps when needed and stays above a sheet or beside a panel.
It hides with the bar.

The viewer scrolls vertically. The photo sticks to the top at full height.
Past 64 px it shrinks to `45dvh` over 200 ms, instantly with animations
off, and stands below the bar on a screen over 480 px high. The toolbox follows its lower edge. Details uses a 720 px column with
96 px top padding and fills at least one viewport. Comments use 18 px text
with author and date below.

At fit, a photo swipe must travel over 40 px in under 700 ms and more than
1.5 times as far as on the other axis. Double-tap toggles between fit and
4× zoom. [Viewer controls](SCREENS.md#viewer) explain the directions.

### Server pages

[Server layouts](go/internal/server/pages/base.html) use 20 px gutters and
form controls at least 48 px high. Sign-in has a 480 px column and full-width
submit button. Account uses 720 px with 2 px between square picture choices.
Admin spans up to 1080 px with 560 px forms. A link above each detail heading
leads back to the list.

Users, Invites, Links, Access and Gallery sit in a sticky desktop sidebar
or fixed phone bar. Phone lists reach both edges. Lists and summaries use
two columns with long fields such as link addresses across both.

## Colour and type

[App.css](packages/webapp/src/App.css) defines the colours and dimensions.
[index.html](packages/webapp/index.html) supplies the initial fallbacks.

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

`:root` uses `color-scheme: dark` for native controls and scrollbars. Each
screen has one vertical scroller with the shared gutter. The grid fills
its content width. Search suggestions above results scroll separately
past 45% of screen height, 75% on phones. On an empty search they take the height they
need.

Use locally bundled Source Sans 3 at 16 px for body text and 14 px for
counts. Write “1 photo” or “203 photos”. A video counts as a photo, except
in a list of videos alone. Keep the same colour and photo
size regardless of count.

`Intl.DateTimeFormat` uses `en-GB` in every locale. The viewer, slideshow and tile names
show “12 February 2024”, the grid shows “March 2022”, and Details links
the weekday, day and time to that day's photos. Separate file sizes from
units with a space as in “457.8 KB”. Show the file name and keep its full
path in the title.

Pair colour with text or shape. Say what failed and offer Retry where
possible. Aim for at least 4.5:1 text contrast. Darken the area under text
on a photo and check it against the lightest possible background.

On the panel surface, main text has a contrast ratio of 14.18:1, secondary text
8.41:1, the accent 9.98:1 and error text 7.94:1.
[WCAG text contrast](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html)
and [use of color](https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html)
define the minimum and redundant-channel requirements.

## WebGL draws the slideshow transitions

The operating system's reduced motion setting overrides Animations for
fades, panel motion, viewer resizing and slideshow effects. With either
restriction the slideshow cuts directly to the next photo. Without WebGL
or after context loss, it crossfades when motion is on.

Only the slideshow uses WebGL. One `aria-hidden` canvas ignores pointer
events and draws over the page. Captions and controls stay in the DOM.
All effects share one context and shader program. A single RGBA atlas
fits in 1024 × 1024 pixels. The canvas caps the pixel ratio at 1.5 and
the drawing buffer at 2,000,000 pixels. It skips depth, stencil and
antialiasing.

The atlas and staging canvas take 4 MiB each, two drawing surfaces take
16,000,000 bytes and geometry takes under 1 KiB. Together these stay below
24 MiB. This count excludes image decoding and driver allocations.
After each effect the renderer deletes textures and buffers and
removes the canvas.

## Layout checks

Check portrait phones at 320 and 390 px wide, landscape at 844 × 390,
and desktops at 1440 × 900 and 1920 × 1080. Check card legibility, the
partial next card, horizontal overflow, keyboard and touch. Browser checks
of input focus and the visual viewport cannot confirm a physical device's
keyboard behaviour or certify accessibility. See [build limits](ARCHITECTURE.md#source-contracts-and-recorded-evidence).
