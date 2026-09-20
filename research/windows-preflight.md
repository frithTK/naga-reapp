# Windows-окружение

Dual-boot: NTFS `/dev/nvme1n1p3` UUID `F8A274E5A274A9B0`, ~467 ГБ.
По состоянию на старт фазы — чистая от компонентов Apple. Замер первого запуска
возможен **один раз**. Удаление iTunes не откатывает DriverStore.

Правило: один проход от чистого к грязному. Образ раздела — до любых тестов
(см. `research/accounts.md` §2.4).

## Заготовленные файлы

| Что | Где |
| --- | --- |
| iTunes 64-bit | `vendor/windows-dist/iTunes64Setup.exe` (194 МБ, PE32+) |
| ipatool-rs Windows | `tools/windows/bin/ipatool.exe` |
| go-ios Windows | `tools/windows/bin/ios.exe` |
| Детект окружения (Go) | `cmd/winpreflight/` → кросс-сборка `GOOS=windows` |
| Детект окружения (PowerShell) | `scripts/windows/Detect-AppleEnvironment.ps1` |
| Apple Devices Store | product id `9NP83LWLPZ9K`, ставить через winget **на Windows** |

Скопировать на Windows (из Linux, после монтирования раздела **только для копирования файлов**,
не для USB-тестов — монтирование само по себе Apple-стек не ставит):

```
~/projects/restore/vendor/windows-dist/
~/projects/restore/tools/windows/bin/
~/projects/restore/scripts/windows/
```

## Проход шага 7

1. Чистая система, ничего не установлено — полный цикл, точка отказа.
2. Только Apple Devices (`winget install --id 9NP83LWLPZ9K`).
3. Восстановление из образа, затем только iTunes из локального exe.
4. Поверх iTunes — Apple Devices, конфликт двух служб.

Виртуалка — только софтовый детект 7.3, без USB.

## Критерии онбординга

- ≤ 3 шагов — экран-помощник, отдельная фаза не нужна
- 4–6 — встроенный установщик стека, ~неделя в следующей фазе
- ≥ 7 — главный риск продукта, смотреть поставку AMDS своей сборкой как X.STORE

Windows **не опциональна**. Fallback «сначала Linux/macOS» отброшен.

## 7.3 Что детектит прототип

- Apple Mobile Device Service в `Common Files` и DriverStore
- служба установлена, но остановлена
- телефон спрашивает «Разрешить», а не «Доверять» (MTP/PTP вместо Apple USB)
- конкуренты: iTunes, Apple Devices, iMazing, 3uTools, iTools, AnyTrans, iCareFone, iExplorer
- VPN, ICS/режим модема

## 7.4 Антивирус

ipatool-rs грузит Unicorn — классический триггер Defender. Зафиксировать карантин
`ipatool.exe` / `unicorn`.

## Журнал прохода

| Стадия | точка отказа | сколько шагов до рабочего USB | Defender |
| --- | --- | --- | --- |
| чистая | | | |
| только Apple Devices | | | |
| только iTunes | | | |
| оба | | | |
