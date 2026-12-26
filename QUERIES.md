# Reveries query language

Reveries runs the HomeGallery query language in Go. The browser sends query
strings and renders the returned pages. The server owns parsing, filtering,
vector comparisons, and ordering.

## Where a query runs

| Entry point | Query behavior |
| --- | --- |
| `GET /api/search.json` and `/api/suggest.json` | Bare text matches names, tags, folders, places, dates and text in the photo, and what a picture shows. Structured fields filter metadata |
| `GET /api/database.json?q=...` | Filters before paging. Bare text searches flattened metadata. `semantic:` requests a text embedding |
| MCP `search` | Uses the database API contract |
| CLI query options | Use Go query execution with the command's compiled plugin context |

The [search transforms](go/internal/server/search_query.go),
[database handler](go/cmd/reveries/database.go), and
[query executor](go/internal/server/query_executor.go) define these boundaries.
The database route also serves `fetch` and `cast`.

## Examples

```text
tag:holiday type:image
year in [2022:2024] and not tag:private
location:"Porto Cesareo" and filesize >= 2MB
tags all in (family, "summer trip")
count(faces) > 1 order by date desc
ratio:landscape and width >= 3000
semantic:"sunset at beach" and not type:video
```

Whitespace between expressions means AND. Use `and`, `or`, `not`, and parentheses when a mixed expression must be clear.
The parser completes explicit OR groups before it applies a whitespace AND.
For example, `tag:a or tag:b type:image` means `(tag:a or tag:b) and type:image`.

Keywords accept all-lowercase or all-uppercase spelling. Mixed forms such as `Order BY` do not parse.
Field names are case-sensitive. Use the spelling in the tables below.
See the executable [native grammar](go/internal/query/grammar.go) and [parser
tests](go/internal/query/parser_test.go).

## Comparison operators

| Syntax | Meaning | Supported fields |
| --- | --- | --- |
| `key:value` | Shorthand for `key = value` in core comparisons | Core text and numeric fields |
| `=` and `!=` | Equal and not equal | Core comparison fields with a valid value |
| `~` | Contains | `id`, text metadata, file fields, `tag`, and `object` |
| `<`, `<=`, `>`, `>=` | Numeric or date comparison | Date parts, `date`, dimensions, `iso`, ratio, duration, coordinates, and file size |

