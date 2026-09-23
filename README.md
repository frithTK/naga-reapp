# Naga Reapp

Клиент для повторной установки приложений из истории Apple Account на iPhone
по USB. Рабочая копия живёт **только** здесь:

```
/home/frith/projects/restore
```

Путь без кириллицы обязателен: `ideviceinstaller` и часть USB-стека не понимают
не-ASCII пути (это отдельная ошибка у конкурентов).

## Где мы сейчас

Phase 0, 2026-09-20: **Go с оговорками.** VK (удалён Apple) скачан, установлен
на iOS 27, запускается, данные на месте. Canary тикает каждые 6 ч. Главное
число: удалённые с известным id — 75% OK на volumeStore; живые — только 31%
(empty songList нельзя считать «нет в магазине»). Windows и iOS 18/26 на шине
ещё не закрыты.

Навигация: [`docs/00-Начните отсюда.md`](docs/00-Начните отсюда.md).
Журналы: [`research/`](research/), свод — [`research/decision.md`](research/decision.md).

## Запуск GUI

Одна команда из корня репозитория:

```
scripts/dev-run.sh
```

Сначала собирается `core/bin/naga-core`, затем открывается окно Naga Reapp на Linux.
Нужны Go 1.22+, Flutter 3.47+ с linux-desktop, `tools/bin/ipatool` и `tools/bin/ios`.

Переменные: `NAGA_CORE` — путь к ядру, `NAGA_ROOT` — корень репозитория или бандла.
Состояние по-прежнему `~/.local/state/naga-restore` (пакеты, логи, кэш) — каталог
не переименовывали, чтобы не потерять вход. Настройки окна:
`~/.config/naga-restore/ui.json`. Учётки по-прежнему читаются из
`~/.config/restore/accounts.env`, если нового файла ещё нет.

Релизная папка: `scripts/build-release.sh` (бинарь `naga-reapp`).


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
