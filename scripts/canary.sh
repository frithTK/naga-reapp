#!/usr/bin/env bash
# Canary: полный цикл раз в N часов.
# Этапы пишутся отдельным полем, чтобы не смешать AUTH_FAIL с отказом загрузки.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export PATH="$ROOT/tools/bin:$PATH"

ENV_FILE="${RESTORE_ACCOUNTS_ENV:-$HOME/.config/restore/accounts.env}"
LOG="${RESTORE_CANARY_LOG:-$ROOT/research/canary-log.csv}"
WORKDIR="$ROOT/research/canary-work"
mkdir -p "$WORKDIR" "$(dirname "$LOG")"

if [[ ! -f "$LOG" ]]; then
  echo "time,account,stage,result,error_code,elapsed_ms,detail" > "$LOG"
fi

# shellcheck source=lib-accounts.sh
source "$ROOT/scripts/lib-accounts.sh"
if ! restore_load_accounts; then
  echo "$(date -Iseconds),NONE,setup,FAIL,NO_ENV,0,missing $ENV_FILE" >> "$LOG"
  exit 1
fi

SLOT="${RESTORE_CANARY_SLOT:-A}"
email_var="RESTORE_${SLOT}_EMAIL"
email="${!email_var:-}"
PASSPHRASE="${RESTORE_KEYCHAIN_PASSPHRASE:-restore-local-keychain}"
# Facebook 284882215 на аккаунте A без лицензии — canary врал бы 100% FAIL.
# CamHi: лицензия A, 67 МБ, 116 версий, version list стабильно OK.
APP_ID="${RESTORE_CANARY_APP_ID:-979100289}"
BUNDLE="${RESTORE_CANARY_BUNDLE:-}"
PURCHASE_FLAG="${RESTORE_CANARY_PURCHASE:-}"    # пусто на аккаунте A

log_row() {
  local stage="$1" result="$2" code="$3" elapsed="$4" detail="$5"
  # CSV: detail без запятых и переносов
  detail="${detail//,/;}"
  detail="${detail//$'\n'/ }"
  echo "$(date -Iseconds),${SLOT},${stage},${result},${code},${elapsed},${detail}" >> "$LOG"
}

if [[ -z "$email" ]]; then
  log_row setup FAIL NO_ACCOUNT 0 "slot $SLOT empty"
  exit 1
fi

run_stage() {
  local stage="$1"; shift
  local start end elapsed
  start=$(date +%s%3N)
  local out
  set +e
  out="$("$@" 2>&1)"
  local rc=$?
  set -e
  end=$(date +%s%3N)
  elapsed=$((end-start))
  local code=""
  if [[ "$out" =~ failureType[^0-9]*([0-9]+) ]]; then
    code="${BASH_REMATCH[1]}"
  elif [[ "$out" =~ \"code\":\ *\"?([0-9A-Za-z_-]+) ]]; then
    code="${BASH_REMATCH[1]}"
  fi
  if [[ $rc -eq 0 ]]; then
    log_row "$stage" OK "${code:-}" "$elapsed" "ok"
    echo "$out"
    return 0
  fi
  log_row "$stage" FAIL "${code:-EXIT$rc}" "$elapsed" "$out"
  echo "$out" >&2
  return "$rc"
}

# 1) убедиться, что сессия жива; если нет — canary НЕ логинится сам на A
info_out=""
if info_out="$(ipatool --format json --keychain-passphrase "$PASSPHRASE" auth info 2>&1)"; then
  log_row auth OK "" 0 "auth info ok"
else
  if [[ "$SLOT" == "A" ]]; then
    log_row auth FAIL SESSION_DEAD 0 "will not auto-login on account A"
    exit 1
  fi
  echo "session dead, login required for slot $SLOT — canary не вводит 2FA сам" >&2
  log_row auth FAIL NEED_LOGIN 0 "run scripts/auth-login.sh $SLOT"
  exit 1
fi

# 2) search
run_stage search ipatool --format json --keychain-passphrase "$PASSPHRASE" \
  search --country "${RESTORE_COUNTRY:-TR}" --limit 1 --platform iphone "calculator" \
  >/dev/null

# 3) download маленького уже лицензированного приложения
dl_args=(ipatool --format json --keychain-passphrase "$PASSPHRASE" download -o "$WORKDIR/canary.ipa")
if [[ -n "$BUNDLE" ]]; then
  dl_args+=(-b "$BUNDLE")
else
  dl_args+=(-i "$APP_ID")
fi
if [[ -n "$PURCHASE_FLAG" ]]; then
  dl_args+=(--purchase)
fi
run_stage download "${dl_args[@]}" >/dev/null

rm -f "$WORKDIR/canary.ipa"
log_row cycle OK "" 0 "complete"
