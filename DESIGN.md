# Reveries visual design

The React app is a dark, image-first interface. Photos fill most of the screen.
The interface uses neutral gray surfaces, one accent color, and one icon set.
This reference describes how the app looks and which source values define it.
Use [screens](SCREENS.md) for routes and controls and [flows](FLOWS.md) for tasks.

The source is the authority. Measured sizes come from a render of the deployed
build at 1440 × 900 and 390 × 844 CSS pixels.

## Design sources

| Layer | Source |
| --- | --- |
| Theme tokens and Leaflet styles | [App.css](packages/webapp/src/App.css) |
| Static loader, browser theme color, body class | [index.html](packages/webapp/index.html) |
| PWA manifest | [Vite configuration](packages/webapp/vite.config.ts) |
| Icons and logo | [public assets](packages/webapp/public), Font Awesome free-solid in [package.json](package.json) |
| Component classes | Tailwind 4 utilities in each component under [src](packages/webapp/src) |

There is no component library, design-token file, or CSS module.
Each component sets its look with Tailwind utility classes.
[classNames](packages/webapp/src/utils/class-names.ts) joins conditional classes.

## Color

### Theme tokens

[App.css](packages/webapp/src/App.css) maps four semantic names onto Tailwind palettes:

| Token | Palette | Base value | Use |
| --- | --- | --- | --- |
| `primary` | teal | `oklch(70.4% 0.14 182.503)` | Selection outline, submit button |
| `gray` | zinc | `oklch(55.2% 0.016 285.938)` | All surfaces, text, and borders |
| `info` | sky | `oklch(68.5% 0.169 237.323)` | Tag help panel |
| `danger` | red | `oklch(63.7% 0.237 25.331)` | Tag removal chip |

