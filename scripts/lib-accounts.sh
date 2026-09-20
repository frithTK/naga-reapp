# Чтение ~/.config/restore/accounts.env без исполнения его содержимого.
#
# `source` для этого файла не годится: пароли Apple Account часто содержат
# ( ) $ ! ` & ; " ' — bash разбирает их как синтаксис и падает ещё до логина.
# Парсим построчно как обычный KEY=VALUE, значение берём буквально.
#
# Подключение: source "$(dirname "$0")/lib-accounts.sh"; restore_load_accounts

restore_load_accounts() {
  local env_file="${RESTORE_ACCOUNTS_ENV:-$HOME/.config/restore/accounts.env}"
  if [[ ! -f "$env_file" ]]; then
    echo "нет $env_file — скопируйте scripts/accounts.env.example" >&2
    return 1
  fi

  local perms
  perms="$(stat -c %a "$env_file" 2>/dev/null || echo '')"
  if [[ -n "$perms" && "$perms" != "600" ]]; then
    echo "внимание: $env_file с правами $perms, ожидались 600" >&2
  fi

  local line key value
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line%$'\r'}"
    line="${line#"${line%%[![:space:]]*}"}"
    [[ -z "$line" || "$line" == '#'* || "$line" != *=* ]] && continue

    key="${line%%=*}"
    key="${key#export }"
    key="${key%"${key##*[![:space:]]}"}"
    [[ "$key" =~ ^RESTORE_[A-Z0-9_]+$ ]] || continue

    value="${line#*=}"
    # Снимаем ровно одну пару обрамляющих кавычек, если пользователь их поставил.
    if (( ${#value} >= 2 )) \
      && [[ ( "${value:0:1}" == '"' && "${value: -1}" == '"' ) \
         || ( "${value:0:1}" == "'" && "${value: -1}" == "'" ) ]]; then
      value="${value:1:${#value}-2}"
    fi

    printf -v "$key" '%s' "$value"
    export "${key?}"
  done < "$env_file"
}
