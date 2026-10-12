---
status: planned
---

# Page view cache

## Problem

Go loads the catalogue and projects events into an in-memory generation.
Queries select and sort that generation before paging. The browser also loads
entries and runs queries. This ties memory use to catalogue size.

A repeated page request needs its calculated view, not another catalogue
scan. External metadata edits also need to reach the served views without
blocking serving on a full import or restart scan.

## Ownership

Python owns ML orchestration, model loading, embeddings, objects, and faces.
Go owns HTTP, authentication, file serving, query semantics, and cache sync.
The frontend sends input and renders pages. It owns no catalogue, query
engine, event projection, or model scheduling.

The CLI and persisted formats retain their contracts in
[the product architecture](1-product-architecture.md). The serving design
uses the projections in [server-owned search](../4/2-server-owned-search.md).
The search draft owns route payloads. This contract owns their storage and
refresh. Whole-query calculation belongs to cache misses, not cache hits.

## One cache per gallery

The local cache path is `<database.file>.views-<gallery-id>.sqlite`. The
gallery ID hashes the canonical catalogue path, event-journal path, and
ordered source roots. The cache manifest stores those identities and checks
them before serving saved pages. Galleries cannot share another gallery's
cached metadata by filename coincidence.

The cache stores parsed source records, directory and date scopes,
calculated item blocks, and view summaries. Directory nodes are rows in
this database.
There is no SQLite file or connection pool per directory.

Source metadata and the event journal remain authoritative. The SQLite file
is disposable derived data. A repair never writes stale cache values back
over a source file. A whole `database.db` replacement requires a streaming
pass over that compressed file. A cache cannot provide random access to the
contents of the gzip file.

Cache durability does not make source writes durable. A cache rebuild
recovers derived views from valid sources. It cannot recover source data that
was never saved safely.

The request path reads saved blocks and summaries by key in a short read
transaction. It performs no directory walk, metadata parse, or ML call on a
cache hit. SQLite owns the disk indexes and bounded page cache. Go holds the
requested page, not the whole catalogue. A separate Go object cache and mmap
tuning require measured benefit.

Item blocks and summaries are separate. A changed total can replace a summary
while unchanged item blocks remain reusable. Their published references
belong to one read snapshot.

