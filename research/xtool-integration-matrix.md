# Матрица интеграции xtool

Дата основного прогона: 2026-10-13; дополнение Discord — 2026-10-14.
Устройство **USB-A**, единственное на USB, iOS **27.0**.
Для исходных проверок аккаунт не использовался; пакет Discord в дополнении
получен с лицензией своего аккаунта TR. Версии и pins:
[xtool-implementation-log.md](xtool-implementation-log.md).

| Сценарий | Окружение | Результат | Ограничение |
| --- | --- | --- | --- |
| Сборка XKit + bridge | Linux x86_64, Swift 6.4.0 | Прошла | Debug; runtime ещё привязан к toolchain/build dir |
| Повторное разрешение зависимостей | SwiftPM, 48 pins | SHA-256 lockfile неизменен | Это повтор resolve, не переносимость на чистую машину |
| Swift protocol tests | Linux | 4 теста прошли, 4 invalid-envelope cases | Native callbacks ими не проверяются |
| NDJSON Swift, открытый stdin | Linux | 9 проверок + чистый EOF | Ping/probe; долгие операции ещё выключены |
| NDJSON Go core → Swift | Linux | 7 проверок + чистый EOF | Диагностические методы |
| Handshake / AFC / installation_proxy XKit | Linux, USB-A | Все три прошли | Без install/upgrade |
| Те же сервисы go-ios 1.3.2 | Linux, USB-A | Все три прошли | Read-only standalone probe |
| USBMux из песочницы | Linux | `ENV_MISSING_DEVICE_STACK` | Ограничение окружения; вне песочницы доступен |
| Go unit tests | Linux | Все пакеты прошли | Обычные тесты не трогают USB |
| Go race tests | bridge/rpc/apple/devices/service | Прошли | Отдельный кэш Go |
| Pending bounds / timeout / late response | Helper child process | Прошли | Timeout не означает remote cancel |
| Падение bridge / restart / старый EOF | Helper child process | Прошли | Включены process generation checks |
| Зависший bridge при close | Helper child process Linux | Убит и reap после grace period | Не доказывает lifetime будущих C callbacks |
| Внезапная смерть owner | SIGKILL helper owner Linux | Bridge перестал исполняться | Будущие native потомки ещё не проверены |
| Windows Go core | Linux cross-build, CGO_ENABLED=0 | Собран | Windows runtime не запускался |
| Windows Swift / USB / Anisette | Windows | Не проверено | Нужна Windows-машина; bridge запуск отключён |
| Магазинный IPA через XKit | USB-A | Не проверено | X0.12, SINF/metadata options и launch |
| Durable install journal / crash recovery | SIGKILL helper Linux | Прошли до/после intent | Установка не повторяется автоматически |
| begin/status/cancel/legacy start | Fake runner + NDJSON core | Прошли | Flutter переведён на begin/status/cancel |
| Snapshot / digest / library boundary | Synthetic IPA, Linux | Прошли source/snapshot/directory replacement, metadata identity/bytes/absence, ctime, symlink escape | Windows runtime отдельно; sidecar не является доказательством лицензии |
| Intent/final write failure | Journal directory replaced by file | Не запускается / не сообщает успех | `interrupted,durable:false` при final write failure |
| Progress backpressure | Blocked event consumer | Cancel/status доступны, terminal доставлен | При перезапуске источник истины — journal/status |
| Owned go-ios CLI process | Helper child Linux | Остановлен после SIGKILL owner | Native descendants и Windows Job Object ещё впереди |
| Install RPC end-to-end | Собранное ядро + fake go-ios | Прошёл | Реальные приложения не устанавливались |
| Flutter: exact IPA / frozen phone/version/transport | Fake RPC | Прошли | Transport передан в preflight/begin, проверен driver |
| Flutter: lost ack / cancel / stale events | Fake RPC + widget tests | Прошли | Отмена ждёт terminal, сверка не означает install success |
| Flutter: core/window recovery | Fake RPC + journal list | Прошли | Карточка из list не повторяет неизвестные параметры |
| Flutter RPC: timeout / EOF / restart | Настоящий Python child Linux | Прошли | Windows runtime не проверен |
| Flutter analyze / полный набор тестов | Linux | Без замечаний, 39 тестов прошли | Fake RPC; нет реальных install из тестов окна |
| Linux Flutter release | Linux x64 | Собран | XKit install/signing по-прежнему выключены |
| Linux release archive / bundled core | ZIP + synthetic end-to-end | CRC, структура, права, RPC smoke прошли | Native bridge/runtime в release ещё не включены |
| DeviceBackend facade | Fake backend + все RPC handlers | Прошли | Default backend go-ios, watch:false |
| Scoped mux USB/Network / ID reuse / cancel | Настоящие Unix sockets + fake mux/CLI | Прошли | Нет перенаправления или неотфильтрованного Listen |
| mDNS target identity / frozen IP | Linux, controlled Avahi/lockdown/TCP | Прошли | Реальная Wi-Fi установка ещё не проверена |
| Journal transport / conflict / recovered reconcile | Synthetic IPA + fake runner | Прошли | Legacy без transport сохраняет прежнюю маршрутизацию |
| Explicit transport end-to-end | Собранное ядро + fake mux/go-ios | Прошёл | USB и Network исполнили по одной команде, потерянный USB не заменён Network |
| Scoped USB info/battery/disk | Linux, USB-live | Прошёл | Read-only, после запуска inactive usbmuxd; без install/pairing mutation |
| Diskspace fields go-ios 1.3.2 | Unit fixture + USB-live | Прошли | Исправлен прежний пропуск TotalBytes/FreeBytes |
| Store session leases / account changes | Fake ipatool + service/jobs | Прошли wrong owner/logout/unknown session, multiple leases, pending 2FA, cancel/release | Process-local; developer account/team locks ещё впереди |
| Cache/partial ownership / metadata failure | Fake ipatool + synthetic cache | Чужой/неизвестный владелец и write failure отвергнуты | Старый cache без owner автоматически не переименовывается |
| Checked IPA FD → go-ios child | Linux fake mux + CLI helper; дополнение USB-live | После замены pathname child прочитал исходные bytes/digest; Discord установлен с `/proc/self/fd/3` | Windows runtime отдельно |
| Discord 349.0: import → install.begin/status → USB | Linux, реальный iPhone iOS 27.0 | 29 с, `done` / `confirmed`; readback 349.0 build 114462; пользователь подтвердил открытие | USB launch требует службы отладки |
| Recovery в production CLI → download RPC | Linux, действующая сессия A/TR | Discord 349.0 скачан и собран обычным RPC, SINF есть | Свежий login и Windows runtime отдельно |
| Windows opened-file sharing | Linux cross-build CGO_ENABLED=0 | Собран | ReOpenFile/sharing, ACL/path races и go-ios проверяются на Windows |
| installation_proxy callback lifetime | Linux C fixture + Swift + AddressSanitizer, pinned SwiftyMobileDevice patch | Cancel/terminal/late C pthread callback, release after close, browse-cycle, immediate error и bounded registry прошли | Leak detection включён, пустой XCTest runner исключён; без USB, hang/deadlines и Windows отдельно |
| Применение bridge dependency patch | SHA/bytes проверки + 5 offline tests | Идемпотентность; changed source/revision/patch отвергнуты | Pins не изменились; fixture symbols отсутствуют в рабочем bridge |
| Development IPA / extension signer | — | Не проверено | X0.02/X0.11/X5.16 |
| Upgrade с пользовательскими данными | — | Не проверено | Нужен собственный тестовый набор |

Матрица содержит только псевдонимы и безопасные результаты; бинарники и IPA в
git не добавляются. Полный M1 и установка через XKit ещё не приняты.
