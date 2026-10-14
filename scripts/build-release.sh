#!/usr/bin/env bash
# Сборка Linux-релиза: Flutter + ядро + tools/bin, затем zip.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
bash "$ROOT/scripts/build-store-tools.sh"
cd "$ROOT/core"
mkdir -p bin
go build -o bin/naga-core ./cmd/naga-core
cd "$ROOT/app"
flutter build linux --release
OUT="$ROOT/app/build/linux/x64/release/bundle"
cp -f "$ROOT/core/bin/naga-core" "$OUT/naga-core"
mkdir -p "$OUT/tools/bin"
if [[ -x "$ROOT/tools/bin/ipatool" ]]; then
  cp -f "$ROOT/tools/bin/ipatool" "$OUT/tools/bin/"
  cp -f "$ROOT/tools/bin/naga-store-auth" "$OUT/tools/bin/"
  cp -f "$ROOT/tools/bin/ios" "$OUT/tools/bin/" 2>/dev/null || true
fi
cp -f "$ROOT/packaging/BETA.txt" "$OUT/BETA.txt"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$STAGE/naga-reapp"
cp -a "$OUT"/. "$STAGE/naga-reapp/"
mkdir -p "$ROOT/dist"
ZIP="$ROOT/dist/naga-reapp-linux-x64.zip"
rm -f "$ZIP"
(
  cd "$STAGE"
  zip -r "$ZIP" naga-reapp
)
echo "сборка: $OUT"
echo "архив: $ZIP"
