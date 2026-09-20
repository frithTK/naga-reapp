# Restore

Клиент для повторной установки приложений из истории Apple Account на iPhone
по USB. Рабочая копия живёт **только** здесь:

```
/home/frith/projects/restore
```

Путь без кириллицы обязателен: `ideviceinstaller` и часть USB-стека не понимают
не-ASCII пути (это отдельная ошибка у конкурентов).

## Где мы сейчас

Phase 0. Окружение поднято 20 сентября 2026. Живые эксперименты с Apple Account
и устройствами ещё не прогнаны — для них нужны пароль/2FA, кабель и `sudo` на
установку `usbmuxd`.

Навигация по документам: [`docs/00-Начните отсюда.md`](docs/00-Начните отсюда.md).
Рабочие артефакты фазы: [`research/`](research/).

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
