---
status: draft
---

# HTML fragments

## Problem

The browser renders JSON from the search, suggestion and entry routes
([ARCHITECTURE.md](../../ARCHITECTURE.md#http-server)). It ships
React, `react-dom`, `react-router-dom`, and a JSON-to-DOM layer inside the size
budget of `scripts/webapp-size.sh`. The owner's direction: after the feature
phases 1 to 3, the browser renders mostly non-reactive server HTML with htmx.

## Approach

The server renders HTML fragments from the projections of those routes: the
search page, the suggestions, and the entry. The JSON routes stay for MCP and API clients. Each fragment route is a sibling of its JSON route and
renders the same data with Go `html/template` beside
`go/internal/server/webapp.go`: the stream page and its next rows, the
suggestion rows, the Tag, Places, and Journeys panels, the slideshow, and the
viewer with its Details column.

htmx attributes carry the interaction: `hx-get` with `hx-trigger="revealed"`
on the last row pages, `hx-get` with a delayed `input changed` trigger fills
the suggestions, `hx-target` swaps the panel slot, `hx-post` on a tag chip
sends the event, the htmx SSE extension resets the stream on a server
message, and a slideshow item loads the next with `hx-trigger="load
delay:<seconds>s"`.

What it replaces: React, `react-dom`, `react-router-dom`, `react-leaflet`,
the Vite build of the application, and the component tests. Leaflet stays as
a plain script for the Places panel. Browser behavior is proven by the
Playwright flows alone.

The hand-written script keeps the viewer gestures and the map bounds of the
Places panel only: swipe, pinch, pan, double tap, wheel zoom, the video
overlay, the keyboard shortcuts, and the bounds query on a map move. Its
bound is 500 lines of plain JavaScript and 16 KB minified, with no bundler.
htmx is one pinned file of about 48 KB. `scripts/webapp-size.sh`
measures the script and fails over the bound.

The owner approved this direction on 2026-10-12. Execution remains outside the
current redesign scope, and the spec stays draft. React remains the frontend
required by `CLAUDE.md` until that separate work begins.

## Code pointers

- `go/cmd/reveries/search.go`, `suggest.go`, `entry.go` — the projections the fragments render.
- `go/internal/server/webapp.go` — the index HTML; template rendering lives
  beside it.
- `packages/webapp/src/single/Zoomable.tsx`,
  `packages/webapp/src/single/MediaView.tsx`,
  `packages/webapp/src/single/MediaViewVideo.tsx` — the behaviors the
  remaining script keeps.
