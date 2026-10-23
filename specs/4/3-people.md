---
status: planned
---

# People

People is the gallery category that groups the faces of the library into persons
without being told who they are, and lets a user give a group a name once.

## Problem

The owner wants persons grouped by recognizing their faces automatically: the
gallery does not know the names, but it can group, and a name given later stays.

The data exists and nothing groups it. Extraction writes a face box and a
unit-length SFace descriptor for every detected face (`inference-api/faces.py:97-102`),
the database keeps boxes as fractions of the image with the descriptor model
(`go/internal/database/build.go:740-784`), and the face search
`face:<id>.<index>` finds the entries whose face lies within a model-specific
distance of one seed face (`go/internal/server/media_query.go:85-104`, `:177-195`).
The People rail lists only supplied `person/<name>` tags
(`go/cmd/reveries/browse.go:96-104`, `:128`; `SCREENS.md:36`), so a library
without hand-made person tags has no People.

## Approach

A group is the face search of one seed face. Seeds are chosen once per database
generation: faces in order of box area, largest first, and a face becomes a seed
when no earlier seed matches it. A group with three or more photos is listed. The
People rail shows a listed group without a name as an Unnamed person card whose
query is the seed's face search, and a named person as the `person/<name>` tag
card it is today. A group's name is the `person/` tag that most of its tagged
photos carry, and the name reaches the group's other photos as a derived tag
event applied before the events file, so an explicit `removeTag` wins. Naming is
an ordinary `addTag person/<name>` on the photos the user sees. Nothing new is
persisted: the events file holds the names, the database holds the faces.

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

| Decision | Why | Test |
| --- | --- | --- |
| A group is the set of entries the face search of its seed returns: an entry with a face of the seed's exact model and dimensions within the model's distance (`media_query.go:177-195`). The distance table is the face search's, 0.55 for `face-api` and 1.128 for `opencv/face_recognition_sface` (`media_query.go:91-98`), shared through one function | The card's query is `face:<seed>.<index>` and its count is the group's size; both come from one definition, so the count a card shows is the number of photos it opens. One table serves search and groups, so a future change moves both | `go/cmd/reveries/people_test.go`: for every listed group, the entries of `face:<seed>.<index>` equal the group's members; a face-api face never joins an SFace seed |
| Seeds are chosen in one pass over faces sorted by box area descending, then entry id, then face index. A face narrower than 5 % of the image width is no seed; it joins a group as the face search finds it. A face becomes a seed when no earlier seed of its model lies within the distance | The largest face is the sharpest descriptor. Small faces are crowd faces with poor descriptors; each would be a seed and cost one comparison per later face. One pass needs no index and no tuning beyond the table | `people_test.go`: two persons' descriptors give two seeds; the seed is the largest face; a 0.04-wide face seeds no group and joins its person's group; the same input gives the same groups |
| A group lists when it has three or more entries, counted over the whole library; a user's card shows the members that user sees | Bursts of a stranger make groups of one or two. Counting at generation keeps one pass per request and leaks nothing: a filtered user sees only visible members | `go/cmd/reveries/browse_test.go`: a two-photo group has no card; a three-photo group has one whose count is the user's visible members |
| A listed group's name is the `person/<name>` tag, matched case-folded as tag queries are, that the most of its members carry; a tie leaves the group unnamed. Owned tags (`4-user-tags.md`) never name a group. The derived spelling is the spelling most members carry, bytewise smallest on a tie | One tagged photo names a whole group, which is the owner's "name once". Counting tagged members only means an import of untagged photos never removes a name. A photo of Anna and Bob carries both tags; the group of Anna's face has Anna on every tagged member and Bob on some, so the plurality is Anna | `go/cmd/reveries/state_test.go`: one `addTag person/Anna` on one member names a five-photo group; `person/anna` and `person/Anna` count together and the card reads the majority spelling; a group tagged Anna and Bob two each stays unnamed |
| Every member of a named group without the tag receives a derived `addTag person/<name>` event, id `person/<seed id>.<face index>`, in memory, applied before the events file. Names derive again whenever the events project | `query.ProjectEvents` takes one list of events (`go/internal/query/event_state.go:15`), so derived events cost no new mechanism, and `events.Apply` runs them in order (`go/internal/events/apply.go:10-42`), so a stored `removeTag` wins over a derived name. `export meta` reads the events file (`go/internal/export/meta.go:140-143`), `GET /api/events.json` reads the file (`go/cmd/reveries/events.go:86-116`) and Recent tags read the file's events (`go/cmd/reveries/suggest.go:123-139`), so a derived tag reaches no sidecar, no event list and no suggestion of recent tags | `state_test.go`: the sixth photo of a named group carries the tag in `/api/search.json`, `/api/entry/{id}` and `/api/database.json`; a `removeTag` on it wins and survives a reload; `/api/events.json` and `export meta` carry no derived tag; the entry's `appliedEventIds` holds `person/<seed>.<index>` |
| An Unnamed person card is a group card of kind `person`, title `Unnamed person`, key and query `face:<seed id>.<face index>` scoped like every card, listed in each year it has members. A user sees the card only when the seed photo is visible to that user | The card opens exactly what it counts. The face search resolves its seed among the user's visible entries (`media_query.go:68-73`), so a hidden seed would open an empty list | `browse_test.go`: the card's query returns its count; a user whose filter hides the seed gets no card and no hint of it |
| A named person is the `person/<name>` tag card People shows today (`browse.go:96-104`, `:339-349`). A named group has no Unnamed person card | Tags belong to photos. `tag:`, the Tag panel, the Details chips, the MCP `tag` tool and Play cover a person with no new code | `browse_test.go`: after naming, People has one card for the name and none titled Unnamed person |
| The cover of a person card is the largest face among the card's visible members in scope, cropped by CSS; a named card without a known face keeps the newest member. The server sends the crop as `face: {"size": "<w>% <h>%", "position": "<x>% <y>%"}` for a square cover with the largest image preview as its background. The square is 1.5 times the larger face side, at most the shorter image side, moved inside the image | The largest face is the sharpest. The browser sets two style properties and computes nothing; a server crop route needs image decoding and a cache for a 64 px picture, and the previews already exist under `/files/`. The square cover keeps the image proportions under percentage sizes | `go/cmd/reveries/people_test.go`: a centred face, a face at a corner and a portrait image give fixed strings; `browse_test.go`: a hidden member is never the cover |
| Naming is Name this person in the Actions of a photo list whose query holds a face seed: one prompt for the name, then one `addTag person/<name>` on every loaded photo of the list. Merging two groups is naming both the same. Correcting a wrong photo is removing the tag on that photo | One event, the Tag panel's own mechanism, and the user sees the photos that get the tag. A removed tag stays removed because `removeTag` wins. Selecting photos and adding `person/<name>` by hand does the same | `packages/webapp/src/browse/browse.browser.test.tsx`: Name this person sends one event whose targets are the loaded photos and whose action is `addTag person/Anna`; the button is absent without a face seed and when editing is disabled |
| People lists when a visible entry carries a person tag or belongs to a listed group; the `people` and `tag` page flags still hide it (`browse.go:71-73`) | The category stays absent from a library without faces or names | `browse_test.go`: a library with one listed group and no person tag shows People |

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
- Photos of an unnamed card: the heading reads Unnamed person and the count.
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

