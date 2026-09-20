#!/usr/bin/env bash
# Полный цикл version list → version meta → download, 3 попытки.
# Список приложений: research/test-set.csv (после заполнения шага 2).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export PATH="$ROOT/tools/bin:$PATH"
CSV="${1:-$ROOT/research/test-set.csv}"
OUT="$ROOT/research/availability-results.csv"
RAW="$ROOT/research/raw"
mkdir -p "$RAW"

# shellcheck source=lib-accounts.sh
source "$ROOT/scripts/lib-accounts.sh"
restore_load_accounts

PASSPHRASE="${RESTORE_KEYCHAIN_PASSPHRASE:-restore-local-keychain}"

if [[ ! -f "$CSV" ]]; then
  echo "нет $CSV — заполните research/test-set.csv" >&2
  exit 1
fi

echo "app_id,bundle,group,attempt,stage,result,error_code,elapsed_ms" > "$OUT"

run() {
  local app_id="$1" bundle="$2" group="$3" attempt="$4" stage="$5"
  shift 5
  local start end rc out code
  start=$(date +%s%3N)
  set +e
  out="$("$@" 2>&1)"
  rc=$?
  set -e
  end=$(date +%s%3N)
  code=""
  if [[ "$out" =~ ([0-9]{3,5}) ]]; then
    code="${BASH_REMATCH[1]}"
  fi
  local result=FAIL
  [[ $rc -eq 0 ]] && result=OK
  echo "$app_id,$bundle,$group,$attempt,$stage,$result,$code,$((end-start))" >> "$OUT"
  printf '%s\n' "$out" > "$RAW/${stage}-${app_id}-${attempt}.txt"
  return "$rc"
}

tail -n +2 "$CSV" | while IFS=',' read -r group app_id bundle name expected rest; do
  [[ -z "$app_id" || "$app_id" == \#* ]] && continue
  for attempt in 1 2 3; do
    echo "== $name ($app_id) attempt $attempt =="
    args_id=()
    if [[ -n "$bundle" ]]; then
      args_id+=(-b "$bundle")
    else
      args_id+=(-i "$app_id")
    fi
    if run "$app_id" "$bundle" "$group" "$attempt" version_list \
      ipatool --format json --keychain-passphrase "$PASSPHRASE" version list "${args_id[@]}"; then
      :
    fi
    # meta требует version-id — берём из предыдущего файла, если получится
    vid=""
    if [[ -f "$RAW/version_list-${app_id}-${attempt}.txt" ]]; then
      vid="$(python3 - "$RAW/version_list-${app_id}-${attempt}.txt" <<'PY'
import json,sys,re
text=open(sys.argv[1]).read()
try:
    data=json.loads(text)
except Exception:
    print(""); raise SystemExit
# ipatool-rs JSON shape is not yet contracted; try common fields
def walk(o):
    if isinstance(o, dict):
        for k,v in o.items():
            if k in ("versionId","version_id","externalVersionId","externalVersionID") and v:
                print(v); raise SystemExit
            walk(v)
    elif isinstance(o, list) and o:
        walk(o[0])
walk(data)
print("")
PY
)"
    fi
    if [[ -n "$vid" ]]; then
      run "$app_id" "$bundle" "$group" "$attempt" version_meta \
        ipatool --format json --keychain-passphrase "$PASSPHRASE" version meta "${args_id[@]}" --version-id "$vid" || true
    fi
    dl=(ipatool --format json --keychain-passphrase "$PASSPHRASE" download "${args_id[@]}" -o "$RAW/dl-${app_id}.ipa")
    run "$app_id" "$bundle" "$group" "$attempt" download "${dl[@]}" || true
    sleep 8  # не выглядеть ботом
  done
done

echo "результаты: $OUT"
