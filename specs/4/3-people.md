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
`person/<name>` tag. Grouping limits are fractions of the face search's
model-specific distance (`go/cmd/reveries/face_groups.go`,
`go/internal/server/media_query.go`).

## Approach

A group is a set of faces with a running sum of their vectors. Faces are added
to groups, at a start and at every database reload, and groups that come close
become one. A listed group has a seed face whose face search opens the group. The
People rail shows a listed group without a name as an Unnamed person card whose
query is the seed's face search, and a named person as the `person/<name>` tag
card it is today. A group's name is the `person/` tag that most of its tagged
photos carry, and the name reaches the group's other photos as a derived tag
event applied before the events file, so an explicit `removeTag` wins. Naming is
an ordinary `addTag person/<name>` on the photos the user sees. The events file
holds names and explicit merges. The database holds the faces.

```text
database faces ──► groups (kept across database reloads)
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

1. A group is kept as the sum of its face vectors, the sum of their squared
   lengths and a count. The distance between a face and a group, or between two
   groups, is the root mean square distance over all pairs of their members.
   A face joins the nearest group under 0.8 of the model's search distance, or
   starts one. A group that gained a face absorbs each group under 0.92 of that
   distance. Only the same model, revision and dimensions are compared. The
   search distances are 0.55 for `face-api` and 1.128 for
   `opencv/face_recognition_sface` (`media_query.go`). Both limits are
   constants.

   The gallery calls inference services on loopback or a private LAN address.
   Photos and face descriptors can reach the configured LAN inference host.
   The faces service gets the 1280-pixel preview, or the largest one that
   exists. YuNet runs with its long side at 1600, scaled up when smaller, and
   at 600, never scaled up. Faces that score 0.75 or more are joined by
   non-maximum suppression at overlap 0.3. On 500 event pictures of the public
   WIDER FACE validation set this finds 68.4% of the faces, against 55.2% for
   one pass on the 800-pixel preview with a floor of 0.7 and a retry at 600
   when it found none. Precision is 95.6% for both, and 359 pictures of
   animals, statues and pictures from Open Images raise 84 false alarms for
   both. SFace matching excludes a face centered inside a detected COCO animal
   unless a person box also contains its center. The stored descriptor and
   face index stay intact.

   An import repeats the results of the older Reveries detector
   (`runtimeVersion` `detector/2:`) from stored previews, 100 photos at a time.
   Names are tags on photos, so they stay.

   Comparing with every member keeps a person in one group when their photos lie
   far from any single face, and keeps out a stranger who is close to one face
   only. On a public set of 45 people and 239 strangers (1411 faces) the
   single-seed rule (every face within 1.128 of one face) makes 81 cards, 73 of
   them for the 45 people (1.62 each) and 8 for strangers, 47 with two people.
   This rule makes 55 cards, 1.22 per person, 3 with two people, and leaves 4.3%
   of the faces in no card. A merge limit of 0.95 makes 1.11 cards per person
   and puts 2.1% of the faces on another person's card, against 0.8% at 0.92.
   Two people in one card are worse than one person in two, so the limit is
   0.92. One limit for join and merge at 0.92 gives 1.24 cards per person and
   1.3% wrong faces; join without merge at 0.95 gives 1.24 and 2.0%. No data
   measures the face-api limits.

   `people_test.go` checks both limits for both models, a chain of faces that
   makes one card, two similar strangers who share none, and a new photo that
   makes two groups one.

2. Faces are added by box area descending, then entry id, then face index. A
   database reload keeps the group of each face whose photo's descriptors did
   not change, sums those groups again, and adds only the other faces. A group
   that gained a face is checked for a merge. A kept face is never compared
   again, so a wrong join stays until the gallery restarts, and a restart can
   group the library differently.

   One load adds at most 200 faces and the file watcher adds the rest in steps
   of 200, so a start does not wait for the whole library. On the
   public set of decision 1 the steps make 52 cards, 1.16 per person, 4 with two
   people, and put 2.1% of the faces on another person's card. One pass over all
   faces puts 0.8% there, and the single-seed rule 12.1%.

   Grouping reads all faces at a load and only the photos of the added faces in
   a step. Until the last step each group holds one vector, its sum, and
   afterwards none. Each step then projects the library like a new tag does.

   The largest face is the sharpest descriptor. One pass needs no index.

   `people_test.go` checks a new photo, a deleted photo and a changed
   descriptor across reloads, that the same input gives the same groups, and
   that the watcher finishes a library larger than one step.

3. A group lists when it has three or more entries across the whole library
   and a face at least 5 % of the image wide. Its seed is the largest such face
   and stays the seed while it is in the group. A user's card shows the members
   that user sees.

   Bursts of a stranger make groups of one or two. Counting at generation keeps
   one pass per request. A filtered user sees only visible members.

   `people_test.go` checks that a narrow face joins a group but seeds none, and
   that a new larger face does not replace the seed. A card's link and hidden-seed
   rule follow the seed.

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

   People cards are ordered by points, highest first, after Photos with people.
   Each photo counted on the card gives one point divided by the faces detected
   in it, at least one. Ties go by count, then key. A name adds nothing.
   `browse_test.go` checks the order and that a filtered photo gives no points.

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
    identifies a photo, face index and box. A face matches an anchor on the
    same photo when their centres lie within half a box side, so a new
    detection keeps the merge. Each projection includes the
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

- Persisted automatic clusters. The groups live in memory; the database and
  the events file carry every fact a start needs.
- Automatic merging of groups with equal names, inferred names, age or gender in
  the People rail, custom pictures, a rename action (retag the person's photos).
- Configurable distance or minimum size; both are constants.
- Pets.

## Risks

- The distance table is OpenCV's published SFace value, not one measured on this
  library. The two grouping fractions are measured on public faces. The demo set gate with real weights (`tests/fixtures/demo/manifest.json`,
  `face_cases`; `inference-api/tests/models/test_demo.py:209-227`) measures it on
  recurring identities; a cross-person join lowers the table for search and
  groups together.
- Two persons who look alike share one group. Naming it tags both; the user
  removes the tag from the wrong photos, and those `removeTag` events hold.
- A restart adds every face again, so it can move photos between groups and
  choose other seeds. Photos with an explicit tag keep the name; a photo that
  had only the derived name is named again by tagging it.
- A copied link to an Unnamed person card names a seed that a restart or a merge
  can replace; the face search then matches by distance alone.
- A hidden seed hides the whole card from users who cannot see it.
- Children and photos decades apart are the hard case: on FG-NET (998 faces, 82
  people) 19 of 129 cards hold two people.
- The steps after a start compare each face with each group on one core: 7
  minutes of grouping for 60,000 faces in 20,000 groups on a desktop CPU, the
  longest step 3 seconds. A new tag waits for the running step. Not measured on
  a Raspberry Pi. The 100,000-entry latency test (`go/cmd/reveries/search_latency_linux_test.go`)
  has a bound of 5 s for grouping its synthetic faces.
- A projection with derived events runs twice per accepted event; without a
  named group it runs once.

## Code pointers

- `go/internal/server/media_query.go` — the distance table, and `matchesFace`,
  which opens a seed's group.
- `go/internal/query/vectors.go` — `facesOf`, which reads the box with the descriptor.
- `go/internal/database/build.go` — `normalizeFaces`: box fractions, the 0.7 score
  and the `face-api` default model the groups read.
- `go/cmd/reveries/state.go` — `reloadDatabaseLocked` updates the groups;
  both reload paths derive names and project twice.
- `go/internal/query/event_state.go`, `go/internal/events/apply.go` — unchanged;
  they give derived events their order.
- `go/cmd/reveries/generation.go` — `entryMetadata` gains the entry's faces with
  their groups; `hasPerson` covers listed groups.
- `go/cmd/reveries/face_groups.go` — the groups of faces and their listed cards.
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
