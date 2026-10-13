---
status: partial
---

# Server-owned search

## Problem

A phone should not download a complete catalogue and its vectors to run a
query. Two query runtimes also create different parsing, visibility, and
ranking behavior. Go already owns the query executor, user filters, event
projection, and gallery data.

The server therefore owns search, suggestion aggregation, and vector
comparisons. React renders pages and supplies input. One generation keeps the
query result and its response metadata consistent during reloads.

## Generation boundary

Entries, projected events, parsed vectors and norms, thin items, and suggestion
metadata form one immutable generation. Database and event reloads prepare the
whole snapshot before publishing it under the existing RW lock. A request
retains that generation through execution and projection.

Queries and user filters run per request through the shared executor. There
is no separate page cache, query-result cache, or SQLite store in this scope.
The semantic client keeps its text-embedding cache. The planned SQLite design
in [spec 3/5](../3/5-page-view-cache.md) is separate future work.
The owner's bound permits plain generation preparation; a missed latency gate
is recorded without adding another optimization mechanism.

## HTTP contract

The routes use the gallery's authentication and prefix handling. User filters
constrain results, counts, individual entries, and similar/face seeds. This
entry-query boundary does not resolve the file and tag-write gap in RV83.

| Route | Parameters | Result |
| --- | --- | --- |
| `/api/search.json` | `q`, `offset`, `limit`, `around` | Thin items, total, offset, limit, and optional month offsets |
| `/api/suggest.json` | `text`, `limit`, `q` | Tags, directories, years, places, videos, and recent tags |
| `/api/entry/{id}` | Full ID or 12-character prefix | One visible entry without vector payloads |

Search pages default to 200 items and allow 1–1,000. Offset is nonnegative.
`around` finds a visible entry in the query and selects its aligned page;
a missing or excluded entry returns 404. Month offsets appear only for date
ordering. Each offset addresses the full query result.

Thin items carry ID, type, date, dimensions, and previews sorted by size.
Optional fields are placeholder color, tags, video `seconds`, and coordinates.
`seconds` is numeric video length, derived once from numeric or clock-text
metadata, including fractional seconds. Invalid or nonfinite text yields zero.
It is omitted for nonvideo items. Zero coordinates are omitted. The persisted
entry's `duration` and the query duration grammar keep their contracts.

Suggestions count the request's visible matching entries. `text` narrows tags,
directories, and places by case-insensitive prefix; directories also match their
last segment. Each list defaults to 12 rows and permits at most 1,000.
A cover is the smallest preview of the newest matching entry. Years sort
newest first. Recent tags are the last ten distinct `addTag` values with at
least one exact target visible to the request.

Suggestion rows include ready query strings. Directory queries use exact,
case-sensitive `path:` comparisons. A name that cannot roundtrip through the
query grammar fails visibly. The entry route instead returns a per-tag error
in `tagQueries`, so the entry stays readable. Stored tags are unchanged.

HTML injects `searchPage` and `searchQuery` for the first render. A view page
uses `around`; a share page contains only its visible entry. The full entry
request supplies Info, annotations, and download metadata. It does not supply
embedding arrays, similarity hashes, or face descriptors.

## Query semantics

Search and suggestion routes convert bare text to `semantic:` and default to
`order by date desc`, including year lists. Explicit ordering is respected.
The database route keeps metadata bare-text search and its established order
rules because `fetch`, `cast`, and MCP search use that route.

Similar-image search accepts scores at least 0.5 from compatible embeddings
or paired legacy `similarityHash` values. Embedding model, version, optional
revision, and dimensions must match. Two absent revisions match.
Face search requires equal full descriptor models and dimensions. The model
name without its revision selects the distance bound: below 0.55 for `face-api`
and below 1.128 for `opencv/face_recognition_sface`. An unsupported seed model
returns HTTP 400. Missing and hidden seeds both yield no matches.

Configured user filters cannot contain similar or face seeds, because seed
visibility cannot depend on another seed lookup. Scores live only within the
request. Parse errors and unknown comparisons return HTTP 400.
[QUERIES.md](../../QUERIES.md) records syntax and remaining unsupported-expression
limits.

The browser joins route context before entered text so a trailing order clause
stays last. Suggestion chips use the server's query string without quoting it.
The standalone map submits current bounds and the active query with
`limit=1000`. It names the subset when the total exceeds its displayed items.

## Browser and supported surface

The URL owns the query. React keeps one contiguous loaded window, in-memory
selection, current viewer entry, and per-event tag request state. It resets,
appends, or prepends pages as navigation requires. SSE resets the stream at its
first visible offset and the viewer around its current ID. Request cancellation
and sequence checks prevent stale responses from replacing the current page.

There is no browser catalogue, query engine, plugin manager, event replay,
worker, IndexedDB, service worker, or offline mode. Local storage keeps only
`gallery-single-view`. The package ID is `@home-gallery/webapp`.
Tag writes use the event API and exact-event retries. SSE supplies projected
results. [Spec 4/1](1-screen-simplification.md) owns interaction details.

