# Шаг 0 — окружение

Дата: 2026-09-20. Хост: CachyOS, путь проекта `/home/frith/projects/restore`.

## Сделано

- Проект скопирован с `/home/frith/Документы/NagaRestoreApps` на латинский путь.
- `git init` выполняется в корне нового пути.
- Go 1.27.1, Rust 1.98.0, jq, unzip, 7z — уже были в системе.
- Скачан и распакован **ipatool-rs 0.1.8** для Linux и Windows.
- Скачан и распакован **go-ios 1.3.2** для Linux и Windows.
- Справки CLI сохранены в `research/tooling/`.
- Каталог AppRestore (46 позиций, все `isStub: true`) сохранён в
  `research/raw/apprestore-catalog.json`.
- PDB конкурента и карта исходников — `research/pdb/`.
- Официальный `iTunes64Setup.exe` (194 МБ) — `vendor/windows-dist/`.
- Исходники ipatool-rs v0.1.8 склонированы в `tools/src/ipatool-rs` для запаса по SAP.

## Пакеты (2026-09-20)

- `usbmuxd 1.1.1-4.1` установлен из `cachyos-extra-v3`. Юнит **static**:
  `systemctl enable` не нужен. Служба поднимается udev при подключении iPhone.
- `ideviceinstaller` **нет в репозиториях**. Это AUR (`ideviceinstaller 1.1.1-1`).
  Установлен, вместе с `libimobiledevice 1.4.0-2.1` и `afcclient`.

## Apple Devices для Windows

Офлайн-msix из Linux штатно не скачивается (это пакет Microsoft Store,
product id `9NP83LWLPZ9K`). На Windows, **после** снимка чистой системы:

```
winget install --id 9NP83LWLPZ9K --exact --source msstore
```

iTunes уже лежит локально, его не нужно качать в момент теста.

## Критерий шага

Инструменты запускаются и показывают версию — **да** (`ipatool 0.1.8`,
`go-ios 1.3.2`). Каталог в репозитории — **да**. Windows-сборки — **да**.
`usbmuxd` — **установлен**, юнит static (старт по udev). `ideviceinstaller` —
**установлен**. Шаг 0 закрыт полностью.
