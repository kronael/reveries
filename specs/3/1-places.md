---
status: draft
---

# Places

## Problem

Every geotagged photo carries coordinates, and the map shows them. Names are
another matter. The `geoReverse` extraction step asks
`https://nominatim.openstreetmap.org` for an address, one photo at a time,
and the default configuration enables it. A private gallery therefore sends
the exact position of every photo to a public service. Operators who turn it
off lose `city`, `state`, and `country` on every entry, and with them the
address rows in Details, the `location:` query, and the titles in
[Journeys](2-journeys.md).

Public names are also not the names people use. "Home" and "Grandma's" are
not in any gazetteer, yet they are the places a visitor searches for.

## Prior art

| Pattern | Source | What Reveries takes |
| --- | --- | --- |
| Reverse geocoding from a local GeoNames extract | Immich | The `cities500` dataset, most populous place per squared distance within a radius, no network per photo |
| Places as cards or chips with counts | Immich Places, PhotoPrism Places | A chip row of place names that filters the stream |
| A user-set home address | Google Photos memory settings | Configured places with a name, a point, and a radius |
| A map that filters the stream | Immich, PhotoPrism | A proposed Places panel using the shared panel slot of ARCHITECTURE.md |

## Approach

Two sources of names, one output each.

- Public names come from a GeoNames extract on the host. The existing
  `geoReverse` step resolves them offline and writes the artifact it already
  writes, so the database mapper and every consumer of `city`, `state`, and
  `country` do not change.
- Personal names come from `places` in the configuration. The server tags
  every entry inside a place's radius with the place name, as a derived
  `addTag` event at load, the mechanism of spec 3/2. A personal place is a
  tag, so `tag:`, the Tag panel, the Details chips, and MCP `search` and `tag`
  cover it.

```text
extract                                   server load
GPS ──► best GeoNames row ≤ 25 km         config places ──► entries within radius
        └─► geo-reverse.json                      └─► derived addTag "Home"
                └─► city/state/country                    └─► tag:Home
```

### Decisions

| Decision | Why | Test |
| --- | --- | --- |
| `extractor.geoReverse.url` defaults to empty. Nominatim runs only when the operator sets a URL | Privacy by default. An explicit URL is informed consent; a default is not | `tests/fixtures/contracts/commands.json`: the defaults command prints an empty URL |
| With an empty URL the step resolves offline against `extractor.geoReverse.geonames`, a directory that holds `cities500.txt`, `admin1CodesASCII.txt`, and `countryInfo.txt`; default `{configDir}/geonames` | GeoNames is CC BY 4.0, about 200 000 rows, and the dataset Immich ships. Three plain tab-separated files need no database | `go/internal/extractor/pipeline_test.go` with a small fixture extract under `go/internal/extractor/testdata` |
| The result is the row within 25 km by great-circle distance with the highest `population / (distance + 1)²`, found through a 1° grid of buckets and their eight neighbors. Rows with feature code `PPLX` (city sections) are skipped | The nearest row names a district: central Prague is "Malá Strana", central Brno "Brno střed". Weighting by population names the city; a small town within a few km of a large city takes the city's name. A grid avoids a linear scan over 200 000 rows per photo. 25 km covers rural Europe with places of 500 inhabitants | pipeline test: 10 km resolves, 30 km writes no artifact, a city outranks its district, a `PPLX` row is skipped |
| The artifact keeps the suffix `geo-reverse.json` and the shape `{"addresstype": "city", "address": {"country", "state", "city"}}` | `mapAddress` in the database builder reads exactly that. Existing Nominatim artifacts stay valid; entries that already have the artifact are skipped | `go/internal/database/build_test.go`: the offline artifact maps to the three fields |
| `city` is the GeoNames `name` column, `state` the admin1 name, `country` the country name from `countryInfo.txt`; `addressLanguage` has no effect offline | GeoNames gives one primary name per place. Translating names needs the alternate-names file, 600 MB, for little gain | pipeline test: fixture names map one to one |
| When the URL is empty and the dataset directory lacks a file, extraction downloads it once from `https://download.geonames.org/export/dump` before the first entry; a failed download fails extraction at start. `geonames: ""` turns reverse geocoding off | A fresh install and a release tarball have no `make`. The download sends no photo data, and later runs read the files on disk. Three states, one rule: URL, else directory, else off | pipeline test: an httptest server supplies the files; a 404 fails before the first entry; an empty setting skips the step |
| Personal places are `places: [{name, latitude, longitude, radius}]` in the configuration, radius in meters, default 500 | Config holds nested shapes and the operator is the user of a private gallery. No event type, no editor, no endpoint | `go/cmd/reveries/state_test.go`: an entry 300 m from a place gets the tag, one 700 m away does not |
| A place name becomes a plain tag on every entry within the radius, as a derived `addTag` event at load, kept in memory | The tag surface already exists everywhere. A user `removeTag` excludes one photo. `export meta` reads the events file, so place tags never reach XMP sidecars | same test: a `removeTag` event wins |
| Places named `Home` are the home points for Journeys | One name, one convention, no flag | `go/internal/server` journey test: a `Home` place overrides inference |
| The `places` rows of `GET /api/suggest.json` (spec 2/5) list configured places first, with `tag:` queries, then cities by count with `city:` queries. The Places panel shows them as one chip row above the map and submits the row's `query` | Names are the way people reach places. The server already counts and quotes; the browser renders chips | `go/cmd/reveries/http_routes_test.go`: a configured place leads the rows with its tag query; `packages/webapp/src/gallery.browser.test.tsx`: the chips render |
| No new query key | `tag:` covers personal places; `city:`, `state:`, `country:`, and `location:` cover public names | `go/internal/query/parser_test.go` has the keys already |

