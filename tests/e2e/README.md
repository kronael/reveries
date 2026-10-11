# End-to-end tests

Playwright specs that drive the Go gallery over HTTP and in Chromium. The
required local gate owns disposable Go, inference, proxy and static-export
processes. The deployed smoke gate is read only.

Run every target from the repository root.

## Targets

| Target | Runs | Against |
|---|---|---|
| `make e2e` | the selected `E2E_SPECS`, or the legacy 16-photo feature suite when empty | the server at `GALLERY_URL` |
| `make e2e-local` | a fresh three-file import and the complete local lifecycle in `local-flow.spec.js` | disposable services on 127.0.0.1 |
| `make smoke` | the single read-only `smoke.spec.js`, with ML and zero skips required | a deployed gallery; needs `GALLERY_USER` and `GALLERY_PASSWORD` |
| `make test-pipeline` | race-enabled Go index, extraction, database, pipeline, storage and gallery tests | local source tree |

Run the narrow deployed smoke check with its real prefixed address and user:

```sh
GALLERY_URL=https://krons.cx/reveries/ GALLERY_USER=<user> \
  GALLERY_PASSWORD=<password> make smoke
```

`make e2e-local` needs a built webapp: `packages/webapp/dist`, or the directory
named by `GALLERY_WEBAPP_DIR`. It uses `go/dist/gallery`, or `GALLERY_BIN`, and
does not build the webapp. `PLAYWRIGHT_BIN` may name a shared Playwright
installation; the runner temporarily links its module directory when local
dependencies are absent.

## Environment

| Variable | Meaning |
|---|---|
| `GALLERY_URL` | Server under test. May carry a path prefix: `https://host/reveries` and `https://host/reveries/` both mean the prefix. |
| `EXPECT_ML` | `1` turns "no embeddings" in `ml.spec.js` from a skip into a failure. |
| `FORBID_SKIPS` | `1` makes any skipped test fail the aggregate. The required local and smoke targets set it. |
| `GALLERY_USER`, `GALLERY_PASSWORD` | HTTP basic credentials, sent with every request when `GALLERY_USER` is set. |
| `AUTH_GALLERY_URL` | Gallery configured with users and `deny all` for `auth.spec.js`. Without it the specs skip. |
| `AUTH_GALLERY_USER`, `AUTH_GALLERY_PASSWORD` | A user of that gallery; the index page is loaded as this user. |
| `AUTH_AGENT_USER`, `AUTH_AGENT_PASSWORD` | A second user of that gallery. |
| `PREFIX_GALLERY_URL` | Address of the gallery behind a prefix-stripping proxy, with the prefix, for `prefix.spec.js`. Without it the specs skip. |
| `GALLERY_BIN` | Existing Go gallery executable for the local gate. Empty builds `go/dist/gallery`. |
| `GALLERY_WEBAPP_DIR` | Webapp build served by `make e2e-local`. Default `packages/webapp/dist`. |
| `PLAYWRIGHT_BIN` | Playwright executable. Default `tests/e2e/node_modules/.bin/playwright` after the target changes directory. |
| `E2E_SPECS` | Explicit specs passed to Playwright by `make e2e`. |

## Paths are relative

A gallery may be served below a prefix by a proxy that strips it. A path with a
leading `/` resolves against the origin and silently tests the root instead.
Every spec path is therefore relative to `GALLERY_URL`: `request.get('api/database.json')`,
`page.goto('./')`, `page.goto('years')`. Write new specs the same way.

Anything the gallery serves stays relative to the configured application root.
The local gate records browser requests and rejects any HTTP request that
escapes a stripping prefix.

## Fixture gallery

`tests/fixtures/gallery/` holds a database of 16 photos and the 69 previews it
names, with a `gallery.config.yml` whose paths are relative to the config file.
Eight photos are Wikimedia Commons works under CC BY-SA 3.0, CC BY-SA 4.0 or CC0, with the
licence, artist and source of each in `CREDITS.json`; the previews derived from
them are shared under the same terms. The other eight are generated scenes.

The legacy suite retains the checked-in 16-photo database for broad feature
coverage. Its former optional differential cases are pinned conformance tests;
semantic-unavailable paths return after asserting their error contract rather
than becoming unexplained skips.

The independent S22 fixture is `tests/fixtures/e2e-media/`. `make e2e-local`
copies two credited image previews and a tiny generated WebM into a new source
directory, runs the real Go import, and verifies pinned IDs, model identity,
dimensions and stored artifacts before opening a browser. It then covers
keyword and semantic search, image/video details, download, SSE, MCP, ordered
collections, a real process restart, three incremental source changes, root
and nested static exports, authentication, a stripping prefix, desktop and
mobile controls, and visible inference failure/recovery.

The local auth config has two
users and `rules: [{type: deny, value: all}]`. Its credentials are for the
tests only: `owner` / `owner-e2e` (`{SHA256-salted}`) and `agent` /
`agent-e2e` (`{SHA}`).
`tests/e2e/prefix-proxy.mjs <port> <prefix> <target-url>` is the proxy: it
forwards `/<prefix>/...` to the target with the prefix removed, leaves
`Location` headers untouched and answers 404 for any path outside the prefix.
