# Installing Reveries

Use Docker Compose v2 to run the gallery and its [inference service](inference-api/README.md)
on one machine. For a gallery without models, follow the single-container instructions below.
Compose limits inference to 3 GiB of memory and the gallery to 768 MiB.

## Build the images

You need network access. Run these commands from the repository root.

```sh
docker info >/dev/null
docker compose version
make image
```

[Dockerfile](Dockerfile) builds `reveries:local`.
[inference-api/Dockerfile](inference-api/Dockerfile) builds `reveries-inference:local`.

## Create an instance

Keep your data outside the checkout. Use a new directory because the last command
changes the owner of everything in it to match the container user.

```sh
export REVERIES_DATA=/srv/data/reveries
sudo mkdir -p "$REVERIES_DATA/photos" "$REVERIES_DATA/config"
sudo chown -R "$(id -u):$(id -g)" "$REVERIES_DATA"
```

Put your media in `photos`. Each folder there becomes an album, and it may be a
link to a folder that the gallery can reach. Save the following as `$REVERIES_DATA/config/reveries.config.yml`.
Paths inside the container start at `/srv/data/reveries` even if you mount another directory there.

**Anyone who can reach this gallery can browse it and download originals.**
[Set up access](#access) before you expose it. Use `downloadable: false` on a source
to serve previews only. Mount originals read-only if the gallery must never move them.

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
pluginManager:
  plugins:
    - url: http://127.0.0.1:49180/vision
server:
  host: 127.0.0.1
  port: 49179
webapp:
  title: Reveries
```

The embeddings service lets you search by description. Vision supplies the face
descriptors for People, detects objects and reads text for Search and Details.
Reading text in existing photos on the next import can take hours on a small computer.
Set `extractor.apiServer.disable: [textRecognition]` to skip it.

## Import and run

[Compose](docker-compose.yml) uses host networking and waits for inference to
report healthy. The server imports on startup, shows each batch as it finishes
and watches for changes. If inference goes down, import continues.
The next import fills in missing results once inference answers and somebody
uses the gallery.

```sh
export REVERIES_UID=$(id -u)
export REVERIES_GID=$(id -g)
docker compose up -d reveries
```

Check for HTTP 200 before opening the gallery.

```sh
curl --fail http://127.0.0.1:49179/ready
```

Open `http://127.0.0.1:49179`. If a source folder is not there or completely
empty, the gallery assumes its disk is not mounted: it keeps the photos it
already knows, names the folder in the log and imports the other sources. If
you emptied it on purpose, put any file in it.

To run without models, set `extractor.apiServer.url` to `''`, omit `pluginManager`
and start just the gallery in place of Compose.

```sh
docker run -d --name reveries --init --memory 768m --network host \
  --user "$(id -u):$(id -g)" \
  --volume "$REVERIES_DATA:/srv/data/reveries" \
  --env REVERIES_CONFIG=/srv/data/reveries/config/reveries.config.yml \
  reveries:local server
```

## Let the disks sleep

While nobody uses the gallery it does not touch the photo or data disks. A
request by a signed-in person wakes it, and so does starting it. A gallery
without accounts wakes for every request. Health checks, public photo links and
a tab left open wake nothing; such a tab counts only when it fetches a list
again because the gallery or an account changed. The server notices new files by
inotify and reads them at the next visit; on a network drive, at the first visit
of a day. Scrolling counts as a visit only for previews that the browser does
not have yet, so a page left open may show new photos only after the next click.
Mount the photo and data disks with `noatime`, so that reading a folder writes
nothing. Keep Docker's own data and logs off any disk that should sleep. One
watch is needed per photo folder: if the log names
`fs.inotify.max_user_watches`, raise it on the host.

## Back up

Stop the gallery with `docker compose stop reveries`. The gallery first finishes
writing names and tags beside the photos. The example Compose file gives it five
minutes; with plain `docker stop`, pass `-t 300`. Copy the configuration,
users file, indexes, database, events and storage. In the example above, they are
all in the data directory. Keep a separate copy of your originals.

## Upgrade

[Back up](#back-up) first. Apply the [removed settings](CHANGELOG.md#removed)
to your configuration. For face detection and text reading, add the `/vision`
entry under `pluginManager.plugins` from the [example above](#create-an-instance)
if it is missing. Update the checkout and run `make image`. Then run
`docker compose up -d reveries` with `REVERIES_DATA`, `REVERIES_UID` and
`REVERIES_GID` set for your instance. With `/vision`, the next import looks for
faces in older photos again and reads their text. This can take hours.

## System service

For a system service, use a systemd unit whose working directory contains its
Compose file and whose start/stop commands are `docker compose up` and
`docker compose down`. Keep the durable instance directory outside the source
checkout and do not delete it when removing the service. Set `REVERIES_DATA`,
`REVERIES_UID` and `REVERIES_GID` in the unit, because a unit does not see your
shell's exports.

Before accepting a deployment with inference, run the [read-only smoke test](tests/e2e/README.md).

## Configuration

With the native CLI, `reveries run init --source ./photos --config gallery.yml`
writes a YAML configuration from the example. Supply `--source` at least once.
Repeat it for more directories. **`--force` overwrites an existing file.**
Use `.yml` or `.yaml` for the new file.

The CLI looks for `reveries.config.yml` or `reveries.config.json` in
`REVERIES_CONFIG_DIR`, the working directory and `~/.config/reveries`, in that order.
Use `--config` or `REVERIES_CONFIG` to name a file. An explicit file may
also end in `.yaml`. Startup stops and names an
unreadable explicit file, an unknown key or an unsupported nonempty `REVERIES_` variable.
See the [example](reveries.config-example.yml) and [schema](reveries.config.schema.json).

A path starting with `./` starts beside the configuration file.
For example, in `data/reveries.config.yml`, `./photos` means `data/photos`.
You can also use absolute paths or `~`. Other relative paths start in the working directory.

A file made by `run init` sets no `server` section and no model service. It
listens on all interfaces (`0.0.0.0`) on port 3000, without sign-in. A file that
leaves out `extractor.apiServer.url` looks for the service at
`http://127.0.0.1:3001`. See the [defaults](go/internal/cli/config.go).
`REVERIES_HOST` and `REVERIES_PORT` override the configured listener. `--host`
and `--port` take precedence over both. Ports run from 0 to 65535. Use
`--prefix` for the URL path. The server also accepts `--import-sources` and
`--watch-sources`. Their negative forms `--no-import-sources` and
`--no-watch-sources` take precedence when set. Set `REVERIES_READY_URL_FILE` to
a file name to have the server write its readiness URL there when the listener
opens. Check that URL before assuming the catalogue has loaded.

## Places

The first extraction downloads missing `cities500.txt`, `admin1CodesASCII.txt`
and `countryInfo.txt` from download.geonames.org. A failed download stops extraction.
Later runs use the local files. No photos or coordinates go to GeoNames.
The directory is `extractor.geoReverse.geonames`, by default `{configDir}/geonames`
or `$REVERIES_DATA/.config/reveries/geonames` with Docker. Set `geonames: ''` to turn it off.

For each GPS position, the gallery looks within 25 km and skips administrative
quarters (`PPLX`). It ranks places by population (at least one) divided by
the square of one plus the distance in kilometres. Near the poles or across the
date line it can miss a nearby place. Existing names stay, so a city can have two names.

To give a place your own name, add it here and restart. Search for
`tag:"Grandma's"` or open Albums. See [place tags](ARCHITECTURE.md#own-places-are-tags-derived-from-coordinates)
for the radius, removal and how Trips uses Home.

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

## Access

Give each user a filter to limit what they see. For example, a folder filter
restricts every search to that folder. To require sign-in, add these settings
to the existing `server` section. Omit Google unless you configure it.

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
      clientSecretFile: /srv/data/reveries/google_secret
```

Create the YAML file named by `server.auth.usersFile` with mode 0600 and at
least one admin. The server reads it at startup and needs write access to save
profiles, invites and the `follows` list. On a machine with Node, replace the
last word below with your password. Each run prints a different salted hash.

```sh
node -e "pw=process.argv[1];const {createHash,randomBytes}=require('crypto');salt=randomBytes(12);hash=createHash('sha256').update(salt.toString()+pw).digest('base64');console.log('{SHA256-salted}'+salt.toString('base64')+'.'+hash)" 'password'
```

```yaml
- username: admin
  admin: true
  password: "<{SHA256-salted} hash>"
```

Paste the hash into the file as shown. A quoted password such as
`"{PLAIN}secret"` also works until the user changes it in Account.
Restart the server with `docker compose restart reveries`, sign in and open
Settings, then [Admin](FLOWS.md#manage-access).

With users and a public filter, the default rules let loopback clients see the
public view anonymously. **Behind a local proxy this can include every visitor.**
Use `deny: all` or list the proxy's IPv4 networks in `server.auth.trustedProxies`. See [access rules](ARCHITECTURE.md#authentication-and-access-scope)
for public filters, cookies and which routes stay open.

The gallery serves HTTP only. Put an HTTPS reverse proxy in front of it and set
`server.publicUrl` to the address people use, including its path. Invites,
passkeys and provider sign-in need this.
See [passkey host requirements](ARCHITECTURE.md#a-passkey-is-a-key-pair-and-the-server-keeps-the-public-half). For Google Branding,
use the public URL as the home page and append `privacy` and `terms` for the policies.

Both `server.auth.google` and `server.auth.facebook` need `clientId` and the client secret.
Put the secret alone into a file that only the gallery can read and name it in
`clientSecretFile`, or write it as `clientSecret` into the configuration.
For OpenID Connect, `server.auth.oidc` also needs an HTTPS `issuer`. If you change
the issuer, give each affected user a new sign-in link. Register the corresponding
redirect URI with each provider.

- `<publicUrl>auth/google/callback`
- `<publicUrl>auth/facebook/callback`
- `<publicUrl>auth/oidc/callback`
