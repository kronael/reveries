#!/usr/bin/env bash
set -Eeuo pipefail

REVERIES_WEBAPP_DIR="${REVERIES_WEBAPP_DIR:-packages/webapp/dist}"
PLAYWRIGHT_BIN="${PLAYWRIGHT_BIN:-./node_modules/.bin/playwright}"
fixture=tests/fixtures/e2e-media
short_timeout=10s
service_timeout=30m
shutdown_timeout=5

bounded() {
  local duration=$1
  shift
  timeout --signal=TERM --kill-after=5s "$duration" "$@"
}

if ! command -v timeout >/dev/null
then
  echo "Failed: required tool timeout is absent"
  exit 1
fi

if [[ ! -f "$REVERIES_WEBAPP_DIR/index.html" ]]
then
  echo "Failed: no webapp build in $REVERIES_WEBAPP_DIR"
  exit 1
fi
REVERIES_WEBAPP_DIR=$(bounded "$short_timeout" realpath "$REVERIES_WEBAPP_DIR")
export REVERIES_WEBAPP_DIR

if [[ "$PLAYWRIGHT_BIN" != /* ]]
then
  PLAYWRIGHT_BIN=$(bounded "$short_timeout" realpath "tests/e2e/$PLAYWRIGHT_BIN")
fi
if [[ ! -x "$PLAYWRIGHT_BIN" ]]
then
  echo "Failed: Playwright is absent at $PLAYWRIGHT_BIN"
  exit 1
fi

for tool in curl exiftool ffmpeg ffprobe node openssl
do
  if ! command -v "$tool" >/dev/null
  then
    echo "Failed: required tool $tool is absent"
    exit 1
  fi
done

if [[ -n "${REVERIES_BIN:-}" ]]
then
  REVERIES_BIN=$(bounded "$short_timeout" realpath "$REVERIES_BIN")
else
  bounded 5m make -C go build
  REVERIES_BIN=$(bounded "$short_timeout" realpath go/dist/reveries)
fi
if [[ ! -x "$REVERIES_BIN" ]]
then
  echo "Failed: reveries is absent at $REVERIES_BIN"
  exit 1
fi

work=$(bounded "$short_timeout" mktemp -d "${TMPDIR:-/tmp}/reveries-e2e.XXXXXX")
pids=()
names=()
playwright_link=

cleanup() {
  local result=$? cleanup_failed=0 index pid name path status
  local -a paths
  trap - EXIT INT TERM
  set +e
  for ((index=${#pids[@]}-1; index>=0; index--))
  do
    pid=${pids[$index]}
    name=${names[$index]}
    if ! kill -0 "$pid" 2>/dev/null
    then
      wait "$pid"
      echo "Failed: $name exited before cleanup"
      cleanup_failed=1
      continue
    fi
    if ! kill -TERM "$pid"
    then
      wait "$pid"
      echo "Failed: $name exited before shutdown"
      cleanup_failed=1
      continue
    fi
    status=0
    wait_for_exit "$pid" || status=$?
    if ((status == 124))
    then
      echo "Failed: $name did not stop before the deadline"
      kill -KILL "$pid" 2>/dev/null
      if ! wait_for_exit "$pid"
      then
        echo "Failed: $name did not stop after SIGKILL"
      fi
      cleanup_failed=1
    elif ((status != 0 && status != 143))
    then
      echo "Failed: $name did not stop cleanly"
      cleanup_failed=1
    fi
  done
  if ((result != 0 || cleanup_failed != 0))
  then
    for path in "$work"/*.log "$work"/auth/*.log
    do
      if [[ -f "$path" ]]
      then
        echo "----- $path"
        bounded "$short_timeout" sed -n '1,240p' "$path"
      fi
    done
  fi
  shopt -s dotglob globstar nullglob
  paths=("$work"/**/*)
  for ((index=${#paths[@]}-1; index>=0; index--))
  do
    path=${paths[$index]}
    if [[ -f "$path" || -L "$path" ]]
    then
      if ! bounded "$short_timeout" unlink "$path"
      then
        cleanup_failed=1
      fi
    elif [[ -d "$path" ]]
    then
      if ! bounded "$short_timeout" rmdir "$path"
      then
        cleanup_failed=1
      fi
    fi
  done
  if ! bounded "$short_timeout" rmdir "$work"
  then
    cleanup_failed=1
  fi
  if [[ -n "$playwright_link" ]] && ! bounded "$short_timeout" unlink "$playwright_link"
  then
    cleanup_failed=1
  fi
  if ((cleanup_failed != 0))
  then
    result=1
  fi
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

wait_for_exit() {
  local pid=$1 deadline=$((SECONDS + shutdown_timeout))
  while kill -0 "$pid" 2>/dev/null
  do
    if ((SECONDS >= deadline))
    then
      return 124
    fi
    sleep 0.1
  done
  wait "$pid"
}

if [[ ! -e tests/e2e/node_modules ]]
then
  playwright_modules=$(bounded "$short_timeout" realpath "${PLAYWRIGHT_BIN%/*}/..")
  bounded "$short_timeout" ln -s "$playwright_modules" tests/e2e/node_modules
  playwright_link=tests/e2e/node_modules
fi

free_port() {
  bounded "$short_timeout" node -e \
    'const s=require("net").createServer().listen(0,"127.0.0.1",()=>{console.log(s.address().port);s.close()})'
}

wait_for() {
  local name=$1 url=$2 deadline=$((SECONDS + 30))
  while ((SECONDS < deadline))
  do
    check_children
    if bounded 2s curl --connect-timeout 1 --max-time 1 -sf "$url" >/dev/null
    then
      return
    fi
    sleep 0.1
  done
  echo "Failed: $name did not answer $url"
  exit 1
}

start() {
  local name=$1
  shift
  timeout --signal=TERM --kill-after=5s "$service_timeout" \
    "$@" >"$work/$name.log" 2>&1 &
  pids+=("$!")
  names+=("$name")
}

check_children() {
  local index pid status
  for ((index=0; index<${#pids[@]}; index++))
  do
    pid=${pids[$index]}
    if ! kill -0 "$pid" 2>/dev/null
    then
      status=0
      wait "$pid" || status=$?
      echo "Failed: ${names[$index]} exited unexpectedly with status $status"
      return 1
    fi
  done
}

gallery_port=$(free_port)
auth_port=$(free_port)
watch_port=$(free_port)
move_port=$(free_port)
control_port=$(free_port)
inference_port=$(free_port)
prefix_port=$(free_port)
passkey_port=$(free_port)
stories_port=$(free_port)

bounded "$short_timeout" mkdir "$work/source" "$work/storage" "$work/auth"
bounded "$short_timeout" mkdir "$work/watch" "$work/watch/source"
bounded "$short_timeout" mkdir -p "$work/move/auth" "$work/move/source/Camera"
bounded "$short_timeout" mkdir -p "$work/stories/auth" "$work/stories/source"
bounded "$short_timeout" cp "$fixture/reveries.config.yml" "$work/reveries.config.yml"
bounded "$short_timeout" cp "$fixture/reveries.config.yml" "$work/watch/reveries.config.yml"
bounded "$short_timeout" cp "$fixture/reveries.auth.config.yml" "$work/auth/reveries.config.yml"
bounded "$short_timeout" cp "$fixture/reveries.auth.users.yml" "$work/auth/users.yml"
bounded "$short_timeout" cp "$fixture/reveries.auth.config.yml" "$work/move/auth/reveries.config.yml"
bounded "$short_timeout" cp "$fixture/reveries.auth.users.yml" "$work/move/auth/users.yml"
bounded "$short_timeout" cp "$fixture/empty-events.ndjson" "$work/events.db"
bounded "$short_timeout" cp "$fixture/empty-events.ndjson" "$work/watch/events.db"
bounded "$short_timeout" cp "$fixture/empty-events.ndjson" "$work/auth/events.db"
bounded "$short_timeout" cp \
  tests/fixtures/gallery/storage/4f/e2/4e1a255936f2c307194bd57e5f6a38cacda3-image-preview-800.jpg \
  "$work/source/golden-retriever.jpg"
bounded "$short_timeout" cp "$work/source/golden-retriever.jpg" \
  "$work/watch/source/golden-retriever.jpg"
bounded "$short_timeout" cp \
  tests/fixtures/gallery/storage/1e/ff/d5b35d539e47090dfe3a81dd17e70556a00d-image-preview-800.jpg \
  "$work/source/city-night.jpg"
bounded "$short_timeout" cp "$fixture/fixture-video.webm" "$work/source/fixture-video.webm"
bounded "$short_timeout" sed -i \
  -e "s/__REVERIES_PORT__/$gallery_port/" \
  -e "s/__INFERENCE_PORT__/$inference_port/g" "$work/reveries.config.yml"
bounded "$short_timeout" sed -i \
  -e "s/__AUTH_PORT__/$auth_port/" \
  -e "s/__PASSKEY_PORT__/$passkey_port/" \
  -e "s/__INFERENCE_PORT__/$inference_port/g" "$work/auth/reveries.config.yml"
bounded "$short_timeout" sed -i \
  -e "s/__REVERIES_PORT__/$watch_port/" \
  -e "s/__INFERENCE_PORT__/$inference_port/g" \
  -e 's/importSources: false/importSources: true/' \
  -e 's/watchSources: false/watchSources: true/' "$work/watch/reveries.config.yml"

bounded "$short_timeout" sed -i \
  -e "s/__AUTH_PORT__/$move_port/" \
  -e "s/__PASSKEY_PORT__/$passkey_port/" \
  -e "s/__INFERENCE_PORT__/$inference_port/g" \
  -e 's/importSources: false/importSources: true/' \
  -e 's/watchSources: false/watchSources: true/' "$work/move/auth/reveries.config.yml"

bounded "$short_timeout" cp "$fixture/reveries.auth.config.yml" "$work/stories/auth/reveries.config.yml"
bounded "$short_timeout" cp "$fixture/reveries.auth.users.yml" "$work/stories/auth/users.yml"
bounded "$short_timeout" sed -i \
  -e "s/__AUTH_PORT__/$stories_port/" \
  -e "s/__PASSKEY_PORT__/$passkey_port/" \
  -e "s/__INFERENCE_PORT__/$inference_port/g" \
  -e 's/concurrent: 1/&\n    disable: [similarDetection]/' "$work/stories/auth/reveries.config.yml"

start inference node tests/e2e/local-inference.mjs "$inference_port"
wait_for inference "http://127.0.0.1:$inference_port/ready"

if ! bounded 2m "$REVERIES_BIN" run import --config "$work/reveries.config.yml" \
  >"$work/import.log" 2>&1
then
  echo "Failed: fresh import failed"
  if [[ -f "$work/storage/extraction-failures.ndjson" ]]
  then
    bounded "$short_timeout" sed -n '1,120p' "$work/storage/extraction-failures.ndjson"
  fi
  exit 1
fi
if ! bounded "$short_timeout" grep -Fx \
  'imported 3 files, extracted 3, database 3 entries' "$work/import.log" >/dev/null
then
  echo "Failed: fresh import did not report the pinned result"
  exit 1
fi
bounded 30s node tests/e2e/verify-fresh-import.mjs \
  "$work/database.db" "$work/storage" "$fixture/expected.json"

gallery_url="http://127.0.0.1:$gallery_port/"
start control node tests/e2e/local-control.mjs \
  "$control_port" "$gallery_url" "$REVERIES_BIN" "$work/reveries.config.yml" "$work/gallery.log"
wait_for control "http://127.0.0.1:$control_port/health"

start auth "$REVERIES_BIN" serve --config "$work/auth/reveries.config.yml" \
  --no-import-sources --no-watch-sources
wait_for auth "http://127.0.0.1:$auth_port/health"

prefix=reveries
start prefix node tests/e2e/prefix-proxy.mjs \
  "$prefix_port" "$prefix" "http://127.0.0.1:$gallery_port"
wait_for prefix "http://127.0.0.1:$prefix_port/$prefix/health"

start watch "$REVERIES_BIN" serve --config "$work/watch/reveries.config.yml"
wait_for watch "http://127.0.0.1:$watch_port/ready"

export MOVE_REVERIES_URL="http://127.0.0.1:$move_port/"
export LOCAL_WATCH_URL="http://127.0.0.1:$watch_port/"
export LOCAL_WATCH_SOURCE_DIR="$work/watch/source"
export LOCAL_CITY_FIXTURE="$work/source/city-night.jpg"
export AUTH_REVERIES_URL="http://127.0.0.1:$auth_port/"
export AUTH_REVERIES_USER=owner
export AUTH_REVERIES_PASSWORD=owner-e2e
export PASSKEY_URL="https://gallery.localhost:$passkey_port/"
export AUTH_AGENT_USER=agent
export AUTH_AGENT_PASSWORD=agent-e2e
export PREFIX_REVERIES_URL="http://127.0.0.1:$prefix_port/$prefix/"
export LOCAL_CONTROL_URL="http://127.0.0.1:$control_port/"
export LOCAL_SOURCE_DIR="$work/source"
export LOCAL_DATABASE_FILE="$work/database.db"
export LOCAL_EXPECTED_FILE="$PWD/$fixture/expected.json"
export LOCAL_BEACH_FIXTURE="$PWD/tests/fixtures/gallery/storage/67/84/\
274f53a6c8e20461ea2077cddda4dae3e916-image-preview-800.jpg"
export LOCAL_MOUNTAIN_FIXTURE="$PWD/tests/fixtures/gallery/storage/40/3e/\
b372e8727ba9a6b3509f54721a20a900dea6-image-preview-800.jpg"
seed_move_photo() {
  bounded "$short_timeout" cp "$1" "$work/move/source/Camera/$2"
  bounded "$short_timeout" touch -d "$3" "$work/move/source/Camera/$2"
}
seed_move_photo "$work/source/city-night.jpg" city.jpg 2026-05-17T20:00Z
seed_move_photo "$work/source/golden-retriever.jpg" dog.jpg 2026-05-18T09:00Z
seed_move_photo "$LOCAL_BEACH_FIXTURE" beach.jpg 2026-05-18T12:30Z
seed_move_photo "$LOCAL_MOUNTAIN_FIXTURE" mountain.jpg 2026-05-18T16:00Z
start move "$REVERIES_BIN" serve --config "$work/move/auth/reveries.config.yml"
wait_for move "${MOVE_REVERIES_URL}ready"

# Six months of photos for Stories; the secret ones are for stories.spec.js to hide.
seed_story_photo() {
  bounded "$short_timeout" cp "tests/fixtures/gallery/storage/$1"/*-image-preview-800.jpg \
    "$work/stories/source/$2.jpg"
  bounded "$short_timeout" touch -d "$3" "$work/stories/source/$2.jpg"
}
seed_story_photo cc/c9 june-1 2026-06-10T10:00Z
seed_story_photo e2/68 june-2 2026-06-10T10:20Z
seed_story_photo a9/b8 june-3 2026-06-20T10:00Z
seed_story_photo df/73 june-4 2026-06-20T10:20Z
seed_story_photo a1/0c secret-june 2026-06-20T10:40Z
seed_story_photo e0/d3 may-1 2026-05-05T12:00Z
seed_story_photo ed/97 may-2 2026-05-12T12:00Z
seed_story_photo e5/5e may-3 2026-05-19T12:00Z
seed_story_photo 67/84 april-1 2026-04-08T12:00Z
seed_story_photo 1e/ff april-2 2026-04-18T12:00Z
seed_story_photo 4f/e2 secret-march 2026-03-15T12:00Z
seed_story_photo 39/64 february 2026-02-14T12:00Z
seed_story_photo 40/3e january 2026-01-10T12:00Z
seed_story_photo c0/2a december 2025-12-12T12:00Z
if ! bounded 2m "$REVERIES_BIN" run import --config "$work/stories/auth/reveries.config.yml" \
  >"$work/stories-import.log" 2>&1
then
  echo "Failed: stories import failed"
  exit 1
fi
export STORIES_REVERIES_URL="http://127.0.0.1:$stories_port/"
start stories "$REVERIES_BIN" serve --config "$work/stories/auth/reveries.config.yml" \
  --no-import-sources --no-watch-sources
wait_for stories "${STORIES_REVERIES_URL}ready"

export LOCAL_MUTATIONS=1
export FORBID_SKIPS=1

bounded 15m make e2e REVERIES_URL="$gallery_url" PLAYWRIGHT_BIN="$PLAYWRIGHT_BIN" \
  E2E_SPECS="specs/slideshow-effects.spec.js specs/local-flow.spec.js specs/auth.spec.js specs/admin.spec.js specs/phone.spec.js specs/users.spec.js specs/move.spec.js specs/passkey.spec.js specs/stories.spec.js"
check_children
