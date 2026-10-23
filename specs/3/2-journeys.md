---
status: draft
---

# Journeys

## Problem

A library of ten thousand photos holds a few hundred journeys: holidays, city
trips, weekends away, day trips. The stream shows them as one long date
order. A visitor who wants "the Lisbon trip" scrolls, or guesses a query. The
data to find the trip is already in every entry: a date, GPS coordinates, an
address from reverse geocoding, a SigLIP embedding, face descriptors, and
object classes.

Google Photos and Apple Photos group such photos into trips, name them by
place and month, type them by scene, and show who was there. Reveries keeps
photos private, so the same grouping must run on the host with the data the
host already has. This draft proposes a Journeys panel and fourth phone tab
using the shared panel slot in [ARCHITECTURE.md](../../ARCHITECTURE.md).

## Prior art

| Pattern | Source | What Reveries takes |
| --- | --- | --- |
| A trip is a span of photos taken away from home | Apple Photos Memories, Google Photos trip memories | Time and distance gaps against a home point; nothing else |
| Title from place and month | Google Photos, Apple Photos | "Lisbon June 2024" |
| A user sets the home address | Google Photos memory settings | A configured place named `Home` wins over inference |
| Themed trip memories by scene | Apple Photos Memories | A fixed list of six scene types, scored against the photos |
| Faces on the trip card | Apple Photos, Google Photos | Up to three faces per journey, each a link to the person or the face group of [People](../4/3-people.md) |
| Everything is a label the user can edit | PhotoPrism labels | A journey is a tag; a correction is a tag edit |

## Approach

A journey is a tag, and so is each experience inside it: a hike, a beach
afternoon, a dinner. The server derives both tags from the entries at load
time, in the same way it applies the event log. The browser shows a list of
those tags and filters the stream by one of them. One new storage file,
`journey-prompts.json`; no new event type, no new route, no new query key, no
browser logic beyond a two-level list.

```text
database + events file + journey-prompts.json + config places
        │
        ▼ server load, once per database generation
  home point ──► away / home per entry ──► spans ──► title ──► type
        │                                    │
        │                                    ▼ inside each span
        │                      smaller gaps + scene change ──► experiences
        ▼
  derived addTag events    journey/<type>/<title>      (memory only)
                           experience/<type>/<date> <n>
        │
        ▼ events.Apply, then the events file on top
  projected entries ──► /api/search.json, /api/entry/{id}, MCP search
        │
        ▼ group by journey tag, then by experience tag
  journeys rows of /api/suggest.json ──► Journeys panel ──► tag:"..."
```

### Decisions

