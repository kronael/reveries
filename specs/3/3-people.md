---
status: draft
---

# People

## Problem

The owner wants to see the people in the library: each person with a profile
picture, and a tap on a person that shows their photos and the journeys they
went to.

The data exists. Extraction writes face boxes and descriptors on every entry
with a detected face. The viewer's Info panel lists the faces, and the face
search `/faces/:id/:faceIndex` finds similar faces from one seed. Nothing
groups faces across the library, nothing gives a group a name, and a journey
card in the [Journeys draft](2-journeys.md) proposes raw face-search links.

Face groups need model-specific distance thresholds. Go face search uses 0.55
for face-api and 1.128 for SFace. OpenCV's SFace threshold reflects its normalized
vectors. The proposed grouping shares those identities and thresholds with
search rather than introducing another model comparison.

## Prior art

| Pattern | Source | What Reveries takes |
| --- | --- | --- |
| Unnamed face groups, named with one text field | Google Photos, Apple Photos, Immich | A face group with a name field; the name is a tag |
| People row at the top of search | Google Photos | A People row in the search suggestions |
| Merge by giving two groups the same name | Google Photos, Immich | Name both groups the same; nothing else |
| Remove a wrong photo from a person | Google Photos, Immich | Remove the person tag from that photo |
| Profile picture is a face crop | Apple Photos, Immich | A CSS crop of an existing preview |
| Everything is a label the user can edit | PhotoPrism labels | A person is a tag |

## Approach

A person is the tag `person/<name>` on every photo that shows them. The
server groups the faces of the library at load, and it gives a group the
name of the `person/` tag that at least half of its photos carry. The other
photos of a named group get that tag as a derived tag. The only persisted
state is the tag events in the events file.

```text
database faces ──► groups (once per database generation)
                       │
events file ──► projection 1 ──► group name = person/ tag on ≥ half its photos
                       │
                       ▼
        derived addTag person/<name> on the other photos of a named group
                       │
journey + place + person derived events, then the events file
                       ▼
            projection 2 ──► every route, MCP search
                       │
                       ▼
     people rows of /api/suggest.json ──► Journeys panel, search suggestions
```

### Decisions

