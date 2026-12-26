#!/usr/bin/env bash
set -euo pipefail
line_limit=4413
byte_limit=463000
mapfile -d '' sources < <(find packages/webapp/src -type f \( -name '*.ts' -o -name '*.tsx' \) \
  ! -name '*.test.*' ! -path '*/src/test/*' -print0 | sort -z)
wait "$!"
handwritten=("${sources[@]}")
lines=$(cat "${handwritten[@]}" | wc -l)
bytes=$(find packages/webapp/dist -type f -name '*.js' -printf '%s\n' | awk '{sum += $1} END {print sum+0}')
printf 'handwritten TS/TSX: %s / %s lines\nshipped JavaScript: %s / %s bytes\n' \
  "$lines" "$line_limit" "$bytes" "$byte_limit"
(( lines <= line_limit && bytes > 0 && bytes <= byte_limit )) || exit 1
mapfile -d '' scan < <(find packages/webapp/src packages/webapp/public -type f \
  \( -name '*.ts' -o -name '*.tsx' -o -name '*.js' -o -name '*.jsx' \) \
  ! -name '*.test.*' ! -path '*/src/test/*' ! -path '*/store/single-view-store.ts' -print0)
wait "$!"
if grep -nE 'Worker|indexedDB|serviceWorker|localStorage' "${scan[@]}" packages/webapp/index.html; then
  echo 'Banned browser API found' >&2
  exit 1
elif (( $? != 1 )); then
  echo 'Browser API scan failed' >&2
  exit 1
fi