| Decision | Why | Test |
| --- | --- | --- |
| Journey tags are derived `addTag` events that the server applies before the events file at load. They stay in memory and are never written to a file | `events.Apply` already projects tags from events, and every route reads the projected generation. A user `removeTag` applies after the derived event, so it wins. `export meta` reads the events file, so derived tags never reach XMP sidecars | `go/cmd/reveries/state_test.go`: a generation carries journey tags; a `removeTag` event for one photo wins; `export meta` writes no journey tag |
| Derivation runs once per database generation, before events | Tag edits reproject events on every accept; detection reads only dates, coordinates, and embeddings, which events never change | `go/cmd/reveries/state_test.go`: an accepted tag event reuses the derived entries |
| Home is a configured place named `Home` ([Places](1-places.md)); without one, the 0.05° cell with the most distinct shooting days | Distinct days, not photo counts: a two-week trip has many photos but few days; home has years of days. A moved house gets a second `Home` in config | `go/internal/server` unit test: 30 days near A and 5 days near B infers A; a `Home` place overrides |
| Away means more than 30 km from every home point; no coordinates means unknown | Daily life stays within 30 km. Below it the map covers "around home". Unknown photos join a journey by date only | unit test: a 20 km photo is home, a 40 km photo is away |
| A journey is a maximal run of away photos in date order with gaps of at most 72 h and no home photo between two of them, with at least 3 away photos | The user can predict a plain gap rule and fix the rare miss with one tag edit. Density clustering cannot be predicted and cannot be fixed by hand | unit test: a home photo splits; a 4-day gap splits; a 2-photo stray is dropped |
| Members are every entry dated inside the span, including entries without coordinates | A camera without GPS still took part in the trip | unit test: an unlocated photo inside the span gets the tag |
| Title is `<Place> <Month Year>`. Place is the `city` shared by at least half of the located members, else `state`, else `country`, else absent. A span over two months reads `June to July 2024` | Reads like the products users know. Address fields already exist on every geocoded entry | unit test: 60 % Lisbon gives `Lisbon June 2024`; a split gives `Portugal June 2024`; no address gives `June 2024` |
| Type is one of `beach`, `city`, `mountains`, `snow`, `countryside`, `celebration`, or `trip`: the prompt with the highest mean cosine similarity over members with a compatible embedding, when that mean is at least 0.05 and leads the runner-up by 0.01; otherwise `trip` | Six prompts and one dot product per photo. The 0.05 floor is the semantic plugin's own cutoff, so the same corpus tunes both | unit test with unit vectors; `inference-api/tests/models/test_pipeline.py`: the corpus photos labeled relevant to its beach query type as `beach` |
| Prompt vectors come from `journey-prompts.json` under the storage directory, written by extraction once per model identity | The server must not call inference at startup. Extraction already talks to the embeddings service, and a storage-level file has precedent in `extraction-failures.ndjson` | `go/internal/extractor/pipeline_test.go`: the file is written once, rewritten on a new model identity, absent without the embeddings capability |
| People are the face groups of [People](../4/3-people.md) with the most entries among the journey's members, at least 2 each, at most three | One grouping for the library, built once per generation with the face search's thresholds. A named group shows the name, so the card says who was there | `go/cmd/reveries/http_routes_test.go`: a journey lists its three largest groups, a group with one entry in it is left out, and a named group carries its name |
| Cover is the member with the highest score for the chosen type prompt; `trip` uses the first member | The score exists already; the most typical photo is the best cover | unit test: the top-scoring member is the cover |
| The tag reads `journey/<type>/<title>` | One string carries both facts. `tag ~ "journey/beach/"` lists every beach journey with the existing contains operator | `go/internal/query` parser test: the tag value parses quoted |
| Inside a journey, members in date order split into experiences at a gap over 3 h, a jump over 2 km between located photos, or a pause over 30 min whose two photos have a SigLIP similarity below 0.3 | The journey rule with smaller numbers, plus one scene cut. The scene cut needs a pause so a burst of a child and the sea in one afternoon stays together; 0.3 is well under the 0.5 the similar-photo search calls "similar" | the experiences table test in `go/internal/server`: a 3 h gap splits; a 2 km jump splits; a 40 min pause at similarity 0.2 splits; a 10 min pause at 0.2 does not; equal photos never split |
| An experience has at least 3 photos; a shorter run joins the experience before it, or the one after it when it is first | Every member sits in exactly one experience, and a stray dissimilar frame makes no card | same test: a 2-photo run joins its predecessor |
| Experience type comes from the same scoring with its own six prompts: `hike`, `beach`, `meal`, `sightseeing`, `museum`, `water`, else `moment` | Same code, same file, same gate. Activities differ from scenes, so the list differs | the type unit test runs on both lists |
| The experience tag reads `experience/<type>/<date> <n>`, with the date of its first photo and its ordinal in that day | Unique across the library because journeys do not overlap, and short enough for a chip. The card shows type, date, and count, not the tag | unit test: two experiences on one day get `1` and `2` |
| Rename, merge, and split are bulk tag edits in the Tag panel: select the photos, add the target tag, remove the old one. A typed `experience/hike/Sintra` makes a card | One mechanism for every correction, and the one users already know. No journey-specific editor | `go/cmd/reveries/state_test.go`: a user `addTag` with the prefix appears as a card |

### Journey list

`GET /api/suggest.json` of spec 2/5 carries one more list, `journeys`, newest
first. Each row is `{tag, query, type, title, start, end, count, cover,
people, experiences}`. `query` is the ready `tag:"…"` string the browser
submits, as every suggestion row carries one. `start` and `end` are the dates
of the first and last member, `count` is the number of entries that carry the
tag after events, `cover` is a relative preview URL, and `people` holds up to
three people rows of [People](../4/3-people.md), with the name when the group has
one. The counts and the pictures cover the user's visible entries only. `experiences` holds
`{tag, query, type, start, end, count, cover}` rows in date order, grouped
from the `experience/` tags of the journey's members, so a user-made
experience tag appears too. `text` and `limit` apply to journeys as to tags.
The search box does not render journeys.

The `tags` rows leave out tags with the `journey/` and `experience/`
prefixes, because the Journeys panel lists them. The browser has no
journey-specific line.

MCP gains no tool (ARCHITECTURE.md, In-process MCP). An agent finds journeys with `search` and
`tag ~ "journey/"`; every returned entry carries its tags.

### Journeys panel

The Journeys panel is a registry entry from the screen simplification: id
`journey`, label "Journeys", the fourth phone tab, route `/journeys`. The
`pages.disabled` flag `journey` hides it.

- The panel is a list of cover cards: the cover, the title, and one line
  `beach · 312 photos · 9 days`, then the face thumbnails. Cards come from
  the `journeys` rows of `/api/suggest.json` with `limit=1000` and nothing
  else.
- A tap on a card submits the row's `query`, `tag:"journey/beach/Lisbon
  June 2024"`, and keeps the panel open, as a Tag panel card does. The panel
  then shows the journey's header row and its experience cards: cover, type,
  date, and count, in date order. A Back row returns to the journey list.
