# End-to-end tests

Playwright drives the Go gallery over HTTP and in Chromium. Run commands at
the repository root. Use `make prepare-browser` to install Chromium.

## Check a running gallery

Only the smoke test is for a deployed gallery. It reads data, requires semantic
search and fails on a skipped test. Include any path prefix in the address.

```sh
REVERIES_URL=http://127.0.0.1:49179 make smoke
REVERIES_URL=https://example.com/reveries/ make smoke
```

`make e2e` runs the files in `E2E_SPECS`. The default, `specs/smoke.spec.js`,
needs `EXPECT_ML=1`. The smoke target sets it and `FORBID_SKIPS=1`.
The local suite also forbids skips.

Every spec uses relative paths such as `request.get('api/database.json')`,
`page.goto('./')` and `page.goto('browse/years')`. A leading slash would bypass a
proxy that strips the prefix. The runner accepts a base URL with or without a
final slash. The prefix test rejects requests outside it and checks global
search, copied links, single-photo access, Back and reload.

## Run a disposable gallery

`make e2e-local` builds the webapp and starts the gallery, inference and proxy
on loopback. [run-local.sh](run-local.sh) lists the specs, including slideshow
effects. For the Go pipeline alone, `make test-pipeline` runs race checks on the
index, extractor, database, pipeline, storage and gallery packages.

`tests/fixtures/gallery/` holds a database of 16 photos and the 69 previews it
names, with a `reveries.config.yml` whose paths are relative to the config file.
Eight photos are Wikimedia Commons works under CC BY-SA 3.0, CC BY-SA 4.0 or CC0, with the
licence, artist and source of each in `CREDITS.json`; the previews derived from
them are shared under the same terms. The other eight are generated scenes.

Go HTTP tests serve that database. The local suite copies two credited previews
from the gallery fixture and a generated WebM from the S22 fixture in
`tests/fixtures/e2e-media/` into a fresh source. It checks IDs, model identity, dimensions and stored files
before opening the browser.

[local-flow.spec.js](specs/local-flow.spec.js) checks keyword and semantic
search, image and video details, downloads, server-sent events, ordered MCP
tag writes, restart and inference failure and recovery. The watcher imports
an addition, a replacement and a removal. The phone test adds a tag to three
photos and checks membership through the API. Look for captures under
`/tmp/reveries-minimize-` with the suffix desktop-stream, desktop-details,
phone-stream, phone-viewer or phone-tags and the extension `.png`.

The test gallery has `rules: [{deny: all}]` and two test accounts,
`owner` / `owner-e2e` (`{SHA256-salted}`) and `agent` / `agent-e2e` (`{SHA}`).
`passkey.spec.js` uses an HTTPS proxy at `https://gallery.localhost`.
Fake Google and Facebook client IDs show the buttons. The tests never click them.
`phone.spec.js` blocks requests outside 127.0.0.1. It checks sign-in, Admin,
Account and the slideshow at 390 px with touch and at 1440 px. It also posts
a form from the open gallery's port to Admin.

`tests/e2e/prefix-proxy.mjs <port> <prefix> <target-url>` removes the prefix from
`/<prefix>/...`, preserves `Location` and returns 404 outside the prefix.

## Environment

Run `E2E_SPECS=specs/users.spec.js make e2e` only on a disposable gallery.
It changes personal tags and follows. Collection fails without `LOCAL_MUTATIONS=1`,
`AUTH_REVERIES_URL` and both pairs of credentials below.

| Variable | Value |
| --- | --- |
| `REVERIES_URL` | Server under test |
| `REVERIES_USER`, `REVERIES_PASSWORD` | Basic credentials on every request if the user is set |
| `AUTH_REVERIES_URL` | Private gallery. Auth, admin and phone specs skip without it |
| `AUTH_REVERIES_USER`, `AUTH_REVERIES_PASSWORD` | First user for the index page |
| `AUTH_AGENT_USER`, `AUTH_AGENT_PASSWORD` | Second user |
| `MOVE_REVERIES_URL` | Gallery with a writable source |
| `PASSKEY_URL` | HTTPS proxy |
| `STORIES_REVERIES_URL` | Two users and six months of photos, two hidden by the test |
| `PREFIX_REVERIES_URL` | Stripping proxy URL including its prefix |
| `REVERIES_BIN` | Existing executable. Leave empty to build `go/dist/reveries` locally |
| `REVERIES_WEBAPP_DIR` | Browser files, default `packages/webapp/dist` |
| `PLAYWRIGHT_BIN` | Default `./node_modules/.bin/playwright` relative to `tests/e2e` |

The local runner temporarily links a shared Playwright module directory when
local dependencies are absent.

## Check the demo library

With [the demo](../../README.md#build-an-isolated-demo-gallery) open, try these checks.

- Open Years and Albums. Compare `trips/beach` and `family/beach`, People
  Demo A/B and automatic face groups from the recurring astronauts, Trips Paris,
  and Places. Open an Unnamed person card and use Name this person.
  Compare Paris clusters and distant beach map markers.
- Search plain words such as `dog on a beach`, a tag, a folder or a date. `tag:beach`,
  `semantic:"dog"` and `type:video` narrow a search. Try similar and face searches.
- Open Details, zoom into the panorama, and download originals. Enable
  Home → Settings → Debug → Show annotations for face and object overlays.
- Select photos and edit tags. Check server-sent event updates in a second tab and saved tags after reload.
- Play a slideshow. Compare favorite pizza and near-variant timing. Open both video posters and play the videos.

The two `Undated/` files lack capture dates. Import uses their modification
times, so they cannot test undated photos. The generator leaves timestamps alone.
Use the local suite for accounts, access, MCP, prefixes, watches and recovery.
Check exports and plugin contracts separately.

To automate the demo, prepare the models, source cache, inference virtual
environment, Chromium and both builds. You can point the three build and
Playwright variables above at existing files.

```sh
MODEL_DIR=/path/to/models DEMO_CACHE=/path/to/source-cache make test-demo
```

The runner starts real inference and imports into a fresh temporary gallery.
It supplies GeoNames data for three cities and blank local map tiles with real
photo markers. It downloads no media, weights or place names. It checks model
queries, desktop and phone use, restart persistence and the [memory limits](../../ARCHITECTURE.md#source-contracts-and-recorded-evidence).
`DEMO_TIMEOUT` defaults to `60m`. The runner prints the gallery path and keeps the logs there.
