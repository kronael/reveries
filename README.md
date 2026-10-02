# Reveries

Reveries is a self-hosted photo and video gallery derived from
[HomeGallery](https://github.com/xemle/home-gallery). It keeps the existing
file-based indexing, extraction, database, server, and React browser workflow,
and adds local SigLIP text-to-image search.

## Why not Immich

[Immich](https://github.com/immich-app/immich) does more, for more people, with
more hands on it: semantic search, face clustering, OCR and mobile auto-upload,
in production today. Reveries forked HomeGallery anyway, for three reasons the
prior-art sweep weighed — see
[the prior-art spec](specs/0/1-gallery-prior-art.md).

- It is small enough to hold in one head: roughly 48k lines against Immich's
  245k across four languages.
- It needs nothing to run. Flat files and a newline-delimited JSON database —
  no Postgres, no Redis, no vector-index server to operate.
- MIT, with a first-class plugin system. Extractor, database mapper and query
  extension points were already there, and the SigLIP search is built on them.

The name states the intent: a *reverie* is a state of dreamy musing. Memories
should surface by meaning rather than by the folder someone filed them in, so
search is the interface rather than a tree. That is intent, not a description
of the current browser, which is still HomeGallery's.

[USELESS.md](USELESS.md) is the case against all of this, kept in the
repository on purpose. It argues the three reasons above do not justify the
engineering that has gone in, and it is worth reading before believing this
section.

## What runs today

- `go/cmd/gallery` is the server. It serves the React build, the database,
  storage files, events, health and readiness from a 14.7MB distroless image.
  Against the TypeScript server on the same data, `GET /api/database.json` is
  byte-identical across six paging variants, and previews are byte-identical.
- `packages/*` is the pinned TypeScript oracle, and still the only CLI —
  index, extract and database build have no Go equivalent yet.
- `inference-api/` is the standalone Python 3.13 FastAPI inference codebase,
  owning SigLIP embeddings, object detection and face descriptors. It runs as
  two services, embeddings and vision, and the gallery reaches both over HTTP.
- `packages/webapp` is React 19 and Vite, built when the image is built. No
  Node process ships in the gallery image.

Semantic search works on the TypeScript server, in the browser and through the
query API. Against real weights on a sixteen-photo library, top-1 accuracy is
8 of 8, and the cutoff of 0.05 comes from those measured scores rather than an
assumed scale (BUGS.md RV39, RV35). The Go server does not search yet: it has
no `text-embed` route and ignores `q=` (RV64).

This is a checkpoint, not a finished product: index, extract and database build
still need the TypeScript CLI.

## Development

The TypeScript oracle is pinned to Node 22.23.2 and pnpm 10.14.0. Python
dependencies are locked by uv.

```sh
make prepare
make build
make test
```

Start the inference services during development:

```sh
cd inference-api
uv run uvicorn main:embeddings_app --host 127.0.0.1 --port 3001
uv run uvicorn main:vision_app --host 127.0.0.1 --port 3002
```

The gallery extractor defaults to `http://127.0.0.1:3001`. The gallery server
proxies text-embedding requests through its own route, so an inference service
does not need a public port.

Each service retains the extractor-facing routes it has models for:

- `GET /health`
- `GET /ready`
- `POST /embeddings`
- `POST /text-embed`
- `POST /objects`
- `POST /faces`

## Plugins are services

A plugin is an HTTP service in whatever language its author likes. The gallery
is configured with a base URL and nothing else — name, version, wire version
and every hook detail come from the service's own `GET /plugin.json`:

```yaml
pluginManager:
  plugins:
    - url: http://127.0.0.1:3101
```

The contract is five routes: `GET /plugin.json`, `GET /health`, `GET /ready`,
`GET /extract.schema.json` and `POST /extract`. Four of them return a constant.
`examples/plugins/dominant-colour.pl` is a whole plugin in core Perl — it
declares one capability, names the entry field it writes, and answers with the
average colour of the preview JPEG:

```perl
my $PLUGIN = '{"name":"dominantColour","version":"1.0.0","apiVersion":"1.0",'
  . '"capabilities":[{"name":"dominantColour","hooks":["extractor","database"],'
  . '"entrySuffix":"dominant-colour.json","mediaTypes":["image","rawImage"],'
  . '"fields":[{"from":"rgb","to":"plugin.dominantColour.rgb"}]}]}';

sub dominant {
  my $pid = open2(my $out, my $in, qw(ffmpeg -v quiet -i pipe:0 -vf scale=1:1
    -f rawvideo -pix_fmt rgb24 pipe:1));
  print {$in} $_[0];
  close $in;
  read $out, my $rgb, 3;
  waitpid $pid, 0;
  return sprintf '{"rgb":[%d,%d,%d]}', unpack 'C3', $rgb;
}
```

The rest of the file is an accept loop over `IO::Socket::INET` that maps those
five paths onto four constants and `dominant`. The gallery validates every
`POST /extract` answer against the plugin's own `GET /extract.schema.json`
before it reaches storage, and folds the declared `fields` onto the database
entry — a plugin declares paths, it never ships a mapper module.

Registered plugins, their live readiness and what each one writes are served
read-only at `GET /api/plugins.json`, alongside `gallery plugin list`.

The full contract, and why it is plain REST rather than GraphQL or gRPC, is in
[the plugin service contract](specs/3/2-plugins-as-microservices.md).

## Running it

Two images. The gallery is a Go binary that serves the React build and the
HTTP API; the inference services are Python processes that own the models. The
gallery runs without them — semantic search, object detection and faces are
simply absent.

```sh
make image                        # builds both images
```

An instance is a directory holding its own configuration and data:

```sh
DIR=/srv/data/reveries_dev
mkdir -p $DIR/photos $DIR/config
```

Write `$DIR/config/gallery.config.yml` with container paths, because the
directory is mounted at `/srv/data/reveries` inside the container. Relative
paths in a configuration resolve against the configuration file's own
directory, not the working directory:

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
  port: 3000
```

Put photos in `$DIR/photos` and build the gallery. Indexing, extraction and
database building are still the TypeScript CLI — the Go binary serves, it does
not yet build:

```sh
RUN="docker run --rm -u $(id -u):$(id -g) -v $DIR:/srv/data/reveries \
  -e GALLERY_CONFIG=/srv/data/reveries/config/gallery.config.yml"

$RUN reveries-gallery:local index -d /srv/data/reveries/photos \
  -i /srv/data/reveries/photos.idx
$RUN reveries-gallery:local extract
$RUN reveries-gallery:local database
```

Check the result rather than the exit status. Extraction reports success even
when every inference call fails, so a gallery can look complete and carry no AI
data at all:

```sh
find $DIR/storage -name '*-image-preview-*.jpg' | wc -l
```

Then serve it:

```sh
docker run -d --name reveries -p 49179:3000 \
  -u $(id -u):$(id -g) -v $DIR:/srv/data/reveries \
  reveries-go:local
```

The gallery is on http://localhost:49179.

### With the inference services

Semantic search needs `inference-embeddings` reachable while extraction runs.
`docker-compose.yml` in the instance directory runs both services; point
extraction at the embeddings one with
`GALLERY_API_SERVER=http://inference-embeddings:3001` and re-run `extract`.
Extraction skips an entry whose embedding file already exists, so entries
extracted without inference do not gain embeddings until those artifacts are
removed.

Together the two services load SigLIP, a detector and a face recogniser, and
want roughly 4GB. Without that much memory they are OOM-killed and the gallery
serves without AI features.

### Checking a running gallery

```sh
cd tests/e2e && npm install
GALLERY_URL=http://localhost:49179 npx playwright test
```

The suite runs against whatever is already serving, so it holds for the Go
server, the TypeScript server, or a deployed instance. Give it `PARITY_URL` to
compare two servers byte for byte.

## Where things are written down

- [specs/index.md](specs/index.md) — every design document with its status:
  the prior-art sweep as 0/1, the Python ML boundary as 1/1, the Go port as
  2/1, and the product direction as 3/1 through 3/4.
- [USELESS.md](USELESS.md) — the dated, cited case against the project.
- [BUGS.md](BUGS.md) — the open defect queue, RV1 onward.
- [INSTALL.md](INSTALL.md) — deploying an instance under systemd.
- [docs/MIGRATION.md](docs/MIGRATION.md) — moving an existing library from
  MobileNet similarity to SigLIP embeddings.

## License and attribution

MIT. Reveries retains attribution to HomeGallery and its author Sebastian
Felis; see [LICENSE](LICENSE).

The fork point is upstream commit `bb6c774` (2026-01-26): HomeGallery 1.20.0
plus its then-unreleased Vite webapp work. This is a shallow clone, so
upstream's history and changelog are not carried here — they are at
[xemle/home-gallery](https://github.com/xemle/home-gallery).
