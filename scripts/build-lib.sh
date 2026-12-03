#!/usr/bin/env bash
# Build libbree from a checkout of github.com/breeso/bree and put it where
# cgo looks for it: lib/<goos>_<goarch>/libbree.a.
#
#   scripts/build-lib.sh [path to the bree checkout]   (default: ../bree)
set -euo pipefail

here="$(cd "$(dirname "$0")/.." && pwd)"
src="$(cd "${1:-$here/../bree}" && pwd)"
platform="$(go env GOOS)_$(go env GOARCH)"
target="${CARGO_TARGET_DIR:-$src/target}"

cargo build --profile ffi --locked --manifest-path "$src/Cargo.toml" -p bree-ffi
mkdir -p "$here/lib/$platform"
# Go refuses to link archives that carry LLVM bitcode, which Rust's standard
# library ships with; the machine code is all cgo needs.
objcopy --remove-section=.llvmbc --remove-section=.llvmcmd   "$target/ffi/libbree.a" "$here/lib/$platform/libbree.a"

if ! cmp -s "$src/crates/bree-ffi/include/bree.h" "$here/include/bree.h"; then
  echo "include/bree.h differs from $src/crates/bree-ffi/include/bree.h; copy it over" >&2
  exit 1
fi
echo "lib/$platform/libbree.a"
