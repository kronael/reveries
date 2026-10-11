#!/usr/bin/env bash

set -Eeuo pipefail

DOCKER_BIN="${DOCKER_BIN:-docker}"
DOCKER_PRIVILEGE="${DOCKER_PRIVILEGE:-}"
GALLERY_IMAGE="${GALLERY_IMAGE:-reveries-gallery:local}"
EXPECTED_SOURCE_COMMIT="${EXPECTED_SOURCE_COMMIT:-$(git rev-parse --verify HEAD)}"
IMAGE_TEST_TIMEOUT_SECONDS="${IMAGE_TEST_TIMEOUT_SECONDS:-120}"
IMAGE_TEST_UID="${IMAGE_TEST_UID:-$(id -u)}"
IMAGE_TEST_GID="${IMAGE_TEST_GID:-$(id -g)}"

if [[ ! "$IMAGE_TEST_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]]
then
  printf 'Failed: IMAGE_TEST_TIMEOUT_SECONDS must be a positive integer\n' >&2
  exit 2
fi

if [[ ! "$IMAGE_TEST_UID" =~ ^[1-9][0-9]*$ \
  || ! "$IMAGE_TEST_GID" =~ ^[0-9]+$ ]]
then
  printf 'Failed: image tests need a non-root numeric UID and numeric GID\n' >&2
  exit 2
fi

for command in base64 curl grep sha1sum timeout
do
  if ! command -v "$command" >/dev/null
  then
    printf 'Failed: required command is absent: %s\n' "$command" >&2
    exit 2
  fi
done

if ! command -v "$DOCKER_BIN" >/dev/null
then
  printf 'Failed: Docker command is absent: %s\n' "$DOCKER_BIN" >&2
  exit 2
fi

docker_cmd() {
  if [[ -n "$DOCKER_PRIVILEGE" ]]
  then
    "$DOCKER_PRIVILEGE" "$DOCKER_BIN" "$@"
  else
    "$DOCKER_BIN" "$@"
  fi
}

docker_timed() {
  if [[ -n "$DOCKER_PRIVILEGE" ]]
  then
    timeout --foreground "${IMAGE_TEST_TIMEOUT_SECONDS}s" \
      "$DOCKER_PRIVILEGE" "$DOCKER_BIN" "$@"
  else
    timeout --foreground "${IMAGE_TEST_TIMEOUT_SECONDS}s" \
      "$DOCKER_BIN" "$@"
  fi
}

tmp=$(mktemp -d)
test_id=${tmp##*/}
name_prefix="reveries-image-${test_id}"
containers=()

cleanup() {
  status=$?
  trap - EXIT INT TERM
  for container in "${containers[@]}"
  do
    if docker_cmd container inspect "$container" >/dev/null 2>&1
    then
      if ! docker_cmd container rm --force "$container" >/dev/null
      then
        printf 'Failed: could not remove test container %s\n' "$container" >&2
        if [[ "$status" -eq 0 ]]
        then
          status=1
        fi
      fi
    fi
  done
  printf 'image test artifacts: %s\n' "$tmp"
  exit "$status"
}

trap cleanup EXIT
trap 'exit 130' INT TERM

run_container() {
  local name=$1
  shift
  containers+=("$name")
  docker_timed run --rm --name "$name" \
    --user "$IMAGE_TEST_UID:$IMAGE_TEST_GID" \
    --env HOME=/work/data/home \
    --volume "$tmp:/work" \
    "$GALLERY_IMAGE" "$@"
}

start_server() {
  local name=$1
  local prefix=$2
  local endpoint
  local attempt
  local args=(server --config /work/data/config/gallery.config.yml \
    --host 0.0.0.0 --port 49179)
  if [[ -n "$prefix" ]]
  then
    args+=(--prefix "$prefix")
  fi
  containers+=("$name")
  docker_cmd run --detach --name "$name" \
    --user "$IMAGE_TEST_UID:$IMAGE_TEST_GID" \
    --env HOME=/work/data/home \
    --publish 127.0.0.1::49179 \
    --volume "$tmp:/work" \
    "$GALLERY_IMAGE" "${args[@]}" >/dev/null
  endpoint=$(docker_cmd port "$name" 49179/tcp)
  server_url="http://${endpoint}${prefix}"
  for ((attempt = 1; attempt <= 60; attempt++))
  do
    if curl --fail --silent --show-error "$server_url/ready" >/dev/null 2>&1
    then
      return
    fi
    if ! docker_cmd container inspect "$name" >/dev/null 2>&1
    then
      printf 'Failed: gallery container stopped before readiness\n' >&2
      docker_cmd container logs "$name" >&2
      return 1
    fi
    sleep 1
  done
  printf 'Failed: gallery readiness timed out at %s\n' "$server_url" >&2
  docker_cmd container logs "$name" >&2
  return 1
}

stop_server() {
  local name=$1
  docker_timed container stop --time 15 "$name" >/dev/null
}

docker_cmd image inspect "$GALLERY_IMAGE" >/dev/null

image_user=$(docker_cmd image inspect --format '{{.Config.User}}' "$GALLERY_IMAGE")
case "$image_user" in
  '' | 0 | 0:0 | root | root:root)
    printf 'Failed: gallery image user is %q\n' "$image_user" >&2
    exit 1
    ;;
esac

image_commit=$(docker_cmd image inspect \
  --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' \
  "$GALLERY_IMAGE")
if [[ "$image_commit" != "$EXPECTED_SOURCE_COMMIT" ]]
then
  printf 'Failed: image source is %s, expected %s\n' \
    "$image_commit" "$EXPECTED_SOURCE_COMMIT" >&2
  exit 1
fi

runtime_name="${name_prefix}-runtime"
containers+=("$runtime_name")
docker_timed run --rm --name "$runtime_name" --entrypoint /bin/sh \
  "$GALLERY_IMAGE" -eu -c '
    test -x /app/gallery
    test -r /app/gallery.config.schema.json
    test -r /app/gallery.config-example.yml
    test -r /app/public/index.html
    command -v curl >/dev/null
    command -v exiftool >/dev/null
    command -v ffmpeg >/dev/null
    command -v ffprobe >/dev/null
    ! command -v node >/dev/null
    ! command -v pnpm >/dev/null
  '

mkdir -p "$tmp/data/config" "$tmp/data/home" "$tmp/source"
base64 --decode >"$tmp/source/photo.jpg" <<'EOF'
/9j/4AAQSkZJRgABAQEASABIAAD/4QGSRXhpZgAATU0AKgAAAAgACAEPAAIAAAAIAAAAbgEQAAIA
AAAIAAAAdgEaAAUAAAABAAAAfgEbAAUAAAABAAAAhgEoAAMAAAABAAIAAAITAAMAAAABAAEAAIdp
AAQAAAABAAAAjoglAAQAAAABAAABGAAAAABUZXN0Q2FtAFBpeGVsIDgAAAAASAAAAAEAAABIAAAA
AQAIgp0ABQAAAAEAAAD0iCcAAwAAAAEBkAAAkAAABwAAAAQwMjMykAMAAgAAABQAAAD8kQEABwAA
AAQBAgMAkgoABQAAAAEAAAEQoAAABwAAAAQwMTAwoAEAAwAAAAH//wAAAAAAAAAAAA4AAAAFMjAy
NjowMTowMiAwMzowNDowNQAAAAAbAAAAAQAFAAAAAQAAAAQCAwAAAAEAAgAAAAJOAAAAAAIABQAA
AAMAAAFaAAMAAgAAAAJFAAAAAAQABQAAAAMAAAFyAAAAAAAAADAAAAABAAAABwAAAAEAAIK4AAAF
WQAAAAsAAAABAAAAHgAAAAEAAAAAAAAAAf/bAEMACAYGBwYFCAcHBwkJCAoMFA0MCwsMGRITDxQd
Gh8eHRocHCAkLicgIiwjHBwoNyksMDE0NDQfJzk9ODI8LjM0Mv/AAAsIAAEAAQEBEQD/xAAUAAEA
AAAAAAAAAAAAAAAAAAAJ/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQAAPwAqn//Z
EOF

fixture_hash=$(sha1sum "$tmp/source/photo.jpg")
fixture_hash=${fixture_hash%% *}
expected_hash=88f4a507d88c84411c6f59d4bb619b3f7db756ac
if [[ "$fixture_hash" != "$expected_hash" ]]
then
  printf 'Failed: fixture SHA-1 is %s, expected %s\n' \
    "$fixture_hash" "$expected_hash" >&2
  exit 1
fi

run_container "${name_prefix}-init" run init \
  --config /work/data/config/gallery.config.yml \
  --source /work/source

cat >>"$tmp/data/config/gallery.config.yml" <<'EOF'
baseDir: '/work/data'
configDir: '/work/data/config'
cacheDir: '/work/data/cache'
storage:
  dir: '/work/data/storage'
database:
  file: '/work/data/database.db'
events:
  file: '/work/data/events.ndjson'
extractor:
  apiServer:
    url: ''
  geoReverse:
    url: ''
server:
  host: '0.0.0.0'
  port: 49179
EOF

grep --fixed-strings "  - dir: '/work/source'" \
  "$tmp/data/config/gallery.config.yml" >/dev/null

run_container "${name_prefix}-index" index create \
  --directory /work/source --index /work/data/index-contract.idx
run_container "${name_prefix}-import" run import \
  --config /work/data/config/gallery.config.yml

index_file="$tmp/data/config/source.idx"
exif_file="$tmp/data/storage/88/f4/a507d88c84411c6f59d4bb619b3f7db756ac-exif.json"
preview_file="$tmp/data/storage/88/f4/a507d88c84411c6f59d4bb619b3f7db756ac-image-preview-800.jpg"
failures_file="$tmp/data/storage/extraction-failures.ndjson"

for file in "$tmp/data/index-contract.idx" "$index_file" "$exif_file" "$preview_file" \
  "$tmp/data/database.db" "$failures_file"
do
  if [[ ! -e "$file" ]]
  then
    printf 'Failed: expected output is absent: %s\n' "$file" >&2
    exit 1
  fi
done

if [[ ! -s "$index_file" || ! -s "$exif_file" || ! -s "$preview_file" \
  || ! -s "$tmp/data/database.db" || -s "$failures_file" ]]
then
  printf 'Failed: import outputs do not match the nonempty and empty contract\n' >&2
  exit 1
fi

grep --fixed-strings '"Make":"TestCam"' "$exif_file" >/dev/null

probe_name="${name_prefix}-probe"
containers+=("$probe_name")
docker_timed run --rm --name "$probe_name" --entrypoint ffprobe \
  --user "$IMAGE_TEST_UID:$IMAGE_TEST_GID" --volume "$tmp:/work:ro" \
  "$GALLERY_IMAGE" -v error /work/data/storage/88/f4/\
a507d88c84411c6f59d4bb619b3f7db756ac-image-preview-800.jpg

root_name="${name_prefix}-root"
start_server "$root_name" ""
curl --fail --silent --show-error "$server_url/" \
  | grep --fixed-strings '<div id="app">' >/dev/null
root_database=$(curl --fail --silent --show-error \
  "$server_url/api/database.json?q=id:${expected_hash}")
grep --fixed-strings "\"id\":\"${expected_hash}\"" <<<"$root_database" >/dev/null

event='{"type":"userAction","id":"image-test-event","targetIds":["'
event+="$expected_hash"
event+='"],"actions":[{"action":"addTag","value":"image-test"}]}'
event_response=$(curl --fail --silent --show-error \
  --header 'Content-Type: application/json' --data "$event" \
  "$server_url/api/events")
if [[ "$event_response" != "$event" ]]
then
  printf 'Failed: event response differs from the accepted event\n' >&2
  exit 1
fi
stop_server "$root_name"

prefix_name="${name_prefix}-prefix"
start_server "$prefix_name" "/reveries"
curl --fail --silent --show-error "$server_url/" \
  | grep --fixed-strings '<div id="app">' >/dev/null
prefix_database=$(curl --fail --silent --show-error \
  "$server_url/api/database.json?q=tag:image-test")
grep --fixed-strings "\"id\":\"${expected_hash}\"" <<<"$prefix_database" >/dev/null
grep --fixed-strings '"image-test"' <<<"$prefix_database" >/dev/null
stop_server "$prefix_name"

grep --fixed-strings '"id":"image-test-event"' \
  "$tmp/data/events.ndjson" >/dev/null

printf 'gallery image contract passed for %s\n' "$GALLERY_IMAGE"
