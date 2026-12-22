#!/usr/bin/env bash

set -Eeuo pipefail

DOCKER_BIN="${DOCKER_BIN:-docker}"
DOCKER_PRIVILEGE="${DOCKER_PRIVILEGE:-}"
REVERIES_IMAGE="${REVERIES_IMAGE:-reveries:local}"
INFERENCE_IMAGE="${INFERENCE_IMAGE:-reveries-inference:local}"
INFERENCE_CORPUS_DIR="${INFERENCE_CORPUS_DIR:-/srv/data/reveries/photos}"
EXPECTED_SOURCE_COMMIT="${EXPECTED_SOURCE_COMMIT:-$(git rev-parse --verify HEAD)}"
EXPECTED_INFERENCE_SOURCE_COMMIT="${EXPECTED_INFERENCE_SOURCE_COMMIT:-$EXPECTED_SOURCE_COMMIT}"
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

for command in cp curl grep sha1sum timeout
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
  local status=0
  if [[ -n "$DOCKER_PRIVILEGE" ]]
  then
    timeout --foreground "${IMAGE_TEST_TIMEOUT_SECONDS}s" \
      "$DOCKER_PRIVILEGE" "$DOCKER_BIN" "$@" || status=$?
  else
    timeout --foreground "${IMAGE_TEST_TIMEOUT_SECONDS}s" \
      "$DOCKER_BIN" "$@" || status=$?
  fi
  if [[ "$status" -eq 124 ]]
  then
    printf 'Failed: docker %s timed out after %ss\n' \
      "$*" "$IMAGE_TEST_TIMEOUT_SECONDS" >&2
  fi
  return "$status"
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
      if ! docker_timed container rm --force "$container" >/dev/null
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
  docker_timed run --rm --name "$name" --init --memory 512m \
    --user "$IMAGE_TEST_UID:$IMAGE_TEST_GID" \
    --env HOME=/work/data/home \
    --volume "$tmp:/work" \
    "$REVERIES_IMAGE" "$@"
}

start_server() {
  local name=$1
  local prefix=$2
  local endpoint
  local attempt
  local args=(server --config /work/data/config/reveries.config.yml \
    --host 0.0.0.0 --port 49179)
  if [[ -n "$prefix" ]]
  then
    args+=(--prefix "$prefix")
  fi
  containers+=("$name")
  docker_timed run --detach --name "$name" --init --memory 512m \
    --log-driver json-file \
    --user "$IMAGE_TEST_UID:$IMAGE_TEST_GID" \
    --env HOME=/work/data/home \
    --publish 127.0.0.1::49179 \
    --volume "$tmp:/work" \
    "$REVERIES_IMAGE" "${args[@]}" >/dev/null
  endpoint=$(docker_cmd port "$name" 49179/tcp)
  server_url="http://${endpoint}${prefix}"
  for ((attempt = 1; attempt <= 60; attempt++))
  do
    if [[ "$(docker_cmd inspect --format '{{.State.Health.Status}}' "$name")" == healthy ]] &&
      curl --fail --silent --show-error "$server_url/ready" >/dev/null 2>&1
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
  printf 'Failed: gallery readiness or Docker health check timed out at %s\n' "$server_url" >&2
  docker_cmd container logs "$name" >&2
  return 1
}

stop_server() {
  local name=$1
  docker_timed container stop --time 15 "$name" >/dev/null
}

