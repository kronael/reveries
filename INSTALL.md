# Installing Reveries

Reveries runs as a native Go gallery image plus an optional Python inference
image. The gallery image includes the React frontend and does not include a
Node runtime.

## Prerequisites

Building requires Docker with Compose v2 and network access:

```sh
docker info >/dev/null
docker compose version
```

## Build

The root `Dockerfile` is the only Reveries runtime definition.
`inference-api/Dockerfile` builds the inference image.

```sh
make image
```

This produces `reveries:local` and `reveries-inference:local` by default.

## Create an instance

Create one durable directory for the instance. Its numeric owner must match
the container user selected through `REVERIES_UID` and `REVERIES_GID`.

```sh
export REVERIES_DATA=/srv/data/reveries_dev
sudo mkdir -p "$REVERIES_DATA/photos" "$REVERIES_DATA/config"
sudo chown -R "$(id -u):$(id -g)" "$REVERIES_DATA"
```

Write `$REVERIES_DATA/config/reveries.config.yml`. Container paths use the
same `/srv/data/reveries_dev` root:

```yaml
sources:
  - dir: /srv/data/reveries_dev/photos
    index: /srv/data/reveries_dev/photos.idx
storage:
  dir: /srv/data/reveries_dev/storage
database:
  file: /srv/data/reveries_dev/database.db
events:
  file: /srv/data/reveries_dev/events.db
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

`reveries.config.schema.json` describes every supported field.

People needs no separate configuration. It groups the face descriptors supplied
by the faces plugin during extraction. Users uses the existing
`server.auth.usersFile`; following saves a `follows` list in that file.
The file must be writable to change follows. Inline users can browse tags,
but their follow settings are read-only.

Places fill on their own. During extraction, a photo with GPS coordinates gets
an address from `extractor.geoReverse.url`, by default
`https://nominatim.openstreetmap.org`, one request per second. Its city, or else
its town, village or hamlet, names the photo's place, and Places groups photos
by it per year. Photos without GPS have no place. Setting the URL to `''` keeps
positions private and leaves Places empty.

## Import and run

The checked-in `docker-compose.yml` uses host networking. The gallery server
imports the sources when it starts, and two importers on the same files fail.
Start the inference service, run the import with the extraction profile, and
then start the gallery:

```sh
export REVERIES_UID=$(id -u)
export REVERIES_GID=$(id -g)
docker compose up -d inference
docker compose --profile extraction run --rm extract
docker compose up -d reveries
```

The gallery is ready when this returns HTTP 200:

```sh
curl --fail http://127.0.0.1:49179/ready
```

For a non-ML installation, leave `extractor.apiServer.url` empty and run the
native image directly:

```sh
docker run --rm --init --memory 512m --network host \
  --user "$(id -u):$(id -g)" \
  --volume "$REVERIES_DATA:/srv/data/reveries_dev" \
  --env REVERIES_CONFIG=/srv/data/reveries_dev/config/reveries.config.yml \
  reveries:local run import

docker run -d --name reveries --init --memory 512m --network host \
  --user "$(id -u):$(id -g)" \
  --volume "$REVERIES_DATA:/srv/data/reveries_dev" \
  --env REVERIES_CONFIG=/srv/data/reveries_dev/config/reveries.config.yml \
  reveries:local server
```

## System service

`deploy/ansible/` owns the reviewed development systemd/Compose deployment.
For another instance, use a systemd unit whose working directory contains its
Compose file and whose start/stop commands are `docker compose up` and
`docker compose down`. Keep the durable instance directory outside the source
checkout and do not delete it when removing the service.

Before accepting a deployment, run the read-only browser smoke check:

```sh
REVERIES_URL=http://127.0.0.1:49179 make smoke
```
