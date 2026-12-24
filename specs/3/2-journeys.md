---
status: shipped
---

# Journeys

A journey is a trip the gallery finds by itself: a run of photos taken away
from home, tagged `journey/trip/<place> <month year>` in memory so the Trips
category lists it.

## Problem

Trips lists cards from `journey/<type>/<title>` tags
(`go/cmd/reveries/browse.go:121-127`, `:439`), and no code made those tags.
A library without hand-made journey tags showed an empty Trips category,
although every geotagged entry already carries a date and coordinates.

## Where it fits

```text
database ──► base entries ──► journeys (new) ──► journey events (new)
                   │                                   │
                   └──► face groups ──► person events  │
                                              │        │
journey events + person events + events file ──► projection (changed) ──► Trips and People cards
```

Derivation reads the base entries once per database generation and turns
each journey into one derived `addTag` event. The reload paths apply journey
events first, then person events, then the events file. Event reloads reuse
the journey events of their generation; database reloads derive them again.

## Module map

```yaml
- path: go/internal/journeys/journeys.go (new)
  job: finds home, away runs and their titles from photo facts
  names:
    - "Photo{ID, Date, Located, Latitude, Longitude, City, State, Country}"
    - "Journey{Tag string, IDs []string}"
    - "Point{Latitude, Longitude}"
    - "Derive(photos []Photo, home *Point) []Journey"
  never: reads files, entries or events, or keeps state between calls
- path: go/cmd/reveries/journeys.go (new)
  job: turns base entries into derived addTag events
  names:
    - "journeyEvents(entries []*query.Entry, home *journeys.Point) []events.Event"
  never: reads the events file or projected entries
- path: go/cmd/reveries/state.go (changed)
  job: derives journey events once per database reload, reuses them on event reloads
  names:
    - "galleryGeneration.journeys []events.Event"
  never: writes a derived event to a file
```

## Derivation

| Rule | Why |
| --- | --- |
| Home is the [configured place](1-places.md) named `Home`, else the 0.05° cell with the most distinct shooting days among located, dated photos; distance is measured to its centre | Distinct days, not photo counts: a two-week trip has many photos but few days, home has years of days |
| Away means more than 30 km from home; no coordinates means unknown; an unparsable date takes no part | Daily life stays within 30 km |
| In date order, then ID order, a run of away photos ends at a home photo or a gap over 72 h; at least 3 away photos make a journey | A user can predict a plain gap rule and fix a rare miss with one tag edit |
| Members are every dated photo from the first to the last away photo | A camera without GPS still took part in the trip |
| The place is the `city` at least half of the located members share, else `state`, else `country`, else none | Reads like the trips users know from other galleries |
| Months read `June 2024`, `June to July 2024` or `December 2024 to January 2025`, from the date as written | The same month the browse sections show |
| The tag is `journey/trip/<title>`, the event ID `journey/<first member id>`, with no event date | Trips already reads the tag; no date keeps `updated` and `export meta --changes-after` unchanged |

The thresholds are constants. The tests in
`go/internal/journeys/journeys_test.go` cover home, away, split, stray and
title.

## Removal and export

A stored `removeTag` of a journey tag applies after the derived event and
wins. Journey tags stay in memory: they reach neither the events file,
`GET /api/events.json` nor XMP sidecars, because `export meta` applies only
the stored events. `GET /api/database.json` serves projected entries, so a
fetched copy stores the projected tags in its local database.

Projection decodes only the entries an event targets. At 100,000 synthetic
entries with 250 trips, derivation takes 53.8 ms, projecting the journey
events 596.5 ms and a full database reload 2.65 s on a host at load 3.
`TestJourneyReloadLatency` gates derivation under 1 s.

## Not in this spec

Journey types scored by SigLIP prompts, experiences inside a journey, people on trip cards, a Journeys panel or route, and a
`journeys` list in `GET /api/suggest.json`.

## Risks

- A later import can change a title, for example when the dominant city
  flips. The tag string changes, and a `removeTag` for the old string stops
  matching: the user removes the photo again.
- A library with few located photos can infer home at its longest trip.
- Two trips to one place in one month share one card.
- A GPS date is UTC, so a photo taken near local midnight can fall in the
  neighbouring day or month.

## Code pointers

- `go/internal/journeys/journeys.go` — the rules.
- `go/cmd/reveries/journeys.go` — entries to derived events.
- `go/cmd/reveries/state.go` — derive once, reuse on event reloads.
- `go/cmd/reveries/journeys_test.go` — removal, reuse, export, Trips under a
  filter, and the 100,000-entry measurement.
