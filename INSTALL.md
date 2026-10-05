# Installing Reveries

Reveries deploys as one Docker image per instance, run by docker compose under
a systemd unit. The layout follows the same convention as the other services on
this host: an instance is a directory under `/srv/data/<project>_<instance>/`
holding its own compose file, configuration, and data.

## Prerequisites

```sh
uname -s -m                      # Linux x86_64
docker info >/dev/null && echo ok
docker compose version           # v2 required
ls -ld /srv/data                 # writable by root; instance dirs are chowned to the run user
```

Building the image needs network access. Running does not.

## Build the image

```sh
make image
```

This builds `reveries-gallery:local` from the root `Dockerfile` and
`reveries-inference-api:local` from `inference-api/`. The gallery image bundles
the Node runtime, the CLI, the server, and the React build — the webapp is
served by the gallery process itself from `packages/server/dist/public`, so
there is no separate web server.

The inference image is only needed for semantic search, object detection, and
faces. The gallery runs without it; those features are simply absent.

## Create an instance

An instance is a directory. Nothing else is registered anywhere.

```sh
INSTANCE=dev
DIR=/srv/data/reveries_$INSTANCE
sudo mkdir -p $DIR/photos $DIR/config
sudo chown -R $(id -u):$(id -g) $DIR
```

Write `$DIR/config/gallery.config.yml`. Paths inside it are resolved relative to
the configuration file's own directory, so absolute container paths are the
least surprising choice:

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

server:
  host: 0.0.0.0
  port: 49179
  openBrowser: false
```

The instance directory is mounted at `/srv/data/reveries` inside the container,
so the same configuration works for every instance.

Write `$DIR/docker-compose.yml`. The container uses the host network, so the
gallery listens directly on `server.port`:

```yaml
services:
  gallery:
    image: reveries-gallery:local
    init: true
    environment:
      GALLERY_CONFIG: /srv/data/reveries/config/gallery.config.yml
      GALLERY_OPEN_BROWSER: "false"
    volumes:
      - "/srv/data/reveries_dev:/srv/data/reveries"
    network_mode: host
    user: "1001:1001"
    command: ["run", "server"]
    healthcheck:
      test: ["CMD", "wget", "--quiet", "--tries=1", "--spider", "http://127.0.0.1:49179/"]
      interval: 30s
      timeout: 5s
      start_period: 20s
      retries: 3
    mem_limit: 2g
    restart: unless-stopped
```

## Fill the gallery

Put photos in `$DIR/photos`, then run the pipeline. Each step is the same image
with a different command:

```sh
RUN="docker run --rm -u $(id -u):$(id -g) -v $DIR:/srv/data/reveries \
  -e GALLERY_CONFIG=/srv/data/reveries/config/gallery.config.yml reveries-gallery:local"

$RUN index -d /srv/data/reveries/photos -i /srv/data/reveries/photos.idx
$RUN extract
$RUN database
```

`index` does not read sources from the configuration; it takes `-d` and `-i`
explicitly.

Check the result before serving it. `extract` and `database` currently exit 0
even when a stage fails entirely, so the exit status is not evidence:

```sh
find $DIR/storage -name '*-image-preview-*.jpg' | wc -l   # previews exist
```

## Run it

```sh
sudo tee /etc/systemd/system/reveries_$INSTANCE.service >/dev/null <<EOF
[Unit]
Description=reveries $INSTANCE (docker compose)
After=docker.service
Requires=docker.service

[Service]
Type=simple
WorkingDirectory=$DIR
ExecStartPre=-/usr/bin/docker compose -f $DIR/docker-compose.yml down --remove-orphans
ExecStart=/usr/bin/docker compose -f $DIR/docker-compose.yml up --remove-orphans
ExecStop=/usr/bin/docker compose -f $DIR/docker-compose.yml down
Restart=on-failure
RestartSec=5
TimeoutStartSec=infinity

SyslogIdentifier=reveries_$INSTANCE
SyslogFacility=local3

[Install]
WantedBy=default.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now reveries_$INSTANCE.service
```

Verify:

```sh
systemctl is-active reveries_$INSTANCE
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:49179/
curl -s http://127.0.0.1:49179/api/database.json | head -c 200
```

## Adding the inference services

Semantic search needs `inference-embeddings` reachable from the gallery. Add
both inference services to the same compose file and point the gallery at the
embeddings one with `GALLERY_API_SERVER`, then re-run `extract` so embeddings
are generated — extraction skips an entry whose embedding file already exists,
so entries extracted without inference do not gain embeddings until their
artifacts are removed.

Register them as plugins instead by listing their URLs under
`pluginManager.plugins`; `GET /api/plugins.json` then reports both, their live
readiness, and the entry fields each one writes.

Together the services load SigLIP, a detector and a face recogniser and want
roughly 4GB. On a host without it they are OOM-killed; the gallery keeps
working without semantic search.

## Removing an instance

```sh
sudo systemctl disable --now reveries_$INSTANCE.service
sudo rm /etc/systemd/system/reveries_$INSTANCE.service
sudo systemctl daemon-reload
```

The instance directory is left alone; delete it separately when you mean to
lose the data.
