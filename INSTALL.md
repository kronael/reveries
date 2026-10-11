# Install and operate Reveries

Use the Go image to serve the gallery and the Node image to run batch jobs.
The TypeScript server remains the behavior reference for the Go migration.
The current Go executable has API gaps. Read the [runtime comparison](ARCHITECTURE.md#http-boundaries) before enabling dependent features.

The paths and ports below define an example instance. They do not describe a verified host deployment.
Commands run from the repository root unless a step changes directory.
The source baseline is the main checkout documented in [README.md](README.md).

## Build prerequisites

### Container image build

Container builds need Docker, Docker Compose v2, network access, and space for dependency layers and model assets.
The [root Makefile](Makefile) uses `sudo docker` for image builds.
Run these checks before a build:

```sh
docker compose version
sudo docker info
```

`make image` builds three tags in dependency order:

```sh
make image
```

| Tag | Contents | Build source |
| --- | --- | --- |
| `reveries-gallery:local` | Node CLI/server, React bundle, ffmpeg, vips tools, Perl | [Dockerfile](Dockerfile) |
| `reveries-go:local` | Go `serve` executable and the Node image's React bundle | [Dockerfile.gallery](Dockerfile.gallery) |
| `reveries-inference-api:local` | Python environment and model files for both inference services | [inference Dockerfile](inference-api/Dockerfile) |

The Node image currently runs `npm install` against a repository with a pnpm lockfile.
This is a build reproducibility limitation, recorded as RV70 in [BUGS.md](BUGS.md).
No fixed memory requirement or image-size promise follows from these Dockerfiles.
The root Compose limits are configuration choices, not measured requirements.
Model builds and release checks require capacity beyond the safe limits recorded for this host in [CLAUDE.md](CLAUDE.md).

### Local source build

A complete local source build needs GNU Make, Node `22.23.2`, pnpm `10.14.0`,
Python `3.13`, uv, and a Go toolchain that meets [go.mod](go/go.mod).
The module declares `1.25.12` as its minimum Go version. Check the toolchain issues in [BUGS.md](BUGS.md) before release.
Dependency preparation needs network access unless every required package is already cached.
Check the version sources in [package.json](package.json), [go.mod](go/go.mod),
and the [inference Makefile](inference-api/Makefile).

Run the full build from the repository root:

```sh
node --version
pnpm --version
python3.13 --version
uv --version
go version
make prepare
make build
make -C go prepare
make -C go build
```

Root `make prepare` installs the pnpm workspace and the Python development environment.
Root `make build` runs `pnpm -r build`, which includes `packages/webapp`, and compiles the Python sources.
The root targets do not build Go. `make -C go build` writes `go/dist/gallery` and `go/dist/parity`.
These commands do not create a catalogue or configuration.

## Create an instance

Choose a new or deliberately reused directory. Keep existing data and configuration backups before changing a populated instance.

```sh
REVERIES_INSTANCE_DIR=/srv/data/reveries_dev
sudo mkdir -p "$REVERIES_INSTANCE_DIR/photos" "$REVERIES_INSTANCE_DIR/config"
sudo chown "$(id -u):$(id -g)" "$REVERIES_INSTANCE_DIR" \
  "$REVERIES_INSTANCE_DIR/photos" "$REVERIES_INSTANCE_DIR/config"
```

Place source media under `photos`. Write `config/gallery.config.yml` in the instance directory:

```yaml
sources:
  - dir: /srv/data/reveries/photos
    index: /srv/data/reveries/photos.idx
    downloadable: false
storage:
  dir: /srv/data/reveries/storage
database:
  file: /srv/data/reveries/database.db
events:
  file: /srv/data/reveries/events.db
webapp:
  title: Reveries
server:
  host: 0.0.0.0
  port: 3000
  openBrowser: false
  importSources: false
  watchSources: false
extractor:
  apiServer:
    disable:
      - similarDetection
      - objectDetection
      - faceDetection
```

This initial configuration disables built-in model extraction. It does not configure semantic text search.
[Configure inference](#configure-inference) before expecting embeddings, objects, or faces.
Node resolves only paths that start with `./` against the configuration directory.
Node leaves other relative paths relative to the process working directory.
Go resolves every relative path against the configuration directory.
Use absolute paths in a configuration shared by both runtimes.
The container example uses absolute container paths.
See [config resolution](packages/cli/src/config/resolve-config.js) and [Go loading](go/cmd/gallery/main.go).

The example disables automatic import so the explicit pipeline below owns writes.
Node can run automatic imports through `server.importSources` and `server.watchSources`.
Do not start a second importer for the same instance without coordinating writes.

## Write the instance Compose file

Write `docker-compose.yml` in the instance directory. Replace `1000:1000` with the output of `id -u` and `id -g`.

```yaml
services:
  gallery:
    image: reveries-go:local
    init: true
    user: "1000:1000"
    environment:
      GALLERY_CONFIG: /srv/data/reveries/config/gallery.config.yml
    volumes:
      - .:/srv/data/reveries
    ports:
      - "127.0.0.1:49179:3000"
    command: ["serve"]
    restart: unless-stopped

  cli:
    image: reveries-gallery:local
    init: true
    profiles: ["batch"]
    user: "1000:1000"
    environment:
      GALLERY_CONFIG: /srv/data/reveries/config/gallery.config.yml
      GALLERY_OPEN_BROWSER: "false"
    volumes:
      - .:/srv/data/reveries

  inference-embeddings:
    image: reveries-inference-api:local
    init: true
    profiles: ["inference"]
    command: ["main:embeddings_app", "--host", "0.0.0.0", "--port", "3001"]
    restart: unless-stopped

  inference-vision:
    image: reveries-inference-api:local
    init: true
    profiles: ["inference"]
    command: ["main:vision_app", "--host", "0.0.0.0", "--port", "3001"]
    restart: unless-stopped
```

The gallery port binds to loopback. Configure a deliberate access boundary before exposing private media elsewhere.
The Node reference supports Basic auth and TLS. Go does not enforce `server.auth` in this checkout.
[Network and trust](ARCHITECTURE.md#network-and-trust) explains proxy and user-filter limits.
There is no React login route. Configure access control at the serving boundary.

The inference profile keeps model processes stopped unless requested. Both services use port 3001 inside separate containers.
Their service names resolve only on the Compose network. Host commands cannot use those names directly.

## Populate the catalogue

Run the Node CLI from the batch service:

```sh
cd "$REVERIES_INSTANCE_DIR"
sudo docker compose run --rm --no-deps cli index \
  --directory /srv/data/reveries/photos --index /srv/data/reveries/photos.idx
sudo docker compose run --rm --no-deps cli extract
sudo docker compose run --rm --no-deps cli database create
```

The standalone index command needs explicit directory and index arguments.
Extraction and database creation read configured sources. Repeat the index command for each source.
Sources: [index command](packages/cli/src/file-index/create-update.js), [extract command](packages/cli/src/extractor.js), [database command](packages/cli/src/database.js).

Check artifacts and logs after extraction. Its error handlers can log failure without a nonzero exit.
Database creation exits 1 for build errors and treats `ENOCHANGE` as an unchanged result.
Preview counts establish only preview production, not model coverage:

```sh
find storage -type f -name '*-image-preview-*.jpg' | wc -l
find storage -type f -name '*-semantic-embeddings.json' | wc -l
find storage -type f -name '*-failures.ndjson' -print
```

Inspect each failure manifest if service plugins are configured.
Missing registration can leave no manifest at all. A zero failure count is not proof that every capability ran.

## Configure inference

For the split services, replace the `extractor` section with the following and add `pluginManager`:

```yaml
extractor:
  apiServer:
    url: http://inference-embeddings:3001
    disable:
      - similarDetection
      - objectDetection
      - faceDetection
pluginManager:
  plugins:
    - url: http://inference-embeddings:3001
    - url: http://inference-vision:3001
```

The URLs register extraction and database capabilities from each service's `/plugin.json`.
The disabled names prevent the built-in extractor from also calling the single `apiServer.url` for all three model tasks.
That URL supplies semantic queries in the Node reference. The current Go executable does not wire the text-embedding proxy.
Pointing only `GALLERY_API_SERVER` at the embeddings service does not provide objects or faces.
See [built-in extraction](packages/extractor/src/extract/image/api-server.js) and [service descriptors](inference-api/services.py).

Start models, then check readiness:

```sh
sudo docker compose --profile inference up -d inference-embeddings inference-vision
sudo docker compose exec inference-embeddings python -c \
  "import urllib.request; print(urllib.request.urlopen('http://127.0.0.1:3001/ready').read().decode())"
sudo docker compose exec inference-vision python -c \
  "import urllib.request; print(urllib.request.urlopen('http://127.0.0.1:3001/ready').read().decode())"
```

A failed check requires log inspection with `sudo docker compose logs inference-embeddings inference-vision`.
Startup loads only the models selected by each app. Missing assets can prevent startup entirely.
Compose `service_started` is not model readiness. The repository root Compose uses that weaker dependency condition.

Repeat `extract` and `database create` after readiness succeeds.
Missing artifacts can be generated on a rerun. Existing suffixes are skipped, even when an artifact is stale.
Do not delete all storage to retry inference. Follow [embedding migration](docs/MIGRATION.md) for selective recovery and compatibility checks.

A combined `main:app` service is another supported Python entry point.
It serves all legacy inference endpoints but has no `/plugin.json` route.
Use it through `extractor.apiServer.url` with built-in extraction enabled, rather than registering it as a service plugin.
See [inference setup](inference-api/README.md).

## Start and check the Go server

```sh
sudo docker compose up -d gallery
sudo docker compose logs --tail 100 gallery
curl --fail http://127.0.0.1:49179/api/database.json
curl --fail http://127.0.0.1:49179/health
curl --fail http://127.0.0.1:49179/ready
```

Open `http://127.0.0.1:49179/`. Check that previews decode, a structured filter changes results, and a tag survives a reload.
Check JSON content, not just status. Go returns 503 from `/ready` for an empty catalogue.
Structured browser filters use downloaded entries. Go ignores database API `q=` filters and lacks `/text-embed` and `/api/plugins.json`.
Inference artifacts do not make those routes available. Verify Python directly as described in [inference setup](inference-api/README.md).
Restart Go after rebuilding the database. Verify tags through event replay because Go does not project events into its database response.
`events.db` can be absent before the first manual tag. `/api/events.json` then returns 404 by design.

## Run Go without instance Compose

Stop the instance gallery before starting another server on the same host port.
Keep Node batch commands available for future imports. From the repository root:

```sh
sudo docker run --rm --name reveries-go \
  -u "$(id -u):$(id -g)" \
  -v "$REVERIES_INSTANCE_DIR:/srv/data/reveries" \
  -p 127.0.0.1:49179:3000 reveries-go:local serve
```

The image already sets `GALLERY_CONFIG` and `GALLERY_WEBAPP_DIR`.
A local binary needs the [complete local source build](#local-source-build), an existing catalogue,
an explicit webapp directory, and a configuration that names host files.
Root `make build` supplies the webapp but not the Go executable.

The example instance above uses container paths under `/srv/data/reveries`.
Write a separate `/srv/data/reveries_dev/config/gallery.host.yml` for a host process:

```yaml
sources:
  - dir: /srv/data/reveries_dev/photos
    index: /srv/data/reveries_dev/photos.idx
    downloadable: false
storage:
  dir: /srv/data/reveries_dev/storage
database:
  file: /srv/data/reveries_dev/database.db
events:
  file: /srv/data/reveries_dev/events.db
webapp:
  title: Reveries
server:
  host: 127.0.0.1
  port: 49179
  openBrowser: false
  importSources: false
  watchSources: false
extractor:
  apiServer:
    disable:
      - similarDetection
      - objectDetection
      - faceDetection
```

Replace every `/srv/data/reveries_dev` value if the host instance uses another directory.
Also convert certificate, logger, exclusion-file, plugin-directory, and inference URLs when those settings are present.
Each value must resolve from the host process, not from a Compose container.

Check the required outputs, then start the local server from the repository root:

```sh
test -x go/dist/gallery
test -f packages/webapp/dist/index.html
test -r "$REVERIES_INSTANCE_DIR/database.db"
GALLERY_WEBAPP_DIR="$PWD/packages/webapp/dist" \
  ./go/dist/gallery serve -c "$REVERIES_INSTANCE_DIR/config/gallery.host.yml"
```

The executable accepts `serve`, `-c`/`--config`, and `GALLERY_CONFIG`. It does not accept Node CLI import commands.
Startup requires a readable database and webapp index. `/ready` rejects an empty catalogue.
Restart after every database rebuild. Do not use this command as evidence that semantic search, auth, or source downloads work.
See [Go entry point](go/cmd/gallery/main.go) and [HTTP differences](ARCHITECTURE.md#http-boundaries).

The repository root [docker-compose.yml](docker-compose.yml) is a separate Go-based layout.
It uses `REVERIES_DATA`, `REVERIES_PORT`, `UID`, and `GID` substitutions.
It starts both inference services but does not write gallery configuration or populate the database.

## Optional systemd supervision

This unit supervises the example instance Compose file. It is not a checked-in or installed host unit.
Use absolute paths that exist on the target host:

```ini
[Unit]
Description=Reveries example instance
After=docker.service
Requires=docker.service

[Service]
Type=simple
WorkingDirectory=/srv/data/reveries_dev
ExecStart=/usr/bin/docker compose --profile inference up
ExecStop=/usr/bin/docker compose --profile inference down
Restart=on-failure
RestartSec=5
TimeoutStartSec=infinity

[Install]
WantedBy=multi-user.target
```

Save it as `/etc/systemd/system/reveries_dev.service` on that host, then run:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now reveries_dev.service
systemctl is-active reveries_dev.service
sudo journalctl -u reveries_dev.service -n 100
```

Remove `--profile inference` from both commands when models are intentionally disabled.
A running systemd unit does not establish model readiness or successful extraction.

## Updates, backups, and verification

Preserve source media, indices, storage, configuration, database, and the event log before replacing an instance.
Stop writers or use a coherent filesystem snapshot. Rebuilding the catalogue alone does not reconstruct manual tags without events.
Restore the same container paths or adjust configuration and source mounts before starting.

Repeat the explicit pipeline after adding files. Node watches database replacement. Go requires a restart.
For automated Node imports, use `node gallery.js run import --help` from a built checkout or `gallery run import --help` inside the Node bundle.
Export and purge operations have distinct effects. See [operator flows](FLOWS.md#operator-flows).

## Install and run Playwright

`tests/e2e` is a separate npm project. The root pnpm workspace does not install it.
Its manifest declares `^1.56.0` and has no lockfile.
This example pins Playwright to `1.56.0`; transitive dependencies remain unlocked:

```sh
cd tests/e2e
npm install --no-save --package-lock=false @playwright/test@1.56.0
./node_modules/.bin/playwright install chromium
GALLERY_URL=http://127.0.0.1:49179 ./node_modules/.bin/playwright test
```

Within the repository, the install command changes only ignored `tests/e2e/node_modules`.
It does not change an application package file or create a lockfile.
If Playwright reports missing Linux libraries, install them with
`sudo ./node_modules/.bin/playwright install-deps chromium` from `tests/e2e`, then rerun the test.

Set `PARITY_URL` only when another server serves the same fixture data.
Set `EXPECT_ML=1` to require semantic coverage. The suite still does not prove all inference or runtime parity.
Read [verification gates](ARCHITECTURE.md#verification-gates) before interpreting a passing run.
This documentation update did not deploy an instance or run these expensive gates.
