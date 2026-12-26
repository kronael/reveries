# Reveries

Reveries is a photo and video gallery for people who keep their files on their own server.
[Install it with Docker](INSTALL.md) or [try a separate demo library](#build-an-isolated-demo-gallery).

Reveries derives from [HomeGallery](https://github.com/xemle/home-gallery).
It keeps HomeGallery's file-based data formats and React browser. A native Go
backend and CLI serve the gallery with local SigLIP text-to-image search.

## What you can do

- Browse by year, folder or place. Open a trip as a story or play any photo list as a slideshow.
- [Search](QUERIES.md) for a date or tag, describe a picture or find photos like it.
  People groups faces so you can name a group once.
- Comment on a photo or add tags. Keep personal tags with Add to my tags.
  In Users, choose whose tags to see alongside yours.
- Share one photo, give someone a read-only album link or invite them to join.
  [Access settings](INSTALL.md#access) control sign-in and which photos each person sees.
- Download originals individually or as a password-protected ZIP. Admins can
  move originals on writable sources. **Trash deletes files after 180 days.**

See [how to use and run the gallery](FLOWS.md), [screens](SCREENS.md)
and [visual design](DESIGN.md). Check [known limits](BUGS.md) before importing a large library.

## Build an isolated demo gallery

Run from the repository root with standard-library Python, ExifTool, FFmpeg
and libvips with a HEIC encoder. Start [inference](inference-api/README.md)
first for full coverage. The demo uses [licensed Wikimedia Commons media](tests/fixtures/demo/manifest.json).
The first import downloads city names into `geonames/` in the demo directory.
Run `make prepare` and `make build` first.

```sh
DEMO_DIR=/path/to/demo make demo-set
go/dist/reveries run import --config /path/to/demo/reveries.config.json
REVERIES_WEBAPP_DIR=packages/webapp/dist go/dist/reveries serve --config /path/to/demo/reveries.config.json
```

Open `http://127.0.0.1:49189`. The demo requires a manual import and leaves
source watching off. Use a fresh directory for a different configuration.
Reruns check cached sources and outputs and stop if photos or settings differ.

| Variable | Default |
| --- | --- |
| `DEMO_PORT` | `49189` |
| `DEMO_INFERENCE_URL` | `http://127.0.0.1:49180` for both model services |
| `DEMO_DIR` | `${XDG_DATA_HOME:-$HOME/.local/share}/reveries/demo` |
| `DEMO_CACHE` | `${XDG_CACHE_HOME:-$HOME/.cache}/reveries/demo` |

`DEMO_DIR` holds the photos and all gallery data, including settings and runtime cache.
`DEMO_OFFLINE=1 make demo-set` needs a complete source cache in `DEMO_CACHE`.
The script also accepts `--offline`. Allow 50 MB for sources, 65 MB for photos
and 16 MB per temporary file. Model weights and previews need extra space.
`manifest.json` records hashes and transformations. `ATTRIBUTION.md`
records each output's source, author, license, and changes.

For [demo checks and browser tests](tests/e2e/README.md), use a disposable gallery.

## Development

Use Node 22.23.2, pnpm 10.14.0, Go 1.27.5 and Python 3.13 managed by `uv`.
You need Node to build and test the browser only.

```sh
make prepare
make build
make test
make right
```

Read the [architecture](ARCHITECTURE.md) for the import pipeline, storage
formats, HTTP plugins and MCP. Edit `reveries.config.schema.json` directly
when changing the configuration schema. See [release checks](ARCHITECTURE.md#source-contracts-and-recorded-evidence)
and the [changelog](CHANGELOG.md).

## License and attribution

Reveries is GPL-3.0-only. It retains HomeGallery's MIT-licensed work and
attribution to Sebastian Felis. See [LICENSE](LICENSE), [NOTICE](NOTICE), and
[licenses/homegallery-MIT.txt](licenses/homegallery-MIT.txt).
