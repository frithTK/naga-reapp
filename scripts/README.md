# Скрипты Phase 0

| Скрипт | Когда |
| --- | --- |
| `device-check.sh` | шаг 1, iPhone на кабеле |
| `auth-login.sh A\|B\|C` | шаг 3, интерактивный 2FA |
| `canary.sh` / `install-canary-timer.sh` | шаг 4, после первого входа |
| `availability.sh` | шаг 5, `AVAIL_GROUP=gone_from_store AVAIL_ATTEMPTS=3` |
| `store-probe.py` | volumeStore / redownload, сырой plist |
| `seed-test-set.py` | засев test-set.csv с устройства |
| `range-info-plist.py` | шаг 8.3 |
| `purchases-probe.py` | шаги 3.7 и 8.1 |
| `install-ipa.sh` | шаг 6 |
| `dev-run.sh` | GUI: собрать ядро и открыть окно |
| `build-release.sh` | Linux-бандл: Flutter + naga-core + tools/bin |

Учётки: скопировать `accounts.env.example` → `~/.config/restore/accounts.env`.
Файл читает `lib-accounts.sh` построчно, без `source`, поэтому спецсимволы в
пароле экранировать не нужно.
