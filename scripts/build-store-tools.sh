#!/usr/bin/env bash
# Rebuild the shipped store CLI from a verified source archive plus our patch.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PIN=06a0ae46e0b7600fcbd8a904a87b38eb9c74562f
SHA=e52bd3a2ed1a930659fe752e82dcfaf433e4fb5d3d3a849c5a90376e0edc0a24
PATCH="$ROOT/tools/patches/03-store-recovery.patch"
AUTH_PATCH="$ROOT/tools/patches/04-auth-transport.patch"
MODULE="$ROOT/tools/store-recovery/recovery.rs"
KEY="$( { printf '%s\n' 'isolated-apply-v2'; cat "$PATCH" "$AUTH_PATCH" "$MODULE"; } | sha256sum | cut -c1-16)"
SOURCE="$ROOT/tools/src/ipatool-reapp-$PIN-$KEY"
ARCHIVE="$ROOT/tools/src/archives/ipatool-rs-$PIN.tar.gz"
mkdir -p "$ROOT/tools/src/archives" "$ROOT/tools/bin"
if [[ ! -f "$SOURCE/.naga-ready" ]]; then
  if [[ ! -f "$ARCHIVE" ]]; then
    curl -fL "https://codeload.github.com/Kosthi/ipatool-rs/tar.gz/$PIN" -o "$ARCHIVE"
  fi
  printf '%s  %s\n' "$SHA" "$ARCHIVE" | sha256sum -c -
  WORK="$(mktemp -d "$ROOT/tools/src/store-build-XXXXXX")"
  trap 'rm -rf "$WORK"' EXIT
  tar -xzf "$ARCHIVE" -C "$WORK" --strip-components=1
  git -C "$WORK" init -q
  git -C "$WORK" apply --check "$PATCH"
  git -C "$WORK" apply "$PATCH"
  git -C "$WORK" apply --check "$AUTH_PATCH"
  git -C "$WORK" apply "$AUTH_PATCH"
  cp "$MODULE" "$WORK/crates/ipatool-core/src/api/recovery.rs"
  rg -q '^pub mod recovery;' "$WORK/crates/ipatool-core/src/api/mod.rs"
  printf '%s\n' "$PIN $KEY" > "$WORK/.naga-ready"
  mv "$WORK" "$SOURCE"
fi
export CARGO_TARGET_DIR="$SOURCE/target"
(cd "$SOURCE" && cargo build --locked --release)
rg -a -q 'Requesting recovery info' "$CARGO_TARGET_DIR/release/ipatool"
STAGED="$ROOT/tools/bin/.ipatool-build-$$"
cp "$CARGO_TARGET_DIR/release/ipatool" "$STAGED"
mv -f "$STAGED" "$ROOT/tools/bin/ipatool"
bash "$ROOT/scripts/build-store-auth.sh"
echo 'собраны магазинная утилита и компонент повторной загрузки'
