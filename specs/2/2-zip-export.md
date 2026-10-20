---
status: draft
---

# Zip export

A zip export is one archive, written while it streams, of the files one
query result lets the requesting user download.

## Problem

The viewer downloads one original at a time from a downloadable source
(`go/cmd/reveries/sources.go:10-50`, `packages/webapp/src/navbar/Menu.tsx:44`).
The owner wants a section, a year, a trip, a folder or a search as one zip,
and wants to share that zip by link the way a photo is shared. A section is
a query (ARCHITECTURE.md, Query paths: the complete ready `query`; `go/cmd/reveries/suggest.go:19`),
what a user may see is their filter
([ARCHITECTURE.md](../../ARCHITECTURE.md#the-users-filter-is-the-permission-on-every-route)), and a
share is a query with an audience ([spec 2/1](1-share-links.md)); the
archive is what remains.

The repository has no archive code. The `zip` identifiers in
`go/internal/server/http_middleware.go:55` are compress/gzip response
compression (`go/internal/server/http_middleware.go:5`).

## Approach

The zip is built on request and streamed, never stored. archive/zip writes
each member with the `Store` method, because JPEG, HEIC and MP4 do not
compress, so the cost is one read and a CRC-32 per byte and the memory is one
copy buffer. The writer switches to ZIP64 on its own past 4 GiB or 65,535
members. A stored zip would double the originals on disk, go stale on every
database or event reload and need a purge; the catalogue's per-file `size`
(`go/internal/database/build.go:911`) gives the total before the first byte,
so a stored copy buys only a resumable download, which is the smaller thing
not built.

What goes in: for each entry of the result, the original when its source is
downloadable (`go/internal/server/sources.go:33-45`), else the largest image
preview (`previewSize`, `go/cmd/reveries/search.go:167`; 1920 is the largest
default, `go/internal/extractor/pipeline.go:236`), and for a video without a
downloadable original its video preview. An entry with neither, such as a
failed extraction, adds no member. A zip holds exactly what the same user
fetches one by one under the same gate and the same filter; it grants
nothing, and it cannot reach a file that the filter hides, because every
member comes from a queried entry.

## Route (proposed)

| Request | Behavior |
| --- | --- |
| `GET /api/zip?q=<query>&name=<file name>` | Runs `q` through the request's filter as `/api/search.json` does, decides every member, then streams application/zip as `attachment; filename="<name>.zip"`. `name` is optional, kept to `[A-Za-z0-9 ._-]`, default `photos` |
| `GET /share/{token}/api/zip` | The same under a share link: the share's effective query of spec 2/1 applies as on every route under the prefix, and `q` is optional, defaulting to the share's query |

Before the first byte every member is stated and stat-ed: an empty result is
404, and a file the catalogue names that the disk lacks is 500 naming the
entry id and filename, so a moved source is one loud answer instead of a
silent hole. After the first byte a read error ends the connection and the
client sees a truncated file; the status is already sent and nothing hides
that.

Member paths: an original is `<index name>/<filename>` as the catalogue
records it (`go/internal/database/build.go:908-913`), unique within a source;
a preview is the same path with `.jpg` or `.mp4` appended, so a `.CR2` name
never holds JPEG bytes. Member order is the query order.

Cut: a `maxBytes` bound. A user downloads what their filter shows, which they
can fetch today one file at a time; a bound would be a new key for no case
that exists.

## Browser (proposed)

Download zip joins the Actions of a `/photos?q=` list and of a section share
page as a plain `<a href="api/zip?q=..." download>`; the viewer keeps
Download original. A zip is shared by sharing its query: the share link of
spec 2/1 on a section carries Download zip, so there is no second share. It is
a few hundred bytes of the 450,000-byte budget at 446,393
(`specs/2/5-server-owned-search.md:135`), measured by `scripts/webapp-size.sh`.

## Cost

A 10,000-photo section of 5 MB originals is 50 GB: the server reads it once
at disk speed and sends it at line speed, one goroutine, one buffer. The
request stays inside `http.Server`, which has `ReadHeaderTimeout` only
(`go/cmd/reveries/main.go:267`), so nothing cuts a long stream. 10,000 `stat`
calls before the first byte are tens of milliseconds. CRC-32 at memory speed
is the only CPU. Concurrent zips multiply that; there is no concurrency cap,
the same exposure `/files/` has today.

## Acceptance

1. A zip of a query over a downloadable source and a non-downloadable one
   holds originals for the first and previews for the second, in query order,
   with the stated paths, and `unzip -t` passes.
2. A filtered user's zip holds no hidden entry; the same query under a share
   prefix holds only the share's entries.
3. A catalogued file missing on disk is 500 naming the entry before any byte;
   an entry with no original and no preview is absent without error.
4. A result past 65,535 members or 4 GiB opens with `unzip` and Go's reader,
   with synthetic sizes in the test, not real files.

## Unverified

- The ZIP64 switch of archive/zip in the Go 1.27.2 toolchain of
  `go/go.mod:3`; the host runs 1.25.5. Probe: acceptance 4 on the build
  toolchain.
- CRC-32 and copy throughput on the gallery host under the 512 MiB limit.
  Probe: a benchmark of `zip.Writer` with `Store` over 1 GB of fixture bytes.

## Code pointers

- `go/cmd/reveries/sources.go`, `go/internal/server/sources.go` — downloadable
  sources and the file resolution the members reuse.
- `go/cmd/reveries/main.go` — `handleFiles` and `routes()`: where the route
  mounts.
- `go/cmd/reveries/search.go` — `previewSize`: the preview order the fallback
  reuses.
- `go/internal/server/serve_file.go` — `OpenRegularFileInRoot`: the open that
  keeps a member inside its root.
- `packages/webapp/src/navbar/Menu.tsx` — Download original; Download zip sits
  beside it.
- `specs/2/1-share-links.md` — the prefix the shared zip serves under.
