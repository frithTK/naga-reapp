#!/usr/bin/env bash
# Вход в Apple Account через ipatool-rs.
# Шаг 1: scripts/auth-login.sh A           — отдаёт email+пароль, Apple шлёт код
# Шаг 2: scripts/auth-login.sh A 123456    — тот же вход с кодом 2FA
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export PATH="$ROOT/tools/bin:$PATH"

SLOT="${1:-}"
if [[ -z "$SLOT" || ! "$SLOT" =~ ^(A|B|C)$ ]]; then
  echo "usage: $0 A|B|C [код-2FA]" >&2
  exit 2
fi
AUTH_CODE="${2:-}"

# shellcheck source=lib-accounts.sh
source "$ROOT/scripts/lib-accounts.sh"
restore_load_accounts

email_var="RESTORE_${SLOT}_EMAIL"
pass_var="RESTORE_${SLOT}_PASSWORD"
email="${!email_var:-}"
password="${!pass_var:-}"
if [[ -z "$email" ]]; then
  echo "$email_var пуст" >&2
  exit 1
fi

PASSPHRASE="${RESTORE_KEYCHAIN_PASSPHRASE:-restore-local-keychain}"
COUNTRY="${RESTORE_COUNTRY:-RU}"
STAMP="$(date -Iseconds)"
OUT_DIR="$ROOT/research/raw"
mkdir -p "$OUT_DIR"

echo "== auth login slot=$SLOT email=$email country=$COUNTRY ${AUTH_CODE:+code=да} =="
echo "время старта: $STAMP"
echo "первый вход тянет библиотеки Apple для SAP — это долго, так и надо"

JSON_OUT="$OUT_DIR/auth-login-${SLOT}.json"
LOG_OUT="$OUT_DIR/auth-login-${SLOT}.log"

start=$(date +%s)
set +e
ipatool --format json --verbose \
  --keychain-passphrase "$PASSPHRASE" \
  auth login --email "$email" \
  ${password:+--password "$password"} \
  ${AUTH_CODE:+--auth-code "$AUTH_CODE"} \
  > >(tee "$JSON_OUT") 2> >(tee "$LOG_OUT" >&2)
status=$?
set -e
wait
end=$(date +%s)

echo
echo "exit=$status elapsed=$((end-start))s"
if [[ $status -ne 0 && -z "$AUTH_CODE" ]]; then
  echo "если Apple прислала код — повторите: $0 $SLOT <код>"
fi
echo "после входа:"
echo "  du -sh ~/.ipatool 2>/dev/null || du -sh ~/.local/share/ipatool* 2>/dev/null"
echo "  ipatool --format json --keychain-passphrase '$PASSPHRASE' auth info"
echo "сырой вывод: $JSON_OUT"
echo "журнал verbose: $LOG_OUT"
exit "$status"
