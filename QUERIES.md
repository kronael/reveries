# Reveries query language

Reveries keeps the HomeGallery query language in the native Go server and in
the retained browser packages. The two runtimes add different plugins around
the shared syntax.

The small [query package README](packages/query/README.md) explains how to inspect parser trees.
Use this file for queries that people can enter or send to the API.

## Where a query runs

| Entry point | Query behavior |
| --- | --- |
| Browser search | Filters loaded entries. Bare text becomes a semantic image query. Structured fields remain metadata filters |
| Native `GET /api/database.json?q=...` | Filters before paging. Bare text searches flattened metadata. `semantic:` requests a text embedding |
| Native CLI query options | Use the same Go query executor. Available compiled plugins depend on the command context |

The [browser binding](packages/webapp/src/init/useSearchFilter.ts), [native
database handler](go/cmd/reveries/main.go), and [native query
executor](go/internal/server/query_executor.go) define these boundaries.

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
tests](go/internal/query/parser_test.go). The retained
[`@home-gallery/query` grammar](packages/query/src/parser/grammar.ne) defines
the browser parse.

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
| `tag` | Any tag on the entry. Comparisons are case-insensitive | `=`, `!=`, `~` |
| `object` | Any detected object class. Comparisons are case-insensitive | `=`, `!=`, `~` |

The `ratio` shortcuts are `panorama` for greater than 2, `landscape` for greater than 1,
`square` for exactly 1, and `portrait` for less than 1.
Use `date = 2024-06-15` for one day. Use `year:2024` or `month:6` for a date part.
`location` joins its four comparisons with OR for every operator.
Use `not location:value` to exclude a location because `location != value` can match when any component differs.
The native [keys and aliases](go/internal/query/keys.go), [comparison
table](go/internal/query/cmp_table.go), and [filters](go/internal/query/filters.go)
define these rules. The browser keeps the corresponding behavior in
[`@home-gallery/query`](packages/query/src/query/cmp-filter.js).

## Lists and ranges

`tags in (...)` matches an entry that has any listed tag.
`tags all in (...)` matches an entry that has every listed tag.
Tag matching is case-insensitive. Separate values with commas or whitespace.

```text
tags in (sea, alps, "family trip")
tags all in (vacation sunny)
```

No other core field implements list membership.
Use singular `tag` for one direct comparison.
See the native [list filters](go/internal/query/filters.go) and the retained
[browser filters](packages/query/src/query/in-list-filter.js).

`key in [low:high]` includes both limits.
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
The parser removes the outer quotes but does not decode backslash escapes into control characters.

```text
city:"New York"
description:'family at the beach'
duration > "1:30"
tag:"order"
```

Bare file values can contain slashes, as in `file:vacation/sunset.JPG`.
Let the HTTP client encode the complete native API query:

```sh
curl --get --data-urlencode 'q=tag:"summer trip" and year:2024' \
  http://127.0.0.1:49179/api/database.json
```

## Ordering

Put one `order by` clause at the end of the query.
The supported core keys are `date`, `updated`, `duration`, `width`, `height`, `filesize`, and `random`.
The supported count keys are `files`, `tags`, `faces`, and `objects`.

```text
type:video order by duration desc
tag:holiday order by date asc
order by count(tags) desc
order by random
```

Known keys and counts default to descending order. Add `asc` or `desc` to override that default.
Equal values use the entry date as a tie breaker in the same direction.
`random` shuffles the results and ignores a direction.

The browser adds `order by date desc` when a normal route has no order clause.
A year route adds ascending date order. The native API preserves catalogue
order when no plugin adds an order.
The semantic plugin also accepts `order by semantic` with a semantic comparison.
It defaults to descending similarity. An explicit `asc` reverses that order.

```text
semantic:"red boat" order by semantic desc
```

See native [ordering](go/internal/query/order_by.go) and the [browser
defaults](packages/webapp/src/plugin/defaultQueryPlugin.ts).

## Plugin-only keys

| Key | Runtime | Behavior |
| --- | --- | --- |
| `semantic:"text"` | Browser and native server | Requests a SigLIP text vector, keeps compatible entries with similarity at least `0.05`, and orders by score |
| `similar:<entry-id-prefix>` | Browser | Uses compatible SigLIP vectors or paired legacy hashes. The similar route normally supplies this expression |
| `face:<entry-id-prefix>.<face-index>` | Browser | Uses the selected zero-based face descriptor. The face route normally supplies this expression |

Browser bare text becomes one semantic expression. A query such as `red boat tag:harbor` sends `red boat` for embedding and keeps the tag filter.
Native API bare text searches flattened metadata instead. That metadata includes the short ID, type, date, camera and location text,
the first filename, tags, object classes, face expressions, and face age decades.

Semantic search needs matching model, checkpoint revision, and vector
dimensions. The wire comparison uses model, version, and dimensions. The
Python service puts `model@revision` in `version`, so revision identity remains
part of that comparison. See [persisted compatibility](ARCHITECTURE.md#persisted-contracts).
Similar-image search uses a minimum score of `0.5`. Face search uses a distance below `0.55` and matching descriptor models.
See the native [semantic plugin](go/internal/server/semantic.go), browser [semantic plugin](packages/plugin/src/query/semanticQueryPlugin.ts), [similar plugin](packages/webapp/src/plugin/similarQueryPlugin.ts),
[face plugin](packages/webapp/src/plugin/faceQueryPlugin.ts), and [metadata text](packages/query/src/stringify-entry.js).

Compiled Go plugins can add query keys or searchable text and are registered in
deterministic dependency order. HTTP plugins are configured only by base URL.
They declare extraction capabilities, schemas, and entry field paths through
`GET /plugin.json`. They do not ship mapper code or add browser handlers. See
the [compiled registry](go/internal/plugins/compiled.go), [service
adapter](go/internal/plugins/service.go), and browser [query
executor](packages/plugin/src/query/queryExecutor.ts).

## Errors and unknown expressions

A syntax error stops execution. The browser shows an alert and clears the
result list. The native database API returns HTTP 400.

The browser installs a match-all filter for an unsupported clause and logs that
it skipped the expression. The native server rejects an unsupported comparison
or `key:value` expression. Other unsupported constructs call its error handler,
which logs the error and continues.
Plugin preparation can reject a query, including when the text embedding request fails.

In the browser, `unknown:value tag:holiday` behaves like `tag:holiday`, and
`not unknown:value` matches no entries because `not` reverses the match-all
clause. The native API returns 400 for both unknown comparisons. An unknown
order key uses a constant score and falls back to date ordering.

Use only documented expressions and check representative results.
The behavior comes from native [query assembly](go/internal/query/assemble.go)
and [server context](go/internal/server/query_context.go), plus the browser
[filter factory](packages/query/src/query/factory.js) and [error
handler](packages/webapp/src/init/useSearchFilter.ts).
