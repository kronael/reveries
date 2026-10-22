---
status: planned
---

# Zip export

A zip export streams one query result as a stored zip of downloadable originals under the requester's filter.

## Problem

The viewer downloads one original at a time from a downloadable source
(`go/cmd/reveries/sources.go:11-72`). The owner wants an album as one download,
including for the read-only user of an [album link](1-share-links.md).
The user's filter already gates file access (`go/cmd/reveries/sources.go:38-55`).

Searching `go/cmd/reveries` and `go/internal/server` for `/api/zip` and
the Go archive/zip package finds no archive endpoint. Unknown API requests use the catch-all
at `go/cmd/reveries/main.go:592-593`.

## Approach

Build the zip on request and write it while it streams, without keeping an
archive on disk. Use stored members without compression, because JPEG, HEIC
and MP4 do not shrink. Every member is an original the requester can download
individually; the zip grants no additional access.

## Route and members (proposed)

`GET /api/zip?q=<query>` sits inside the gate before the API catch-all
(`go/cmd/reveries/main.go:592-593`). Any signed-in user can use it, including a
share user. It runs the complete query result through the requester's filter
using the search query path (`go/cmd/reveries/search.go:77-88`).

For each result entry, in query order, include each `files` item whose `index`
names a source in `gallery.sources`. That list contains the downloadable
sources (`go/internal/server/sources.go:33-46`). Each member is
`<index>/<filename>`, with its original bytes and file modification time.
Files from non-downloadable sources contribute no member; there is no preview
fallback.

Before sending success headers or zip bytes, open and close every member with
`server.OpenRegularFileInRoot` (`go/internal/server/serve_file.go:29-45`). No
members returns 404 with "No downloadable photos". An open failure returns 500
with "File <filename> of <entry id> is missing" and no zip bytes.

The successful response carries:

- `Content-Type: application/zip`
- `Content-Disposition: attachment; filename="photos.zip"`
- `Cache-Control: <cacheScope>, no-store`, using the requester's cache scope
  (`go/cmd/reveries/sources.go:68`).

Each member uses `zip.Store`. A read error after streaming starts ends the
response and logs through `gallery.errorf`; the client receives a truncated
archive.

## Browser link (proposed)

A `/photos?q=` list's Actions menu offers Download album after Select photos
(`packages/webapp/src/navbar/Menu.tsx:36-42`). It appears when the list has
results and the gallery has a downloadable source, using the existing download
availability check without a new fetch. The link is a plain anchor with
`download` and a relative `api/zip?` URL whose `q` is the list query encoded by
`URLSearchParams`.

An album link opens that list. Home, the viewer and `/share/<entry id>` pages
do not offer Download album.

## Acceptance

1. A source named `photos` holds downloadable `a.jpg` and `b.jpg`; another,
   non-downloadable source holds `c.jpg`. A user filtered to hide `b.jpg` gets
   exactly "photos/a.jpg", with matching bytes and method Store. An unfiltered
   user gets `a.jpg` and `b.jpg`, never `c.jpg`, in query order.
2. A query with no downloadable members returns 404. Removing `a.jpg` from disk
   returns 500 naming the file and entry before any zip bytes.
3. On `/photos?q=tag%3Asummer` with results and a downloadable source, Actions
   contains Download album with an `href` ending in `api/zip?q=tag%3Asummer`.
   Without a downloadable source the link is absent.
