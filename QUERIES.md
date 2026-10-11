# Reveries query language

Reveries uses one parser with different plugins in the browser and the Node reference server.
The main Go server at `3f964db2cbc353d2b92387340afb271804cbcad1` ignores the database API's `q=` parameter.
It can still serve entries that the browser filters locally.

The small [query package README](packages/query/README.md) explains how to inspect parser trees.
Use this file for queries that people can enter or send to the API.

## Where a query runs

| Entry point | Query behavior |
| --- | --- |
| Browser search | Filters loaded entries. Bare text becomes a semantic image query. Structured fields remain metadata filters |
| Node `GET /api/database.json?q=...` | Filters the server response. Bare text searches flattened metadata. `semantic:` requests a text embedding |
| Main Go `GET /api/database.json?q=...` | Ignores `q` and returns the unfiltered catalogue page |
| Node CLI query options | Use the core query engine. Available plugins depend on the command's query context |

The [browser binding](packages/webapp/src/init/useSearchFilter.ts), [Node database API](packages/server/src/api/database/index.js),
and [Go database handler](go/cmd/gallery/main.go) define these boundaries.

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
See the executable [grammar](packages/query/src/parser/grammar.ne) and [parser tests](packages/query/src/parser/index.test.js).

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
Plugins define their own operators. Semantic search requires `semantic:`; `semantic = "text"` does not request an embedding.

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
The [field lists](packages/query/src/ast/ast-keys.js), [aliases](packages/query/src/ast/ast-aliases.js),
and [comparison filters](packages/query/src/query/cmp-filter.js) define these rules.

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
See the [any-tag filter](packages/query/src/query/in-list-filter.js) and [all-tags filter](packages/query/src/query/all-in-filter.js).

`key in [low:high]` includes both limits.
Ranges support `date`, date parts, file size, dimensions, ISO, ratio, duration, and coordinates.
Aliases for those fields also work.

```text
date in [2024-01-01:2024-12-31]
filesize in [1MB:20MB]
longitude in [-10.5:12.25]
duration in ["1:00":"2:30"]
```

The [range transform](packages/query/src/ast/transform-rules.js) rewrites a range as `>= low and <= high`.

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

See the [count filter](packages/query/src/query/cmp-fn-filter.js) and [existence filter](packages/query/src/query/exists-filter.js).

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
For parity development against the Node reference API, let the HTTP client encode the complete query:
The Go product API ignores this parameter.

```sh
curl --get --data-urlencode 'q=tag:"summer trip" and year:2024' \
  http://127.0.0.1:3000/api/database.json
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
A year route adds ascending date order. The Node API preserves catalogue order when no plugin adds an order.
The semantic plugin also accepts `order by semantic` with a semantic comparison.
It defaults to descending similarity. An explicit `asc` reverses that order.

```text
semantic:"red boat" order by semantic desc
```

See [ordering](packages/query/src/query/order-by.js) and the [browser defaults](packages/webapp/src/plugin/defaultQueryPlugin.ts).

## Plugin-only keys

| Key | Runtime | Behavior |
| --- | --- | --- |
| `semantic:"text"` | Browser and Node reference | Requests a SigLIP text vector, keeps compatible entries with similarity at least `0.05`, and orders by score |
| `similar:<entry-id-prefix>` | Browser | Uses compatible SigLIP vectors or paired legacy hashes. The similar route normally supplies this expression |
| `face:<entry-id-prefix>.<face-index>` | Browser | Uses the selected zero-based face descriptor. The face route normally supplies this expression |

Browser bare text becomes one semantic expression. A query such as `red boat tag:harbor` sends `red boat` for embedding and keeps the tag filter.
Node API bare text searches flattened metadata instead. That metadata includes the short ID, type, date, camera and location text,
the first filename, tags, object classes, face expressions, and face age decades.

Semantic search needs matching model, checkpoint revision, and vector dimensions.
The current wire fields compare model, version, and dimensions; the version omits checkpoint revision.
Operators must align image and text checkpoints separately. See [compatibility limits](ARCHITECTURE.md#compatibility-limits).
Similar-image search uses a minimum score of `0.5`. Face search uses a distance below `0.55` and matching descriptor models.
See the [semantic plugin](packages/plugin/src/query/semanticQueryPlugin.ts), [similar plugin](packages/webapp/src/plugin/similarQueryPlugin.ts),
[face plugin](packages/webapp/src/plugin/faceQueryPlugin.ts), and [metadata text](packages/query/src/stringify-entry.js).

Installed code plugins can add query keys or searchable text.
Remote service plugins do not add query or UI handlers. Their declared field paths only map extracted data under the entry's `plugin` namespace.
See the [query executor](packages/plugin/src/query/queryExecutor.ts) and [remote adapter](packages/plugin/src/manager/remote/remotePlugin.ts).

## Errors and unknown expressions

A syntax error stops execution. The browser shows an alert and clears the result list.
The Node database API returns HTTP 400. The Go API does not parse `q`.

An unsupported core field, operator, value, list, range, or function does not fail in the shipped browser or Node context.
The core executor installs a match-all filter for that clause and calls the context's error handler.
The browser logs that it skipped the expression. The Node server logs a query error and continues.
Plugin preparation can reject a query, including when the text embedding request fails.

For example, `unknown:value tag:holiday` behaves like `tag:holiday`.
`not unknown:value` matches no entries because `not` reverses the match-all clause.
An unknown order key uses a constant score and falls back to date ordering.

Use only documented expressions and check representative results.
The behavior comes from the [filter factory](packages/query/src/query/factory.js),
[browser error handler](packages/webapp/src/init/useSearchFilter.ts), and [Node error handler](packages/server/src/api/database/queryContext.js).
