#!/usr/bin/env bash
# Включить canary timer пользователя. Перед этим: успешный вход на выбранном слоте.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
UNIT_DIR="$HOME/.config/systemd/user"
mkdir -p "$UNIT_DIR"
ln -sfn "$ROOT/scripts/systemd/restore-canary.service" "$UNIT_DIR/restore-canary.service"
ln -sfn "$ROOT/scripts/systemd/restore-canary.timer" "$UNIT_DIR/restore-canary.timer"
systemctl --user daemon-reload
systemctl --user enable --now restore-canary.timer
systemctl --user list-timers restore-canary.timer --no-pager
echo "лог: $ROOT/research/canary-log.csv"
echo "слот задаётся RESTORE_CANARY_SLOT в ~/.config/restore/accounts.env (C, иначе B, иначе A раз в 6ч)"