Because `gray` maps to zinc, every `gray-*` class has a slight blue-violet tint.
The `info-50` to `info-950` steps refer to themselves, for example
`--color-info-800: var(--color-info-800)`. These values do not resolve.
See [inconsistencies](#inconsistencies).

### Surfaces and text

The app is dark only. No component uses `dark:` variants or `prefers-color-scheme`.

| Role | Class | Where |
| --- | --- | --- |
| Page background | `bg-gray-900` (zinc-900, `oklch(21% 0.006 285.885)`) | `<body>` in [index.html](packages/webapp/index.html) |
| Raised surface | `bg-gray-800` | Navigation bar, dialog, scrollbar thumb, details tag chips |
| Hover fill | `bg-gray-700` | Navigation items, list rows, dialog icon buttons |
| Pressed fill | `bg-gray-600` | Navigation items, dialog icon buttons |
| Dialog footer | `bg-gray-700` | [Tag dialog](packages/webapp/src/dialog/tag-dialog.tsx) |
| Main text | `text-gray-300` | Search input, dialog title, details links, chips |
| Secondary text | `text-gray-400`, `text-gray-500` | Page headings, list rows, details values, idle navigation |
| Disabled text | `text-gray-700` | Disabled navigation item |
| Input border | `border-gray-500`, `focus-within:border-gray-300` | [Search input](packages/webapp/src/navbar/SearchInput.tsx) |
| Row border | `border-gray-800` | [Years](packages/webapp/src/year/Years.tsx), [Tags](packages/webapp/src/tags/Tags.tsx) |

Text is light on dark only where a component sets a `text-*` class.
The body has no text color, so unstyled text is black.

### Accent and status colors

| Purpose | Classes or value | Source |
| --- | --- | --- |
| Selected tile | `outline-4 outline-primary-300 outline-offset-[-0.25rem] brightness-110 saturate-[1.3]` | [FluentList](packages/webapp/src/list/FluentList.tsx) |
| Submit button | `bg-primary-400 border-primary-700 hover:bg-primary-500` | [Tag dialog](packages/webapp/src/dialog/tag-dialog.tsx) |
| Removal chip | `bg-danger-600 hover:bg-danger-500` | [Tag input](packages/webapp/src/dialog/tag-input.tsx) |
| Error text | `text-red-300` | [Search input](packages/webapp/src/navbar/SearchInput.tsx), tag dialog |
| Load failure | `text-red-600`, logo stroke `#dc2626` | [AppLoading](packages/webapp/src/init/AppLoading.tsx) |
| Face boxes | `border-pink-700`, label `text-pink-700`, hover `bg-pink-900/15` | [MediaAnnotations](packages/webapp/src/single/MediaAnnotations.tsx) |
| Object boxes | `border-green-700`, label `text-green-700`, hover `bg-green-900/15` | Same file |
| Tile placeholder | Second entry of `vibrantColors` as inline `backgroundColor` | [FluentList](packages/webapp/src/list/FluentList.tsx) |

The tile placeholder shows the photo's own vibrant color until the preview decodes.

### Browser and PWA colors

| Value | Setting | Source |
| --- | --- | --- |
| `#909090` | `<meta name="theme-color">` | [index.html](packages/webapp/index.html) |
| `#000000` | Manifest `theme_color` | [Vite configuration](packages/webapp/vite.config.ts) |
| `#eee` | Manifest `background_color` (splash screen) | Same file |
| `#222` | Static loader background | [index.html](packages/webapp/index.html) |
| zinc-900 | App background after load | `<body class="bg-gray-900">` |

The manifest sets `display: fullscreen` and `orientation: any`.
An installed app hides the browser chrome.

## Typography

The app sets no font family. Tailwind 4 preflight applies its default
`--font-sans` stack: `-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto,
"Helvetica Neue", "Noto Sans", Arial, sans-serif` plus emoji fonts.
Two exceptions exist. The static loader uses `Verdana, Arial`. Leaflet sets
`"Helvetica Neue", Arial, Helvetica, sans-serif` inside the map.

| Size | Value | Use |
| --- | --- | --- |
| `text-sm` | 0.875rem | Video duration badge, scrollbar dates, recent and used tags, search error |
| base | 1rem, line height 24px | Navigation labels, dialog title, details text, list rows |
| `text-xl` | 1.25rem | Page headings on Years and Tags, "Media Details" |
| `md:text-2xl` | 1.5rem | Viewer overlay icons at `md` and wider |

No component sets a font weight. Preflight resets heading size and weight,
so `<h1>` to `<h3>` look like body text unless a class sets `text-xl`.
The tag help text uses `<i class="text-gray-200">` for key names.
Suggestion matches use `not-italic underline`.

## Spacing and shape

Tailwind's spacing unit is `0.25rem`. The common steps are `gap-2` (0.5rem),
`px-2 py-1` for chips, `px-2 py-2` for navigation items, and `p-4` for panels.

| Shape | Value | Use |
| --- | --- | --- |
| `rounded` | 0.25rem | Buttons, chips, inputs, viewer controls |
| `rounded-md` | 0.375rem | Tag dialog panel |
| `rounded-full` | Pill | Map cluster count |
| `shadow` | Small two-layer shadow | Navigation items |
| `shadow-md` | Medium shadow | Map cluster count |

Borders are 1px. The interface has no gradients and no elevation scale beyond these two shadows.

## Media stream layout

[fluent.ts](packages/webapp/src/list/fluent.ts) builds justified rows.
Each row has one height. Each tile keeps its aspect ratio.
The algorithm adds entries until the row is wider than the viewport.
It then scales the row down to fit. A row of portrait-average entries targets the portrait height.

[List](packages/webapp/src/list/List.tsx) passes these heights in CSS pixels:

| Layout | `minHeight` | `maxHeight` | `maxPotraitHeight` |
| --- | --- | --- | --- |
| Desktop (≥1280px) | 120 | 200 | 280 |
| Mobile (<1280px) | 75 | 110 | 185 |

The gap between rows and between tiles is 8px. Each row has 4px padding.
The last row keeps its target height and does not stretch to full width.
Tiles use `object-cover`. The preview width is the tile width times `devicePixelRatio`.
[VirtualScroll](packages/webapp/src/list/VirtualScroll.tsx) renders two rows above and five rows below the viewport.

Video tiles show a badge at `bottom-2 right-2`: play icon, duration, `text-sm text-gray-100 bg-gray-900`.
At `lg` and wider the badge is `bg-gray-900/60` until hover.

The [date scrollbar](packages/webapp/src/list/scrollbar/index.tsx) is fixed to the right edge below the 48px navigation bar:

- Thumb: `bg-gray-800 rounded` with up and down chevron buttons, `px-2 py-1`.
- Date bubble beside the thumb during fast scrolls: `bg-gray-800/90 px-4 py-2`.
- Date overview while dragging: a `w-36` (9rem) column, `bg-gray-900/50`, with `text-sm text-gray-400` labels on `bg-gray-800/70`.

## Iconography

All interface icons come from Font Awesome free-solid through `@fortawesome/react-fontawesome`.
Icons take `1em`, so they follow the text size. The viewer uses `md:text-2xl`. The video badge uses `size="sm"`.

| Area | Icons |
| --- | --- |
| [View navigation](packages/webapp/src/navbar/ViewNavBar.tsx) | Collections `faImages`, Show All `faGlobe`, Years `faClock`, Videos `faPlay`, Edit `faPen`, Tags `faTags`, Map `faMap`, Search `faSearch` |
| [Edit navigation](packages/webapp/src/navbar/EditNavBar.tsx) | Back `faArrowLeft`, Reset all `faUndo`, All `faFolder`, invert `faExchangeAlt`, View selected `faEye`, Edit N `faCheck` |
| [Viewer](packages/webapp/src/single/MediaNav.tsx) | Close `faXmark`, previous/next `faChevronLeft`/`faChevronRight`, stream `faTh`, map `faMap`, similar `faSeedling`, chronology `faClock`, annotations `faUsersViewfinder`, details `faInfo` |
| [Details](packages/webapp/src/single/Details.tsx) | `faIdCard`, `faCalendar`, `faFolder`, `faMapPin`, `faNewspaper`, `faTags`, `faCamera`, `faShapes`, `faUser`, `faShareNodes` |
| [Tag dialog](packages/webapp/src/dialog/tag-dialog.tsx) | `faCaretDown`/`faCaretUp`, `faXmark`, `faQuestionCircle`, chip `faPlus`/`faMinus`/`faTimes` |

The logo is a house outline that contains a looped figure. It uses strokes only:
`viewBox="0 0 12.7 12.7"`, `stroke-width: 0.53`, round caps and joins.
[logo.svg](packages/webapp/public/logo.svg) uses a black stroke.
The PWA icons are [favicon.ico](packages/webapp/public/favicon.ico),
[logo192.png](packages/webapp/public/logo192.png), and [logo512.png](packages/webapp/public/logo512.png).

## Components

### Navigation bar

[NavBar](packages/webapp/src/navbar/NavBar.tsx) is `sticky top-0 z-10 bg-gray-800 h-12` (48px).
Actions sit on the left with `space-x-2`. Search sits on the right.

[NavItem](packages/webapp/src/navbar/NavItem.tsx) is the shared navigation button:

| State | Classes |
| --- | --- |
| Idle | `px-2 py-2 rounded shadow text-gray-500` |
| Hover | `bg-gray-700 text-gray-300` |
| Pressed | `bg-gray-600 text-gray-200` |
| Disabled | `text-gray-700`, transparent border, `hover:border-gray-600`, `cursor-not-allowed` |

Below `md` the label is hidden (`max-md:hidden`) and only the icon shows.
An item can show a short `smText` label below `md`; Edit N shows only the count.
The search field is a bordered group: a transparent input with placeholder `Search...`
and a `bg-gray-700` search button on its right.
Below 1280px, the search field collapses to the search button. A tap expands it with a back arrow.

### Buttons

| Kind | Classes | Example |
| --- | --- | --- |
| Primary | `px-4 py-2 border rounded bg-primary-400 border-primary-700` | Add Tags, Save Tags |
| Secondary | `px-4 py-2 text-gray-300 bg-transparent hover:bg-gray-500` | Cancel |
| Outline | `px-2 py-1 border border-gray-700 text-gray-500 hover:bg-gray-700` | Edit tags, Share media |
| Inline search link | `text-gray-300 rounded hover:bg-gray-600` | Details values |
| Icon only | `w-8 h-8 rounded hover:bg-gray-700` | Dialog collapse and close |
| Viewer overlay | `w-8 h-8 md:w-12 md:h-12 rounded bg-gray-400/60 md:bg-gray-400/70`, icon `text-gray-800` | Viewer controls |

The dialog footer uses `flex-row-reverse`, so the primary action is on the right.

### Chips and tags

- Details tag: `px-2 py-1 text-gray-300 bg-gray-800 rounded`. A click starts a tag search.
- Dialog chip: `bg-gray-700` with a trailing `faTimes` remove button. In bulk mode a leading
  `faPlus` or `faMinus` shows the operation. A removal chip is `bg-danger-600`.
- Recent and used tags: `px-2 py-1 text-sm bg-gray-700 rounded`. Used tags add a `x<count>` suffix in `text-gray-500`.
- Suggestion list: `bg-gray-800 border border-gray-300 rounded-t-none`. The active row is `bg-gray-700`.

### Dialogs

The [tag dialog](packages/webapp/src/dialog/tag-dialog.tsx) is the only dialog.

| Part | Classes |
| --- | --- |
| Layer | `fixed inset-0 z-30`, centered with `p-2` |
| Backdrop | `bg-gray-700/50` |
| Panel | `w-[40rem] max-w-full max-h-full bg-gray-800 border border-gray-950 rounded-md` |
| Header | `p-4`, title `text-gray-300`, collapse and close icon buttons |
| Body | `p-4 pt-0 overflow-y-auto` |
| Footer | `bg-gray-700 px-4 py-2 gap-4` |
| Help panel | `p-4 border rounded bg-info-800 border-info-900` |

### Viewer chrome

[MediaView](packages/webapp/src/single/MediaView.tsx) fills `w-screen h-dvh` on the page background.
[MediaNav](packages/webapp/src/single/MediaNav.tsx) places controls in three groups:

- Close at `top-4 right-4`, with a transparent background.
- Previous and next at `left-4` and `right-4`, centered vertically.
- Action row at `bottom-4`, centered, `gap-2`.

At `md` and wider the controls rest at `opacity-40` and go to full opacity on hover.
Below `md` they stay at full opacity.
[MediaViewImage](packages/webapp/src/single/MediaViewImage.tsx) stacks a small preview under the full image. Both use `object-contain`.
[MediaViewVideo](packages/webapp/src/single/MediaViewVideo.tsx) uses native controls.
Its gesture layer stops at `bottom-14` (`md:bottom-18`) to leave the control strip free.

The [details panel](packages/webapp/src/single/Details.tsx) is `md:w-90` (22.5rem, 360px) beside the media.
Below `md` it sits under the media, which takes `h-1/2`.
Each detail row has a `w-8` icon column in `text-gray-300`. Rows are separated by `gap-6`.

[Annotations](packages/webapp/src/single/MediaAnnotations.tsx) draw 1px rounded boxes over the image.
The label sits in the top-left corner and fills with the box color on hover.

### Lists, map, and collections

Years and Tags use the same row pattern: `h2` at `m-4 text-xl text-gray-400`, then bordered rows
with `p-4 text-gray-500` links that turn `text-gray-300 bg-gray-700` on hover.

The [map](packages/webapp/src/map/Map.tsx) keeps Leaflet's own light popup style.
[Entry markers](packages/webapp/src/map/EntryMarker.tsx) are thumbnails with a 64px longest side.
Popup images have a 320px longest side.
[Cluster markers](packages/webapp/src/map/ClusterMarker.tsx) are pills:
`px-2 py-1 bg-gray-700 border border-gray-800 shadow-md rounded-full text-gray-300`.
A cluster popup is `w-64` with `w-16 h-16 p-1` thumbnails.

The [collection screens](packages/webapp/src/collections/Collections.tsx) use only `p-4 space-y-4`.
They have no navigation bar and no color classes. Controls use browser defaults.
The [player](packages/webapp/src/collections/CollectionPlayer.tsx) limits images to `max-h-[70vh]`.

### Loading

[index.html](packages/webapp/index.html) shows a static loader before JavaScript runs:
the logo on `#222`, 128px wide, or 192px at 720px and wider, with
"Reveries is loading..." in `#999`.
[AppLoading](packages/webapp/src/init/AppLoading.tsx) reuses that markup while plugins load.
It shows zero to three dots and adds one each second. The dots toggle `visibility`, so the text width stays fixed.
On failure the logo stroke turns `#dc2626`, the stroke animation stops, and a `text-red-600` heading appears.

## Motion

The only animations are on the loader logo. Both run `1.5s ease-in-out infinite alternate`:

- `glowing`: path stroke from `#666` to `#ccc`, while the icon has the `-glowing` class.
- `shadow-glow`: `drop-shadow` from `2px #222` to `6px rgba(101, 248, 180, .7)`, always.

No component uses Tailwind `transition`, `animate-*`, or `duration-*` classes.
Hover, selection, dialog open, and details toggle change at once.
Zoom and pan in [Zoomable](packages/webapp/src/single/Zoomable.tsx) set a CSS `transform` with no transition.
Returning from the viewer jumps to the last row with `window.scrollTo`.

## Responsive behavior

| Threshold | Mechanism | Effect |
| --- | --- | --- |
| 640px (`sm`, 40rem) | `max-sm:hidden` | Years hides the words "images" and "videos" |
| 720px | Media query in [index.html](packages/webapp/index.html) | Loader logo grows from 128px to 192px |
| 768px (`md`, 48rem) | `md:` and `max-md:` | Navigation labels show; viewer controls grow and dim; details move beside the media |
| 1024px (`lg`, 64rem) | `lg:` | Video badge becomes translucent |
| 1280px | [useDeviceType](packages/webapp/src/utils/useDeviceType.ts) in JavaScript | Desktop navigation bar and desktop row heights |

The 1280px threshold reads `document.documentElement.clientWidth`.
Between 768px and 1279px the app shows navigation labels, a collapsed search button,
mobile row heights, and the side details panel.
The viewer uses `h-dvh`. The map uses `h-screen`. The static loader uses `100vh`.

## Touch targets

| Control | Size (CSS px) |
| --- | --- |
| Navigation item, icon only (<768px) | 36 × 32 |
| Navigation item, with label | 72–122 × 40 |
| Search button | 44 × 32 |
| Scrollbar page buttons | 36 × 32 |
| Viewer controls | 32 × 32 below `md`, 48 × 48 at `md` and wider |
| Tag dialog icon buttons | 32 × 32 |
| Details close, tag help | 24 × 24 |
| Mobile tiles at 390px | About 108–208 × 78–109 |

On a 390px phone, every navigation and viewer control is 32px tall.
That meets the 24px minimum of [WCAG 2.2 SC 2.5.8](https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html)
and is below the 44px of [SC 2.5.5](https://www.w3.org/WAI/WCAG22/Understanding/target-size-enhanced.html).
Tiles accept tap and long press. A tap after more than 10px of vertical scroll does nothing.

## Inconsistencies

These are genuine quirks of the current source. They are recorded, not fixed.

| Quirk | Effect | Source |
| --- | --- | --- |
| `info-50` to `info-950` refer to themselves | `bg-info-800`, `border-info-900`, `text-info-950` resolve to nothing. The help panel has no fill and a black close icon | [App.css](packages/webapp/src/App.css), [help](packages/webapp/src/dialog/tag-dialog-help.tsx) |
| Body has no text color | Text without a `text-*` class is black on zinc-900. Collection screens and the primary button label show this | [index.html](packages/webapp/index.html), [Collections](packages/webapp/src/collections/Collections.tsx) |
| Errors use raw `red-300` and `red-600`, not `danger` | Two red families for one meaning | [SearchInput](packages/webapp/src/navbar/SearchInput.tsx), [AppLoading](packages/webapp/src/init/AppLoading.tsx) |
| Annotations use raw `pink` and `green` | Colors outside the theme | [MediaAnnotations](packages/webapp/src/single/MediaAnnotations.tsx) |
| Loader uses hex values and a mint glow | `#222`, `#999`, `#aaa`, `rgba(101, 248, 180, .7)` sit outside the zinc and teal tokens | [index.html](packages/webapp/index.html) |
| Theme colors disagree | Meta `#909090`, manifest `#000000`, splash `#eee`, loader `#222`, body zinc-900 | [index.html](packages/webapp/index.html), [Vite configuration](packages/webapp/vite.config.ts) |
| Loader `.icon.-glowing-l` and `shadow-glow-l` | Defined, never applied | [index.html](packages/webapp/index.html) |
| Scrollbar `{hidden: !visible}` receives a string | The thumb never hides. `partial` and `hidden` look like `full` | [ScrollbarHandle](packages/webapp/src/list/scrollbar/ScrollbarHandle.tsx) |
| `NAV_HEIGHT = 44` | The bar is 48px (`h-12`). The scrollbar page height is 4px too large | [List](packages/webapp/src/list/List.tsx) |
| Tile fallback `backgroundColor: 'inherited'` | Not a CSS value; the browser ignores it | [FluentList](packages/webapp/src/list/FluentList.tsx) |
| Classes that do not exist: `item-center`, `border-bg-gray-700`, `max-dvh`, `link` | No styles apply. The tag input border takes the black text color | [FluentList](packages/webapp/src/list/FluentList.tsx), [tag input](packages/webapp/src/dialog/tag-input.tsx), [tag dialog](packages/webapp/src/dialog/tag-dialog.tsx), [ClusterMarker](packages/webapp/src/map/ClusterMarker.tsx) |
| Two layout thresholds | Navigation and row heights switch at 1280px; labels and viewer layout switch at 768px | [useDeviceType](packages/webapp/src/utils/useDeviceType.ts), [NavItem](packages/webapp/src/navbar/NavItem.tsx) |
| `--vh` custom property | Set on resize, read by nothing | [App.ts](packages/webapp/src/App.ts) |
| Map uses `h-screen mt-12` | The map extends 48px below the viewport | [Map](packages/webapp/src/map/Map.tsx) |
| Details close icon is `text-gray-700` on zinc-900 | Low contrast at rest | [Details](packages/webapp/src/single/Details.tsx) |
| Label case varies | "Show All" and "Reset all"; "invert" is lower case | [ViewNavBar](packages/webapp/src/navbar/ViewNavBar.tsx), [EditNavBar](packages/webapp/src/navbar/EditNavBar.tsx) |
