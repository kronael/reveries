# End-to-end tests

Playwright specs that drive the Go gallery over HTTP and in Chromium. The
required local gate owns disposable Go, inference and proxy processes. The deployed smoke gate is read only.

Run every target from the repository root.

## Targets

| Target | Runs | Against |
|---|---|---|
| `make e2e` | the selected `E2E_SPECS`, or the checked-in 16-photo feature suite when empty | the server at `REVERIES_URL` |
| `make e2e-local` | a fresh three-file import and the complete local lifecycle in `local-flow.spec.js`, then `auth.spec.js`, `admin.spec.js`, `phone.spec.js`, `users.spec.js`, `move.spec.js`, `passkey.spec.js` and `stories.spec.js` | disposable services on 127.0.0.1 |
| `make smoke` | the single read-only `smoke.spec.js`, with ML and zero skips required | a deployed gallery; credentials are optional |
| `make test-pipeline` | race-enabled Go index, extraction, database, pipeline, storage and gallery tests | local source tree |

The prefix flow verifies global search, copied links, single-photo scope,
and Back through navigation and reload. Phone checks select three tag targets,
use Add, and verify saved membership through the server API. Captures use
`/tmp/reveries-minimize-` with desktop-stream, desktop-details, phone-stream,
phone-viewer, and phone-tags PNG suffixes.

Run the deployed smoke check with its prefixed address:

```sh
REVERIES_URL=https://example.com/reveries/ make smoke
```

`make e2e-local` builds the webapp into `packages/webapp/dist` and serves that
directory, or the one named by `REVERIES_WEBAPP_DIR`. It uses
`go/dist/reveries`, or `REVERIES_BIN`. `PLAYWRIGHT_BIN` may name a shared Playwright
installation; the runner temporarily links its module directory when local
dependencies are absent.

`make e2e` excludes `users.spec.js` by default. Select it with
`E2E_SPECS=specs/users.spec.js` only against a disposable gallery. It requires
`LOCAL_MUTATIONS=1`, `AUTH_REVERIES_URL`, and both users' names and passwords
from the table below. Missing prerequisites fail test collection.

## Environment

| Variable | Meaning |
|---|---|
| `REVERIES_URL` | Server under test. May carry a path prefix: `https://host/reveries` and `https://host/reveries/` both mean the prefix. |
| `EXPECT_ML` | `1` turns "no embeddings" in `ml.spec.js` from a skip into a failure. |
| `FORBID_SKIPS` | `1` makes any skipped test fail the aggregate. The required local and smoke targets set it. |
| `REVERIES_USER`, `REVERIES_PASSWORD` | HTTP basic credentials, sent with every request when `REVERIES_USER` is set. |
| `AUTH_REVERIES_URL` | Gallery configured with users and `deny all` for `auth.spec.js`, `admin.spec.js` and `phone.spec.js`. Without it the specs skip. |
| `AUTH_REVERIES_USER`, `AUTH_REVERIES_PASSWORD` | A user of that gallery; the index page is loaded as this user. |
| `AUTH_AGENT_USER`, `AUTH_AGENT_PASSWORD` | A second user of that gallery. |
| `STORIES_REVERIES_URL` | Disposable gallery with the two users and six months of photos for `stories.spec.js`, which hides two of them. |
| `LOCAL_MUTATIONS` | `1` permits the selected `users.spec.js` to write to a disposable gallery. |
| `PREFIX_REVERIES_URL` | Address of the gallery behind a prefix-stripping proxy, with the prefix, for `prefix.spec.js`. Without it the specs skip. |
| `REVERIES_BIN` | Existing Go gallery executable for the local gate. Empty builds `go/dist/reveries`. |
| `REVERIES_WEBAPP_DIR` | Webapp build served by `make e2e-local`. Default `packages/webapp/dist`. |
| `PLAYWRIGHT_BIN` | Playwright executable. Default `tests/e2e/node_modules/.bin/playwright` after the target changes directory. |
| `E2E_SPECS` | Explicit specs passed to Playwright by `make e2e`. |

## Paths are relative

A gallery may be served below a prefix by a proxy that strips it. A path with a
leading `/` resolves against the origin and silently tests the root instead.
Every spec path is therefore relative to `REVERIES_URL`: `request.get('api/database.json')`,
`page.goto('./')`, `page.goto('years')`. Write new specs the same way.

Anything the gallery serves stays relative to the configured application root.
The local gate records browser requests and rejects any HTTP request that
escapes a stripping prefix.

## Fixture gallery

`tests/fixtures/gallery/` holds a database of 16 photos and the 69 previews it
names, with a `reveries.config.yml` whose paths are relative to the config file.
Eight photos are Wikimedia Commons works under CC BY-SA 3.0, CC BY-SA 4.0 or CC0, with the
licence, artist and source of each in `CREDITS.json`; the previews derived from
them are shared under the same terms. The other eight are generated scenes.

The checked-in 16-photo database provides stable HTTP and browser coverage.
Semantic-unavailable paths return after asserting their error contract rather
than becoming unexplained skips.

The independent S22 fixture is `tests/fixtures/e2e-media/`. `make e2e-local`
copies two credited image previews and a tiny generated WebM into a new source
directory, runs the real Go import, and verifies pinned IDs, model identity,
dimensions and stored artifacts before opening a browser. It then covers
keyword and semantic search, image/video details, download, SSE, MCP, ordered
MCP tag writes, a real process restart, three incremental source changes, authentication, a stripping prefix, desktop and
mobile controls, and visible inference failure/recovery.

The local auth config has two
users and `rules: [{type: deny, value: all}]`. Its credentials are for the
tests only: `owner` / `owner-e2e` (`{SHA256-salted}`) and `agent` /
`agent-e2e` (`{SHA}`). Its `publicUrl` is `https://gallery.localhost`, where
`passkey.spec.js` runs an https proxy, and it has fake Google and
Facebook client ids so the sign-in buttons render; no spec clicks one, and
`phone.spec.js` aborts any request to a host other than 127.0.0.1. That spec
runs sign-in, admin, account and slideshow at 390 px with touch and at 1440 px,
and posts a form from the open gallery's port to the admin route.
`tests/e2e/prefix-proxy.mjs <port> <prefix> <target-url>` is the proxy: it
forwards `/<prefix>/...` to the target with the prefix removed, leaves
`Location` headers untouched and answers 404 for any path outside the prefix.
