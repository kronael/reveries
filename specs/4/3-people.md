---
status: shipped
---

# People

People is the gallery category that groups the faces of the library into persons
without being told who they are, and lets a user give a group a name once.

## Problem

The owner wants persons grouped by recognizing their faces automatically: the
gallery does not know the names, but it can group, and a name given later stays.

Extraction writes a face box and a unit-length SFace descriptor for each
detected face. The database keeps boxes as fractions of the image with the
descriptor model. People groups matching faces and lists groups with at least
three photos, including groups without names. A user names a group through a
`person/<name>` tag. The face search `face:<id>.<index>` and grouping use the
same model-specific distance (`go/cmd/reveries/people.go`,
`go/internal/server/media_query.go`).

## Approach

A group is the face search of one seed face. Seeds are chosen once per database
generation: faces in order of box area, largest first, and a face becomes a seed
when its search matches at least three photos and no earlier listed seed matches it. The
People rail shows a listed group without a name as an Unnamed person card whose
query is the seed's face search, and a named person as the `person/<name>` tag
card it is today. A group's name is the `person/` tag that most of its tagged
photos carry, and the name reaches the group's other photos as a derived tag
event applied before the events file, so an explicit `removeTag` wins. Naming is
an ordinary `addTag person/<name>` on the photos the user sees. The events file
holds names and explicit merges. The database holds the faces.

```text
database faces ──► seeds and their match sets (once per database generation)
                                  │
events file ──► projection 1 ──► name of each listed group = plurality person/ tag
                                  │
                                  ▼
          derived addTag person/<name> on the group's other photos (in memory)
                                  │
                   derived events, then the events file ──► projection 2
                                  │
                                  ▼
       People rail: named tag cards and Unnamed person cards with face covers
```

### Decisions

1. A group contains the entries returned by its seed's face search. A matching
   face has the seed's exact model and dimensions and lies within the model's
   distance (`media_query.go:177-195`). Search and grouping share one threshold
   function: 0.55 for `face-api` and 1.128 for `opencv/face_recognition_sface`
   (`media_query.go:91-98`).

   The gallery calls inference services on loopback or a private LAN address.
   Photos and face descriptors can reach the configured LAN inference host.
   YuNet retries an empty detection on a 600-pixel preview when the input is
   larger. The score floor is 0.7 on both passes. SFace matching excludes a
   face centered inside a detected COCO animal unless a person box also
   contains its center. The stored descriptor and face index stay intact.

   The card's query is `face:<seed>.<index>` and its count is the group's size.
   One definition keeps the displayed count equal to the number of photos the
   card opens. One table keeps threshold changes consistent in search and groups.

   `go/cmd/reveries/people_test.go` checks every listed group's members against
   `face:<seed>.<index>`. A face-api face never joins an SFace seed.

2. Seeds are chosen in one pass over faces sorted by box area descending, then
   entry id, then face index. A face narrower than 5 % of the image width cannot
   seed a group. The face can join a group through face search. A face becomes
   a seed when it matches at least three photos and no earlier listed seed.

   The largest face is the sharpest descriptor. Small crowd faces have poor
   descriptors. Making each a seed costs one comparison per later face. One
   pass needs no index and no tuning beyond the table.

   `people_test.go` checks that two persons' descriptors give two seeds, with
   the largest face as the seed. A 0.04-wide face seeds no group and joins its
   person's group. The same input gives the same groups.

3. A group lists when it has three or more entries across the whole library.
   A user's card shows the members that user sees.

   Bursts of a stranger make groups of one or two. Counting at generation keeps
   one pass per request. A filtered user sees only visible members.

   `go/cmd/reveries/browse_test.go` checks that a two-photo group has no card.
   A three-photo group has one whose count equals the user's visible members.

4. A listed group's name is the `person/<name>` tag carried by the most members.
   Matching ignores case, as tag queries do. A tie leaves the group unnamed.
   Owned tags (`4-user-tags.md`) never name a group. The derived spelling is
   the spelling most members carry, bytewise smallest on a tie.

   One tagged photo names a whole group. Counting tagged members only keeps
   imports of untagged photos from removing a name. A photo of Anna and Bob
   carries both tags. Anna's face group carries Anna on every tagged member
   and Bob on some, so Anna wins the plurality.

   `go/cmd/reveries/state_test.go` checks that one `addTag person/Anna` on one
   member names a five-photo group. `person/anna` and `person/Anna` count
   together, with the majority spelling on the card. Equal counts stay unnamed.

