#!/usr/bin/env bash
# Собрать ядро и открыть GUI.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT/core"
mkdir -p bin
go build -o bin/naga-core ./cmd/naga-core
export NAGA_CORE="$ROOT/core/bin/naga-core"
export NAGA_ROOT="$ROOT"
cd "$ROOT/app"
exec flutter run -d linux "$@"