The parser accepts every comparison symbol for every identifier.
The executor supports only the combinations in this reference.
Unsupported combinations follow the [unknown-expression behavior](#errors-and-unknown-expressions).
Plugins define their own operators. Semantic search requires `semantic:`.
`semantic = "text"` does not request an embedding.

## Fields

| Fields | Values and behavior | Operators |
| --- | --- | --- |
| `id` | Entry ID prefix or substring. The query value must contain at least five characters | `=`, `!=`, `~` |
| `type` | One of `image`, `rawImage`, or `video` | `=`, `!=` |
| `make`, `model`, `description` | Case-insensitive whole value or substring | `=`, `!=`, `~` |
| `country`, `state`, `city`, `road` | Case-insensitive whole value or substring | `=`, `!=`, `~` |
| `location` | Alias that checks `country`, `state`, `city`, or `road` | Same as location fields |
| `street` | Alias for `road` | Same as `road` |
| `index` | Source index name. Equality is case-sensitive. Contains is case-insensitive | `=`, `!=`, `~` |
| `file` | Full source filename. Equality is case-sensitive. Contains is case-insensitive | `=`, `!=`, `~` |
| `path`, `filename` | Directory or base name from each source file. Equality is case-sensitive | `=`, `!=`, `~` |
| `ext` | Source extension without the dot. Comparisons are case-insensitive | `=`, `!=`, `~` |
| `filesize` | Size of any source file in bytes. Units `K`, `M`, `G`, and `T` use powers of 1024. A trailing `B` is optional | `=`, `!=`, `<`, `<=`, `>`, `>=` |
| `date` | Date prefix in `YYYY`, `YYYY-MM`, or `YYYY-MM-DD` form. Equality compares against the entry's full `YYYY-MM-DD` value | `=`, `!=`, `<`, `<=`, `>`, `>=` |
| `year`, `month`, `day`, `hour`, `minute` | Numeric parts of the entry date | `=`, `!=`, `<`, `<=`, `>`, `>=` |
| `y`, `m`, `d`, `H`, `M` | Aliases for year, month, day, hour, and minute | Same as date parts |
| `width`, `height`, `iso` | Non-negative integers | `=`, `!=`, `<`, `<=`, `>`, `>=` |
| `ratio` | Width divided by height. Use a decimal, a positive fraction such as `3/4`, or a named shortcut | `=`, `!=`, `<`, `<=`, `>`, `>=` |
| `duration` | Seconds, `MM:SS`, or `HH:MM:SS` | `=`, `!=`, `<`, `<=`, `>`, `>=` |
| `latitude`, `longitude` | Signed decimal coordinates | `=`, `!=`, `<`, `<=`, `>`, `>=` |
| `lat`, `lon`, `lng` | Coordinate aliases | Same as coordinates |
| `geo` | Alias that checks both latitude and longitude | Same as coordinates |
| `text` | Text recognised in the photo. Matches from the start of a word, without case, accents or punctuation; `:`, `=` and `~` mean contains | `=`, `!=`, `~` |
| `tag` | Any tag on the entry. Comparisons are case-insensitive | `=`, `!=`, `~` |
| `object` | Any detected object class. Comparisons are case-insensitive | `=`, `!=`, `~` |

A tag named `@<user>/<name>` belongs to that user. Query it with its full
stored name, for example `tag:"@alice/summer"`. Following controls which tags
the browser shows, not which tags a query can match.

The `ratio` shortcuts are `panorama` for greater than 2, `landscape` for greater than 1,
`square` for exactly 1, and `portrait` for less than 1.
A shortcut accepts only `:` and `=`. With `!=`, `<`, `<=`, `>` or `>=` it returns HTTP 400.
Use a number for those comparisons, as in `ratio > 1`.
Use `date = 2024-06-15` for one day. Use `year:2024` or `month:6` for a date part.
`location` joins its four comparisons with OR for every operator.
Use `not location:value` to exclude a location because `location != value` can match when any component differs.
The native [keys and aliases](go/internal/query/keys.go), [comparison
table](go/internal/query/cmp_table.go), and [filters](go/internal/query/filters.go)
define these rules. A directory query matches the exact path, not its children.

## Lists and ranges

`tags in (...)` matches an entry that has any listed tag.
`tags all in (...)` matches an entry that has every listed tag.
Tag matching is case-insensitive. Separate values with commas or whitespace.
A word of lowercase hexadecimal digits that holds a digit, such as an entry id, is one value.

```text
tags in (sea, alps, "family trip")
tags all in (vacation sunny)
```

No other core field implements list membership.
Use singular `tag` for one direct comparison.
See the [list filters](go/internal/query/filters.go).

`key in [low:high]` includes both limits, with one exception for `date`.
A `date` limit compares as text with the entry's full `YYYY-MM-DD` value.
A short upper limit leaves out the dates it contains, because `2025-03-01` sorts after `2025`.
`date in [2024:2025]` and `date <= 2025` drop every date in 2025.
Write `[2024:2026]` or a full date such as `[2024:2025-12-31]`.
Date parts compare as numbers, so `year in [2024:2025]` includes 2025.
Ranges support `date`, date parts, file size, dimensions, ISO, ratio, duration, and coordinates.
Aliases for those fields also work.

```text
date in [2024-01-01:2024-12-31]
filesize in [1MB:20MB]
longitude in [-10.5:12.25]
duration in ["1:00":"2:30"]
```

The native [transform rules](go/internal/query/rules.go) rewrite a range as
`>= low and <= high`.

## Functions

`count(key)` supports `tags`, `faces`, `objects`, and `files`.
Compare the result with an integer and a numeric operator.

```text
count(tags) >= 2
count(objects) = 0
```

`exists(key)` supports `make`, `model`, the four location fields, both coordinates,
and the `tags`, `faces`, `objects`, and `files` arrays.
It requires a nonempty value, a nonzero coordinate, or a nonempty array.
`exists(location)` checks any location field. `exists(geo)` requires both coordinates.

```text
exists(model) and exists(files)
exists(geo) and not exists(tags)
```

See the native [function filters](go/internal/query/filters.go).

## Values and quoting

Use matching single or double quotes around a value that contains whitespace.
Also quote a value that contains query punctuation such as `:`, `,`, parentheses, or brackets.
Quote a value that is also a keyword.
The parser removes the outer quotes. A backslash before the outer quote mark puts that mark into the
value, as in `tag:"Anna's \"big\" day"`; every other backslash stays as it is.

```text
city:"New York"
description:'family at the beach'
duration > "1:30"
tag:"order"
```

Bare file values can contain slashes, as in `file:vacation/sunset.JPG`.
Suggestion rows, entry `tagQueries` and entry `dayQuery` supply ready query strings. Use those
strings unchanged. A stored name that the grammar cannot represent produces a
visible suggestion error or a per-tag entry error. Let the HTTP client encode
the complete API query:

```sh
curl --get --data-urlencode 'q=tag:"summer trip" and year:2024' \
  http://127.0.0.1:49179/api/database.json
```

## Ordering

Put one `order by` clause at the end of the query.
The supported core keys are `date`, `filename`, `mtime`, `ctime`, `updated`,
`duration`, `width`, `height`, `filesize`, and `random`.
The supported count keys are `files`, `tags`, `faces`, and `objects`.

```text
type:video order by duration desc
tag:holiday order by date asc
path:"holiday/2020" order by filename asc
order by count(tags) desc
order by random
```

Keys and counts default to descending order. `filename` defaults to ascending.
Add `asc` or `desc` to override the default.
`random` shuffles the results and ignores a direction.

`date` uses the stored photo date, which comes from EXIF or falls back to the
indexed modification time. `filename` compares the primary file's basename,
including the extension, in lowercase lexical order. `mtime` and `ctime` use the
primary file's indexed modification time and file status change time.
These four keys place missing values last in either direction and break ties
by basename, source index, full filename, and entry ID in ascending order.
The other comparable keys use the entry date as a tie breaker in the same direction.

Search and suggestion routes order a query with bare words or `semantic:` by
relevance when it has no order clause: entries whose text matched come first,
oldest first, then the rest by picture similarity. Every other query, including
year, similar-image, and face searches, gets `order by date asc`. The database
API preserves catalogue order when no plugin adds an order.
The semantic plugin also accepts `order by semantic` with a semantic comparison.
It defaults to descending similarity. An explicit `asc` reverses that order.

```text
semantic:"red boat" order by semantic desc
```

See [ordering](go/internal/query/order_by.go) and
[search defaults](go/internal/server/search_query.go).

## Prepared query keys

| Key | Behavior |
| --- | --- |
| `semantic:"text"` | Requests a text vector and keeps compatible entries with similarity at least `0.05` |
| `similar:<entry-id-prefix>` | Compares compatible embeddings or paired legacy hashes, with score at least `0.5` |
| `face:<entry-id-prefix>.<face-index>` | Compares the selected zero-based face descriptor against matching models |
| `story:"<key>"` | Matches the photos of one [story](#stories) |

The face that seeds a People group finds that group's photos. Every other face
finds the photos within its model's distance. An Unnamed person card in People
opens the face search of its seed. A named
People card opens its `person/<name>` tag query. An explicitly merged card
opens `person:<merge-id>`, which selects the stored members still present and
photos in the matched groups. Undoing the merge empties this query.

These keys run on server query routes. Browser routes supply the seed terms
for similar-image and face searches. The seed resolves through the same user
filter as the results. Hidden or missing seeds produce no matches.
Configured user filters cannot contain similar or face seeds, or `story:`.
That includes the public filter, the filter of an invite and the filter of an
album link.

### Stories

`story:"2025-05"` works in every gallery search, on the search and on the
database routes. Stories are cut from all the photos the viewer may see, so two
viewers can get different photos for one key. The rest of the query narrows the
story and never moves a cut.

The dated photos, oldest first, form episodes: a gap over four hours starts the
next one. An episode belongs to the `journey/trip/` tag that more than half of
its photos carry, else to the event folder that holds more than half of them,
else to the month of its first photo. Photos without a date belong to the folder
of their first file. [Story rules](ARCHITECTURE.md#stories-are-cut-from-dates-trips-and-folders-when-they-are-asked-for)
say what an event folder is.

| Key | Story |
| --- | --- |
| `story:"2025-05"` | The episodes of May 2025 that belong to no trip or event folder |
| `story:"journey/trip/<name>"` | The episodes of that trip |
| `story:"folder/<path>"` | The episodes of that event folder, or the photos without a date in that folder |

The key is matched exactly, letter case included. A key that names no story
matches no photo. See [story cutting](go/internal/stories/stories.go).

Database-route bare text searches flattened metadata: short ID, type, date,
camera and location text, first filename, tags, objects, face expressions, and
face age decades.

Search-route bare text matches an entry in either of two ways. For `red boat
tag:harbor`, the tag filter applies and an entry also needs one of:

- Every word starts a word of that same metadata text, ignoring case and
  diacritics. A word shorter than three letters must be a whole word. A month
  name, English or Czech, matches the month of the entry date.
- Its picture is similar to `red boat`, as `semantic:` decides it.

When no embedding arrives within five seconds, the service is down or not
configured, or a stored embedding is incompatible, the answer matches the text
alone and its `notice` field says so. Such an answer is not cached. An explicit
`semantic:` term still fails instead.

Search-route text that does not parse, holds a letter or digit, and holds none
of `:`, `=`, `<`, `>`, `~` is searched as words, so `Anna, Petr` is no error.

Semantic and similar-image embedding comparisons require equal model, version, optional
revision, and dimensions. Both absent revision fields match. Python's native
SigLIP `version` contains the checkpoint revision. See
[persisted compatibility](ARCHITECTURE.md#persisted-contracts).

Face descriptors require equal full `descriptorModel` and dimensions. Missing
model names mean `face-api`. The model name without its `@` revision selects
the threshold; matching still requires the full identity. SFace search skips a face
centered inside a detected animal box unless a person box also covers its center.

| Model | Accepted distance |
| --- | --- |
| `face-api` | Below `0.55` |
| `opencv/face_recognition_sface` | Below `1.128` |

An unsupported seed model returns HTTP 400. Database semantic queries default
to descending similarity. To rank media seeds, use `order by similar` for
descending score or `order by face` for ascending distance. Search-route date
ordering applies unless an explicit order selects a different key.
See [semantic preparation](go/internal/server/semantic.go),
[media queries](go/internal/server/media_query.go),
[vector identity](go/internal/query/vectors.go), and
[metadata text](go/internal/query/stringify_entry.go).

Compiled Go plugins can add query keys or searchable text and are registered in
deterministic dependency order. HTTP plugins are configured only by base URL.
They declare extraction capabilities, schemas, and entry field paths through
`GET /plugin.json`. They do not ship mapper code or add browser handlers. See
the [compiled registry](go/internal/plugins/compiled.go), [service
adapter](go/internal/plugins/service.go), and
[query executor](go/internal/server/query_executor.go).

## Errors and unknown expressions

A syntax error stops execution and returns HTTP 400, apart from the plain text
that [search routes read as words](#prepared-query-keys). The search routes
answer it in one sentence without the parser's report. The browser shows an
alert with a retry action. Unsupported comparisons and `key:value` expressions
also fail with HTTP 400, including `unknown:value tag:holiday` and
`not unknown:value`.

A query that needs more than 50,000 parser states returns HTTP 400 with the
message `query too complex`. Shorten the query or split it into smaller ones.

`/api/database.json` accepts one `q` parameter. A repeated `q`, and the keys
`q[]`, `q[0]` and `q[x]`, return HTTP 400.

`POST /text-embed` returns HTTP 415 for a charset that does not start with
`utf-`, such as `iso-8859-1`, and for a `Content-Encoding` other than
`identity`. A `utf-16` or `utf-32` charset passes this check, and the body then
fails JSON parsing with HTTP 400. Send the JSON body as plain UTF-8.

A list, `exists` or `count` expression that no table or plugin serves also
fails with HTTP 400. An unknown order key uses a constant score and falls back
to date ordering.
Plugin preparation can reject a query, including a failed embedding request.

Use documented expressions and check representative results. See
[query assembly](go/internal/query/assemble.go) and
[server context](go/internal/server/query_context.go).