run_inference() {
  local name="${name_prefix}-inference"
  local exit_code
  local memory_usage
  local network_mode
  local oom_killed
  local restart_count
  containers+=("$name")
  docker_timed run --detach --name "$name" --init --memory 3g \
    --log-driver json-file \
    --network none \
    --volume "$INFERENCE_CORPUS_DIR:/work/corpus:ro" \
    --volume "$PWD/inference-api/tests/models/corpus.json:/work/corpus.json:ro" \
    --volume "$PWD/inference-api/tests/integration/test_image.py:/work/test_image.py:ro" \
    "$INFERENCE_IMAGE" main:app --host 127.0.0.1 --port 49180 >/dev/null
  network_mode=$(docker_cmd container inspect \
    --format '{{.HostConfig.NetworkMode}}' "$name")
  if [[ "$network_mode" != none ]]
  then
    printf 'Failed: inference network mode is %q\n' "$network_mode" >&2
    return 1
  fi
  if ! docker_timed exec \
    --env IMAGE_TEST_TIMEOUT_SECONDS="$IMAGE_TEST_TIMEOUT_SECONDS" \
    "$name" python /work/test_image.py
  then
    docker_cmd container logs "$name" >&2
    return 1
  fi
  memory_usage=$(docker_timed exec "$name" python -c '
from pathlib import Path
peak = Path("/sys/fs/cgroup/memory.peak")
current = Path("/sys/fs/cgroup/memory.current")
print((peak if peak.exists() else current).read_text().strip())
')
  if [[ ! "$memory_usage" =~ ^[0-9]+$ ]]
  then
    printf 'Failed: inference memory evidence is %q\n' "$memory_usage" >&2
    return 1
  fi
  printf 'inference memory reading: %s bytes\n' "$memory_usage"
  docker_timed container stop --time 15 "$name" >/dev/null
  exit_code=$(docker_cmd container inspect --format '{{.State.ExitCode}}' "$name")
  oom_killed=$(docker_cmd container inspect --format '{{.State.OOMKilled}}' "$name")
  restart_count=$(docker_cmd container inspect --format '{{.RestartCount}}' "$name")
  if [[ "$exit_code" != 0 || "$oom_killed" != false || "$restart_count" != 0 ]]
  then
    printf 'Failed: inference exit=%s oom=%s restarts=%s\n' \
      "$exit_code" "$oom_killed" "$restart_count" >&2
    docker_cmd container logs "$name" >&2
    return 1
  fi
  printf 'inference stopped cleanly\n'
}

docker_cmd image inspect "$REVERIES_IMAGE" >/dev/null
docker_cmd image inspect "$INFERENCE_IMAGE" >/dev/null

image_user=$(docker_cmd image inspect --format '{{.Config.User}}' "$REVERIES_IMAGE")
case "$image_user" in
  '' | 0 | 0:0 | root | root:root)
    printf 'Failed: gallery image user is %q\n' "$image_user" >&2
    exit 1
    ;;
esac

