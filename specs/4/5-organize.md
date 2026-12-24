---
status: shipped
---

# Move photos into folders

An admin selects photos on the phone and moves the originals into a folder of
their source, or into Trash. There is no new screen: Move and Same moment are
two buttons in the selection bar, and Trash is a list in Settings.

## Problem

Albums shows the folders of the source, but only a file manager could change
them. The owner wants to make folders, move photos into them from a short list,
take the photos of one event together, and delete by moving into Trash, which
is wiped after 180 days.

```text
select one photo ─► Same moment ─► Move ─► New folder / Trash / a folder
                                             │ POST /api/move
                                   check all, then rename in the source
                                             │
                       index → extract → database → server, asked to run now
```

## Decisions

1. `sources[].writable: true` turns this on for one source and defaults to
   false. A source that is `offline` is never changed. Only a signed-in user
   with `admin: true` who is not an album-link visitor gets `user.move`, the
   folder list and the move; everyone else gets 403.
2. A move is a rename inside one source through `os.Root`, with the file name
   kept. It takes the files the
   [sidecar rules](../../go/internal/common/sidecars.go) group with the photo
   on disk: RAW, XMP, the video of a live photo. A photo with several copies
   moves with all of them.
3. The whole selection is checked first. The move is refused, and changes
   nothing, when a file is gone, a photo lies in a source that is not writable,
   the selection spans two sources, or a file would share its name in the
   target with a file from another folder. `IMG_1.jpg` cannot join a foreign
   `IMG_1.mov`: the database would make them one photo. A rename that fails
   midway is undone.
4. After a move the server asks the running import to start at once. Until the
   import ends the gallery shows the photos in the old folder. IDs, tags,
   comments and previews are keyed by content, so they stay.
5. Same moment works on the loaded photos in the browser: it extends the
   selection over gaps of at most four hours, in both directions.
6. Trash is the folder `Trash` at the top of the source. The gallery makes it
   with the marker file `.reveries-trash`. A `Trash` without the marker is
   somebody's own folder: it stays an ordinary folder, and the gallery neither
   moves into it nor deletes from it.
7. A photo whose files all lie in a marked Trash leaves the
   [generation](../../go/cmd/reveries/state.go) that every read uses. An admin
   gets it only for the query `path:"Trash"` and for that photo's entry and
   previews. A photo with another copy stays, without the trashed one. When the
   disk is away the marker cannot be seen, and Trash stays hidden.
8. A photo keeps its folder below its last day, 180 days ahead:
   `Trash/until 2027-06-22/Prague/a.jpg`. At start and once a day the server
   deletes each such folder in a marked Trash whose day is over.

## Limits

- Anything that someone drops into Trash with a file manager is hidden and is
  never deleted, because its name has no last day.
- Sources with `server.importSources: false` show a move after the next import.
- An import adds new names in batches of up to 200, so photos of a larger move
  come back batch by batch.
- A folder name that the source `excludes` hides the photos moved into it.
- The previews of a deleted photo stay in storage until
  `reveries storage purge`.

Tests: [move_test.go](../../go/cmd/reveries/move_test.go),
[move.browser.test.tsx](../../packages/webapp/src/panels/move.browser.test.tsx),
[move.spec.js](../../tests/e2e/specs/move.spec.js).
