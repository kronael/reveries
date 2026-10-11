#!/usr/bin/env bash
set -Eeuo pipefail

GALLERY_WEBAPP_DIR="${GALLERY_WEBAPP_DIR:-packages/webapp/dist}"
fixture=tests/fixtures/gallery

if [[ ! -f "$GALLERY_WEBAPP_DIR/index.html" ]]
then
  echo "Failed: no webapp build in $GALLERY_WEBAPP_DIR; build it or set GALLERY_WEBAPP_DIR"
  exit 1
fi
GALLERY_WEBAPP_DIR=$(cd "$GALLERY_WEBAPP_DIR" && pwd)
export GALLERY_WEBAPP_DIR

(cd go && go build -o dist/gallery ./cmd/gallery)

work=$(mktemp -d "${TMPDIR:-/tmp}/reveries-e2e.XXXXXX")
pids=()
passed=false

cleanup() {
  local pid
  for pid in "${pids[@]}"
  do
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
  if ! $passed
  then
    cat "$work"/*.log 2>/dev/null || true
  fi
  rm -f "$work"/*.log "$work"/*.yml "$work"/*.db "$work/events.db.lock" "$work/storage"
  rm -f "$work"/auth/*.yml "$work"/auth/*.db "$work/auth/events.db.lock" "$work/auth/storage"
  rmdir "$work/auth" 2>/dev/null || true
  rmdir "$work"
}
trap cleanup EXIT INT TERM

free_port() {
  node -e 'const s=require("net").createServer().listen(0,"127.0.0.1",()=>{console.log(s.address().port);s.close()})'
}

wait_for() {
  local name=$1 url=$2 tries=0
  until curl -sf "$url" >/dev/null
  do
    tries=$((tries + 1))
    if ((tries > 50))
    then
      echo "Failed: $name did not answer $url"
      exit 1
    fi
    sleep 0.2
  done
}

start_gallery() {
  local name=$1 config=$2 port pid
  port=$(free_port)
  sed -i -e "s/^  port: .*/  port: $port/" \
    -e 's/^  dir: storage$/  dir: .\/storage/' \
    -e 's/^  file: database.db$/  file: .\/database.db/' \
    -e 's/^  file: events.db$/  file: .\/events.db/' "$config"
  go/dist/gallery serve -c "$config" >"$work/$name.log" 2>&1 &
  pid=$!
  pids+=("$pid")
  wait_for "$name" "http://127.0.0.1:$port/health"
  printf -v "${name}_port" %s "$port"
  printf -v "${name}_pid" %s "$pid"
}

cp "$fixture/gallery.config.yml" "$work/gallery.config.yml"
cp "$fixture/database.db" "$work/database.db"
ln -s "$PWD/$fixture/storage" "$work/storage"
cat >>"$work/gallery.config.yml" <<EOF
extractor:
  apiServer:
    url: ${ML_API_URL:-http://127.0.0.1:1}
EOF

start_gallery gallery "$work/gallery.config.yml"

mkdir "$work/auth"
cp "$fixture/gallery.auth.config.yml" "$work/auth/gallery.config.yml"
cp "$fixture/database.db" "$work/auth/database.db"
ln -s "$PWD/$fixture/storage" "$work/auth/storage"
start_gallery auth "$work/auth/gallery.config.yml"

prefix=reveries
prefix_port=$(free_port)
node tests/e2e/prefix-proxy.mjs "$prefix_port" "$prefix" "http://127.0.0.1:$gallery_port" \
  >"$work/prefix.log" 2>&1 &
pids+=("$!")
wait_for prefix "http://127.0.0.1:$prefix_port/$prefix/health"

export AUTH_GALLERY_URL="http://127.0.0.1:$auth_port"
export AUTH_GALLERY_USER=owner
export AUTH_GALLERY_PASSWORD=owner-e2e
export AUTH_AGENT_USER=agent
export AUTH_AGENT_PASSWORD=agent-e2e
export PREFIX_GALLERY_URL="http://127.0.0.1:$prefix_port/$prefix/"
export LOCAL_MUTATIONS=1

make e2e GALLERY_URL="http://127.0.0.1:$gallery_port"
passed=true