SQLite uses WAL with one ordered writer, a bounded read pool, and an explicit
combined memory budget. Cache publication uses `synchronous=FULL`. WAL and
checkpoint handling follow the [SQLite contract](https://www.sqlite.org/wal.html).
Cache eviction uses a disk budget and creation order. Reading a page does
not synchronously write access statistics.

## Two view operations

A registered view supplies two operations:

- `Affected(change)` returns scopes that a normalized entry change affects.
- `Calculate(snapshot, request)` computes the requested blocks and summary
  from a consistent source snapshot.

The registration supplies a stable name and format version. Built-in views
and compiled query extensions use the same deterministic registry. A new
query can reuse an existing view or add a calculator. It does not add a
service, scanner, watcher, write queue, or cache implementation.

The common cache owns lookup, storage, invalidation, publication, restart,
and eviction. Views own calculation and the smallest safe affected scope.
A view that cannot identify a smaller scope invalidates its gallery scope.
Errors remain errors. A failed calculation is never saved as an empty success.

Date, year, month, and stream views share date blocks. Tag views share tag
membership. Directory views share directory records. Entry views use an
entry ID. Parameterized searches reuse those inputs and cache requested pages
within the same disk budget. There is no permanent cache for every query
string or operator.

The key includes the view version, effective query, order, scope, page
position, and authorization context. Scope revisions identify the inputs.
ML results also include model, revision, and dimensions. Existing query
normalization, matching, tie order, omission, and error rules define the
answer. SQLite collation does not redefine those rules.

## Partial sync

One sync owner receives changes from the native pipeline, durable events,
file watches, and restart checks. It coalesces repeated changes by entry ID.
The bounded queue records a rescan requirement if notifications overflow.
If the changed scope is unknown, it marks the whole gallery for background
reconciliation.
Views consume the same normalized before and after values.
Moving an entry between months affects both month scopes. Removing a tag
affects its old tag scope as well as the entry view.

A source change updates its parsed record and the affected scope revisions
in one transaction. The same transaction invalidates calculated pages that
depend on those scopes. Unrelated scopes remain usable. Work is limited to
dirty sources and pages requested by users.

Calculations run outside the writer transaction. Publication checks the
captured scope revisions. A result calculated from older inputs cannot
replace the current page. Query filters apply before counts and pagination.
Authorization changes invalidate the matching policy key immediately.

Accepted user edits require their new revision on the next refresh. External
edits become visible after reconciliation. A last complete page can serve
during background source verification under the same authorization policy.
An uncached page waits for its calculation within a deadline. If calculation
fails or exceeds that deadline, the request returns an error.

## Filesystem checks and restart

A source stamp records device, inode, size, mtime, and ctime with available
timestamp precision. These values identify cheap change candidates. Inodes
can be reused, so an inode alone is not an entry identity or content revision.
Changed metadata is read and validated before its stamp is accepted.

Directory mtimes detect changes to directory entries. They do not detect an
edit to the contents of an existing child file. Watch events identify those
edits while the service runs. Watch overflow marks the affected scope for
reconciliation. The [Linux inode](https://man7.org/linux/man-pages/man7/inode.7.html)
and [inotify](https://man7.org/linux/man-pages/man7/inotify.7.html) contracts
define these limits.

Startup opens the last valid cache and serves it while a bounded background
stat sweep checks sources. The sweep saves its position and resumes after a
restart. It parses only changed files and reconciles known deletions and new
directory entries. The sweep cycles through all sources, including sources
checked before a restart. A full startup scan does not gate an existing valid
cache.

Metadata edits during downtime require that sweep unless the external writer
provides a durable change journal. A writer that preserves all observed
timestamps can evade stat checks. An explicit content verification hashes
sources when stronger detection is required.

A changed file is accepted only after a stable, valid read. In-place edits
can remain incomplete or change during parsing. Their old valid data stays
available and the error is reported. Atomic replacement is the preferred
external write contract. Cache updates record source stamps and consumed
event positions with the affected revisions, so interrupted sync can resume.

## Limits and checks

Loss of a warm cache requires a rebuild before its missing pages are ready.
An unindexed query can still scan many source records. Exact semantic search
can still score many compatible vectors. Cache hits, cold calculations, and
background reconciliation have separate measurements. No million-user
throughput claim follows from catalogue size or filesystem speed.

Acceptance checks cover exact query parity, scoped invalidation, unrelated
page reuse, external edits, preserved directory mtimes, watch overflow,
restart during reconciliation, and a change during calculation. They also
cover cross-user isolation, acknowledged edits, invalid metadata, failed
publication, eviction, and complete cache reconstruction.

A million-entry fixture verifies bounded RAM under the 512 MiB gallery
limit. A warm page verifies no source-file reads or full query calculation.
A persisted-cache restart verifies that serving starts before the sweep
finishes. These are implementation gates, not measured results.

## Code pointers

- `go/cmd/reveries/main.go` owns loading and the server route tree.
- `go/cmd/reveries/state.go` owns loaded generations and event projection.
- `go/cmd/reveries/query.go` owns the server query entry point.
- `go/internal/plugins/query_executor.go` and `go/internal/plugins/registry.go`
  own query extensions and deterministic registration.
- `go/internal/query/cmp_table.go` and `go/internal/query/order_by.go`
  define query semantics.
- `go/internal/database/build.go` owns normalized catalogue construction.
- `go/internal/pipeline/import.go` owns source change detection and imports.
- `go/internal/events/file.go` and `go/internal/events/accept.go`
  own durable event acceptance.
- `inference-api/main.py`, `inference-api/routes.py`, and
  `inference-api/services.py` own ML execution.
- `specs/4/2-server-owned-search.md` defines the page projections.
- `specs/6/1-html-fragments.md` describes an optional HTML rendering surface.