| Decision | Why | Test |
| --- | --- | --- |
| A person is the tag `person/<name>`. The name keeps the case the user typed; counts and matches fold case, as tag queries do | Tags replace collections (ARCHITECTURE.md, Events and tags). `tag:`, the Tag panel, the Info chips, the MCP `tag` tool, and Play cover a person with no new code. `tag ~ "person/"` lists every person | `go/internal/query` parser test: `tag:"person/Anna Maria"` parses quoted |
| Each descriptor model has one distance threshold: `face-api` 0.55, `opencv/face_recognition_sface` 1.128. The model string without its `@` revision is the key. A model without a threshold makes no groups, and a face search on it answers 400 with the model name | 0.55 is the face-api value in server search. 1.128 is OpenCV's published L2 threshold for normalized SFace features; it is the 0.363 cosine threshold of the same sample. One table serves the face search (spec 2/5), the groups, and the journey people (spec 3/2) | `go/internal/server` unit test: two SFace faces at 1.0 match and at 1.2 do not; two face-api faces at 0.5 match and at 0.6 do not; an unknown model is a 400 |
| Groups form once per database generation in one greedy pass. Faces go in order of box area, largest first, then entry id and face index. A face joins the first group whose seed has the same model and lies within the threshold; else the face is the seed of a new group | Descriptors change only with the database, so tag edits never regroup. One pass needs no index and no tuning beyond the threshold. Largest first makes the seed the face with the most pixels, which is the best descriptor and the best picture | unit test: descriptors of two persons give two groups; models never mix; the seed is the largest face; the same input gives the same groups |
| Faces narrower than 5 % of the image width do not join groups | Background people in a crowd make most of the small faces. Their descriptors are poor, and every one of them is a new seed that costs one comparison per later face | unit test: a 0.04-wide face joins no group |
| A group is listed when the user can see at least 5 of its entries | Bursts of a stranger make groups of 2 to 4. Five entries means the person comes back | `go/cmd/reveries/http_routes_test.go`: a 4-entry group is not listed; a user filter that hides one entry of a 5-entry group removes the row |
| A group's name is the `person/` tag that at least half of its entries carry after the events file, without the person tags this rule derives. A tie or no such tag leaves the group unnamed. The derived tag uses the spelling that most of those entries carry | Tags belong to photos, not faces. A photo of Anna and Bob carries both tags, so one photo cannot name a face; a majority of the group's photos can. The first projection excludes the derived person tags, so a name never feeds itself | `go/cmd/reveries/state_test.go`: 3 of 5 entries tagged `person/Anna` name the group; 2 of 5 do not |
| Every entry of a named group without the tag gets a derived `addTag person/<name>`. The person events go with the journey and place events of specs 3/2 and 3/1, before the events file, kept in memory | New photos of a named person join that person with no action. A user `removeTag` applies after the derived event, so it wins. `export meta` reads the events file, so derived tags never reach XMP sidecars | same test: a sixth entry gets the derived tag; a `removeTag` on it wins; `export meta` writes no derived person tag |
| Names derive again on every accepted tag event: the server projects the events file once, reads the names, and projects again with the derived events | A name is a tag fact, so a tag edit can change it. The groups do not change, so the cost is one extra projection per accepted event and no regrouping | same test: an accepted `addTag person/Anna` on the third entry names the group and tags the other two |
| Naming a group is one `addTag person/<name>` event on every entry of the group's query, sent from the name field | One event, the Tag panel's own mechanism. The user sees the photos that get the tag before Enter | `packages/webapp/src/gallery.browser.test.tsx`: Enter sends one event whose targets are every page of the query |
| Merging two groups is naming both with the same name. Correcting a wrong photo is removing the person tag from it | No merge editor and no face-level state. A removed derived tag stays removed because `removeTag` wins | `state_test.go`: two groups with one name give one person count; a `removeTag` on a group member survives a database reload |
| The profile picture is the largest face of the group on an entry the user can see. For a person, it is the largest named group's picture; a person without a group shows the newest photo, as a tag card does | The largest face is the sharpest face. A user filter must never show a face from a hidden photo | `http_routes_test.go`: a hidden seed entry gives the next face as the picture |
| The server sends the crop as two CSS values for a square element with the preview as its background: `size` and `position`. The square is 1.5 times the larger side of the face box, at most the shorter image side, moved inside the image. The preview is the smallest one in which the square is at least 96 px wide; else the largest | The view stays dumb: the browser sets three style properties and computes nothing. A server crop route needs image decoding and a cache for a 64 px picture. The previews already exist under `/files/` | `go/internal/server` table test: a centered face, a face at the corner, a portrait image, and the preview choice give fixed strings |
| The journeys of a person are the `journeys` rows of `/api/suggest.json` with `q` set to the person's query. Spec 2/5 gives the route `q`: every count covers only the entries that match, and rows with no match leave out | One parameter answers "her journeys", "her places", and "who appears with her" with the pass the route already runs. A per-person journey list at load is a second index of the same facts | `http_routes_test.go`: with `q=tag:"person/Anna"`, a journey with two of her photos lists with count 2 and a journey without her leaves out |
| People lives in the Journeys panel as its first row and in the search suggestions as a row of named persons | People uses the proposed Journeys panel without another phone tab. See Screens | `packages/webapp/src/gallery.browser.test.tsx`: the People row renders and a chip opens the person view |
| No new route, no new query key, no new event type, and no MCP tool | `/api/suggest.json` carries the people rows; a person is a `tag:` query; a group is a `face:` query; an agent names a person with `search` on the group's `face:` query and the `tag` tool | none |

### People rows

`GET /api/suggest.json` (spec 2/5) carries one more list, `people`:

