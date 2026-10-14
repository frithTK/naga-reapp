#!/usr/bin/env bash
# Account-bound download authorization helper; no Python runtime dependency.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PIN=b0fe32d8a1499c91969a490288cb32b30abd6072
SHA=e100f3d5bb6324999b007a743e8bcefe165f9ba1cb479c175d3fd0d3e7ce4e6b
SOURCE="$ROOT/tools/src/ipatool-go"
TARGET="${1:-linux}"
case "$TARGET" in
  linux) OUT="$ROOT/tools/bin/naga-store-auth" ;;
  windows) OUT="$ROOT/tools/windows/bin/naga-store-auth.exe" ;;
  *) echo 'usage: build-store-auth.sh [linux|windows]' >&2; exit 2 ;;
esac
if [[ ! -f "$SOURCE/.naga-source-pin" ]] || [[ "$(cat "$SOURCE/.naga-source-pin")" != "$PIN" ]]; then
  ARCHIVE="$(mktemp)"
  trap 'rm -f "$ARCHIVE"' EXIT
  curl -fL "https://codeload.github.com/majd/ipatool/tar.gz/$PIN" -o "$ARCHIVE"
  printf '%s  %s\n' "$SHA" "$ARCHIVE" | sha256sum -c -
  mkdir -p "$SOURCE"
  tar -xzf "$ARCHIVE" -C "$SOURCE" --strip-components=1
  printf '%s\n' "$PIN" > "$SOURCE/.naga-source-pin"
fi
mkdir -p "$SOURCE/cmd/naga-store-auth" "$(dirname "$OUT")"
cp "$ROOT/tools/store-auth/main.go" "$SOURCE/cmd/naga-store-auth/main.go"
cp "$ROOT/tools/store-auth/main_test.go" "$SOURCE/cmd/naga-store-auth/main_test.go"
cd "$SOURCE"
STAGED="$OUT.build-$$"
CGO_ENABLED=0 GOOS="$TARGET" GOARCH=amd64 go build -buildvcs=false -trimpath -o "$STAGED" ./cmd/naga-store-auth
mv -f "$STAGED" "$OUT"
echo "собран helper: $OUT"
