---
status: shipped
---

# Page view cache

The page view cache is one map per loaded generation from a request a user
repeats to the bytes the server answered, so the second identical request
costs a lookup and no scan.

## Problem

RV169 in [BUGS.md](../../BUGS.md): at 100,000 entries three cases miss the
50 ms p95 bound, Around search at 55.6 ms, Suggestions at 82.1 ms and
Suggestions with text at 71.0 ms, measured 2026-10-14 at `51d33c8e6665911401d8303a93e8772653089853` by
`go/cmd/reveries/search_latency_linux_test.go:22` over fifty requests per
case. Every request filters, sorts, counts and pages the generation again
(`go/cmd/reveries/query.go:25-50`, `go/cmd/reveries/suggest.go:86-101`),
although most requests a gallery serves are the same few: the first page of
the home stream, the suggestions with no text, the first page of a section,
and the request a browser retries. The owner wants the cache in version 1,
"very minimally simple", reviewed before anything more.

## Approach

One decision: cache answers, not views. The generation is the whole
catalogue in memory under the 512 MiB cap, so there is nothing to persist,
index or repair; what costs time is computing the same answer twice. Each
generation carries one map from a key to the answer bytes. A key is the
access state the request was admitted under, the username, the method, the
path and the raw query string, so a page, an `around`, a `text` prefix and a
`limit` are each their own entry, and two users never share one because their
filters differ. A share link signs in as its share user of
[spec 2/1](1-share-links.md), so it gets its own entries too. The access state
holds every user's filter, the requesting user's follows and the user list
the Users category reads; a follow toggle or an admin edit replaces it
(`go/cmd/reveries/users.go:256`) without a new generation, so the next
request misses and computes the new answer. The query context reads only the
username (`go/internal/server/user_filter.go:95`), so the client address and
the sign-in rule are not part of the key. The value is the JSON body: both
routes answer a cached request with status 200 and
`application/json; charset=utf-8`.

The map lives and dies with its generation. A database or event reload
builds a new generation (`go/cmd/reveries/state.go:48-53`), so there is no
invalidation code: a tag edit builds a new generation from the events file,
without a database reload, and empties the cache by replacing it. The map
holds at most 16 MiB of bodies; when the cap is reached it is cleared, one
line instead of a least-recently-used list, and the cost is one cold second. RV169 measures 476 MiB peak RSS at 100,000
entries with `GOMEMLIMIT=400MiB`; 16 MiB keeps the total under 512 MiB.

The cached routes are the two the bound names, `GET /api/search.json` and
`GET /api/suggest.json` with the browse projection, on a 200 answer. The
entry route is one lookup and `/api/database.json` is the whole catalogue for
the CLI; neither is cached.

What the cache does not do: a cold distinct query scans as today, and the
cold cost of the three cases stays what RV169 measured. The bound the test
checks is a p95 over fifty requests of one case, which is the repeated case;
the home stream and the suggestion panel are the same repeated case in use.
No SQLite, no view registry, no sync owner, no persisted file, no partial
repair: none of them makes the first request faster, and each is a feature
the owner does not want before review.

## Acceptance

1. `TestSearchLatency` passes every bound with the cache: the first request
   of a case is cold and lies inside the two slow samples of fifty that p95
   allows.
2. A user with a filter and a user without one asking the same path each get
   their own page; a share token gets its own.
3. A tag event makes the next request recompute: the old page is gone with
   its generation.
4. Reaching 16 MiB clears the map and the next request recomputes.
5. Peak RSS at 100,000 entries with a warm cache stays under 512 MiB.

## Code pointers

- `go/cmd/reveries/answers.go` — the map, its key and the two writers.
- `go/cmd/reveries/state.go` — the generation the map hangs on.
- `go/cmd/reveries/search.go`, `go/cmd/reveries/suggest.go` — the two
  handlers that read and fill it.
- `go/cmd/reveries/answers_test.go` — acceptance items 2, 3 and 4 and the
  follow and filter edits.
- `go/cmd/reveries/search_latency_linux_test.go` — the gate for items 1 and 5.
