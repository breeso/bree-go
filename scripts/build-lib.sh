#!/usr/bin/env bash
# For working on bree-go itself: build libbree from a checkout of
# github.com/breeso/bree and put it where cgo looks by default,
# lib/<goos>_<goarch>/libbree.a.
#
#   scripts/build-lib.sh [path to the bree checkout]   (default: ../bree)
set -euo pipefail

here="$(cd "$(dirname "$0")/.." && pwd)"
src="$(cd "${1:-$here/../bree}" && pwd)"
platform="$(go env GOOS)_$(go env GOARCH)"

built="$(bash "$src/scripts/libbree.sh")"
mkdir -p "$here/lib/$platform"
cp "$built/libbree.a" "$here/lib/$platform/libbree.a"

if ! cmp -s "$built/bree.h" "$here/include/bree.h"; then
  echo "include/bree.h differs from the engine's; copy $built/bree.h over it" >&2
  exit 1
fi
echo "lib/$platform/libbree.a"
