---
status: draft
---

# Organize photos in source folders

Organize is a workspace where a gallery administrator files photos into real directories, one selection or one suggested group at a time.

## Problem

The Albums screen answers “what is in this folder?” It also shows tags, which can put one photo in several albums. Neither a tag nor a year changes where the original lives. The owner wants to open a folder of incoming photos, file a day’s shooting together, and recover a mistaken deletion. One gallery entry can represent several byte-identical originals. A command on its ID alone cannot say which copy should move. See [browse membership](1-photo-browse-home.md), [database grouping](../../go/internal/database/build.go#L109) and [source downloads](../../go/cmd/reveries/sources.go#L21).

## Where it fits

```text
Albums / photo selection ── Organize (new) ──► source / folder / suggested groups
                                                   │ move or restore (new)
                                                   ▼
                                         /srv/foto/<set>/folder
                                                   │
                           index → extract → database → server → Albums, Years, shares

       Trash in this set (new) ── restore (new) ──► /srv/foto/<set>/folder
```

Open **Organize** from Albums. A folder card opens it at that location. **Organize selection** in a photo list carries the selection in. Back returns to the originating list, query and scroll position. A dedicated route under the gallery prefix keeps a destination and a review queue visible across several moves. A viewer mode would make the user leave the current photo to see either. Reuse the list’s thumbnails, selection controls and keyboard focus. People and the viewer acquire no filing controls. Lightroom Classic puts physical folders in its Library module. Shotwell gives date groups their own entry in the sidebar. [Lightroom Classic Folders](https://helpx.adobe.com/lightroom-classic/desktop/manage-catalogs-and-files/create-folders.html) · [Shotwell Events](https://shotwell-project.org/doc/html/event.html)

### Module map

Proposed ownership at the existing component boundaries:

```yaml
- path: packages/webapp/src/routes.ts (changed)
  job: recognize /organize
- path: packages/webapp/src/AppRoutes.tsx (changed)
  job: mount Organize at that route
- path: packages/webapp/src/navbar/Menu.tsx (changed)
  job: enter Organize with the current folder or selection
- path: packages/webapp/src/organize/Organize.tsx (new)
  job: display folders, group selections, destination list and Trash
  never: decide write access or resolve an OS path
- path: schema/cli.schema.json (changed)
  job: declare sources[].writable and regenerate reveries.config.schema.json
- path: go/cmd/reveries/config.go (changed)
  job: read writable independently of downloadable and offline
- path: go/cmd/reveries/main.go (changed)
  job: mount organizer routes and enforce media visibility on file reads
- path: go/cmd/reveries/organize.go (new)
  job: authorize folder reads and commands, serve reviewed groups, schedule expiry
- path: go/internal/organize (new)
  job: resolve source copies, move groups, retain and recover unfinished operations
  never: write the gallery database or synthesize tag events
- path: go/internal/pipeline/import.go (changed)
  job: coordinate imports and publication with organized source changes
- path: go/internal/database/build.go (changed)
  job: omit managed trash paths before grouping duplicate files and sidecars
- path: go/internal/storage/purge_orphan_files.go (changed)
  job: collect unreferenced artifacts while protecting retained copies
- path: go/internal/events/file.go (changed)
  job: remove final-copy targets atomically with respect to appends
```

## Filing one selection

```text
Set › Incoming       [✓ 12 selected]    Move to…
                                         Family
                                         Trips › Prague
                                         New folder…       Trash
```

The left side on a wide screen, or the first screen on a phone, lists immediate child directories and the photos directly in the current folder. Breadcrumbs lead back to the set root. The picker lists destinations within that set, including empty directories. **New folder** takes one name under the displayed parent and selects the created directory. Show the full relative destination, selected copy count and a Move button. Report the resulting folder and remaining items. Cancel before Move leaves the photos in place. The picker, group selection and confirmation work with taps or a keyboard.

A set is one configured source and its unique index. A folder is a directory below its root. Empty folders exist on disk and appear in Organize immediately. For example, filing a photo from `/srv/foto/family/Incoming` into `/srv/foto/family/Prague` keeps the `family.idx` source. The photo leaves the Incoming folder card and joins Prague. A populated folder already has a gallery representation through `files[].index` and the directory of `files[].filename`. Albums keeps its existing exact-path query, including its existing scope across sources. Organize always qualifies a path with its set. Moving into an album made from a tag has no filesystem meaning. Shared tags, personal tags and follows keep their existing meanings. [Lightroom Classic folders and volumes](https://helpx.adobe.com/lightroom-classic/desktop/manage-catalogs-and-files/create-folders.html) · [Reveries user tags](4-user-tags.md)

The mutation addresses **(index, source-relative primary filename, expected content ID)**. Resolve the physical group with the database builder’s directory-local sidecar rules. Include every grouped companion, including RAW/JPEG pairs, video companions and XMP when grouped. If a carried gallery selection resolves to several copies, show their set and paths and require the user to select the copies. Handle one set per move. An identical copy elsewhere stays there. [Sidecar grouping](../../go/internal/common/sidecars.go#L73) · [Reveries zip members](../2/2-zip-export.md)

Move by same-filesystem rename with basenames intact. Validate the entire selection before the first rename. Refuse an occupied name, a duplicate destination among selected files, or a destination where grouping would attach or detach an unrelated companion. Reject an excluded destination or an incomplete, changed or missing source group. A move to the current folder changes nothing. Touch neither file bytes nor modification time. Reconcile old and new names in the set’s index through the import journal. Reuse intact content-keyed previews, descriptors and extracted metadata. Refresh path-dependent caches and rebuild `files[]`, entry hash and generation through the pipeline. Retain the primary ID, its stored events and compatibility fields. Years, People, Trips and tags derive from their existing inputs. No cluster event is appended. [Import publication](../../go/internal/pipeline/import.go#L146) · [Storage lookup](../../go/internal/storage/read_entry_files.go#L11)

A published move can change who sees the photo. An `index = family` grant follows it inside that set. An exact old-folder grant loses it and a destination-folder grant gains it. A tag share follows the same ID while its filter matches. Apply the existing entry-level semantics when a duplicate still satisfies a filter. Before confirmation tell the organizer that anyone with access to the destination may see these photos. The source download URL changes. Existing links remain live queries and receive the new generation, including counts, covers and zip members. Already delivered downloads and browser copies cannot be recalled. [Reveries share links](../2/1-share-links.md)

## Reviewing suggested groups

```text
Incoming → Suggested groups → 18 May · Prague · 23 photos → Move to…
                 ↑                  │ split selection / combine groups
                 └──── remaining ───┘
```

Run **Group by date** on the current folder’s direct contents. This bounds the work and lets an owner review an existing camera subfolder as easily as the set root. Use the calendar date as written in the gallery date (EXIF when available, otherwise file mtime). Within a day, start a new group when consecutive capture times differ by more than four hours. Order by time, then primary filename in byte order. A valid day without a time forms its own day-only group. List invalid or missing dates under **Unknown date** for manual filing. Include singletons. Label a dated group with the day and the existing city if all known cities agree. Location is a label, so missing GPS never splits a family gathering. Use the year/day semantics already familiar from Years. Trips continues to group journeys across days and folders. People, faces, embeddings and inference are unnecessary for this queue. [Gallery date](../../go/internal/database/build.go#L315) · [Journeys](../3/2-journeys.md) · [Shotwell Events](https://shotwell-project.org/doc/html/event.html)

Show a cover, date range and count. Opening a group selects its exact source copies. **Split** puts the checked subset into a second suggestion and leaves the rest in the first. **Merge** takes the union of selected suggestions in that folder. **Rename** edits the proposed new folder name. **File group** opens the same picker, prefilled with that name, with the option to select an existing folder. Create the proposed folder only on confirmation. Advance to the next remaining group after success. Skipping advances for this visit. Split, merge, rename and skip are session edits until filing. None changes the originals by itself. [Shotwell event editing](https://shotwell-project.org/doc/html/event.html) · [PhotoPrism Moments](https://docs.photoprism.app/user-guide/organize/moments/)

Freeze membership when the queue opens. An import may add a new photo from the same day. Show that a refresh is available and exclude the newcomer from the pending Move. Reject stale members and let the user refresh. A fresh visit or explicit refresh derives groups again from the folder as it stands. A filed group survives every re-import as its actual destination directory. New arrivals in Incoming receive suggestions and never move automatically. Opening the destination deliberately allows another round of grouping there. There is no durable cluster ID, accepted flag or background classifier. PhotoPrism likewise distinguishes an updating moment from the user’s decision to collect its members. [PhotoPrism Moments](https://docs.photoprism.app/user-guide/organize/moments/)

## Who can write originals

The current source schema allows read-only directories. The server offers reads from online, downloadable sources. The supplied Pi layout establishes the account and paths, but the live mount flags and directory ACLs have not been verified. In the proposed contract, one explicit per-source opt-in extends that schema. [Source schema](../../schema/cli.schema.json#L10) · [Download eligibility](../../go/internal/server/sources.go#L31) · [Immich external libraries](https://docs.immich.app/features/libraries/)

Current source capabilities in `go/cmd/reveries/config.go:129-131` include:

```go
Offline          bool     `json:"offline"`
Downloadable     bool     `json:"downloadable"`
```

Proposed addition to the same record:

```go
Writable         bool     `json:"writable"`
```

Default false, including string sources. Only an authenticated, non-share admin with an empty user filter may enter Organize, enumerate folders, create, move, trash, restore or empty. Read-only and offline sets have no write destinations. Anonymous access, including an installation without accounts or an authentication bypass, confers no write right. A filtered admin cannot infer the names of empty or hidden folders. The server checks the current account and source at commit time, including on retries. Protect write requests against cross-site submission. The `downloadable` flag continues to govern serving original bytes. [Access and filters](../../ARCHITECTURE.md#the-users-filter-is-the-permission-on-every-route) · [Immich external-library permissions](https://docs.immich.app/FAQ/)

On the Pi, enable selected sets only after their mounts and parent directories allow uid 10001 to traverse, create, rename and unlink. Writable gallery data in `/srv/data/reveries` alone is insufficient. Verify the configured source identity and mounted volume before mutation or expiry. Resolve an intentional root symlink once. Confine operations below that root, reject nested source aliases, symlink descendants, mount crossings, absolute paths, traversal, reserved names and excluded trees. Fail closed if a privileged path changes during resolution. An unavailable or read-only mount yields a visible failure. Keep the durable request available for recovery if work already started.

## Trash and the 180-day wipe

```text
Move to Trash → set/.reveries-trash/<receipt>/originals → Restore or Move to…
                               │
                  confirmed Empty Trash or 180 days elapsed
                               ▼
                    unlink this copy → reconcile references → collect
```

Show **Trash** alongside the set’s folders, including in the destination picker. It uses the same thumbnails, selection and Move out controls. Also show original path, date trashed and expiry. **Restore** defaults to the original parent. If missing or occupied, leave the item in Trash and offer the folder picker. Moving out cancels its deadline. A later move back starts a fresh deadline. Trash cannot be renamed, nested or used to create subfolders. **Empty Trash** names the set and shows its copy count and captured receipt list, then permanently deletes that confirmed selection, including younger items. Only the same authorized admin can confirm. [digiKam’s per-collection Trash](https://docs.digikam.org/en/main_window/image_view.html)

Use a private per-copy directory on the same source filesystem so two deleted files named IMG_0001.JPG can coexist with their own sidecars. Keep the receipt in the service data directory. It records source identity, original and trash paths, expected file identities, deletion time in UTC and recovery state. Index the retained files so their checksums protect their extracted artifacts. Exclude the managed subtree from the live database **before** sidecar grouping and duplicate-ID collapse, across all build and reload paths. Render the admin Trash list and its protected previews from receipts. Keep Trash inaccessible through ordinary reads even after a source becomes read-only or user authentication is disabled. Never adopt an existing unowned directory of the reserved name. Refuse enablement on that collision, keep existing files visible as before, and never schedule unreceipted files for deletion. [Database build](../../go/internal/database/build.go#L101) · [Storage purge references](../../go/internal/storage/purge_orphan_files.go#L78)

The running Go server checks on startup and once per day. A copy becomes eligible at its receipt time plus 180 × 24 hours. An offline Pi catches up on the next successful run. Process one set at a time in bounded batches under the same writer lock as restore. Recheck the deadline, mount, receipt and file identities immediately before unlinking each recorded member. Skip offline, disabled or changed sources and report failures for the next run. Do not recurse through the trash directory or infer age from file timestamps. Expiry means filesystem unlink, including all recorded companions. It does not erase backups or promise physical overwriting of flash. [Immich scheduled trash retention](https://docs.immich.app/administration/system-settings/)

After unlink, reconcile the index, then calculate surviving references from **all** configured indices (including offline ones), live entries, pending operations and retained receipts. Defer cleanup if the reference set is incomplete. Keep artifacts for each still-referenced member ID. Remove newly orphaned previews, metadata, descriptors and path-cache rows, preserving other entries in shared cache files. Apply the existing storage purge reference rules to affected IDs; expiry must never sweep unrelated orphans. Refresh shared media caches even when an ID survives, so an old path does not linger. When the last primary copy is gone, remove that ID from stored events. In each personMerge action, remove every anchor for that photo, including its face index and box. When a face endpoint key embeds the wiped photo ID, replace the key with `face:` and retain its surviving anchors for overlap matching. Keep a targetless merge if its endpoints still contribute photos or a surviving parent refers to it. Resolve retained endpoints before checking access. If the merge has no current members, only its author can see its history or undo it. Preserve named endpoints and child merge IDs. Drop other emptied target-bearing events, preserve surviving targets, unrelated actions, unknown fields, event IDs, log header and order, and atomically replace the NDJSON under the event-writer lock. Rebuild projections and invalidate generation caches. Another live or recoverable copy keeps its tags, comments and artifacts. Restoring the last trashed copy before expiry recovers those annotations. [Storage purge](../../go/internal/storage/purge_orphan_files.go#L55) · [Event encoding](../../go/internal/events/json.go#L39)

## Publication and recovery

Record the move intent durably under the data directory before changing a directory entry. Reuse that record as the receipt for Trash. Serialize organizer writes with server watches, startup and standalone imports, index/database writers, event maintenance and storage cleanup on the same gallery. Coordinate across processes. Check both source and destination against current disk state under this boundary. A user’s stale selection cannot overwrite a file or file an additional photo. Ordinary moves do not leave permanent operation history.

A group can span several renames and an import can publish in batches. Hold intermediate generations back and withhold affected entries and file reads while the change is unresolved. Return success only when the complete selection, index journals, database, path caches and served generation agree. On restart recover pending records before serving affected data. Resume only verified renames or unlinks. An unexpected file at either end stops recovery with the copy and conflict identified for the administrator. If a response was lost, refresh the original selection against its expected paths; a repeat cannot move a replacement file. Expiry and Empty share this recovery path. Restore and expiry racing for one receipt have one winner. A failed cleanup remains pending after unlink. [Batch import order](../../go/internal/pipeline/import.go#L156) · [Generation publication](../../ARCHITECTURE.md#serving-generations)

## Acceptance

1. On a disposable Pi-format set, create an empty nested folder, restart and find it in the picker. Move a JPEG and grouped XMP into it. Compare bytes, mtimes, IDs, compatible descriptors and previews before and after. The set index and database name only the new paths. A clean rebuild matches the served catalogue. A tag album of the same name stays independent.
2. Select an entry with copies in two sets. Confirm one path. Only that group moves. Reject cross-set moves, basename regrouping, collisions, links, excluded folders and replaced originals before any mutation. A missing mount cannot redirect writes into its underlying mountpoint.
3. Exercise the folder picker and review queue on a phone and by keyboard. Split four photos into two pairs, rename one suggestion, merge it with another, file it and return to the original browse position. On refresh only the moved members have left Incoming.
4. Use dated photos exactly four hours apart, just over four hours apart, across midnight, without GPS, with conflicting cities and with no valid date. Check deterministic membership and labels. Import another photo during review. It joins only after refresh. A second import leaves filed directories untouched. The flow works with inference stopped and intact extracted data.
5. Exercise anonymous, ordinary, share, filtered-admin and unrestricted-admin accounts against the organizer endpoints directly. Only the last account can list or mutate an enabled online set. Repeat with a read-only mount, revoked admin rights and a non-downloadable writable set. Grants to view, download and organize remain independent.
6. Move a shared photo between exact folders. Check the old and new recipients, a tag recipient and a set recipient through search, counts, covers, entry, storage, original URL, ZIP, events, SSE and MCP. Trash a last live copy and repeat with a saved URL, an active share and after restart. No live route reveals the trashed paths, preview or metadata. A live duplicate remains available under its existing grants.
7. Trash two same-named groups. Restore one and check tags, comments, sidecars and deadline cancellation. Occupy the other group’s original path before restoring it and verify the picker offers a different destination without overwriting. Empty a confirmed set while a new item enters Trash. The new receipt survives.
8. With a fixed clock, run cleanup one second before expiry, at expiry and after a Pi outage. Verify exact file removals and byte-for-byte survival of unrelated originals. Include offline references, a shared preview/cache file, a multi-target event, a personMerge with the wiped photo as a face seed and as an anchor alongside surviving faces, another retained trash copy and a normal folder literally named Trash and an unowned directory at the reserved path. Re-import the wiped bytes as new after final-copy cleanup. Check that the rewritten merge contains neither the wiped ID nor its face boxes and that surviving anchors and targets still work. Old annotations do not return.
9. Interrupt a sidecar rename, index commit, database publish, expiry unlink and event rewrite in turn. Restart and retry while a watch, CLI import or restore competes. Check for one outcome per copy, intact event history for surviving IDs and no intermediate share exposure. Repeat with accounts disabled after trashing a last copy. A direct storage URL still reveals nothing. Run import, review and expiry sequentially within the gallery’s 512 MiB limit on arm64. Stream thumbnail pages and batch cleanup. No inference job or additional service is required for review or expiry.

## Open questions for the owner

1. **Which production sets may Reveries change?** An enabled set lets uid 10001 move and eventually unlink family originals. Recommend enabling one owner-named set first and leaving all others read-only. Sign-off on the design alone grants no live filesystem access. [Source configuration](../../schema/cli.schema.json#L24)
2. **Who files for the household?** A person filtered to one set can view it today. Filing would change what everyone sharing that directory sees. Recommend unrestricted admins only for this version. This uses the existing admin bit and avoids a new write-permission system. [User filters](../../ARCHITECTURE.md#the-users-filter-is-the-permission-on-every-route)
3. **May the owner discard photos before day 180?** Recommend 180 full days from each move to Trash, with a confirmed per-set Empty Trash for an admin who needs the disk space sooner. The timer never starts when a photo is merely imported. [Pi storage and purge](../../go/internal/storage/purge_orphan_files.go#L55)
