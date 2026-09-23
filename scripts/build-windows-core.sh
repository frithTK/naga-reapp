#!/usr/bin/env bash
# Кросс-сборка ядра для Windows. Запуск exe — на Windows.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT/core"
mkdir -p "$ROOT/dist"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$ROOT/dist/naga-core.exe" ./cmd/naga-core
file "$ROOT/dist/naga-core.exe"
