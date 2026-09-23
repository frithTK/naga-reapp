#!/usr/bin/env bash
# Доступность: version list по числовому app_id.
# По умолчанию НЕ скачивает пакеты — полная загрузка 80+ приложений сожгла бы
# аккаунт A. --download включает загрузку после успешного list.
#
# usage:
#   scripts/availability.sh [csv]
#   AVAIL_GROUP=gone_from_store AVAIL_ATTEMPTS=3 scripts/availability.sh
#   AVAIL_DOWNLOAD=1 AVAIL_GROUP=gone_from_store scripts/availability.sh
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export PATH="$ROOT/tools/bin:$PATH"
CSV="${1:-$ROOT/research/test-set.csv}"
OUT="$ROOT/research/availability-results.csv"
RAW="$ROOT/research/raw/avail"
mkdir -p "$RAW"

# shellcheck source=lib-accounts.sh
source "$ROOT/scripts/lib-accounts.sh"
restore_load_accounts
PASSPHRASE="${RESTORE_KEYCHAIN_PASSPHRASE:-restore-local-keychain}"
GROUP_FILTER="${AVAIL_GROUP:-}"
ATTEMPTS="${AVAIL_ATTEMPTS:-1}"
DO_DOWNLOAD="${AVAIL_DOWNLOAD:-0}"
SLEEP_SEC="${AVAIL_SLEEP:-2}"

if [[ ! -f "$CSV" ]]; then
  echo "нет $CSV — заполните research/test-set.csv" >&2
  exit 1
fi

echo "app_id,bundle,group,attempt,stage,result,error_code,elapsed_ms" > "$OUT"

classify() {
  local out="$1" rc="$2"
  local code="" result=FAIL
  if [[ $rc -eq 0 ]]; then
    echo "OK,"
    return
  fi
  if [[ "$out" == *"license not found"* ]]; then code=NO_LICENSE
  elif [[ "$out" == *"empty songList"* ]]; then code=EMPTY_SONGLIST
  elif [[ "$out" == *"license already exists"* ]]; then code=LICENSE_EXISTS
  elif [[ "$out" == *"app not found"* ]]; then code=APP_NOT_FOUND
  elif [[ "$out" =~ failureType[^0-9]*([0-9]+) ]]; then code="${BASH_REMATCH[1]}"
  elif [[ "$out" =~ ([0-9]{3,5}) ]]; then code="${BASH_REMATCH[1]}"
  else code=FAIL
  fi
  echo "FAIL,$code"
}

run() {
  local app_id="$1" bundle="$2" group="$3" attempt="$4" stage="$5"
  shift 5
  local start rc out result code
  start=$(date +%s%3N)
  set +e
  out="$("$@" 2>&1)"
  rc=$?
  set -e
  IFS=',' read -r result code <<<"$(classify "$out" "$rc")"
  echo "$app_id,$bundle,$group,$attempt,$stage,$result,$code,$(( $(date +%s%3N) - start ))" >> "$OUT"
  local key="${app_id:-nobundle}"
  [[ -n "$app_id" ]] || key="b-${bundle}"
  printf '%s\n' "$out" > "$RAW/${stage}-${key}-${attempt}.txt"
  echo "  $stage $result ${code:-} ${out:0:80}"
  return "$rc"
}

python3 - "$CSV" "$GROUP_FILTER" <<'PY' |
import csv, sys
path, group = sys.argv[1], sys.argv[2]
with open(path, encoding="utf-8") as fh:
    for row in csv.DictReader(fh):
        if group and row.get("group") != group:
            continue
        print("|".join([
            row.get("group",""),
            row.get("app_id","") or "-",
            row.get("bundle_id","").replace("|"," "),
            row.get("name","").replace("|"," "),
            row.get("expected",""),
            row.get("license",""),
        ]))
PY
while IFS='|' read -r group app_id bundle name expected license; do
  if [[ -z "$app_id" || "$app_id" == "-" ]]; then
    echo "== SKIP $name ($bundle) no app_id expected=$expected =="
    echo ",$bundle,$group,0,skip,SKIPPED,NO_ID,0" >> "$OUT"
    continue
  fi
  echo "== $name ($app_id) group=$group lic=$license =="
  args_id=(-i "$app_id")
  ok_list=0
  for attempt in $(seq 1 "$ATTEMPTS"); do
    if run "$app_id" "$bundle" "$group" "$attempt" version_list \
      ipatool --format json --keychain-passphrase "$PASSPHRASE" version list "${args_id[@]}"; then
      ok_list=1
    fi
    sleep "$SLEEP_SEC"
  done
  if [[ "$DO_DOWNLOAD" == "1" && "$ok_list" == "1" ]]; then
    run "$app_id" "$bundle" "$group" 1 download \
      ipatool --format json --keychain-passphrase "$PASSPHRASE" download "${args_id[@]}" \
        -o "$RAW/dl-${app_id}.ipa" || true
    rm -f "$RAW/dl-${app_id}.ipa"
  fi
done

echo "результаты: $OUT"
