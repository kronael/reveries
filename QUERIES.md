# Reveries query language

Try `red boat tag:harbor`. The gallery looks for red boats among photos
tagged `harbor`. To search only what the picture shows, use
`semantic:"red boat" tag:harbor`.

## Where a query runs

Go parses HomeGallery queries and filters and sorts the results before paging.
The browser sends the query as written. The route determines what plain words mean.

- [`GET /api/database.json?q=...`](go/cmd/reveries/database.go) and MCP `search`
  search [metadata](go/internal/query/stringify_entry.go). This includes the
  first ten characters of the ID and date, type, camera make and model,
  first filename, description, place fields, tags, objects, face expressions
  and ages by decade. Use `semantic:` to search pictures.
- [`GET /api/search.json` and `/api/suggest.json`](go/internal/server/search_query.go)
  also search text in the photo and compare the picture with your words.
  The example above needs the tag and either a text or a picture match.

For a text match, each word must start a word in the entry. Case and accents
do not matter. Words shorter than three letters must match a whole word.
English and Czech month names match the month of the entry date.

If inference is off, down or takes more than five seconds, plain words still
find text. An incompatible vector rules out a picture match for that entry.
The search page carries a `notice` and the server skips caching these results.
Explicit `semantic:` queries fail when inference fails.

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

A space between expressions means `and`. Use parentheses with `and`, `or`
and `not` to make groups clear. The parser groups explicit `or` before it
applies a space. So `tag:a or tag:b type:image` means `(tag:a or tag:b) and type:image`.

Keywords accept all-lowercase or all-uppercase spelling. Mixed forms such as `Order BY` do not parse.
Field names are case-sensitive. Use the spelling in the tables below.
See the [parser](go/internal/query/parser.go) and its
[tests](go/internal/query/parser_test.go).

## Comparison operators

| Syntax | Meaning | Supported fields |
| --- | --- | --- |
| `key:value` | Shorthand for `key = value` in core comparisons | Core text and numeric fields |
| `=` and `!=` | Equal and not equal | Core comparison fields with a valid value |
| `~` | Contains | `id`, text metadata, file fields, `tag`, and `object` |
| `<`, `<=`, `>`, `>=` | Numeric or date comparison | Date parts, `date`, dimensions, `iso`, ratio, duration, coordinates, and file size |