```json
"people": [
  {"name": "Anna", "count": 412, "query": "tag:\"person/Anna\"",
   "face": {"preview": "e2/68/...-image-preview-320.jpg", "size": "666% 500%", "position": "44.1% 20.6%"}},
  {"count": 37, "query": "face:8d0728033e8a.0",
   "face": {"preview": "8d/07/...-image-preview-800.jpg", "size": "833% 625%", "position": "61.0% 12.5%"}}
]
```

- Named persons come first, by count: one row per distinct `person/` tag on
  the visible entries. `count` is the number of entries with the tag.
- Unnamed groups follow, by count, without `name`. Their `query` is the face
  search of the face in the picture.
- A row has `face`, or `cover` when the person has no named group.
- `text` narrows persons by case-insensitive prefix of the name and leaves
  out unnamed groups. `limit` applies to the list as to tags.
- The `tags` rows leave out tags with the `person/` prefix, because the
  People rows list them.

With `q=tag:"person/Anna"`, the `journeys` rows are her journeys: each
journey with at least one of her photos, with `count` as the number of her
photos in it.

A journey row's `people` (spec 3/2) holds up to three of these rows: the
groups with the most entries among the journey's members, at least 2, with
the name when the group has one.

### Screens

People lives in the Journeys panel, as its first row, and in the search
suggestions, as one more row. The proposed phone bar across the specs of phases 1 and 3 contains
Search, Tag, Places, Journeys, and Play. The current registry contains Search,
Tag, and Info. People and journeys answer "who and where" through the draft
journey cards. Search is where Google Photos puts people, and spec 3/1 proposes
places in both a panel and the suggestions.

Journeys panel, list view:

```text
│ People                                                       │
│ (Anna) (Ben) (Eva) (Tom) (  ?  ) (  ?  )   → scrolls sideways │
│ Lisbon June 2024                                             │
│ [cover]  beach · 312 photos · 9 days   (Anna) (Ben)          │
```

- One row of round 64 px pictures with the name under each: named persons
  first, then unnamed groups with "?" under them. The row hides when there
  are no rows.
- A tap on a person submits the row's `query` and keeps the panel open. The
  panel shows the person view: the picture, the name, the count, and her
  journey cards from `/api/suggest.json?q=<query>&limit=1000`. A Back row
  returns to the list. A journey card behaves as in spec 3/2.
- A tap on an unnamed group submits its `query`. The panel shows the
  picture, the count, and a name field when editing is enabled. The field is
  the chip input of `tag-input.tsx` with the person names as suggestions.
  Enter pages the group's `query` through `/api/search.json` with
  `limit=1000` for the ids, sends one `addTag person/<name>` event, and
  returns to the list. The field refuses an empty name and a name with `"`.
- A face on a journey card opens the person view, or the unnamed group view
  when the group has no name.

Search suggestions: a People row between Tags and Directories with up to
twelve named persons, each a 44 px pill with a 32 px picture and the name. A
tap submits the row's `query` and opens the Journeys panel on the person
view.

The `pages.disabled` flag `people` hides the People rows and the person
view.

| Feature | From | Click 1 | Click 2 |
| --- | --- | --- | --- |
| See the people | Stream | Journeys tab | None |
| A person's photos and journeys | Stream | Journeys tab | A person's picture |
| Find a person by name | Stream | Search field or tab | A person chip, after zero or more letters |
| A journey of a person | Person view | A journey card | None |
| Name a group | Stream | Journeys tab | An unnamed picture, then type the name and press Enter |
| Merge two groups | Stream | Journeys tab | The second group's picture, then type the first group's name and press Enter |
| Remove a wrong photo | Viewer | Tag tab | The remove control on the person chip |
| Who was on this journey | Stream | Journeys tab | A face on the journey card |

### What leaves the host

Nothing. Face detection and descriptors run in the faces service of the
inference API on a private address during extraction.
Grouping, names, and crops run in the gallery process. Pictures are the
existing previews under `/files/`, behind the same authentication and user
filter as every tile.

## Non-goals

- Pets, as a separate kind.
- Face-level names. A name belongs to photos, through a tag.
- A rename action. A rename is a tag edit on the person's stream: select
  all, add the new tag, remove the old one.
- Hiding a person or a group. Removing the person tag from all photos
  removes the person; an unnamed group stays in the list.
