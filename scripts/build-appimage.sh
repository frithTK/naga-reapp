#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
if [[ "${1:-}" != "--skip-build" ]]; then
  bash "$ROOT/scripts/build-release.sh"
fi
VERSION="$(sed -n 's/^version: \([^+]*\).*/\1/p' "$ROOT/app/pubspec.yaml")"
TOOL="${APPIMAGETOOL:-$(command -v appimagetool || true)}"
if [[ -z "$TOOL" ]]; then
  echo 'Нужен appimagetool: https://github.com/AppImage/appimagetool/releases' >&2
  exit 1
fi
BUNDLE="$ROOT/app/build/linux/x64/release/bundle"
for FILE in naga-reapp naga-core tools/bin/ipatool tools/bin/naga-store-auth tools/bin/ios; do
  [[ -x "$BUNDLE/$FILE" ]] || { echo "Нет $FILE в Linux-бандле" >&2; exit 1; }
done
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
APPDIR="$STAGE/NagaReapp.AppDir"
mkdir -p "$APPDIR" "$ROOT/dist"
cp -a "$BUNDLE"/. "$APPDIR/"
cp "$ROOT/packaging/linux/AppRun" "$APPDIR/AppRun"
cp "$ROOT/packaging/linux/install.sh" "$APPDIR/install.sh"
cp "$ROOT/packaging/naga-reapp.desktop" "$APPDIR/naga-reapp.desktop"
cp "$ROOT/packaging/naga-reapp.png" "$APPDIR/naga-reapp.png"
ln -s naga-reapp.png "$APPDIR/.DirIcon"
printf '%s\n' "$VERSION" > "$APPDIR/VERSION"
chmod 755 "$APPDIR/AppRun" "$APPDIR/install.sh"
if command -v desktop-file-validate >/dev/null 2>&1; then
  desktop-file-validate "$APPDIR/naga-reapp.desktop"
fi
OUTPUT="$ROOT/dist/NagaReapp-$VERSION-x86_64.AppImage"
ARCH=x86_64 APPIMAGE_EXTRACT_AND_RUN=1 "$TOOL" --no-appstream "$APPDIR" "$OUTPUT"
chmod 755 "$OUTPUT"
(cd "$ROOT/dist" && sha256sum "$(basename "$OUTPUT")" > "$(basename "$OUTPUT").sha256")
echo "AppImage: $OUTPUT"