5. Every member of a named group without the tag receives a derived
   `addTag person/<name>` event with id `person/<seed id>.<face index>`.
   The event exists in memory and applies before the events file.
   Names derive again whenever the events project.

   `query.ProjectEvents` takes one event list (`go/internal/query/event_state.go:15`).
   Derived events need no new mechanism. `events.Apply` runs events in order
   (`go/internal/events/apply.go:10-42`), so a stored `removeTag` wins.
   `export meta` reads the events file (`go/internal/export/meta.go:140-143`).
   `GET /api/events.json` reads that file (`go/cmd/reveries/events.go:86-116`).
   Recent tags read the file's events (`recentTags` in `go/cmd/reveries/suggest.go`).
   A derived tag reaches no sidecar, event list or Recent tags suggestion.

   `state_test.go` checks the sixth photo's tag in `/api/search.json`,
   `/api/entry/{id}` and `/api/database.json`. A `removeTag` wins and survives
   a reload. `/api/events.json` and `export meta` carry no derived tag.
   The entry's `appliedEventIds` holds `person/<seed>.<index>`.

6. An Unnamed person card has kind `person`, title `Unnamed person`, and key
   and query `face:<seed id>.<face index>`. The card uses the scope of every
   card and lists in each year with members. A user sees the card only when
   the seed photo is visible to that user.

   The card opens exactly what it counts. Face search resolves its seed among
   the user's visible entries (`media_query.go:68-73`). A hidden seed cannot
   resolve and opens an empty list.

   `browse_test.go` checks that the card's query returns its count. A user
   whose filter hides the seed gets no card and no hint of the seed.

7. A named person uses the `person/<name>` tag card
   (`browse.go:96-104`, `:339-349`). A named group has no Unnamed person card.

   Tags belong to photos. `tag:`, the Tag panel, Details chips, the MCP `tag`
   tool and Play cover a person through the tag mechanism.

   `browse_test.go` checks that naming leaves one card for the name and none
   titled Unnamed person.

8. A person card's cover is the largest face among its visible members in
   scope, cropped by CSS. A named card without a known face keeps the newest
   member. The crop is `face: {"size": "<w>% <h>%", "position": "<x>% <y>%"}`.
   The square cover uses the largest image preview as its background. Its
   side is 1.5 times the larger face side, at most the shorter image side.
   The square stays inside the image.

   The largest face is the sharpest. The browser sets two style properties
   and computes nothing. A crop route needs image decoding and a cache for
   a 64 px picture. Previews already exist under `/files/`. The square cover
   keeps the image proportions under percentage sizes.

   `go/cmd/reveries/people_test.go` checks fixed strings for a centred face,
   a corner face and a portrait image. `browse_test.go` checks that a hidden
   member is never the cover.

9. Name this person appears in Actions for a photo list whose search page
   is `nameable`, which the server sets for a face query. A merged person is not
   nameable: it takes its title from its inputs. One prompt collects the name. One `addTag person/<name>` targets
   every loaded photo in the list. Groups with the same name share a tag card.
   Removing the tag corrects a wrong photo.

   Naming uses one event and the Tag panel's mechanism. The user sees the
   photos that get the tag. A removed tag stays removed because `removeTag`
   wins. Selecting photos and adding `person/<name>` by hand does the same.

   `packages/webapp/src/browse/browse.browser.test.tsx` checks one event with
   the loaded photos as targets and `addTag person/Anna` as its action.
   The button is absent without a face seed and when editing is disabled.

10. People lists when a visible entry matches `object:person`, carries a person tag or belongs to a
    listed group. The `people` and `tag` page flags hide it (`browse.go:71-73`).

    Each section with visible `object:person` matches includes a Photos with people
    card of kind `object`. Its query and count use the section and search scope.

    `browse_test.go` checks that one listed group with no person tag shows People.

11. A signed-in user chooses **Merge people**, selects two People cards and
    confirms. A merged card opens `person:<merge-id>` in the same year and
    query scope. It counts each photo once, including photos with both faces.
    The first selected name titles the card, or the second name when the first
    card has none. Two unnamed cards can merge without a name.

    `POST /api/people/merge` accepts form fields `left` and `right` naming
    the two whole cards. The server requires access to every member of both.
    It writes a `personMerge` record with a fresh ID, the member photo IDs,
    and each card's key and face anchors to the events file. An anchor
    identifies a photo, face index and box. Each projection includes the
    recorded photos that still exist and the current members of each matched
    card. A named card follows its tag. A face group follows the unique
    group with the most matching anchors. A tie contributes only the stored
    photos. A merge of a merged card refers to the earlier merge ID.

    The People sections response lists visible active merges under `merges`.
    Undo sends the stored ID in the `undo` form field. The server records
    `undoPersonMerge` and rebuilds People from the current database, tags and
    remaining merges. A nested merge can be undone after its containing merge.
    The original author can undo after members leave the library if all
    remaining members are visible. Share and anonymous sessions cannot edit.
    Normal event downloads omit merge records and the stream signals a reload.

### Proposed derived event

```json
{"type":"userAction","id":"person/8d0728033e8a0b4d3b2d6a9f1c4e7b2a5d6c8e9f.0",
 "targetIds":["<member without the tag>", "..."],
 "actions":[{"action":"addTag","value":"person/Anna"}]}
```

It exists in memory for one projection. The entry it changes shows the tag in
`tags`, its id in `appliedEventIds` and a recomputed `hash`, as a stored event's
entry does (`go/internal/query/event_state.go:34-76`).

