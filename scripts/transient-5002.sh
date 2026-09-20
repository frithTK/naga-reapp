#!/usr/bin/env bash
# 20 вызовов version list подряд — частота транзиторного 5002.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export PATH="$ROOT/tools/bin:$PATH"
# shellcheck source=lib-accounts.sh
source "$ROOT/scripts/lib-accounts.sh"
restore_load_accounts
PASSPHRASE="${RESTORE_KEYCHAIN_PASSPHRASE:-restore-local-keychain}"
APP_ID="${1:-284882215}"
OUT="$ROOT/research/raw/transient-5002.csv"
echo "n,result,error_code,elapsed_ms" > "$OUT"
ok=0
fail=0
for n in $(seq 1 20); do
  start=$(date +%s%3N)
  set +e
  out="$(ipatool --format json --keychain-passphrase "$PASSPHRASE" version list -i "$APP_ID" 2>&1)"
  rc=$?
  set -e
  elapsed=$(( $(date +%s%3N) - start ))
  code=""
  if [[ "$out" =~ (5002|[0-9]{3,5}) ]]; then
    code="${BASH_REMATCH[1]}"
  fi
  result=FAIL
  if [[ $rc -eq 0 ]]; then result=OK; ok=$((ok+1)); else fail=$((fail+1)); fi
  echo "$n,$result,$code,$elapsed" >> "$OUT"
  printf '%s\n' "$out" > "$ROOT/research/raw/transient-5002-$n.txt"
  echo "$n $result $code ${elapsed}ms"
done
echo "OK=$ok FAIL=$fail / 20  →  $(python3 - <<PY
print(f'{100*$fail/20:.1f}% отказов')
PY
)"
echo "запись: $OUT"
