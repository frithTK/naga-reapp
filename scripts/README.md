# Скрипты Phase 0

| Скрипт | Когда |
| --- | --- |
| `device-check.sh` | шаг 1, iPhone на кабеле |
| `auth-login.sh A\|B\|C` | шаг 3, интерактивный 2FA |
| `canary.sh` / `install-canary-timer.sh` | шаг 4, после первого входа |
| `availability.sh` | шаг 5, `AVAIL_GROUP=gone_from_store AVAIL_ATTEMPTS=3` |
| `store-probe.py` | volumeStore / redownload, сырой plist |
| `probe-owned-download.py` | безопасный owned-ID probe через Reapp: session/versions/download без покупки и установки |
| `test-owned-probe.py` | offline проверка порядка owned-ID probe и отсутствия секретов в выводе |
| `probe-saved-store-session.py` | исследовательская проверка volumeStore с явно указанной сохранённой сессией своего аккаунта |
| `test-saved-store-probe.py` | offline проверка скрытия секретов, аккаунта, витрины и заголовков сохранённой сессии |
| `probe-redownload.py` | исследовательская проверка redownload/updateProduct/ent/download с контролем и оригинальным IPA |
| `test-redownload-probe.py` | offline проверка протокола, скрытия секретов, ограниченного fallback и платформы IPA |
| `build-store-tools.sh` / `build-store-tools.ps1` | сборка магазинной утилиты с повторной загрузкой и helper |
| `build-store-auth.sh [linux\|windows]` | сборка pinned Go helper для авторизации загрузки |
| `test-store-recovery.py --core-binary ...` | RPC smoke: ID → версии → metadata → download, fake store без покупок/USB |
| `seed-test-set.py` | засев test-set.csv с устройства |
| `range-info-plist.py` | шаг 8.3 |
| `purchases-probe.py` | шаги 3.7 и 8.1 |
| `install-ipa.sh` | шаг 6 |
| `dev-run.sh` | GUI: собрать ядро и открыть окно |
| `build-release.sh` | Linux-бандл: Flutter + naga-core + tools/bin |
| `build-appimage.sh [--skip-build]` | Linux AppImage со всем бандлом и установкой в профиль пользователя |
| `build-apple-bridge.sh [debug\|release]` | диагностический Linux bridge; pinned resolve, проверка и применение dependency patches |
| `apply-bridge-patches.py [--check]` | проверка SHA upstream и точных bytes патча/исходников; повторное применение безопасно |
| `test-bridge-patches.py` | offline проверки отказа при изменении upstream/исходников/патча |

Linux-образ: `dist/NagaReapp-0.3.1-x86_64.AppImage`. Установка:

```sh
chmod +x NagaReapp-0.3.1-x86_64.AppImage
./NagaReapp-0.3.1-x86_64.AppImage --appimage-extract-and-run --install
```

Установщик копирует образ в `$XDG_DATA_HOME/naga-reapp` (по умолчанию
`~/.local/share/naga-reapp`), добавляет ярлык в меню и команду
`~/.local/bin/naga-reapp`. Состояние аккаунта и библиотека IPA сохраняются.
Запуск ярлыка использует extract-and-run, поэтому FUSE не требуется.
Нужны системные GTK 3 и usbmuxd; они не переустанавливаются. Для сборки нужен
`appimagetool`, остальные требования совпадают с `build-release.sh`.

Учётки: скопировать `accounts.env.example` → `~/.config/restore/accounts.env`.
Файл читает `lib-accounts.sh` построчно, без `source`, поэтому спецсимволы в
пароле экранировать не нужно.

Проверка уже приобретённого приложения, например Discord после смены региона:

```sh
python3 scripts/probe-owned-download.py --app-id 985746746 --expected-country TR --download
```

При отсутствии сессии можно явно добавить `--login-slot A`: один вход через
настроенный слот, без пароля/кода в командной строке скрипта. Для различения
сбоя ядра и ошибки инструмента есть `--diagnose-tool-login` вместе с login slot.
Скрипт выводит только summary, при несовпадении витрины не проверяет приложение,
не вызывает purchase/install и не меняет регион. IPA, метаданные, summary и логи
ядра остаются в отдельном private `/tmp/naga-owned-probe-*`; raw auth stdout
обрабатывается только в памяти. Если нужны 2FA или восстановление входа, сначала
войти в окне Reapp; код/пароль не отправлять в чат. GUI и терминал могут иметь
разные Linux session keyrings — успешный вход в одном контексте не доказывает
наличие сессии в другом.

Если новый вход недоступен, исследовательский скрипт может использовать ранее
сохранённый ответ входа и cookies из `~/.ipatool/cookies.json`:

```sh
python3 scripts/probe-saved-store-session.py \
  --session-file research/raw/auth-login-A.json --slot A \
  --app-id 985746746 --expected-country TR --control-app-id 564177498
```

Он проверяет соответствие аккаунта настроенному слоту и витрине, запрашивает
только `volumeStoreDownloadProduct` и выводит безопасные счётчики. Не переносит
сессию в Reapp, не скачивает IPA, не меняет keyring или регион аккаунта. Опция
`--compare-storefront RU` меняет заголовок одного запроса для целевого приложения;
контрольное приложение проверяется с исходной сессией. Это исследовательский
эксперимент, не автоматический обход регионов. Код выхода `0` означает завершение
проверки: результат загрузки определяется полем `outcome`, а не кодом выхода.
Не создавать новые raw auth файлы ради запуска: скрипт предназначен для уже
существующего локального материала. Результаты проверки Discord записаны в
[`research/discord-region-probe.md`](../research/discord-region-probe.md).

Проверка резервного маршрута повторного получения пакета:

```sh
python3 scripts/probe-redownload.py \
  --session-file research/raw/auth-login-A.json --expected-country TR \
  --target-catalog-country US --route ent \
  --native-helper /tmp/naga-redownload-kbsync-helper --download
```

US используется только для публичного определения версии Discord; запросы
загрузки выполняются исходной турецкой сессией. Сначала проверяется CamHi.
`--download` скачивает целевой пакет, `--download-control` — также контрольный.
Исходный IPA и оригинальные данные лицензии сохраняются в приватном `/tmp`;
это ещё не автоматическая установка или перенос сессии в окно.

`--route ent --native-helper /tmp/naga-redownload-kbsync-helper` проверяет
дополнительный маршрут с локальным helper. Его нужно собрать внутри снимка
`majd/ipatool`, указанного в исследовательском отчёте: скопировать
`research/redownload-kbsync-helper.go` в `cmd/naga-kbsync-helper/main.go`, затем
`go build -buildvcs=false -o /tmp/naga-redownload-kbsync-helper ./cmd/naga-kbsync-helper`.
Helper предназначен только для вызова скриптом: его stdout содержит приватные
данные авторизации, которые скрипт обрабатывает в памяти. Компоненты Apple
кешируются отдельно в каталоге исследования, максимум подготовки 4 минуты,
генерации — 2 минуты. Progress JSON содержит только количества и статусы HTTP.

На проверке 2026-10-14 именно `--route ent` выдал Discord 349.0 на исходном
аккаунте TR. Полученный IPA собран с оригинальным SINF, установлен через ядро
Reapp по USB; пользователь подтвердил открытие Discord. Автоматический маршрут
затем подключён к штатной загрузке и проверен реальным download RPC.
Описание: [11-Повторная загрузка Apple.md](../docs/11-Повторная%20загрузка%20Apple.md).

Полные результаты, сборка IPA и ограничения:
[`research/consumer-redownload-probe.md`](../research/consumer-redownload-probe.md).
