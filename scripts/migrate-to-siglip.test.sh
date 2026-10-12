#!/bin/bash

set -Eeuo pipefail

fixture="$(mktemp -d)"
relative_fixture="$(mktemp -d ./.migration-relative.XXXXXX)"
home_fixture="$(mktemp -d)"
mkdir -p "$home_fixture/.cache/home-gallery/storage"

cleanup() {
  rmdir "$fixture"
  rmdir "$relative_fixture"
  rmdir "$home_fixture/.cache/home-gallery/storage"
  rmdir "$home_fixture/.cache/home-gallery"
  rmdir "$home_fixture/.cache"
  rmdir "$home_fixture"
}
trap cleanup EXIT

output="$(./scripts/migrate-to-siglip.sh "$fixture")"

grep -F "gallery storage: $fixture" <<<"$output" >/dev/null
grep -F "reveries extract --storage $fixture" <<<"$output" >/dev/null
grep -F "reveries database create --storage $fixture" <<<"$output" >/dev/null

relative_output="$(./scripts/migrate-to-siglip.sh "${relative_fixture#./}")"
grep -F "gallery storage: $PWD/${relative_fixture#./}" <<<"$relative_output" >/dev/null

default_output="$(HOME="$home_fixture" ./scripts/migrate-to-siglip.sh)"
grep -F "gallery storage: $home_fixture/.cache/home-gallery/storage" <<<"$default_output" >/dev/null
