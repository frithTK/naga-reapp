# Windows dist for step 7

Скачано на Linux 2026-09-20, чтобы в момент замера на чистой Windows не ходить
в интернет за инструментами.

| Файл | Назначение |
| --- | --- |
| `iTunes64Setup.exe` | официальный установщик iTunes x64 с apple.com/itunes/download/win64 |
| `../../tools/windows/bin/ipatool.exe` | ipatool-rs 0.1.8 |
| `../../tools/windows/bin/ios.exe` | go-ios 1.3.2 |

Apple Devices (Microsoft Store, product id `9NP83LWLPZ9K`) с Linux штатно не
скачивается. На Windows после снимка чистой системы:

```
winget install --id 9NP83LWLPZ9K --exact --source msstore
```

Порядок прохода — в `research/windows-preflight.md`. Не ставить ничего, пока
не снят образ раздела.
