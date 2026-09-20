#!/usr/bin/env bash
# Установка IPA двумя путями без sudo и без tunnel start.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export PATH="$ROOT/tools/bin:$PATH"
IPA="${1:-}"
if [[ -z "$IPA" || ! -f "$IPA" ]]; then
  echo "usage: $0 /path/to/app.ipa" >&2
  exit 2
fi
# путь обязан быть ASCII — это и есть причина латинского корня проекта
case "$IPA" in
  *[А-Яа-яЁё]*) echo "WARN: путь содержит кириллицу, ideviceinstaller может отказать" >&2 ;;
esac

echo "== whoami / euid =="
id
echo "== без sudo, без tunnel =="

echo
echo "== ios list =="
ios list || true
echo "== ios info (ProductVersion) =="
ios info 2>/dev/null | rg -i 'ProductVersion|ProductType|UniqueDeviceID' || true
echo "== ios apps (user) =="
ios apps --output=list 2>/dev/null | head || ios apps 2>/dev/null | head || true

echo
echo "== ideviceinstaller -i =="
if command -v ideviceinstaller >/dev/null; then
  ideviceinstaller -i "$IPA" || true
else
  echo "ideviceinstaller не установлен"
fi

echo
echo "== ios install --path =="
ios install --path="$IPA" || true

echo
echo "Записать в research/install-matrix.md: ставится ли, запускается ли, текст ошибки."