### Places panel

The draft Places panel uses the shared panel slot of ARCHITECTURE.md and adds a chip row.
The current map is a standalone route reached from Search.

```text
│ [Home 412] [Grandma's 96] [Lisbon 312] [Brno 1 203] [Vienna 88] … │ chips
│ ┌──────────────────────────────────────────────────────────────┐ │
│ │                        map, markers, clusters                │ │
│ └──────────────────────────────────────────────────────────────┘ │
```

- A configured place chip submits `tag:"Grandma's"`. A city chip submits
  `city:Lisbon`. The map fits the result.
- Markers, clusters, popups, and the viewer behavior keep the rules of
  SCREENS.md. In the viewer the row shows only the current item's place tags.
- The Places row of the search suggestions shows the same rows.
- Empty: "No photos have a location." The row hides when there are no names.

| Feature | From | Click 1 | Click 2 |
| --- | --- | --- | --- |
| Photos at a named place | Stream | Places tab | A place chip |
| Photos in a city | Stream | Field or Search tab | A chip in the Places row |
| Browse the map | Stream | Places tab | A marker or a cluster |
| This photo's place | Viewer | Places tab | A marker |
| Exclude a photo from a place | Viewer | Tag tab | The remove control on the place chip |

### What leaves the host

Nothing for geocoding by default. The GeoNames files download once, on the
first extraction. Coordinates stay on the host. With a configured
`geoReverse.url`, each photo's coordinates go to that service. The browser
fetches map tiles from OpenStreetMap, which reveals the viewed map area to the
tile server; that is the existing map behavior and out of scope here.

## Non-goals

- Street-level names offline. GeoNames has no roads; `road` stays empty for
  offline entries.
- An editor for personal places in the browser or over MCP. Places live in
  the configuration file.
- Setting coordinates on a photo that has none.
- Self-hosted or offline map tiles.
- Re-geocoding entries that already have a Nominatim artifact.

## Risks

- Mixed vocabularies. Old entries hold Nominatim names, new ones GeoNames
  names: "Praha" and "Prague" split one city into two chips. A storage purge
  of the old artifacts and a new extraction unify them.
- Photos more than 25 km from any place with 500 inhabitants, at sea or in
  wilderness, get no name.
- Place tags and user tags share one namespace. A user tag "Home" and the
  configured place merge into one count.
- A configured place applies at server start. A config change needs a
  restart.
- A changed default alters the config contract. The schema default, the
  defaults command fixture, and the defaults table in `BUGS.md` change in
  the same commit.
- Attribution. CC BY 4.0 requires a GeoNames credit; `NOTICE` carries it.

## Code pointers

These existing modules are extension points for the draft. They do not imply
that the proposed feature or its checks are implemented.

- `go/internal/extractor/pipeline.go` — `extractGeo` gains the offline
  branch beside the HTTP one.
- `go/internal/extractor/geo.go` — position parsing; the place lookup
  lives next to it.
- `go/internal/database/build.go` — `mapAddress` reads the artifact; it does
  not change.
- `go/internal/cli/defaults.go`, `go/cmd/reveries/cli_extract.go` — the
  empty URL default and the dataset directory.
- `schema/extractor.schema.json`, `schema/base.schema.json` —
  `geoReverse.geonames` and `places`; `pnpm build:config` regenerates
  `reveries.config.schema.json`.
- `go/cmd/reveries/config.go`, `go/cmd/reveries/state.go` — configured
  places become derived tag events at load.
- `packages/webapp/src/map/Map.tsx` — the current standalone map to reuse
  in the proposed panel.
- `packages/webapp/src/panels/SearchPanel.tsx` — current place suggestions.
- `specs/2/5-server-owned-search.md` — the `places` suggestion rows; this
  spec puts configured places at their head.
- `Makefile` — the `prepare` download.
- `NOTICE` — GeoNames attribution.
- `BUGS.md`, `tests/fixtures/contracts/commands.json` — the defaults
  contract.
- `go/internal/extractor/pipeline_test.go`, `go/cmd/reveries/state_test.go`,
  `go/cmd/reveries/http_routes_test.go`,
  `packages/webapp/src/gallery.browser.test.tsx` — the tests named
  above.
