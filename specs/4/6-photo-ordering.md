---
status: planned
---

# Photo ordering

Photo ordering arranges a gallery list by photo date, file name, modification time, or
file status change time.

## The photo list needs an order people can choose

`order by` accepts `date`, `updated`, `duration`, `width`, `height`, `filesize`,
`random`, and `count(...)`. `date` uses the first usable EXIF date or the indexed
modification time. The webapp accepts query text, but its list toolbar offers no sort
control. The database already knows each file name. Its source index also records three
file times, two of which the query needs. `go/internal/query/order_by.go:60-103`
`go/internal/database/build.go:315-357` `go/internal/database/build.go:891-897`
`go/internal/index/index.go:31-45` `packages/webapp/src/navbar/NavBar.tsx:23-45`
`packages/webapp/src/gallery.browser.test.tsx:107-109`

HomeGallery uses the same four EXIF date keys and falls back to index mtime. It writes
the five file fields through `filename`. Its core query keys match the list above.
[Upstream date mapping](https://github.com/xemle/home-gallery/blob/0272ea7d04133d9c02ad6fa93c41b83db654084d/packages/database/src/media/date.js#L39-L58)
[Index fallback](https://github.com/xemle/home-gallery/blob/0272ea7d04133d9c02ad6fa93c41b83db654084d/packages/database/src/stream/map-database-entry.js#L4-L14)
[Media mapping](https://github.com/xemle/home-gallery/blob/0272ea7d04133d9c02ad6fa93c41b83db654084d/packages/database/src/media/map-media.js#L21-L35)
[File mapping](https://github.com/xemle/home-gallery/blob/0272ea7d04133d9c02ad6fa93c41b83db654084d/packages/database/src/media/files.js)
[Order keys](https://github.com/xemle/home-gallery/blob/0272ea7d04133d9c02ad6fa93c41b83db654084d/packages/query/src/query/order-by.js)

## Where it fits

```text
┌──────────────┐     ┌─────────────────────┐
│ Source index ├────►│ Catalogue (changed) │
└──────────────┘     └──────────┬──────────┘
                                │
                     ┌──────────▼──────────┐
                     │ Query sort (changed)│
                     └──────────┬──────────┘
                                │
                     ┌──────────▼──────────┐
                     │ Photo list          │
                     │ Sort by (new)       │
                     └─────────────────────┘
```

### Module map

```yaml
- path: go/internal/database/build.go (changed)
  job: Copy indexed times to every catalogue file record.
  names: ["files[]: id, index, type, size, filename, mtimeMs, ctimeMs", orderedFile]
  never: Read source files from the query path.
- path: go/internal/query/order_by.go (changed)
  job: Order entries by date or primary file in the existing query sort.
  names: [assembleOrderKey, assembleOrderBy, sortDate, Basename, ToLower]
  never: Inspect later files when the primary file lacks a value.
- path: go/internal/query/ast.go (changed)
  job: Carry the authored order clause offset on its node.
  names: ["Node.Offset: int (UTF-16, in memory only)"]
  never: Serialize Offset in the AST JSON.
- path: go/internal/query/grammar.go (changed)
  job: Copy the order token offset to the order clause node.
  names: [orderBy, orderExpression, orderExpressionDirection]
  never: Introduce a new order clause grammar.
- path: go/cmd/reveries/list_name.go (changed)
  job: Supply the explicit order offset from the same parse that names the list.
  names: ["listName(text) -> title, nameable, order offset or nil"]
  never: Find a clause inside a quoted term.
- path: go/cmd/reveries/search.go (changed)
  job: Return the authored clause position and selected order with each page.
  names: [searchGenerationPage, "searchPage.OrderBy", "searchOrder: start, key?, direction?"]
  never: Return file times on thin items.
- path: go/cmd/reveries/bootstrap.go (unchanged)
  job: Answer the `q` parameter only. A `/search/<query>` reload bootstraps the empty query; `usePage` ignores it because `searchQuery` differs and fetches the path query as JSON, which carries `orderBy`.
  never: Parse the Search path query in the bootstrap.
- path: packages/webapp/src/api/models.ts (changed)
  job: Declare the search page order fields.
  names: ["Page.orderBy: {start, key?, direction?}"]
  never: Put sort fields on Item.
- path: packages/webapp/src/api/usePage.ts (changed)
  job: Identify which URL query the displayed page answers.
  names: [usePage, pageQuery]
  never: Apply a browser sort.
- path: packages/webapp/src/navbar/NavBar.tsx (changed)
  job: Offer Sort by and navigate with the edited query.
  names: [NavBar, photosPath, searchPath]
  never: Read or write a sort preference outside the URL.
- path: go/internal/database/build_test.go (changed)
  job: Check file field order, index and journal inputs, and stable rebuilds.
  names: [TestBuildCreatesStableDatabaseFromIndexAndStorage, TestBuildProjectsJournalWithoutMutatingIndex]
  never: Require live originals to backfill a catalogue from its index.
- path: go/internal/query/assemble_test.go (changed)
  job: Assert ordering through parse, assemble, filter and sort.
  names: [TestAssembleOrdering]
  never: Derive expected IDs from the comparator.
- path: go/internal/query/search_performance_test.go (changed)
  job: Check legacy date comparison behavior where chronology still agrees.
  names: [TestDateSortMatchesGenericSort]
  never: Use the legacy comparator as the oracle for date ties or missing dates.
- path: go/internal/query/entry_metadata_test.go (changed)
  job: Compare date ordering with and without prepared metadata.
  names: [TestPreparedEntryPreservesDateComparisons]
  never: Require a different order for prepared entries.
- path: go/cmd/reveries/list_name_test.go (changed)
  job: Pin the raw query offset and keep list naming behavior.
  names: [listName]
  never: Infer a clause position from rendered text.
- path: go/cmd/reveries/search_test.go (changed)
  job: Assert explicit clause metadata, visibility and ordered page boundaries.
  names: [TestSearchPagesUseDateOrderAndAlignedAround, TestSearchAndEntryEnforceVisibility]
  never: Read originals while serving a page.
- path: packages/webapp/src/gallery.browser.test.tsx (changed)
  job: Drive the control through normal gallery navigation.
  names: ["getByRole('combobox', {name: 'Sort by'})"]
  never: Assert order from a client-side sort.
- path: QUERIES.md (changed)
  job: Describe the new order keys and the meaning of date.
  names: [date, filename, mtime, ctime]
  never: Define a second way to express the same order.
```

## File times travel with the source file

```text
┌──────────────┐   indexed ms   ┌───────────────────────┐
│ Index entry  ├───────────────►│ files[] (changed)     │
└──────────────┘                │ mtimeMs, ctimeMs (new) │
                                └───────────────────────┘
```

`go/internal/database/build.go:891-897`

```go
func orderedFile(item galleryindex.Entry, indexName, mediaType string) *common.JSObject {
	return &common.JSObject{Properties: []common.Property{
		{Name: "id", Value: item.SHA1Sum}, {Name: "index", Value: indexName},
		{Name: "type", Value: mediaType}, {Name: "size", Value: item.Size},
		{Name: "filename", Value: filepath.ToSlash(item.Filename)},
	}}
}
```

Proposed file record with both times present.

```json
{
  "id": "0123456789abcdef0123456789abcdef01234567",
  "index": "photos",
  "type": "image",
  "size": 1024,
  "filename": "holiday/IMG_0001.jpg",
  "mtimeMs": 1609372800123.5,
  "ctimeMs": 1735689600456.25
}
```

Append `mtimeMs` then `ctimeMs` after `filename`. Use the index values as JSON numbers
in milliseconds since the Unix epoch, with their fractional precision. Store the indexed
`mtimeMs`, including epoch zero. Omit `ctimeMs` when the index supplies zero as its
missing value. Each record gets its own timestamps, including duplicates and sidecars.
Keep the existing primary file at `files[0]`, the record for the primary media of the
first grouped copy. `go/internal/database/build.go:112-139`
`go/internal/database/build.go:315-331` `go/internal/index/index.go:438-477`

On Linux, ctime changes when the file's status changes, for example on `chmod`. Mtime
records content modification. Birthtime is the file instance's creation time where the
filesystem supports it. The current index can substitute ctime for birthtime and does so
on the Linux arm64 build. Reserve a creation-time order for a source that distinguishes
genuine birthtime from missing birthtime. [Linux statx](https://man7.org/linux/man-pages/man2/statx.2.html)
`go/internal/index/index.go:462-473` `go/internal/index/birthtime_linux_amd64.go:50-69`
`go/internal/index/birthtime_other.go:1-7`

The home-gallery/database@1.3.0 envelope, gzip, top-level entry property order, IDs,
`updated`, and catalogue order keep their contracts. The builder includes the new fields
in the normal entry hash and uses its regular publication path. `database create`
backfills from the existing indices and extraction storage. A normal import or journal
build refreshes the values when the index publishes them, with the configured index
matcher still in effect. Existing catalogues can serve immediately. A file without a
timestamp field sorts as missing for that key. `go/internal/database/build.go:77-109`
`go/internal/database/build.go:141-208` `go/internal/index/index.go:515-547`
`go/internal/index/index.go:648-664`

HomeGallery readers accept the same database type and parse whole entries as JSON. The
nested fields leave the stream reader's entry prefix intact. HomeGallery can read the
extra properties. Its own rebuild emits its own file shape and its own queries use its
supported keys. Verify compatibility against the pinned reader using a rebuilt fixture.
[HomeGallery migration](https://github.com/xemle/home-gallery/blob/0272ea7d04133d9c02ad6fa93c41b83db654084d/packages/database/src/database/migrate.js)
[HomeGallery stream reader](https://github.com/xemle/home-gallery/blob/0272ea7d04133d9c02ad6fa93c41b83db654084d/packages/database/src/database/read-database-stream.js#L157-L202)

## `order by` sorts the full result

```text
┌──────────────────┐     ┌──────────────────────┐     ┌─────────────┐
│ Filtered entries ├────►│ Order key (changed)  ├────►│ Page window │
└──────────────────┘     └──────────────────────┘     └─────────────┘
```

`go/internal/query/order_by.go:62-70`

```go
switch key {
case "date", "updated", "duration", "width", "height":
	node.Score = func(entry *Entry) any { return entry.field(key) }
	node.Direction = orderDescending
case "filesize":
	node.Score = firstFileSize
	node.Direction = orderDescending
case "random":
	node.Sort = shuffle
```

Proposed clauses in the existing grammar.

```text
order by date desc
tag:holiday order by filename asc
path:"holiday/2020" order by mtime desc
order by ctime asc
```

| Key | Sort by | Direction when omitted |
| --- | --- | --- |
| `date` | Stored photo date | `desc` |
| `filename` | Primary file basename including extension | `asc` |
| `mtime` | Primary file `mtimeMs` | `desc` |
| `ctime` | Primary file `ctimeMs` | `desc` |

Every row accepts `asc` and `desc`. Use `Basename` and `ToLower` for the file name.
Compare the result in lexical UTF-16 order, so `IMG_10.jpg` precedes `IMG_2.jpg` in
ascending order. Compare the file times numerically. For `date`, compare nonempty stored
strings in the existing chronological string order. Missing primary values sort last in
either direction. A timestamp field counts as present if it is a finite JSON number. A
date or basename counts as present if it is a nonempty string.

When primary values tie, including two missing values, compare the lowercased primary
basename ascending with missing names last. Then compare `files[0].index`,
`files[0].filename`, and full entry ID ascending in UTF-16 order. For these last three
comparisons, treat missing strings as empty. A missing `files[0]` counts as missing for
all file keys. The fixed ties let pages, `around`, viewer navigation, and slideshow use
the same order for one catalogue generation. The persisted catalogue and existing keys
other than `date` keep their ordering rules. The query sort runs after visibility and
query filters and before paging. `go/internal/plugins/query_executor.go:240-261`
`go/cmd/reveries/search.go:96-148`

## Automatic order uses the photo date already in the catalogue

```text
┌──────────────────────┐     ┌─────────────────────────────┐
│ EXIF date or mtime   ├────►│ date desc                   │
└──────────────────────┘     │ basename for ties (changed) │
                             └─────────────────────────────┘
```

Keep the current precedence across primary and sidecar metadata. Within one EXIF record,
use the first usable value from `GPSDateTime`, `SubSecDateTimeOriginal`,
`DateTimeOriginal`, and `CreateDate`. If the metadata supplies no usable date, use the
indexed mtime. Preserve the existing format and timezone rules for `date`. Search and
suggestions still default to `date desc`. A database or MCP query without an order
retains its existing default. Explicit `date` uses the same photo date, including its
mtime fallback. `go/internal/database/build.go:348-356`
`go/internal/database/build.go:414-422` `go/internal/database/build.go:921-969`
`go/internal/server/search_query.go:15-34`

| Corpus evidence | Files |
| --- | ---: |
| JPEGs scanned | 176 |
| Missing all four date tags | 176 |
| No EXIF date or time tags | 168 |
| EXIF `ModifyDate` only | 8 |
| Valid year-first date in basename | 10 |
| Compact `YYYYMMDD` | 7 |
| Separated `YYYY-MM-DD` | 3 |
| Camera, WhatsApp, or screenshot date prefixes checked | 0 |
| Filename date differs from UTC mtime day | 10 |
| File mtime on 2026-12-20 UTC | 176 |

Measured on 2026-12-22 at `006511625601d788c09f30abb91f4f4737bb012f` against the
read-only `/srv/spool/reveries/corpus1280` JPEGs. ExifTool 12.57 supplied the tags and
mtime.

```sh
TZ=UTC exiftool -q -q -r -ext jpg -json -FileName -GPSDateTime \
  -SubSecDateTimeOriginal -DateTimeOriginal -CreateDate -FileModifyDate \
  /srv/spool/reveries/corpus1280
```

Count each basename once for a real Gregorian date matching the first pattern before
the extension. The second pattern checks the camera, WhatsApp, and screenshot prefixes.

```text
(?<![0-9])([12][0-9]{3})(?:([-. _])([0-9]{2})\2([0-9]{2})|([0-9]{2})([0-9]{2}))(?![0-9])
(?i)^(IMG|VID|PXL|Screenshot)[_ -]?[12][0-9]{3}
```

A second pass with `-G1 -time:all` finds only `IFD0:ModifyDate` among EXIF time tags.
That tag records a modification and lies outside the photo-date precedence. File times
and ICC profile dates also lie outside that precedence. The date-like names have no
confirmed capture date. All 176 mtimes are distinct within one UTC day.

Use the existing fallback and offer explicit filename order in a folder's photo list.
Filename parsing would supply at most ten candidates in this sample, with no evidence
that those candidates are capture dates. Formats such as `IMG_20201231_123456`,
`IMG-20201231-WA0001`, and `Screenshot_2020-12-31` are candidates for a future corpus
with verified dates. Keep date inference and automatic folder grouping out of this
contract. The stored date also drives Years and Trips, so a change to it would affect
more than ordering. `ARCHITECTURE.md:690-712`

## One control edits the URL query

```text
┌────────────────┐  query suffix (new)  ┌──────────────────┐
│ Sort by (new)  ├─────────────────────►│ List URL         │
└───────▲────────┘                      └────────┬─────────┘
        │ clause metadata (new)                  │ q
        │                               ┌────────▼─────────┐
        └───────────────────────────────┤ Search page      │
                                        └──────────────────┘
```

`go/cmd/reveries/search.go:96-98`

```go
page.Title, page.Nameable = listName(text)
entries := result.Entries
page.Total = len(entries)
```

Proposed extra field at the end of the search page for `tag:"summer trip" order by
filename`.

```json
{"orderBy":{"start":18,"key":"filename","direction":"asc"}}
```

`orderBy.start` is the zero-based UTF-16 offset of the authored `order` token in the
original `q`. Take it from the Go grammar and retain it off the serialized AST. A quoted
`order by` is part of the filter text. Omit `orderBy` for implicit ordering and shared
bootstrap pages. Include `key` and resolved `direction` for the four supported choices.
For any other explicit order, return `start` alone. The field is page metadata in both
HTML bootstrap and JSON responses. The bootstrap answers the `q` parameter; Search
reads its query from the path and gets `orderBy` from its JSON fetch. It always describes the requested query, regardless
of how many results the query returns. `go/internal/query/grammar.go:132-159`
`go/internal/query/lexer.go:194-216` `go/cmd/reveries/list_name.go:13-23`
`go/cmd/reveries/bootstrap.go:11-35`

Place one native select named **Sort by** in the toolbar of Photos and Search results,
including lists opened from folder cards. Use one option for each direction of Date,
File name, File modified, and File status changed. Label the date choices **Photo date ·
Newest first** and **Photo date · Oldest first**. Use **A to Z** and **Z to A** for the
name choices. Use **Newest first** and **Oldest first** for both file times.
**Automatic** removes the explicit clause. Show **Custom order** as the selected
placeholder when the query uses another key. Keep the control outside Home and Browse
cards, viewers, shares, slideshow, and selection mode.

Only enable the control when the successful page belongs to the current query. On
change, keep the query before the authored clause, trim the separator, and append the
selected clause or no suffix for Automatic. Navigate with `photosPath` or `searchPath`
for the active list. The empty Search result query returns to unfiltered Photos. The
existing query navigation starts the new list at offset zero. Reload and history restore
the selection from the URL. The viewer and slideshow carry that query, including the
selected order. Month offsets remain a feature of photo-date order.
`packages/webapp/src/routes.ts:22-26` `packages/webapp/src/AppContext.tsx:104-107`
`packages/webapp/src/api/usePage.ts:77-98` `go/cmd/reveries/search.go:110-128`

## Acceptance checks

- `cd go && go test ./internal/database ./internal/query ./internal/server
  ./cmd/reveries` checks the database, shared query, and serving paths. A fresh build
  and a rebuild from the same index and storage yield identical file fields. An old
  catalogue reads before rebuild. A journal update refreshes a primary file's indexed
  times. Exercise both `touch` and `chmod` with the default index matcher. A sidecar or
  duplicate with a newer time remains a separate file record. Pin JSON property order,
  absent ctime, and the unchanged entry date in the fixtures.
- Read a rebuilt two-entry gzip fixture through HomeGallery's pinned whole-file and
  stream readers. Both return both IDs, photo dates, and primary filenames. Check the
  same fixture in Reveries before and after the timestamp fields are added.
- Assert both directions and defaults for all four keys with hand-ordered IDs. Include
  equal dates and names, mixed-case and numeric names, duplicate source files, numeric
  millisecond precision, epoch mtime, a missing primary file, and a legacy row without
  the two fields. Use a hidden entry and a tie across a page boundary. `offset`,
  `around`, and slideshow yield the same visible order for that generation. Non-date
  pages omit months. Existing `updated`, `filesize`, `random`, `count(...)`, and plugin
  ordering still use their own paths.
- `make -C go test-latency` keeps the existing search latency gate.
- `make test-components` drives Sort by on Photos and Search results. Changing an
  explicit clause keeps quoted text, leading whitespace, and Unicode inside the query. A
  quoted `order by` can coexist with a real clause. A custom sort stays selected until
  the user chooses another. A new order starts at zero, Automatic clears the suffix, and
  Back and reload restore both query and selected value. Confirm the control is absent
  on a shared viewer and when page data is stale it cannot edit the current URL.
