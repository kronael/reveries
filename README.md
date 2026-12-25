# Reveries

Reveries is a self-hosted photo and video gallery. Browse your library,
find photos with descriptions or filters, and add tags for later retrieval.

Reveries derives from [HomeGallery](https://github.com/xemle/home-gallery).
It keeps HomeGallery's file-based data formats and React browser. A native Go
backend and CLI serve the gallery with local SigLIP text-to-image search.

See [architecture](ARCHITECTURE.md), [operator and user flows](FLOWS.md),
[screens and states](SCREENS.md), [visual design](DESIGN.md), and the
[query language](QUERIES.md).

## Architecture

- `go/cmd/reveries` owns the CLI, index, extraction, database, server, export,
  fetch, cast, compiled extensions, plugin-service integration, and the
  in-process MCP endpoint.
- `packages/webapp` is the React 19 and Vite frontend. It renders server
  pages through the `@home-gallery/webapp` package.
- `inference-api` is the Python 3.13 FastAPI service for SigLIP embeddings,
  object detection, and face descriptors. One process mounts the embeddings
  and vision sub-apps.
- `tests/e2e` contains independent HTTP, browser, and whole-flow tests.

Go runs queries against one immutable gallery generation and returns thin
search pages, suggestions, and individual entries. React renders those results
and refreshes its loaded window after server events. There is no page or
query-result cache. RV169 in [BUGS.md](BUGS.md) records the measured latency
gap at 100,000 entries.

Node is required to build and test the browser. It is not part of the product
runtime. The runtime image contains the Go executable, the built webapp, media
tools, schemas, examples, and license notices.

The pipeline is index → extract → database → server. `reveries run import`
runs the first three stages in batches. By default, the server imports on
startup and watches sources for later changes. It reloads the database and
event file and keeps the last good generation if a reload fails.

The native server supplies sign-in with a passkey, a password, Google, Facebook or any
OpenID Connect service, per-user and public query filters, an admin page and an account page,
URL-prefix mounting, browser event streaming, original source access, durable
tags, and a slideshow that plays any photo list. Tags and exact source
directories group photos. Its Streamable HTTP MCP endpoint exposes four tools:
`search`, `get_entry`, `tag`, and `plugins`.

- People groups faces automatically and lets you name a group once.
- Users shows each user's tags and lets you choose whose tags appear elsewhere.
  The Tag panel's Add to my tags adds personal tags.

## Development

Use Node 22.23.2, pnpm 10.14.0, Go 1.27.5, and the Python version managed by
`uv`:

```sh
make prepare
make build
make test
make right
```

`make test` runs independent harness, race-enabled Go, browser utility,
model-free inference, and migration tests. The root targets also cover strict
Go, Python, and React checks, component tests, and disposable whole flows.
`make test-all` adds the build, server latency, component, whole-flow,
real-model, and pipeline checks. The measured RV169 latency gap remains open.
Those checks need more time, memory, media tools, and browser dependencies than
the fast suite.

The root `reveries.config.schema.json` is generated. Its sources are
`schema/base.schema.json`, the other `schema/*.schema.json` fragments, and
`packages/webapp/webapp.schema.json`:

```sh
pnpm build:config
```

## Build an isolated demo gallery

`make demo-set` creates a gallery from [licensed Wikimedia Commons media](tests/fixtures/demo/manifest.json).
Run from the repository root with standard-library Python, ExifTool, FFmpeg,
and libvips with a HEIC encoder. Full coverage needs real embedding, face, and object models.
Start inference and your own compatible geocoder or caching proxy.
Set `DEMO_GEO_URL` to its base URL. Places needs city names. No public geocoder is configured.

```sh
DEMO_GEO_URL=http://127.0.0.1:49181 DEMO_DIR=/path/to/demo make demo-set
reveries run import --config /path/to/demo/reveries.config.json
reveries serve --config /path/to/demo/reveries.config.json
```

Open `http://127.0.0.1:49189`. `DEMO_PORT` changes the port.
`DEMO_INFERENCE_URL` defaults to `http://127.0.0.1:49180` for `/embeddings`
and `/vision`. Import runs manually. The server does not import or watch sources.
`DEMO_DIR` defaults to `${XDG_DATA_HOME:-$HOME/.local/share}/reveries/demo`.
Photos, indexes, storage, database, events, configuration, logs, and runtime cache
stay there. `DEMO_CACHE` defaults to `${XDG_CACHE_HOME:-$HOME/.cache}/reveries/demo`.
Budgets are 50 MB for sources, 65 MB for photos, and 16 MB per temporary file.
Model weights and runtime previews need separate space.
Reruns verify cached sources and outputs. `DEMO_OFFLINE=1 make demo-set` needs
a complete source cache. The script also accepts `--offline` directly.
Changed photos or configuration stop the run. Use a new directory for another
profile. `manifest.json` records hashes and transformations. `ATTRIBUTION.md`
records each output's source, author, license, and changes.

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

The two `Undated/` files lack capture dates. Import uses filesystem modification times,
so undated examples remain blocked. The generator does not forge timestamps.
Photos do not cover authentication, accounts, access filters, MCP, plugin contracts,
URL prefixes, watch/import, export/fetch, or recovery. Use `make e2e-local` for those flows.
That suite also checks Users, personal tags and following with two signed-in users.
Run the disposable import and browser gate with prepared source and model caches:

```sh
MODEL_DIR=/path/to/models DEMO_CACHE=/path/to/source-cache make test-demo
```

The gate requires `go/dist/reveries`, `packages/webapp/dist`, the inference
virtual environment, and Playwright Chromium. `REVERIES_BIN`,
`REVERIES_WEBAPP_DIR`, and `PLAYWRIGHT_BIN` can select existing builds.
It creates a fresh temporary gallery and starts real inference plus a local
geocoder with fixed city responses. It downloads no media or model weights.
The browser uses blank local map tiles and real photo markers.
Import, model queries, desktop and phone flows, and restart persistence must pass.
Gallery memory stays below 512 MiB; inference memory stays below 3 GiB.
`DEMO_TIMEOUT` sets the outer deadline, which defaults to `60m`.
The command prints the temporary gallery path and retains its logs.
`make test-demo-unit` checks the manifest and generator without Internet access.
The ordinary `make test` target includes these unit checks.

## Configuration

The default configuration file is `reveries.config.yml`. Set `REVERIES_CONFIG`
to select another file. `reveries.config-example.yml` is a minimal starting
point. `reveries.config.schema.json` is the complete contract.

A path that starts with `./` resolves against the directory of the
configuration file, not the working directory. In `data/reveries.config.yml`,
`./photos` is `data/photos`. A path can also be absolute or start with `~`.
Other relative paths resolve against the working directory.

The keys `database.maxMemory`, `server.openBrowser` and
`extractor.stream.printEntry`, and the flag `--print-entry`, are accepted and
ignored. HomeGallery configurations carry them, and the schema rejects unknown
keys.

An instance normally keeps its photos, configuration, indexes, database,
events, and extracted storage under one directory:

```yaml
sources:
  - dir: /srv/data/reveries/photos
    index: /srv/data/reveries/photos.idx
storage:
  dir: /srv/data/reveries/storage
database:
  file: /srv/data/reveries/database.db
events:
  file: /srv/data/reveries/events.db
extractor:
  apiServer:
    url: http://127.0.0.1:49180/embeddings
server:
  host: 127.0.0.1
  port: 49179
  openBrowser: false
webapp:
  title: Reveries
```

This development example is an open instance because it has no `server.auth`
users. Caption generation is deferred.

The inference service also reads the text in a photo, for search and Details. After an
upgrade, the next import reads the photos already in the gallery, which can take hours on a
small computer. `extractor.apiServer.disable: [textRecognition]` turns this off.

### Places

Name your own places. Every photo taken within `radius` metres of a place,
500 by default, gets its name as a tag: search `tag:"Grandma's"`, or open it in
Albums. A place named `Home` is also the home that Trips measures from. Removing
the tag from a photo keeps it removed. The tags are not written to the events
file or to XMP sidecars. Restart the server after a change.

```yaml
places:
  - name: Home
    latitude: 50.0755
    longitude: 14.4378
  - name: "Grandma's"
    latitude: 49.1951
    longitude: 16.6068
    radius: 200
```

### Access

Users make a gallery private. Each user has a filter, and the server ANDs it
onto every query of that user, so a tag, folder or source named in one line is
all that user sees. A photo with the tag `hidden` is for admins only. Health and readiness checks, static assets, public policies and sign-in
routes stay open. For Google Branding, use the gallery’s public URL for the home
page and append `privacy` and `terms` for the policy URLs.

```yaml
server:
  publicUrl: https://gallery.example/reveries/
  auth:
    usersFile: /srv/data/reveries/users.yml
    rules:
      - deny: all
    trustedProxies:
      - 127.0.0.1
    google:
      clientId: <client id>
      clientSecret: <client secret>
```

- `server.auth.usersFile` names the YAML file that the server reads at
  startup and saves when users, invites or profiles change. The file has
  to exist and list one admin. Inline `server.auth.users` work too, and the
  admin and account pages then only read them. Setting both is an error.
- `server.auth.rules` decide which addresses need no credentials. The default
  allows loopback and denies the rest. A request from an allowed address
  without credentials is anonymous and sees what `server.auth.public.filter`
  names, which is nothing when the key is absent. `deny: all` makes every
  client sign in.
- `server.auth.trustedProxies` lists the IPv4 networks of the proxies in front
  of the gallery. Only their `X-Forwarded-For` is read, and `all` is refused. A
  proxy on the same host needs this key or `deny: all`, else every visitor is
  anonymous.
- `server.publicUrl` is the address people type. The server accepts any `Host`
  header. This URL supplies provider callbacks and a trusted origin for writes.
  A session cookie is `Secure` and has the path of this URL.
- Passkeys need no key of their own: with `usersFile` and an https `publicUrl`
  that has a host name, the sign-in page and every invite offer them. They work
  only at that address, so a second address such as a LAN name shows none.
- `server.auth.google` and `server.auth.facebook` take `clientId` and
  `clientSecret`. `server.auth.oidc` takes `issuer` as well, the https address of any
  OpenID Connect service. Each turns that provider
  on and needs an https `publicUrl`. The redirect URI to register at the provider is
  `<publicUrl>auth/google/callback`, `<publicUrl>auth/facebook/callback` or
  `<publicUrl>auth/oidc/callback`. An account belongs to its
  issuer: after a change of `issuer`, each of its users needs a new invite.

To create the first admin, make a password hash with the generator in the
`server.auth.users` description of `reveries.config.schema.json`, write the
users file with mode 0600, set `usersFile`, and start the server:

```yaml
- username: admin
  admin: true
  password: "<{SHA256-salted} hash>"
```

Enter these credentials on the sign-in page and open the admin page from Settings to add users, set filters
and passwords, and see who sees what. A quoted password `"{PLAIN}secret"`
also works until its owner changes it on the account page at `/auth/`.

On Admin, open Invites and choose Create invite. Enter the photo filter,
expiry in UTC and maximum number of accounts. A link name such as `summer-2026`
gives `<publicUrl>join/summer-2026-` and eight random characters, so nobody can
guess it. The link works until the invite expires, has no uses left or is revoked.
Select Admin only for people who should manage users and invites. Choose Email this invite for a message with the link, the
sign-in providers and the expiry, or copy the link. Each recipient creates a passkey or signs in with a configured provider, then chooses a
display name and picture in Account. For a lost phone, open the user in Admin and
choose Create sign-in link: it works once, for seven days, and opens the same account. Revoke a link to close it to new accounts.

HomeGallery database/index/event/storage formats, `similarityHash`, and legacy
face-api descriptors remain supported. Embeddings are compared only when their
model, version, optional revision, and dimensions match. Two absent revision
fields match; the native SigLIP version also includes its checkpoint revision. Native query
ordering, persisted SHA-1 file and entry hashes, and JSON field omission keep
the established contracts.

### Moving photos into folders

An admin moves photos into folders and into Trash from the browser.

- The gallery renames the original files. It offers Move where its user may write
  to the source. A source that is mounted read-only or `offline` is never changed.
- Trash is the folder `Trash` at the top of the source. The gallery makes it
  and puts the marker file `.reveries-trash` inside. A photo keeps its folder
  below its last day, 180 days ahead: `Trash/until 2027-06-22/Prague/a.jpg`.
  **The gallery deletes that folder when the day is over.** Your own `Trash` folder has no
  marker, and the gallery leaves it alone.
- Only admins see the photos in Trash, in Settings → Trash. Move them to a
  folder to keep them.
- With `server.importSources: false`, a move shows after the next import.

## Containers

The root `Dockerfile` defines the native runtime image.
`inference-api/Dockerfile` builds the inference image:

```sh
make image
```

The default image names are `reveries:local` and
`reveries-inference:local`. The checked-in Compose file uses host networking,
stores data at `/srv/data/reveries`, exposes Reveries on
`127.0.0.1:49179`, and the one inference service on `127.0.0.1:49180`. The
service serves embeddings at `/embeddings` and vision at `/vision`, and is
limited to 3 GiB.

Start the gallery with Compose. The gallery shows each batch as it finishes.

```sh
export REVERIES_DATA=/srv/data/reveries
docker compose up -d reveries
```

The inference service is optional. Without it, photos import and the gallery
works, while ML-backed features are unavailable. When it answers, the next import
adds what is missing.

Everyone who sees a photo can download its original: one from the viewer, a
selection, or a whole list as a ZIP. The gallery locks every ZIP with a
password that it shows before the download; 7-Zip opens it on Windows. An album
link gives the same for its album. `downloadable: false` on a source serves its
previews only.

## Extensions and plugins

In-process extensions are compiled Go packages registered in deterministic
dependency order. An HTTP plugin is configured only by base URL. It declares
its name, version, capabilities, schemas, hooks, and field paths through
`GET /plugin.json`. It does not ship a mapper module. See the
[compiled registry](go/internal/plugins/compiled.go) and
[service adapter](go/internal/plugins/service.go).

## Tests

The Playwright suite can target an existing server or launch a disposable
native flow:

```sh
REVERIES_URL=http://127.0.0.1:49179 make smoke
make e2e-local
```

See [tests/e2e/README.md](tests/e2e/README.md) for the environment and fixture
contracts.

Required checks cover Go packages under the race detector, model-free Python
tests, mounted component tests, and disposable whole flows. Real-model
gates use 176 licensed photos and verify complete artifacts, model identity,
and retrieval quality. Image tests enforce runtime memory limits and clean
shutdown. `make smoke` checks a deployed gallery without changing its data.

Pull requests, pushes to master, and version tags run these checks
automatically. The workflow runs real-model and image checks in sequence.
Both image publishing workflows require all checks to pass.
Publishing runs only on the default branch and version tags.
The images publish to `ghcr.io/kronael/reveries` and
`ghcr.io/kronael/reveries-inference`. Publish jobs grant `contents: read` and
`packages: write`. They authenticate with `github.actor` and the automatic
[`GITHUB_TOKEN`](https://docs.github.com/en/actions/tutorials/publish-packages/publish-docker-images#publishing-images-to-github-packages).
The build job keeps `contents: read`.
The workflow installs Chromium through `make prepare-browser`.
`make prepare-models` downloads pinned model weights into `MODEL_DIR`.
`CORPUS_DIR=/path/to/photos make prepare-corpus` downloads the licensed
176-photo corpus and verifies every SHA256 against the checked-in manifest.
Use an empty, test-only directory: files already there are verified in place,
so a corpus downloaded for an older manifest fails its check.
The [manifest](inference-api/tests/models/corpus.json) retains source credits.
Eight synthetic photos come from checked-in fixtures.
Cached files must pass the same checks. Missing inputs and changed bytes fail
the workflow.

## Project records

- The `specs` directory holds the design records of planned work.
- [BUGS.md](BUGS.md) is the open defect queue.
- [USELESS.md](USELESS.md) records the case against the project.
- [INSTALL.md](INSTALL.md) covers installation.
- [docs/MIGRATION.md](docs/MIGRATION.md) covers migration from MobileNet
  similarity data to SigLIP embeddings.

## License and attribution

Reveries is GPL-3.0-only. It retains HomeGallery's MIT-licensed work and
attribution to Sebastian Felis. See [LICENSE](LICENSE), [NOTICE](NOTICE), and
[licenses/homegallery-MIT.txt](licenses/homegallery-MIT.txt). Reference screen
captures keep per-image credits and licenses in
[docs/images/credits.json](docs/images/credits.json).