The server supplies database JSON for external consumers, metadata export,
fetch, and local serving. Browsing needs the server search routes; static
export is outside the supported CLI surface. Tree routes and `server.api.tree`
are outside the HTTP and configuration contracts. A configuration that names
the tree key fails schema validation. Backend extensions remain compiled Go
packages or URL-configured services.

## Acceptance and gaps

Checks on 2026-10-13 passed all 16 Go race packages with serial package
execution, Go analysis, 52 browser component tests in eight files, and three
local browser flows. The flows cover auth, prefixes, phone controls, source
watching, tags, video durations, and restart. Desktop and phone screenshots
were inspected. Browser typecheck, build, and size checks pass:

| Measure | Result | Budget |
| --- | --- | --- |
| Handwritten TS/TSX lines | 2,324 | 3,500 |
| All shipped JavaScript bytes | 444,617 | 450,000 |
| Banned browser APIs outside the preference module | 0 | 0 |

JavaScript bytes include 443,065 main-bundle bytes and the 1,552-byte optional
remote-console asset. `scripts/webapp-size.sh` runs through `make right-webapp`
and scans production TS/TSX and public scripts. Tests and generated schema
types are outside the source-line count.

The final root `make test` passes with all 16 Go race packages at default
package concurrency, eight harness tests, 40 Node tests, 34 Python tests,
and the migration check. Ten Python tests retain their expected-failure marks.
The disk guard stops the final `make right` before execution: 791 MiB is free,
below the owner's 800 MiB minimum. Earlier milestone analysis and browser size
checks pass. No model or image gate runs in this acceptance step.

The synthetic latency fixture has 100,000 entries, with embeddings and face
descriptors on 10,000. Fifty requests per case through the real route tree
produce these p95 results without race instrumentation on 2026-10-13:

| Request | Measured p95 | Bound |
| --- | --- | --- |
| Empty search | 32.876 ms | 50 ms |
| Tag search | 17.328 ms | 50 ms |
| Year search | 5.037 ms | 50 ms |
| Around search | 27.220 ms | 50 ms |
| Suggestions | 43.028 ms | 50 ms |
| Suggestions with text | 56.799 ms | 50 ms |
| Suggestions with query | 17.293 ms | 50 ms |
| Warm semantic search | 27.815 ms | 200 ms |
| Similar search | 111.787 ms | 200 ms |

Eight cases pass. Prefix suggestions exceed 50 ms, recorded as RV169 under
the owner's instruction to continue without more optimization. The stub
embedding service receives one warm request. Live Go heap is 366.4 MiB.

The gallery image and synthetic gate set Go's standard `GOMEMLIMIT` to
400 MiB, leaving room within the 512 MiB container limit for runtime overhead.
The same test process peaks at 450.7 MiB resident memory with this budget;
without the budget it peaks at 768.4 MiB. At the bounded budget, around search
takes 57.150 ms p95, suggestions take 82.258 ms, and prefix suggestions take
62.255 ms. These latency failures remain in RV169 under the same continue
instruction. The memory budget adds no query cache or application mechanism.

`make -C go test-latency` runs the Linux latency and peak resident-memory gate.
`make test-all` includes it;
normal tests skip it. The deployed 176-photo smoke gate remains unmeasured for
this change. Its search and suggestion bound is 250 ms p95 over twenty requests
each, including the network. Model and image release gates are separate
requirements and are not established by local browser checks.

Status remains partial for RV169, unmeasured deployed smoke, and
stored names that the grammar cannot represent. Offset pages can shift across
generations until SSE refreshes the window. A page request is internally
consistent; multiple requests do not pin one generation.

## Code pointers

- `go/cmd/reveries/generation.go` — immutable item and suggestion metadata.
- `go/cmd/reveries/state.go` — reload, event projection, and publication.
- `go/cmd/reveries/search.go` — page, entry, and video-seconds projections.
- `go/cmd/reveries/suggest.go` — visible counts and ready queries.
- `go/cmd/reveries/bootstrap.go` — first pages and share scope.
- `go/internal/server/search_query.go` — search-only transforms.
- `go/internal/server/query_executor.go` — compiled query composition.
- `go/internal/server/media_query.go` — filtered seeds and model thresholds.
- `go/internal/query/vectors.go` — vector identity, validation, and norms.
- `go/internal/server/semantic.go` — text embeddings and semantic comparisons.
- `go/cmd/reveries/mcp.go` — vector-free entry projection and MCP adapter.
- `packages/webapp/src/api/usePage.ts` — browser window and request ordering.
- `packages/webapp/src/AppContext.tsx` — SSE, viewer entry, and selection.
- `go/cmd/reveries/search_latency_linux_test.go` — synthetic latency and RSS fixture.
- `packages/webapp/src/api/page.browser.test.tsx` — paging checks.
- `tests/e2e/specs/smoke.spec.js` — deployed latency checks.