- `browseGroup` gains `face`, omitted when absent (`go/cmd/reveries/browse.go:30-39`).
- `query.Face` gains the box fractions (`go/internal/query/vectors.go:23-26`).
- The projection applies derived events before the events file
  (`go/cmd/reveries/state.go:37-62`, `:64-92`).
- The face distance table is one function used by the face search and by grouping
  (`go/internal/server/media_query.go:91-98`).
- `SCREENS.md:36`, `FLOWS.md:12-13` and `DESIGN.md:75` state that People needs
  supplied tags; they state the group rule above.

## Non-goals

- Persisted group ids, seeds, assignments, aliases or exclusions. The events file
  and the database carry every fact a rebuild needs.
- A new query key or route. `face:` opens a group, `tag:` opens a person,
  `POST /api/events` names one.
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
- Grouping costs one comparison per face and seed, twice: seed selection and the
  match sets. Random descriptors are the worst case, because every face is a
  seed. The 100,000-entry latency test (`go/cmd/reveries/search_latency_linux_test.go:22-60`)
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
- `go/cmd/reveries/browse.go` — Unnamed person templates, the face cover and `face`.
- `go/cmd/reveries/suggest.go` — Recent tags read the file's events, unchanged.
- `go/internal/export/meta.go` — reads the events file, unchanged.
- `packages/webapp/src/browse/Browse.tsx` — the cover reads `face`.
- `packages/webapp/src/navbar/Menu.tsx` — Name this person in a list's Actions.
- `packages/webapp/src/App.css` — a square cover for person cards.
- `tests/fixtures/demo/manifest.json`, `inference-api/tests/models/test_demo.py`,
  `tests/e2e/specs/demo.spec.js` — the recurring-identity fixture and its gate.
- `SCREENS.md`, `FLOWS.md`, `DESIGN.md`, `QUERIES.md` — the supplied-tag sentences
  and the `face:` card queries.
