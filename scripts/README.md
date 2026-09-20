# Скрипты Phase 0

| Скрипт | Когда |
| --- | --- |
| `device-check.sh` | шаг 1, iPhone на кабеле |
| `auth-login.sh A\|B\|C` | шаг 3, интерактивный 2FA |
| `canary.sh` / `install-canary-timer.sh` | шаг 4, после первого входа |
| `availability.sh` | шаг 5 |
| `transient-5002.sh` | шаг 5.3 |
| `purchases-probe.py` | шаги 3.7 и 8.1 |
| `range-info-plist.py` | шаг 8.3 |
| `install-ipa.sh` | шаг 6 |
| `windows/Detect-AppleEnvironment.ps1` | шаг 7.3 на dual-boot |

Учётки: скопировать `accounts.env.example` → `~/.config/restore/accounts.env`.
Файл читает `lib-accounts.sh` построчно, без `source`, поэтому спецсимволы в
пароле экранировать не нужно.
