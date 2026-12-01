#!/usr/bin/env bash
# Developer build only. Runtime bundling and Windows builds have separate gates.
set -euo pipefail
task_root="$(cd "$(dirname "$0")/.." && pwd)"
task_mode="${1:-debug}"
if [[ "$task_mode" != debug && "$task_mode" != release ]]; then
  echo 'usage: scripts/build-apple-bridge.sh [debug|release]' >&2
  exit 2
fi
if [[ "$(uname -s)" != Linux ]]; then
  echo 'This build script is for the Linux bridge.' >&2
  exit 2
fi
task_swift="${NAGA_SWIFT_BIN:-swift}"
task_version="$("$task_swift" --version)"
if [[ "$task_version" != *'Swift version 6.4'* ]]; then
  echo 'The pinned bridge requires Swift 6.4.x.' >&2
  exit 2
fi
pkg-config --exists libimobiledevice-1.0 libusbmuxd-2.0 libplist-2.0 openssl
task_cache="${NAGA_SWIFT_WORK_DIR:-${TMPDIR:-/tmp}/naga-swift-${UID}}"
mkdir -p "$task_cache/cache" "$task_cache/config" "$task_cache/security"
cd "$task_root/bridge"
"$task_swift" package \
  --cache-path "$task_cache/cache" --config-path "$task_cache/config" \
  --security-path "$task_cache/security" --only-use-versions-from-resolved-file resolve
python3 "$task_root/scripts/apply-bridge-patches.py"
"$task_swift" build --configuration "$task_mode" \
  --cache-path "$task_cache/cache" --config-path "$task_cache/config" \
  --security-path "$task_cache/security" --only-use-versions-from-resolved-file \
  -j "${NAGA_SWIFT_JOBS:-4}"
python3 "$task_root/scripts/apply-bridge-patches.py" --check
echo "bridge/.build/$task_mode/naga-apple-bridge"
