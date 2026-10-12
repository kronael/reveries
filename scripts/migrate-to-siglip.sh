#!/bin/bash

set -Eeuo pipefail

storage="${1:-${GALLERY_STORAGE:-${HOME}/.cache/home-gallery/storage}}"
case "$storage" in
  /*) ;;
  *) storage="${PWD}/${storage#./}" ;;
esac

if [ ! -d "$storage" ]; then
  echo "Error: Gallery storage not found at $storage" >&2
  exit 1
fi

legacy_count="$(find "$storage" -type f \
  -name '*-similarity-embeddings.json' -print | wc -l)"
semantic_count="$(find "$storage" -type f \
  -name '*-semantic-embeddings.json' -print | wc -l)"

echo "gallery storage: $storage"
echo "legacy MobileNet embeddings preserved: $legacy_count"
echo "existing SigLIP embeddings: $semantic_count"
echo
echo "Generate missing SigLIP embeddings without deleting legacy metadata:"
printf '  reveries extract --storage %q\n' "$storage"
echo
echo "After extraction succeeds, rebuild the browser database:"
printf '  reveries database create --storage %q\n' "$storage"
echo
echo "Legacy similarity hashes remain available for visual-similarity search."
