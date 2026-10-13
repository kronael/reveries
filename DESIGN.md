# Reveries visual design

Photos occupy the main surface. A single bar holds navigation and search.
Search, Tag, and Info share one panel slot. The interface uses dark neutral
surfaces, teal for actions and selection, and red for errors.
Use [screens](SCREENS.md) for behavior and [flows](FLOWS.md) for tasks.

[App.css](packages/webapp/src/App.css) owns tokens, layout, and component styles.
[index.html](packages/webapp/index.html) supplies the loader and initial color
fallbacks. Component classes and retained media utilities live under
[src](packages/webapp/src). The source values below do not certify every device
or the complete app's accessibility.

## Color and type

| Token | Value | Role |
| --- | --- | --- |
| `--bg` | `#0a0a0a` | Page background |
| `--viewer` | `#000` | Viewer and video badge |
| `--surface` | `#171717` | Bar, panel, controls, map popups |
| `--surface-2` | `#262626` | Hover fill and tile fallback |
| `--line` | `#262626` | Borders |
| `--ink` | `#f5f5f5` | Main text |
| `--ink-2` | `#a3a3a3` | Secondary text and object annotations |
| `--accent` | `#2dd4bf` | Links, focus, selection, face annotations |
| `--danger` | `#ef4444` | Alerts and failed tag writes |

The body uses 16 px `system-ui, sans-serif`. Panel headings use 20 px at weight
600. Section headings use 16 px at weight 600. Labels, counts, map popup text,
and chips use 14 px. The browser theme color matches `--bg`.

Buttons have an 8 px radius, a 1 px border, and neutral fill. Hover uses
`--surface-2`. Pressed panel tabs use teal text and border. Disabled controls
use half opacity. Keyboard focus has a 2 px teal outline.
Chips and date pills have a 24 px radius. The app has no light theme.

## Bar and panel

The responsive breakpoint is 768 CSS px. The bar is 56 px tall. Desktop places
it above the content. Phone places it at the bottom and adds the safe-area
inset. Search and Tag use visible labels. Info appears only in the viewer.
The desktop search field fills the remaining width.

The desktop panel is 400 px wide and reduces the media area. The phone panel
is a sheet over the media, initially `50dvh`, with rounded upper corners.
Its handle expands or closes it by drag and expands or collapses it by click.
An expanded viewer sheet keeps space for the top controls.
Search suggestions use this same slot at both widths.

The status strip is 44 px tall and sits next to the bar on the content side.
It shows query and selection chips. A seed thumbnail is 44 px square.
See [NavBar](packages/webapp/src/navbar/NavBar.tsx),
[StatusStrip](packages/webapp/src/navbar/StatusStrip.tsx), and
[PanelSlot](packages/webapp/src/panels/PanelSlot.tsx).

## Media stream

The [fluent layout](packages/webapp/src/list/fluent.ts) builds justified rows.
Each row has one height and scales tile widths to fit. Images crop within
their tiles. The last row keeps its target height. The stream has 4 px gaps on desktop and 2 px on phone.

| Layout | Minimum height | Maximum height | Portrait target |
| --- | --- | --- | --- |
| Desktop | 150 px | 260 px | 320 px |
| Phone | 90 px | 150 px | 200 px |

The minimum height is enforced. The other inputs guide row fitting.
Tiles use `object-fit: cover`. Their placeholder is the server's `color`, with
`--surface-2` as fallback. A video badge shows the play glyph and duration.
Selected tiles have a 3 px inset teal outline.

A check circle appears on hover, keyboard focus, selected tiles, or Tag
selection mode. Coarse pointers keep it hidden until selection is active.
The date pill sits at the right edge and appears during scrolling. Its
vertical overview lists server month offsets or a photo-position slider.
See [List](packages/webapp/src/list/List.tsx) and
[FluentList](packages/webapp/src/list/FluentList.tsx).

## Tags and search

Search suggestions use labelled chip groups. Tag cards have square covers,
names, and counts. The desktop grid has two columns; phone columns have a
120 px minimum. Directory cards show a folder glyph and final path segment.
Their accessible name keeps the full path.

Tag operations show Sending or Retry chips. Alerts and failed requests use
`--danger`. Tags applied to part of a selection show a fraction. The panel
has no Save footer: Enter or comma commits the name.
See [SearchPanel](packages/webapp/src/panels/SearchPanel.tsx) and
[TagPanel](packages/webapp/src/panels/TagPanel.tsx).

## Viewer

The viewer uses pure black. Images use `object-fit: contain`; zoom and pan
apply a transform. Desktop previous and next buttons sit at the media edges.
Coarse pointers hide those buttons and use swipes. More stays at the upper
right. On phone, Back and Info occupy the upper edge while Search and Tag
remain in the bottom bar.

Chrome fades after two idle seconds on a fine pointer. Pointer movement or a
media tap restores it. Panels, menus, and keyboard focus keep controls visible.
Video playback hides chrome and pause restores it. Hidden chrome cannot take
keyboard focus. The More menu uses the shared raised surface and radius.

Info uses the shared panel slot. Face rectangles use teal and object rectangles
use secondary gray. Rectangle sizes follow image coordinates rather than a
minimum control size. The video element supplies native playback controls.
See [MediaView](packages/webapp/src/single/MediaView.tsx),
[Details](packages/webapp/src/single/Details.tsx), and
[annotations](packages/webapp/src/single/MediaAnnotations.tsx).

## Map, icons, and loader

Leaflet popups, attribution, and zoom controls use the neutral theme. Cluster
counts use rounded surface pills. Preview thumbnails remain the map's primary
visual targets. Tile imagery comes from OpenStreetMap.

Navigation uses text glyphs with visible labels. Retained media and map
components use Font Awesome where their source imports it. The loader logo is
a house outline with a looped figure, drawn with `currentColor`. It is 128 px
square. [Public assets](packages/webapp/public) include the favicon and touch
icons. The HTML loader uses the same font and colors as the app.

## Targets and motion

Primary bar controls, panel close actions, and empty-state actions have a
48 px minimum height and width. Chips, secondary buttons, and map zoom controls
use a 44 px minimum. Media tiles and annotation rectangles follow their image
geometry. The panel's full-width handle is a button.

Bar, viewer controls, and scrubber opacity change over 150 ms. Phone sheets
enter and change height over 200 ms. Reduced-motion preference disables these
transitions and animations. Image zoom transforms have no CSS transition.

Component and local browser checks cover desktop panels, phone sheet geometry,
focus, dragging, idle chrome, and date offsets. The current acceptance evidence
and size measurements live in [spec 4/2](specs/4/2-server-owned-search.md).
Reference captures and their licenses are listed in [SCREENS.md](SCREENS.md#reference-screen-captures).
