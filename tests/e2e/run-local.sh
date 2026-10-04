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
  rm -f "$work"/*.log "$work"/*.yml "$work"/*.db "$work/storage"
  rmdir "$work"
}
trap cleanup EXIT INT TERM

start_gallery() {
  local name=$1 config=$2 port pid
  port=$(node -e 'const s=require("net").createServer().listen(0,"127.0.0.1",()=>{console.log(s.address().port);s.close()})')
  sed -i "s/^  port: .*/  port: $port/" "$config"
  go/dist/gallery serve -c "$config" >"$work/$name.log" 2>&1 &
  pid=$!
  pids+=("$pid")
  local tries=0
  until curl -sf "http://127.0.0.1:$port/health" >/dev/null
  do
    tries=$((tries + 1))
    if ((tries > 50))
    then
      echo "Failed: $name did not answer /health"
      exit 1
    fi
    sleep 0.2
  done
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

make e2e GALLERY_URL="http://127.0.0.1:$gallery_port"
passed=true
