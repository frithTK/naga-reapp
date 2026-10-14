# Naga Reapp

Клиент для повторной установки приложений из истории Apple Account на iPhone
по USB. Рабочая копия живёт **только** здесь:

```
/home/frith/projects/restore
```

Путь без кириллицы обязателен: `ideviceinstaller` и часть USB-стека не понимают
не-ASCII пути (это отдельная ошибка у конкурентов).

## Где мы сейчас

Сборка **0.3.1** (2026-10-14). Окно умеет каталог удалённых, поиск по названию,
ссылке и ID, автоматическую повторную загрузку Apple, проверку пакета до
установки, докачку оборванного файла, свою библиотеку IPA с названиями и значками
и несколько почт в меню аккаунта. Задачи USB-установки сохраняются и проверяются
после прерывания. Discord после смены региона РФ → Турция восстановлен на своём
аккаунте; регион не меняется. Список покупок
магазин не отдаёт. Автоподбор по Range не включён: подробный лог загрузки не
печатает подписанный адрес файла.

Числа Phase 0 от 2026-09-20 по-прежнему в [`research/decision.md`](research/decision.md):
удалённые с известным id — 75% OK на volumeStore, живые — 31%. `empty songList`
не значит «нет в магазине».

Навигация: [`docs/00-Начните отсюда.md`](docs/00-Начните отсюда.md).
Журналы: [`research/`](research/), свод — [`research/decision.md`](research/decision.md).

## Запуск GUI

Одна команда из корня репозитория:

```
scripts/dev-run.sh
```

Сначала собирается `core/bin/naga-core`, затем открывается окно Naga Reapp на Linux.
Нужны Go 1.25+, Flutter 3.47+ с linux-desktop, `tools/bin/ipatool` и `tools/bin/ios`.

Переменные: `NAGA_CORE` — путь к ядру, `NAGA_ROOT` — корень репозитория или бандла.
Состояние по-прежнему `~/.local/state/naga-restore` (пакеты, логи, кэш) — каталог
не переименовывали, чтобы не потерять вход. Настройки окна:
`~/.config/naga-restore/ui.json`. Учётки по-прежнему читаются из
`~/.config/restore/accounts.env`, если нового файла ещё нет.

Релизная папка: `scripts/build-release.sh` (бинарь `naga-reapp`).

Linux AppImage: `bash scripts/build-appimage.sh`. Образ включает окно, ядро,
магазинную утилиту, helper повторной загрузки и go-ios. Для установки в профиль:

```sh
./dist/NagaReapp-0.3.1-x86_64.AppImage --appimage-extract-and-run --install
```

После установки — **Naga Reapp** в меню приложений или `~/.local/bin/naga-reapp`.
Установка и обновление сохраняют прежнюю сессию и библиотеку. FUSE не нужен;
системные GTK 3 и usbmuxd должны быть установлены. Подробности —
[`scripts/README.md`](scripts/README.md). Windows UI собирается на Windows;
запуск текущих изменений на Windows ещё требует отдельной проверки.


## Инструменты

| Инструмент | Версия | Бинарник |
| --- | --- | --- |
| ipatool-rs | 0.1.8 (`06a0ae4`) | `tools/bin/ipatool` |
| go-ios | 1.3.2 | `tools/bin/ios` |
| Windows-сборки тех же | те же | `tools/windows/bin/` |
| iTunes 64-bit Windows | официальный установщик | `vendor/windows-dist/iTunes64Setup.exe` |

Справки CLI: `research/tooling/`.

## Что сделать руками в первый день

1. `sudo pacman -S usbmuxd ideviceinstaller` и `sudo systemctl enable --now usbmuxd`
2. Подключить iPhone, разблокировать, выполнить `scripts/device-check.sh`
3. Создать `~/.config/restore/accounts.env` по образцу `scripts/accounts.env.example`
4. Войти: `scripts/auth-login.sh A`
5. Снять образ чистой Windows **до** любых тестов USB (см. `research/windows-preflight.md`)