### Proposed People cards

`GET /api/suggest.json?browse=people` keeps the browse object of
`1-photo-browse-home.md` (Server browse projection). Two additions:

| Field | On | Value |
| --- | --- | --- |
| `face` | a group of kind `person`, after `covers`, absent otherwise | `{"size": "666% 500%", "position": "44.1% 20.6%"}` for `covers[0]` |
| title `Unnamed person` | a listed group without a name | key and query `face:<seed id>.<face index>`, count as every card |

### Screens

- People `/browse/people`: year rows of person cards. A named card reads the
  name; an unnamed card reads Unnamed person. Both show a face.
- Photos of an unnamed card: the bar reads the server's list title, such as
  Year 2024 · Unnamed person, and the count.
  Actions hold Name this person when editing is enabled. The prompt asks for
  the name; Enter sends the event; the Tag panel's Tag changes show a failure
  and its Retry as for any tag write. The People rail then shows the name.
- Viewer, Details and the Tag panel show `person/<name>` as a tag; the × on the
  chip removes the name from that photo.

### What leaves the host

Nothing. Descriptors come from the faces service during extraction. Grouping,
names and crops run in the gallery process, and pictures are previews under
`/files/` behind the gate and the user's filter.

## Contract changes this spec authorizes

- `browseGroup` gains `face`, omitted when absent (`go/cmd/reveries/browse_groups.go`).
- `query.Face` gains the box fractions (`go/internal/query/vectors.go:23-26`).
- The projection applies derived events before the events file
  (`go/cmd/reveries/state.go:37-62`, `:64-92`).
- The face distance table is one function used by the face search and by grouping
  (`go/internal/server/media_query.go:91-98`).
- `SCREENS.md:36`, `FLOWS.md:12-13` and `DESIGN.md:75` state that People needs
  supplied tags; they state the group rule above.

## Non-goals

- Persisted automatic clusters. The database and the events file carry every
  fact a rebuild needs.
- Automatic merging of groups with equal names, inferred names, age or gender in
  the People rail, custom pictures, a rename action (retag the person's photos).
- Configurable distance or minimum size; both are constants.
- Pets.

## Risks

- The distance table is OpenCV's published SFace value, not one measured on this
  library. The demo set gate with real weights (`tests/fixtures/demo/manifest.json`,
  `face_cases`; `inference-api/tests/models/test_demo.py:209-227`) measures it on
  recurring identities; a cross-person join lowers the table for search and
  groups together.
- Two persons who look alike share one group. Naming it tags both; the user
  removes the tag from the wrong photos, and those `removeTag` events hold.
- A new, larger face of a person becomes the seed after an import, and photos at
  the border of the old group can leave it. Photos with an explicit tag keep the
  name; a photo that had only the derived name is named again by tagging it.
- A copied link to an Unnamed person card names a seed that a rebuild can
  replace; the list is then empty and the People rail has the new card.
- Each candidate outside the listed groups scans all faces for matches. Unrelated
  faces give the worst case: each eligible candidate scans the library. The 100,000-entry latency test (`go/cmd/reveries/search_latency_linux_test.go:22-60`)
  gains a bound of 5 s for its synthetic faces and the second projection.
- A projection with derived events runs twice per accepted event; without a
  named group it runs once.

## Code pointers

- `go/internal/server/media_query.go` — the distance table and `matchesFace`,
  which define a group's membership.
- `go/internal/query/vectors.go` — `facesOf`, which reads the box with the descriptor.
- `go/internal/database/build.go` — `normalizeFaces`: box fractions, the 0.7 score
  and the `face-api` default model the groups read.
- `go/cmd/reveries/state.go` — `reloadDatabaseLocked` groups once per database;
  both reload paths derive names and project twice.
- `go/internal/query/event_state.go`, `go/internal/events/apply.go` — unchanged;
  they give derived events their order.
- `go/cmd/reveries/generation.go` — `entryMetadata` gains the entry's faces with
  their groups; `hasPerson` covers listed groups.
- `go/cmd/reveries/people.go` — unnamed person templates and face selection.
- `go/cmd/reveries/browse_groups.go` — group covers and the `face` field.
- `go/cmd/reveries/suggest.go` — Recent tags read the file's events, unchanged.
- `go/internal/export/meta.go` — reads the events file, unchanged.
- `packages/webapp/src/browse/Browse.tsx` — the cover reads `face`.
- `packages/webapp/src/navbar/Menu.tsx` — Name this person in a list's Actions.
- `packages/webapp/src/App.css` — a square cover for person cards.
- `tests/fixtures/demo/manifest.json`, `inference-api/tests/models/test_demo.py`,
  `tests/e2e/specs/demo.spec.js` — the recurring-identity fixture and its gate.
- `SCREENS.md`, `FLOWS.md`, `DESIGN.md`, `QUERIES.md` — the supplied-tag sentences
  and the `face:` card queries.
