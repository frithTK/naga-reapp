# Зафиксированные версии инструментов

Дата: 2026-09-20. Это точка отказа продукта: обновлять только сознательно.

| Инструмент | Версия | Коммит / тег | Источник |
| --- | --- | --- | --- |
| ipatool-rs | 0.1.8 | `06a0ae46e0b7600fcbd8a904a87b38eb9c74562f` | https://github.com/Kosthi/ipatool-rs/releases/tag/v0.1.8 |
| go-ios | 1.3.2 | tag `v1.3.2` | https://github.com/danielpaulus/go-ios/releases/tag/v1.3.2 |
| libimobiledevice | 1.4.0-2.1 | пакет CachyOS | pacman |
| libusbmuxd | 2.1.1-2.1 | пакет CachyOS | pacman |
| Go | 1.27.1 | системный | pacman |
| Rust | 1.98.0 | системный | pacman |

SHA-256 linux-архива ipatool-rs:

```
c07f5569d494df9da263fcef1ab60fc05173493bd2c95f1f8850edf0b89b6b62  ipatool-rs-x86_64-unknown-linux-gnu.tar.xz
```

Пакет OS X 10.9, из которого ipatool-rs Range-чтением берёт SAP-библиотеки:

- URL: `https://swcdn.apple.com/content/downloads/27/34/041-98128-A_SYPWICN3KH/5dqkl4rqgbsr18yzy61yeie9g3cmjc5hiv/OSXUpd10.9.pkg`
- Проверка 2026-09-20: HTTP 200, `Content-Length: 1276165185`, `Accept-Ranges: bytes`, Range даёт 206.
- Last-Modified: Fri, 06 Sep 2019.

`usbmuxd` и `ideviceinstaller` **не установлены**: `sudo` в этой сессии недоступен.
`libimobiledevice` уже есть (`idevice_id`, `ideviceinfo`, `idevicepair`).