The [executor](go/internal/server/query_executor.go) checks the operator and
value even when the parser accepts the expression. For example, only
`semantic:` requests an embedding. `semantic = "text"` gives HTTP 400. See [errors](#errors-and-unknown-expressions).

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
| `path` | Folder of a source file, with all its folders: `path:trips` also finds `trips/day1`. `path:""` finds the photos in no folder. Equality is case-sensitive | `=`, `!=`, `~` |
| `filename` | Base name of a source file. Equality is case-sensitive | `=`, `!=`, `~` |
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
| `text` | Text recognised in the photo. Matches from the start of a word, without case, accents or punctuation. `:`, `=` and `~` mean contains | `=`, `!=`, `~` |
| `tag` | Any tag on the entry. Comparisons are case-insensitive | `=`, `!=`, `~` |
| `object` | Any detected object class. Comparisons are case-insensitive | `=`, `!=`, `~` |

Search for a personal tag by its full name, as in `tag:"@user/summer"`.
[Following](ARCHITECTURE.md#events-and-tags) affects display only.

The `ratio` shortcuts are `panorama` for greater than 2, `landscape` for greater than 1,
`square` for exactly 1, and `portrait` for less than 1.
A shortcut accepts only `:` and `=`. With `!=`, `<`, `<=`, `>` or `>=` it returns HTTP 400.
Use a number for those comparisons, as in `ratio > 1`.

Use `date = 2024-06-15` for one day. Use `year:2024` or `month:6` for a date part.
`location` joins its four comparisons with OR for every operator.
Use `not location:value` to exclude a location because `location != value` can match when any component differs.
The native [keys and aliases](go/internal/query/keys.go), [comparison
table](go/internal/query/cmp_table.go), and [filters](go/internal/query/filters.go)
define these rules. `path` takes a folder with everything in it.

## Lists and ranges

`tags in (...)` matches an entry that has any listed tag.
`tags all in (...)` matches an entry that has every listed tag.
Tag matching is case-insensitive. Separate values with commas or whitespace.
A word of lowercase hexadecimal digits that holds a digit, such as an entry id, is one value.

```text
tags in (sea, alps, "family trip")
tags all in (vacation sunny)
```

Only `tags` supports lists. Use singular `tag` to compare one value.

### Ranges include both ends

The [parser rules](go/internal/query/rules.go) turn `key in [low:high]` into
`>= low and <= high`. Dates compare as text against the full `YYYY-MM-DD`.
A short upper limit can exclude an entire year. For example, `2025-03-01`
sorts after `2025`, so both `date in [2024:2025]` and `date <= 2025` omit 2025.

Use `[2024:2026]` or `[2024:2025-12-31]`. Date parts compare as numbers,
so `year in [2024:2025]` includes 2025. Ranges also work for file size,
dimensions, ISO, ratio, duration, coordinates and their aliases.

```text
date in [2024-01-01:2024-12-31]
filesize in [1MB:20MB]
longitude in [-10.5:12.25]
duration in ["1:00":"2:30"]
```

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

Quote a keyword or a value containing whitespace or punctuation such as
`:`, `,`, parentheses or brackets. Use matching single or double quotes.

```text
city:"New York"
description:'family at the beach'
duration > "1:30"
tag:"order"
```

Bare file values can contain slashes, as in `file:vacation/sunset.JPG`.
To include the surrounding quote mark in a value, escape it, as in
`tag:"a \"big\" day"`. A backslash can also precede another backslash,
`r` or `n`. Those pairs stay as written. Any other escape makes the quotes
literal characters, so a space ends the value.

Send suggestion queries, `tagQueries` and `dayQuery` unchanged. Let the HTTP
client encode the complete query.

```sh
curl --get --data-urlencode 'q=tag:"summer trip" and year:2024' \
  http://127.0.0.1:49179/api/database.json
```

## Ordering

The search and suggestion routes normally show the newest photo first,
including for year, similar-image and face searches. With bare words or
`semantic:` they use relevance. Text matches come first, newest first.
Pictures follow by best similarity, then newest first. The database API
keeps catalogue order unless a query or plugin sets another order.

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

### How photo order breaks ties

`date` compares the stored [photo date](ARCHITECTURE.md#persisted-contracts).
`filename` compares the lowercase basename with its extension in UTF-16 order.
For example, `IMG_10.jpg` precedes `IMG_2.jpg`.
`mtime` and `ctime` compare [indexed times](ARCHITECTURE.md#persisted-contracts)
numerically. All file keys here use `files[0]`.

Empty names or dates, absent primary files and non-finite or absent times
sort last in both directions. Ties, including two missing values, use
the lowercase basename (missing last), source index, full filename and
entry ID, all ascending in UTF-16 order. For the last three, missing means
an empty string. This keeps pages, the viewer and slides in the same order.
Other comparable keys break ties by entry date in the requested direction.

### Rank pictures by similarity

Database semantic queries default to descending similarity. Use `order by semantic`
with a semantic comparison or add `asc` to reverse it. Use `order by similar`
for descending score and `order by face` for ascending distance.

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

A seed is the photo or face you want to match. The browser supplies the seed
and the server applies the same user filter to it as to the results.
Hidden or missing seeds match nothing. Use a full ID to avoid ambiguity.

Any face of a People group finds that group's photos. A face in no group finds
the photos within its model's distance. A face index the photo no longer has
finds the group of its only grouped face, or nothing. An Unnamed person card in People
opens the face search of its seed. A named
People card opens its `person/<name>` tag query. An explicitly merged card
opens `person:<merge-id>`, which selects the stored members still present and
photos in the matched groups. Undoing the merge empties this query.

User filters, including those for public views, invites and album links,
cannot use `semantic:`, `similar:`, `face:` or `story:`. A filter must work
without calling inference or relying on a result it controls.

### Which vectors can match

Image and text embeddings must agree on model, version, revision and dimensions.
Two missing revisions match. SigLIP includes the checkpoint revision in
`version`. An entry without an embedding cannot match a description. One entry
with an incompatible embedding fails an explicit `semantic:` query with HTTP
400. The error names the entry and both identities. After a checkpoint change
such queries fail until every entry has a new embedding. Similar-image search
can fall back to two legacy `similarityHash` values. It never compares one with
a SigLIP vector.

Face descriptors need the same full `descriptorModel` and dimensions.
A missing name means `face-api`. See [People](ARCHITECTURE.md#people-adds-faces-to-groups)
for the strict distance thresholds and the SFace animal exclusion.
An unsupported seed model gives HTTP 400.

See [semantic preparation](go/internal/server/semantic.go),
[media queries](go/internal/server/media_query.go),
[vector identity](go/internal/query/vectors.go), and
[metadata text](go/internal/query/stringify_entry.go).
[HTTP plugins](ARCHITECTURE.md#extension-model) cannot add query keys or browser handlers.

### Stories

`story:"2025-05"` works in every gallery search, on the search and on the
database routes. Stories are cut from all the photos the viewer may see, so two
viewers can get different photos for one key. The rest of the query narrows the
story and never moves a cut.

[Story rules](ARCHITECTURE.md#stories-are-cut-from-dates-trips-and-folders-when-they-are-asked-for)
say which photos each story holds.

| Key | Story |
| --- | --- |
| `story:"2025-05"` | The episodes of May 2025 that belong to no trip or event folder |
| `story:"journey/<kind>/<name>"` | The episodes of the trip with that tag |
| `story:"folder/<path>"` | The episodes of that event folder, or the photos without a date in that folder |

The key is matched exactly, letter case included. A key that names no story
matches no photo. See [story cutting](go/internal/stories/stories.go).

## Errors and unknown expressions

On search routes, input that fails to parse can still work as plain words.
It needs a letter or digit and none of `:`, `=`, `<`, `>`, `~`.
For example, `red, green` is a search.

Other syntax errors return HTTP 400 with the first line and column and up to
100 characters of the query. Browse and search show the same message, such as
`Search could not read this: unexpected ")" at line 1, column 5.`
The browser shows an alert and offers Retry.

The following limits each give HTTP 400 if exceeded.

- One `q` parameter per request.
- 65,536 bytes and 500 conditions. A word, comparison, list, range or function
  counts once. List values do not count separately. A failed parse read as
  plain words counts once.
- 32 picture comparisons. Count each `semantic:`, `similar:` and `face:`.
  With inference configured, also count each group of search words,
  such as the words between two `or` operators.

Unsupported comparisons, lists, `exists` and `count` also give HTTP 400,
even in `unknown:value tag:holiday` or `not unknown:value`.
On search routes the message is `Search does not understand “<key>:”.` with a
hint. The database route answers `Failed to filter database with query` and
`Unknown cmp mapping. key=<key>, op=<op>`.
An unknown sort key uses a constant score and falls back to date order.
Plugin preparation can reject a query, including a failed embedding request.

Use documented expressions and check representative results. See
[query assembly](go/internal/query/assemble.go) and
[server context](go/internal/server/query_context.go).
