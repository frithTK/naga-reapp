# Naga Reapp — для агентов

Клиент ставит приложения из истории Apple Account на iPhone по USB.
Окно — Flutter, ядро — Go, между ними NDJSON RPC. Магазин — `ipatool-rs`, телефон — `go-ios`.

Рабочая копия только `/home/frith/projects/restore`. Путь без кириллицы.

## Куда смотреть

| Путь | Что это |
| --- | --- |
| `app/` | Окно. Запуск: `scripts/dev-run.sh` |
| `core/` | Ядро `naga-core`. Тесты: `cd core && go test ./...` |
| `tools/bin/` | Linux `ipatool` и `ios`. В git не входят |
| `tools/windows/bin/` | Те же exe для Windows. В git не входят |
| `packaging/` | `BETA.txt` и установщик Inno Setup |
| `docs/` | Решения. Навигация: `docs/00-Начните отсюда.md` |
| `research/` | Журналы проверок. Свод: `research/decision.md` |

Состояние: `~/.local/state/naga-restore`. Настройки окна: `~/.config/naga-restore/ui.json`. Учётки: `~/.config/restore/accounts.env`.

## Границы продукта

Умеет: каталог удалённых, поиск по id, загрузку, установку по USB, удаление с телефона, свою библиотеку IPA.

Не делать без отдельной просьбы: список покупок, `redownloadProduct`, второй CDN, ключи, подписки, автообновление. Apple Devices из Microsoft Store рядом с iTunes не ставить.

`empty songList` — это не «приложения нет». Ошибку `5002` не показывать как «лицензия уже есть».

## Секреты

Пароль Apple, токены, UDID, DSID и сырой вывод входа не писать в чат, коммиты, `BETA.txt` и установщик.

Не коммитить: `accounts.env`, `*.keychain`, `research/raw/auth-*`, `*.ipa`, `dist/`, `*.exe`, `tools/bin/`, `tools/windows/`, `vendor/windows-dist/*.exe`.

Коммит и пуш — только когда об этом попросили.

## Сборка

Linux-архив: `scripts/build-release.sh` → `dist/naga-reapp-linux-x64.zip`. Корень архива — папка `naga-reapp/` целиком (`lib/`, `data/`, ядро, инструменты).

Ядро Windows с Linux: `scripts/build-windows-core.sh` (`CGO_ENABLED=0`). Окно Windows и `NagaReappSetup.exe` собираются на Windows: `scripts/build-windows.ps1`. С Linux их не собирать.

Имя exe — `naga-reapp`. Ядро ищет `tools/bin/ipatool` или `ipatool.exe` рядом с корнем, не в `PATH`.

Кириллический дом: на Linux пакеты в `/var/tmp/naga-restore-<uid>/ipa` с правами `0700`, на Windows в `%ProgramData%\naga-restore\ipa` только для текущего пользователя. В тесте `Resolve` задавать `XDG_STATE_HOME` на временный каталог.

Вход в Apple ID — флаги `--password` и `--auth-code`. Интерактивный терминал для пароля не использовать. Сессия пропадает после перезагрузки.

Установщик Windows: сначала исключение Defender на папку программы, потом файлы. `msiexec` только с `/norestart`. Службу Apple Mobile Device Service запускать всегда. Удаление программы iTunes не трогает. Имена MSI брать из распакованного `iTunes64Setup.exe`.
