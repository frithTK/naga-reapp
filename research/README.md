# Research — Phase 0

Журнал валидации. Milestone 1 на iOS 27 закрыт 2026-09-20. Canary тикает.

| Файл | Шаг | Смысл |
| --- | --- | --- |
| [step0-environment.md](step0-environment.md) | 0 | окружение |
| [step1-device.md](step1-device.md) | 1 | USB/pairing — одно устройство на шине |
| [accounts.md](accounts.md) | 2 | слот A живой, B/C пусты |
| [test-set.csv](test-set.csv) | 2.3 | 93 приложения с телефона |
| [auth-matrix.md](auth-matrix.md) | 3 | SAP, 2FA, сессия, коды |
| [canary.md](canary.md) / [canary-log.csv](canary-log.csv) | 4 | таймер 6 ч, CamHi |
| [availability-report.md](availability-report.md) | 5 | **главное число** |
| [install-matrix.md](install-matrix.md) | 6 | iOS 27 закрыта |
| [windows-preflight.md](windows-preflight.md) | 7 | ждёт образ |
| [ios17-tunnel-requirement.md](ios17-tunnel-requirement.md) | 6.3 | туннель не нужен |
| [purchases-recon.md](purchases-recon.md) | 8 | purchases / redownload |
| [version-metadata-fields.md](version-metadata-fields.md) | 8.2–8.3 | meta + Range |
| [sap-artifacts.md](sap-artifacts.md) | 8.4 | SAP |
| [old-ios-device.md](old-ios-device.md) | пробел | 6s/7/8 |
| [xtool.md](xtool.md) | источник | установка с Linux, XKit, подпись и GSA |
| [xtool-plan-review.md](xtool-plan-review.md) | проверка плана | исправления зависимостей, native-кода и приёмки |
| [xtool-implementation-log.md](xtool-implementation-log.md) | внедрение | выполненный Linux-срез и оставшиеся задачи |
| [xtool-integration-matrix.md](xtool-integration-matrix.md) | проверки | сборка, RPC, процессы и живой USB |
| [discord-region-probe.md](discord-region-probe.md) | смена региона | Discord после РФ → Турция, контрольные приложения и границы выводов |
| [consumer-redownload-probe.md](consumer-redownload-probe.md) | повторная загрузка | production recovery и живой RPC A/TR; Discord скачан, установлен и открыт на iPhone |
| [decision.md](decision.md) | 9 | Go с оговорками |
| [raw/](raw/) | — | сырые ответы |
| [tooling/](tooling/) | 0.4–0.5 | CLI |
| [pdb/](pdb/) | 0.7 | символы AppRestore |

Скрипты: `../scripts/` (`availability.sh`, `store-probe.py`,
`range-info-plist.py`, `seed-test-set.py`, `canary.sh`).