- Configurable thresholds and minimum group size. They are constants.
- An MCP tool for groups. An agent uses the face search and the `tag` tool.

## Risks

- The SFace threshold is OpenCV's published value, not a value measured on
  this library. The 176-photo corpus has 14 faces and no labeled repeated
  person, so grouping precision is unmeasured. One pair at 1.111 forms a
  group of 2, under the minimum of 5.
- Greedy grouping depends on the order of faces. A new, larger face of a
  person becomes the new seed after an import, and the group can gain or lose
  border faces. Names survive because they are tags.
- A large import of a named person's new photos can drop the tagged share
  of the group below half. The group then shows as unnamed with her picture,
  and naming it again with her name restores it.
- The group's `query` is the face search of its picture face, not the list
  of grouped faces. It can show a few border photos that the greedy pass put
  in a neighbor group. Naming tags what the stream shows.
- Two persons who look alike share one group. Naming it tags both; the user
  removes the tag from the wrong photos, and the group keeps the name.
- Grouping costs one comparison per face and seed. Random descriptors are the
  worst case, because every face is a seed: `search_latency_linux_test.go` of
  spec 2/5 gains one check that groups its 10,000 synthetic faces in under
  5 s. The
  load runs on the refresh path while the old generation serves requests.
- Every accepted tag event projects the events twice. The same latency test
  gains an accept check on its 100,000 entries with a bound of 1 s; the cost
  of one projection at that size is unmeasured.
- Naming pages the whole group for ids. One event body is at most 1 MiB,
  which holds about 24,000 ids.
- A person tag written by MCP with a `"` in the name makes a `query` that the
  parser rejects; the search shows the 400 message.
- `QUERIES.md` states the 0.55 face threshold for every model. It changes
  with the code.

## Code pointers

These existing modules are extension points for the draft. They do not imply
that the proposed feature or its checks are implemented.

- `go/cmd/reveries/state.go` — the generation load. The groups build once
  per database load; the names and the derived person events build on every
  events projection, with the journey and place events.
- `go/internal/query/event_state.go` — `ProjectEvents`; it does not change
  and runs twice per projection.
- `go/internal/events/apply.go` — the tag mechanism of the derived events;
  it does not change.
- `go/internal/server/media_query.go` — the current face thresholds and seed
  matching for the proposed grouping code.
- `go/internal/query/vectors.go` — descriptor validation and identity.
- `go/internal/database/build.go` — `normalizeFaces`: the box fields, the
  0.7 detection score, and the `face-api` default model the groups read.
- `go/internal/export/meta.go` — reads the events file only, so derived
  person tags never reach XMP sidecars.
- `go/cmd/reveries/events.go` — `maxEventRequestBytes`, the bound on one
  naming event.
- `go/cmd/reveries/mcp.go` — the tool list, which does not change.
- `inference-api/faces.py` — the SFace descriptors, normalized to unit
  length.
- `packages/webapp/src/panels/TagPanel.tsx` — the tag input pattern for the
  proposed name field.
- `packages/webapp/src/panels/useTagWrites.ts` — immediate event requests.
- `packages/webapp/src/single/Details.tsx` — the Info panel face rows; the
  person tags show as chips.
- `packages/webapp/src/navbar/Pages.schema.json` — the `people` flag;
  `pnpm build:config` regenerates `reveries.config.schema.json`.
- `SCREENS.md` and `ARCHITECTURE.md` — the V1 screens and the shared panel slot.
- `packages/webapp/src/panels/SearchPanel.tsx` — the suggestion surface to
  extend with a People row.
- `specs/2/5-server-owned-search.md` — the suggestion route, its `q`
  parameter, and the face threshold table.
- `specs/3/2-journeys.md` — the Journeys panel and the journey `people`
  rows.
- `go/cmd/reveries/state_test.go`, `go/cmd/reveries/http_routes_test.go`,
  `packages/webapp/src/gallery.browser.test.tsx` — the tests named
  above; the grouping and crop unit tests live in `go/internal/server`.
