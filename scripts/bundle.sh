#!/usr/bin/env bash
set -euo pipefail

BUILD_COMMIT=${BUILD_COMMIT:-$(git rev-parse HEAD)}
BUILD_CREATED=${BUILD_CREATED:-$(git show -s --format=%cI HEAD)}
ldflags="-s -w -X main.buildCommit=${BUILD_COMMIT}"
ldflags+=" -X main.buildCreated=${BUILD_CREATED}"
ldflags+=" -X main.buildCreatedBy=github-actions"

(
  cd go
  mkdir -p dist
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
    -ldflags="$ldflags" \
    -o dist/reveries ./cmd/reveries
)

bundle_dir=dist/reveries-linux-amd64
mkdir -p \
  "$bundle_dir/public" \
  "$bundle_dir/licenses" \
  "$bundle_dir/go/internal/extractor"
install -m 0755 go/dist/reveries "$bundle_dir/reveries"
cp -R packages/webapp/dist/. "$bundle_dir/public/"
install -m 0644 \
  reveries.config.schema.json \
  reveries.config-example.yml \
  LICENSE \
  NOTICE \
  "$bundle_dir/"
install -m 0644 licenses/homegallery-MIT.txt "$bundle_dir/licenses/"
install -m 0644 \
  go/internal/extractor/vibrant_LICENSE.md \
  "$bundle_dir/go/internal/extractor/"
tar -C dist -czf dist/reveries-linux-amd64.tar.gz reveries-linux-amd64

extract_dir=$(mktemp -d)
runtime_dir=$(mktemp -d)
export REVERIES_CONFIG_DIR="$runtime_dir"
export REVERIES_CACHE_DIR="$runtime_dir/cache"
tar -xzf dist/reveries-linux-amd64.tar.gz -C "$extract_dir"
bundle_dir="$extract_dir/reveries-linux-amd64"
mkdir -p "$runtime_dir/photos"
port=$(python3 -c '
import socket
s = socket.socket()
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
')
cd "$runtime_dir"
"$bundle_dir/reveries" --version
"$bundle_dir/reveries" run init \
  --config "$runtime_dir/reveries.config.yml" \
  --source "$runtime_dir/photos"
"$bundle_dir/reveries" run import --config "$runtime_dir/reveries.config.yml"
"$bundle_dir/reveries" server \
  --config "$runtime_dir/reveries.config.yml" \
  --host 127.0.0.1 \
  --port "$port" \
  --no-open-browser \
  --no-import-sources \
  --no-watch-sources \
  >"$runtime_dir/server.log" 2>&1 &
server_pid=$!
trap 'kill -TERM "$server_pid" 2>/dev/null || true' EXIT
ready=false
for attempt in $(seq 1 100)
do
  if curl --fail --silent "http://127.0.0.1:$port/health" >/dev/null 2>&1
  then
    ready=true
    break
  fi
  if ! kill -0 "$server_pid" 2>/dev/null
  then
    cat "$runtime_dir/server.log"
    exit 1
  fi
  sleep 0.1
done
if [[ "$ready" != true ]]
then
  cat "$runtime_dir/server.log"
  exit 1
fi
curl --fail --silent --show-error "http://127.0.0.1:$port/" >/dev/null
kill -INT "$server_pid"
wait "$server_pid"
trap - EXIT
printf 'standalone /health and / smoke checks passed\n'