- A tap on an experience card submits its `query`.
- A tap on a face opens the person view of [People](../4/3-people.md), or
  the group view when the group has no name.
- People puts a People row above the cards.
- In the viewer the panel shows the card whose tag the current item carries,
  and the card of its experience, or "No journey".
- Empty: "No journeys yet. Journeys need photos with a location."

A photo's tag chips, in the Tag panel and the Info panel, show the journey
and experience tags like any tag. The remove control on a chip excludes the
photo. To add a photo, the user types the tag in the Tag panel; the All tags
grid does not list journey tags.

| Feature | From | Click 1 | Click 2 |
| --- | --- | --- | --- |
| Browse journeys | Stream | Journeys tab | A card filters the stream and lists experiences |
| Open an experience | Journeys panel | A journey card | An experience card filters the stream |
| Who was there | Stream | Journeys tab | A face opens the person |
| This photo's journey | Viewer | Journeys tab | The card opens the journey |
| Exclude this photo | Viewer | Tag tab | The remove control on the journey or experience chip |
| Add a photo to a journey | Viewer | Tag tab | Type the journey tag, Enter |
| Merge two experiences | Experience stream | Tag tab | Select all, type the other experience's tag, Enter |
| Journey on the map | Journey stream | Places tab | A marker or a cluster |
| All beach journeys | Stream | Search field | `tag ~ "journey/beach/"` and Enter |
| All hikes | Stream | Search field | `tag ~ "experience/hike/"` and Enter |

### What leaves the host

No photo data. The twelve fixed prompt texts go to the configured embeddings
service during extraction. That service runs on a private address under the
plugin contract. Coordinates, dates, faces, and embeddings stay in the
gallery process.

## Non-goals

- A journey or experience editor. Bulk tag edits cover rename, merge, split,
  and dismiss.
- Experiences outside a journey. Days at home are not split.
- Journeys for a library without GPS data.
- Captions, highlights, music, or a generated slideshow. Play
  plays any journey in date order.
- Configurable thresholds. The rules are constants.
- A `journey:` query key. `tag:` is the key.

## Risks

- A later import can change a title, for example when the dominant city
  flips. The tag string changes, and `removeTag` events for the old string
  stop matching: an excluded photo reappears and the user removes it again.
  No data is lost.
- A library with few located photos can infer home at the wrong place, for
  example at the longest trip. A `Home` place in config fixes it.
- English prompts and a cutoff tuned on 176 licensed photos. Precision on a
  real library is unmeasured until the model gate runs on one.
- The raw tag string shows in the status strip and the URL. The browser shows
  it as it shows any tag query.
- Derived event ids appear in `appliedEventIds` of projected entries.
- Typing a journey tag by hand means typing `journey/beach/Lisbon June
  2024` exactly. The Info chips show the string to copy.
- Prompt vectors appear only after an extraction with the embeddings
  capability. Until then every journey is `trip` and every experience is
  `moment`.
- The scene cut over-splits a long afternoon with pauses and changing
  subjects. A merge is two bulk tag edits. The 0.3 cut is tuned on the same
  176-photo corpus as the type gate and is unmeasured on a real library.
- Every member carries two derived tags. The Info panel shows both chips.

## Code pointers

These existing modules are extension points for the draft. They do not imply
that the proposed feature or its checks are implemented.

- `go/cmd/reveries/state.go` — the generation load. Derived journey and
  experience events are built here once per database load and applied before
  the events file.
- `go/internal/query/event_state.go` — `ProjectEvents` applies the combined
  list; it does not change.
- `go/internal/events/apply.go` — the tag mechanism the derived events use;
  it does not change.
- `go/internal/query/vectors.go` — vector identity and cosine similarity.
- `go/internal/server/semantic.go` — the 0.05 semantic cutoff for type scoring.
- `go/internal/extractor/pipeline.go`,
  `go/internal/extractor/api_client.go` — extraction writes
  `journey-prompts.json` through the embeddings client.
- `go/internal/export/meta.go` — reads the events file only, so derived tags
  never reach XMP sidecars.
- `go/cmd/reveries/config.go` — reads `places` for the home points.
- `packages/webapp/src/navbar/Pages.schema.json` — the `journey` flag;
  `pnpm build:config` regenerates `reveries.config.schema.json`.
- `packages/webapp/src/panels/TagPanel.tsx` — the cover card grid the Journeys
  panel copies.
- `packages/webapp/src/panels/registry.ts` — the registry for a proposed panel.
- `ARCHITECTURE.md` — the shared panel slot (Browser state).
- `go/cmd/reveries/suggest.go` — the suggestion route to extend with journey
  rows and the draft tag exclusions.
- `ARCHITECTURE.md` — the MCP tool list (In-process MCP), which this spec
  leaves unchanged.
- `go/cmd/reveries/state_test.go`, `go/internal/extractor/pipeline_test.go`,
  `inference-api/tests/models/test_pipeline.py` — the tests named above.
