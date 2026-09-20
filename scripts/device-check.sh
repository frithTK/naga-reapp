#!/usr/bin/env bash
# Проверка, что iPhone виден тремя инструментами. Ничего не ставит.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export PATH="$ROOT/tools/bin:$PATH"

echo "== usbmuxd =="
systemctl is-enabled usbmuxd 2>/dev/null || echo "usbmuxd: unit not found"
systemctl is-active usbmuxd 2>/dev/null || echo "usbmuxd: inactive"
ls -l /var/run/usbmuxd 2>/dev/null || echo "no /var/run/usbmuxd"

echo
echo "== idevice_id -l =="
idevice_id -l || true

echo
echo "== ideviceinfo (ProductType, ProductVersion, UniqueDeviceID, SerialNumber) =="
ideviceinfo -k ProductType 2>/dev/null || true
ideviceinfo -k ProductVersion 2>/dev/null || true
ideviceinfo -k UniqueDeviceID 2>/dev/null || true
ideviceinfo -k SerialNumber 2>/dev/null || true

echo
echo "== ios list =="
ios list || true

echo
echo "== ios info (truncated) =="
ios info 2>/dev/null | head -40 || true

echo
echo "Дальше вручную:"
echo "  idevicepair pair"
echo "  ios pair"
echo "Записать: требовался ли тап по «Доверять», был ли экран разблокирован."
