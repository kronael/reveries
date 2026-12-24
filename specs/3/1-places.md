---
status: shipped
---

# Places

A photo's coordinates get two kinds of names: the city, state and country from
a local GeoNames copy, and the owner's own places such as "Home" or
"Grandma's".

## City names

With `extractor.geoReverse.url` empty, the default, extraction names each
position from the GeoNames files in `extractor.geoReverse.geonames`, downloaded
once. Coordinates go to a network service only when the operator sets a URL.
The rules are in [geonames.go](../../go/internal/extractor/geonames.go).

## Own places

`places` in the configuration lists `name`, `latitude`, `longitude` and
`radius` in metres, default 500. A missing name or coordinates out of range
are a configuration error.

- At load, each entry inside a place's radius gets the place name as a plain
  tag through a derived `addTag` event kept in memory. Search, Albums,
  Details and MCP show it like any tag.
- A stored `removeTag` of that name wins.
- The tag reaches neither the events file nor `export meta`.
  `GET /api/database.json` serves projected entries, so a fetched copy stores
  it.
- A place named `Home` is the home point of [Journeys](2-journeys.md).
- A configuration change applies at the next server start.

Places are edited in the configuration file only; there is no panel, endpoint
or query key for them.

## Code pointers

- `go/cmd/reveries/places.go` — places to derived events and the home point.
- `go/cmd/reveries/state.go` — applied once per database generation.
- `go/cmd/reveries/places_test.go` — radius, removal, export and home.