image_commit=$(docker_cmd image inspect \
  --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' \
  "$REVERIES_IMAGE")
if [[ "$image_commit" != "$EXPECTED_SOURCE_COMMIT" ]]
then
  printf 'Failed: image source is %s, expected %s\n' \
    "$image_commit" "$EXPECTED_SOURCE_COMMIT" >&2
  exit 1
fi

inference_user=$(docker_cmd image inspect --format '{{.Config.User}}' \
  "$INFERENCE_IMAGE")
if [[ "$inference_user" != 10002:10002 ]]
then
  printf 'Failed: inference image user is %q, expected 10002:10002\n' \
    "$inference_user" >&2
  exit 1
fi

inference_commit=$(docker_cmd image inspect \
  --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' \
  "$INFERENCE_IMAGE")
if [[ "$inference_commit" != "$EXPECTED_INFERENCE_SOURCE_COMMIT" ]]
then
  printf 'Failed: inference image source is %s, expected %s\n' \
    "$inference_commit" "$EXPECTED_INFERENCE_SOURCE_COMMIT" >&2
  exit 1
fi

if [[ ! -d "$INFERENCE_CORPUS_DIR" ]]
then
  printf 'Failed: inference corpus is absent: %s\n' \
    "$INFERENCE_CORPUS_DIR" >&2
  exit 1
fi

for file in inference-api/tests/models/corpus.json \
  inference-api/tests/integration/test_image.py
do
  if [[ ! -r "$file" ]]
  then
    printf 'Failed: inference image test input is absent: %s\n' "$file" >&2
    exit 1
  fi
done

runtime_name="${name_prefix}-runtime"
containers+=("$runtime_name")
docker_timed run --rm --name "$runtime_name" --init --memory 512m --entrypoint /bin/sh \
  "$REVERIES_IMAGE" -eu -c '
    test -x /app/reveries
    test -r /app/reveries.config.schema.json
    test -r /app/reveries.config-example.yml
    test -r /app/public/index.html
    test -r /app/LICENSE
    test -r /app/NOTICE
    test -r /app/licenses/homegallery-MIT.txt
    test -r /app/licenses/vibrant_LICENSE.md
    command -v curl >/dev/null
    command -v exiftool >/dev/null
    command -v ffmpeg >/dev/null
    command -v ffprobe >/dev/null
    command -v convert >/dev/null
    command -v vipsthumbnail >/dev/null
    ! command -v node >/dev/null
    ! command -v pnpm >/dev/null
  '

mkdir -p "$tmp/data/config" "$tmp/data/home" "$tmp/source"
cp tests/fixtures/runtime-photo.jpg "$tmp/source/photo.jpg"

fixture_hash=$(sha1sum "$tmp/source/photo.jpg")
fixture_hash=${fixture_hash%% *}
expected_hash=18916746acfc4e1eb758a11e96d1cb7a2f22124d
if [[ "$fixture_hash" != "$expected_hash" ]]
then
  printf 'Failed: fixture SHA-1 is %s, expected %s\n' \
    "$fixture_hash" "$expected_hash" >&2
  exit 1
fi

run_container "${name_prefix}-init" run init \
  --config /work/data/config/reveries.config.yml \
  --source /work/source

cat >>"$tmp/data/config/reveries.config.yml" <<'EOF'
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
    geonames: ''
server:
  host: '0.0.0.0'
  port: 49179
EOF

grep --fixed-strings "  - dir: '/work/source'" \
  "$tmp/data/config/reveries.config.yml" >/dev/null

run_container "${name_prefix}-index" index create \
  --directory /work/source --index /work/data/index-contract.idx
run_container "${name_prefix}-import" run import \
  --config /work/data/config/reveries.config.yml

index_file="$tmp/data/config/source.idx"
exif_file="$tmp/data/storage/18/91/6746acfc4e1eb758a11e96d1cb7a2f22124d-exif.json"
preview_file="$tmp/data/storage/18/91/6746acfc4e1eb758a11e96d1cb7a2f22124d-image-preview-800.jpg"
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
docker_timed run --rm --name "$probe_name" --init --memory 512m --entrypoint ffprobe \
  --user "$IMAGE_TEST_UID:$IMAGE_TEST_GID" --volume "$tmp:/work:ro" \
  "$REVERIES_IMAGE" -v error /work/data/storage/18/91/\
6746acfc4e1eb758a11e96d1cb7a2f22124d-image-preview-800.jpg

for backend in convert vipsthumbnail
do
  run_container "${name_prefix}-${backend}" extract \
    --config /work/data/config/reveries.config.yml \
    --index /work/data/config/source.idx \
    --storage "/work/native-${backend}" --use-native "$backend"
  probe_name="${name_prefix}-${backend}-probe"
  containers+=("$probe_name")
  dimensions=$(docker_timed run --rm --name "$probe_name" --init --memory 512m \
    --entrypoint ffprobe --user "$IMAGE_TEST_UID:$IMAGE_TEST_GID" \
    --volume "$tmp:/work:ro" "$REVERIES_IMAGE" \
    -v error -select_streams v:0 -show_entries stream=width,height \
    -of csv=p=0 \
    "/work/native-${backend}/18/91/6746acfc4e1eb758a11e96d1cb7a2f22124d-image-preview-800.jpg")
  if [[ "$dimensions" != '800,600' ]]
  then
    printf 'Failed: %s preview dimensions are %s\n' \
      "$backend" "$dimensions" >&2
    exit 1
  fi
done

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

printf 'reveries image contract passed for %s\n' "$REVERIES_IMAGE"

run_inference

printf 'inference image contracts passed for %s\n' "$INFERENCE_IMAGE"
