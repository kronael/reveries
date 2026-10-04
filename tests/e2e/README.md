# End-to-end tests

Playwright specs that drive a gallery server over HTTP and in a browser. They
never start a server themselves, so the same specs check the Go server, the
TypeScript server or a deployed instance.

Run every target from the repository root.

## Targets

| Target | Runs | Against |
|---|---|---|
| `make e2e` | the specs | the server at `GALLERY_URL` (default `http://127.0.0.1:49179`) |
| `make e2e-local` | builds `go/dist/gallery`, serves the fixture gallery on a free port, runs `make e2e` against it, stops the server | a throwaway server on 127.0.0.1 |
| `make smoke` | `make e2e` with `EXPECT_ML=1` | a deployed gallery; needs `GALLERY_USER` and `GALLERY_PASSWORD` |

`make e2e-local` needs a built webapp: `packages/webapp/dist`, or the directory
named by `GALLERY_WEBAPP_DIR`. It does not build one. The Playwright browser
and `tests/e2e/node_modules` come from `npm --prefix tests/e2e install`.

## Environment

| Variable | Meaning |
|---|---|
| `GALLERY_URL` | Server under test. May carry a path prefix: `https://host/reveries` and `https://host/reveries/` both mean the prefix. |
| `PARITY_URL` | Second server for `parity.spec.js`, which compares responses byte for byte. Without it those specs skip. |
| `EXPECT_ML` | `1` turns "no embeddings" in `ml.spec.js` from a skip into a failure. |
| `GALLERY_USER`, `GALLERY_PASSWORD` | HTTP basic credentials, sent with every request when `GALLERY_USER` is set. |
| `GALLERY_WEBAPP_DIR` | Webapp build served by `make e2e-local`. Default `packages/webapp/dist`. |
| `ML_API_URL` | Inference service for `make e2e-local`. Default `http://127.0.0.1:1`, which always refuses, so semantic search takes its unavailable branch. |

## Paths are relative

A gallery may be served below a prefix by a proxy that strips it. A path with a
leading `/` resolves against the origin and silently tests the root instead.
Every spec path is therefore relative to `GALLERY_URL`: `request.get('api/database.json')`,
`page.goto('./')`, `page.goto('years')`. Write new specs the same way.

## Fixture gallery

`tests/fixtures/gallery/` holds a database of 16 photos and the 69 previews it
names, with a `gallery.config.yml` whose paths are relative to the config file.
Eight photos are Wikimedia Commons works under CC BY-SA 3.0, CC BY-SA 4.0 or CC0, with the
licence, artist and source of each in `CREDITS.json`; the previews derived from
them are shared under the same terms. The other eight are generated scenes.

`make e2e-local` copies the config and database into a temporary directory and
links the storage, so events written during a run never change the tree.
