# Журнал внедрения xtool

Дата: 2026-10-13. Выполнены сборка XKit, постоянный bridge, Go-клиент,
безопасная диагностика USB, исправление отмены и durable install через go-ios.
M1 целиком ещё не закрыт. План: [09-Пошаговое внедрение xtool.md](../docs/09-Пошаговое%20внедрение%20xtool.md).
Живые проверки: [xtool-integration-matrix.md](xtool-integration-matrix.md).

## X0.01 — Исходная точка

Naga HEAD: `36cdc6c4db098bd4bacba3de5160e491ab8db8af` (2026-10-01).
Ядро: 0.2.1; Flutter: 0.2.1+3. До начала этого среза уже были материалы изучения
xtool и аудита плана. Чужое изменение `research/canary-log.csv` (+52 строки)
сохранено; этот файл не редактировался. Коммитов/пуша не выполняли.

| Компонент | Закреплённый источник |
| --- | --- |
| xtool / XKit | `d802c719e43fb2d66a7c7879f7dff75bfdd96a27` |
| SwiftyMobileDevice 1.7.0 | `1f6e4cc614a31953bda5d1092a747cfdea90916f` |
| xtool-core | `f867f9c2aea16ac78ca14d0d2f948b47db0732b4` |
| zsign 1.9.0 | `f6158be9e62a5ce2a53d72b1a6d880880da956c8` |
| xadi 0.4.2 | `3db108d3cafe719a4b2e9d13a9c8c52770e20aa7` |
| go-ios 1.3.2, только сравнительный probe | `2fb34682ef12db97c9fafdf99f1dd1d3522604ad` |

Linux x86_64: Swift 6.4.0, Go 1.27.1-X:nodwarf5; системные
libimobiledevice 1.4.0, libusbmuxd 2.1.1, libplist 2.7.0, OpenSSL 3.6.5.
Swift runtime берётся из локального toolchain. `ldd` также показал `libXADI.so`
из SwiftPM products. Из этого не следует готовность переносимого релизного
архива: runtime/native libraries и relocatable RUNPATH остаются задачами M7.
SDK iOS для этой сборки не использовался.

## X0.03 / X0.05 — Сборка

Добавлены `bridge/Package.swift`, `Package.resolved`, targets `BridgeProtocol`,
`NagaAppleBridge`, `BridgeProtocolTests`, игнорирование SwiftPM build/cache.
`scripts/build-apple-bridge.sh` требует Swift 6.4.x, проверяет системные
pkg-config dependencies и использует lockfile без обновления версий.

Проверки: `swift build` и `swift test` прошли. Четыре Swift-теста, включая
четыре случая некорректного envelope, проверяют JSON и лимиты. Повторный
`swift package resolve` не изменил lockfile (48 pins): SHA-256 до и после
`280646b246004631db03f445e5101ef9d261da7707d11654e4272e7d4dedeca7`.

`bridge/patches/README.md` пока только фиксирует отсутствие upstream patches.
Подготовка локальных зависимостей и проверка применимости патчей ещё не
реализованы: X0.04 открыт. X0.02 тоже открыт: локальные магазинные IPA и
synthetic fixture есть, полный набор development/extension/upgrade с
подтверждёнными сценариями ещё не подготовлен.

## X0.06 — Живой транспорт

На единственном USB-телефоне, псевдоним **USB-A**, iOS **27.0**, XKit успешно
открыл handshake, AFC и installation_proxy. Проверка прошла напрямую Swift и
через цепочку Go RPC → Go bridge client → Swift → XKit. Соединения отпущены,
процессы завершились после EOF.

Те же сервисы на том же единственном USB-телефоне открыл pinned go-ios 1.3.2.
Исходник сравнения: `xtool-go-ios-probe.go`. Его собирали из checkout go-ios
указанной выше ревизии, не добавляя зависимость в production core:

```sh
# Из закреплённого checkout go-ios:
go build -o /tmp/naga-go-ios-service-probe /absolute/path/to/research/xtool-go-ios-probe.go
# Из Naga:
python3 scripts/test-apple-bridge.py --probe-device \
  --core-binary /tmp/naga-core-bridge-smoke \
  --compare-goios /tmp/naga-go-ios-service-probe
```

В песочнице Swift возвращал `ENV_MISSING_DEVICE_STACK` из-за недоступности
USBMux-сокета; после разрешённого запуска вне неё оба backend прошли проверку.
UDID, DSID, имена устройств/приложений и native вывод в журнал/чат не записаны.
Установка и запуск IPA не выполнялись: X0.12 остаётся открытым.

## X1.01–05 — Bridge

Добавлены `bridge/PROTOCOL.md`, ограниченный reader Swift, dispatch workers,
единый writer. Upstream stdout/stderr перенаправлены в `/dev/null`, собственный
writer использует отдельный fd. Только `bridge.ping` и `device.probe`.
В capabilities выключены install, upgrade, device_events, developer_auth,
SMS, sign и local_anisette.

Живой тест выявил блокировку `FileHandle.read(upToCount:)` на Linux pipe при
открытом stdin. Reader заменён на POSIX `read`, обрабатывает EINTR и частичные
чтения. `scripts/test-apple-bridge.py` проверяет ответ без закрытия stdin,
несколько запросов, безопасные ошибки, oversized frame и восстановление после
него. Прямой Swift-прогон: 9 проверок и EOF, stderr пуст. Go facade: 7 проверок
и EOF; stderr ядра захвачен и не выводится.

Go-клиент `core/bridge/` владеет постоянными pipe, pending requests, deadline,
ограниченными очередями, процессной generation и handshake. Проверяет версию
протокола и upstream SHA; remote message/raw отбрасывает, известные коды
преобразует в фиксированные сообщения. Проверены ответы вне порядка, поздний
ответ после timeout, переполнение pending, повреждённый/слишком длинный stdout,
падение с активным запросом, restart и EOF старой generation.

`core/env/paths.go` ищет bridge в бандле или по явному override; PATH не
используется. Отсутствие/неверная сборка дают disabled capabilities.
Ядро зарегистрировало `bridge.ping` и `bridge.deviceProbe`; проверка телефона
возвращает только четыре безопасных поля. Go сам ограничивает включаемые
capabilities реализованным `device_probe`. Изменений Flutter в этом срезе нет.

X1.04–05 закрыты для текущего контура. X1.01–03 остаются **частично выполненными**:
есть работающий диагностический протокол и изоляция вывода, но ещё нет
контракта/методов долгих операций, coalescing/terminal events и проверки
реальных ADI/auth/provisioning callbacks. Успех ping не закрывает эти пункты.

## X1.06 — EOF и очередь

`rpc.Server.Serve` отменяет общий context до ожидания handlers. `Serial.Do`
захватывает очередь через cancellable channel вместо голого Mutex; zero value
сохраняется. Apple login/store и go-ios install/device callers больше не
игнорируют ошибку очереди; возвращается `CANCELLED`, а не нулевой Result с
успешным exit code. Status/logout/probe/lookup/license сохраняют этот код.

Проверены handler, ожидающий context при EOF, отмена queued-запроса при занятом
владельце, отсутствие вызова callback, отменённый login и вызовы магазина/
устройства. В существующем `TestRetryUsesSameOutput` race detector обнаружил
одновременное чтение/запись тестового bytes.Buffer; он заменён на буфер с mutex.

## X1.07 — Владение процессом, частично

Linux: отдельная process group, SIGKILL parent-death; проверку гонки parent PID
делает Go `syscall.forkAndExecInChild` при установке Pdeathsig. После закрытия
stdin ждём bounded grace period, затем убиваем группу и reap основного child.
Тесты подтвердили завершение зависшего bridge после close и SIGKILL owner.
Завершение будущих native потомков после внезапной смерти ядра и Windows Job
Object ещё не проверены. Запуск Go-клиента bridge на Windows пока возвращает
`BRIDGE_PLATFORM_UNSUPPORTED`. X1.07 целиком не закрыт.

## Итог проверок и следующий срез

Прошли `go test ./...`, `go test -race ./bridge ./rpc ./apple ./devices ./service`,
Swift-тесты, реальный NDJSON smoke, сравнение USB-сервисов, сборки ядра Linux
и Windows с `CGO_ENABLED=0`, `git diff --check`, syntax check shell/Python.
Для `-race` использовали отдельный `GOCACHE=/tmp/naga-go-race-cache`: системный
кэш сначала мешал сборке `runtime/race`. Сборка Windows-ядра не проверяет Swift,
Flutter или установщик Windows и не закрывает X0.07–09.

## Второй блок — журнал задач и async install через go-ios

Добавлен `core/jobs`: atomic protected journal, single-owner lock, bounded
registry/workers, immutable IPA snapshot/digest, ID conflict/replay, per-device
reservation, status/cancel/list, read-only reconciliation, generation/revision.
API: `install.begin/status/cancel/list/reconcile`; `install.start` ждёт тот же
job engine и сохраняет прежнюю форму результата. Contract и пределы:
[10-Задачи установки и восстановление.md](../docs/10-Задачи%20установки%20и%20восстановление.md).

`devices.InstallWithHooks` записывает intent внутри command queue до запуска
go-ios и confirmed после успешного ответа. Предварительный список устройств
не включает побочное включение Wi-Fi. Native output в новом контуре не
передаётся; прогресс — фиксированные сообщения. Проверяются real library path,
bundle/digest и сохранённый owner sidecar; corrupt/symlink sidecar отвергается.
Запуск install worker Linux имеет process group + Pdeathsig, cancel убивает
группу, stdout pipes имеют bounded WaitDelay.

Проверены crash до/после intent с настоящим SIGKILL helper процесса, отсутствие
replay, потерянный ack, legacy wait, responsive RPC status/cancel, конфликт ID,
device reservation, snapshot tampering/source replacement, ошибки intent/final
write, приватность status/journal и доставка terminal при blocked consumer.
Отдельный тест SIGKILL owner подтвердил остановку owned CLI child. End-to-end
`scripts/test-install-jobs.py` на собранном ядре и fake go-ios прошёл:
async ack, один вызов при повторном begin, interrupted после cancel с intent,
read-only reconcile, replay после restart без вызова и legacy start.
Настоящие приложения на телефон в этом блоке не устанавливались.

Прошли Go tests/race checks, `go vet`, Linux/Windows core builds. Windows ACL /
LockFileEx / MoveFileEx только скомпилированы; runtime не проверен. До Job Object
cross-generation reconcile там не освобождает неопределённую задачу.

X1.08/09/17 и X1.13 выполнены **для указанной части установки go-ios**, не
целиком: account/team locks, auth/sign async jobs, безопасный native lifetime,
полная проверка directory/sidecar races и новый Flutter caller ещё нужны.
Следом — `DeviceBackend`, исправление установки выбранного файла и привязки
цели в окне (X1.10–13), затем перевод окна на begin/status/events.
X0.04/02/12 и X1.14–18 остаются отдельными работами до включения XKit install /
developer signing. Автовыбор XKit пока не включается.

## Третий блок — окно, точный IPA и async install

Flutter теперь вызывает `install.begin` с заранее созданным случайным ID,
отслеживает `install.state` и status polling, отменяет через `install.cancel`.
Потерянный ack проверяется по исходному ID; автоматического второго begin нет.
Явный повтор неизвестного запроса сохраняет первоначальные ID/params. Отмена
до Begin ack запоминается; cancel ack не считается остановкой worker. Success
требует durable done + confirmed effect + result.ok. Interrupted сохраняется
после read-only сверки даже при совпадении версии.

`restoreFromLibrary` использует общий путь установки именно выбранного IPA,
без поиска по App ID и загрузки. До первого await фиксируются Phone, версия
и DownloadItem. Каталоговая загрузка фиксирует version ID/expect_version.
Разделены download/install ID, события фильтруются по своей задаче, install
проверяет generation/revision. Поздний список приложений старого телефона не
перезаписывает карточку нового. Повтор библиотечной установки сохраняет файл
и телефон. X1.11 закрыт fake RPC проверкой импорта с appId=0.

Карточка показывает исходный телефон и версию, отмену установки и отдельный
неподтверждённый результат. После обрыва ядра проверка переподключает RPC и
сбрасывает устаревший статус аккаунта. После перезапуска окна `install.list`
восстанавливает непроверенную задачу. Эта общая карточка не повторяет параметры,
которых нет в public status; позволяет проверить/отменить, затем выбрать IPA
для новой операции. Непроверенные задачи из журнала показываются по одной.

RpcClient имеет короткие install deadlines, typed RPC_TIMEOUT/CORE_EXITED,
guard экземпляра процесса и EOF shutdown с bounded grace/kill/reap. Старые
stdout/EOF/exit callbacks не отключают новый процесс; late reply игнорируется.
При закрытии AppState отменяются timers/subscriptions и ожидание загрузки;
boot после dispose не заводит новый poll timer.

Добавлена 21 проверка: 15 fake RPC сценариев, 2 widget tests и 4 Linux
child-process tests. Прошли полный набор Flutter (37 тестов), analyze без
замечаний, Linux release build и пересборка текущего Go core для нового окна.
Проверены exact file/duplicate paths, смена и исчезновение карточки телефона,
замена version metadata, ранний download.done, чужие и устаревшие install
события, потерянный ack, cancel pending/terminal/success race, core/window
recovery, polling и отсутствие ложного успеха. Реальный child проверил
timeout/late reply, EOF, restart, crash и kill/reap зависшего процесса.
Настоящие приложения и Apple Account в этом блоке не использовались.

Собран `dist/naga-reapp-linux-x64.zip` (35 801 811 байт): единственный корень
`naga-reapp/`, окно, lib/data, текущий core и Linux ipatool/ios. Проверены ZIP CRC,
исполняемые права инструментов, обязательные файлы и отсутствие IPA/account
files в архиве. На ядре из bundle повторно прошёл synthetic end-to-end install
smoke: async ack, duplicate/replay, cancel/reconcile, restart и legacy start.
Бинарники остаются вне git; коммит и push не выполнялись.

X1.09/17 закрыты для install UI, остаются auth/sign/native части. X1.12 не
отмечен завершённым: Phone.network сохранён в модели, но transport ещё не
поддерживается RPC/backend. Следующий блок — DeviceBackend (X1.10), явный
транспорт и продолжение account/library locks. XKit install/signing и Windows
runtime остаются отдельными непроверенными этапами.

## Четвёртый блок — DeviceBackend и закреплённый transport

Service переведён на `devices.DeviceBackend`; GoIOSBackend оборачивает прежний
Client. Snapshot/info/apps/install/uninstall проходят через интерфейс, fake
backend проверяет все handlers. Watch заявлен false и возвращает unsupported,
polling остаётся прежним. `core.ping.device_backend` отдаёт capabilities.
Native XKit не выбирается автоматически. X1.10 закрыт.

Transport `usb/network` передаётся окном в info/apps/fit/uninstall/begin,
сохраняется в Request/Status и fingerprint. Другой transport того же ID даёт
конфликт; per-phone reservation нельзя обойти сменой маршрута. Reconcile после
restart использует сохранённый Target. Пустой transport старых caller и journal
records оставлен совместимым: omitempty не меняет прежний fingerprint, legacy
маршрутизация сохранена. Гарантия фиксированного маршрута относится к явному Target.

Отдельный scoped mux скрывает другие устройства/соединения от каждого go-ios
CLI. Linux имеет private directory/socket 0700/0600, Windows — loopback TCP.
Native DeviceID фиксируется, проверяется после ожидания очереди и перед Connect;
проверка и Connect выполняются на одном upstream socket. Если USB исчез или ID
получил другой телефон, другой маршрут не используется. После intent ошибка
может дать interrupted, но второго install нет. Прокси держит correlation tag,
ограничивает envelope 1 MiB, tracked sockets 64, закрывает idle/stream sockets
по cancel/close и ждёт handlers. Неотфильтрованный Listen, чужой ReadPairRecord
и pairing writes запрещены. Старый relabeling USB helper используется только
отключённым tunnel experiment и не входит в production install path.

Linux network: Native Network entry либо поиск именно target UniqueDeviceID
через mDNS/read-only GetValue. Выбранный IP закрепляется, другой телефон на том
же IP отвергается. Windows не выполняет Linux discovery/relabeling. Окно показывает
USB/Wi-Fi задачи; ответ старого соединения того же UDID не заменяет новую карточку.
X1.12 закрыт для нового caller; живая установка/upgrade, Wi-Fi и Windows runtime
остаются в своих проверках, весь M1 ещё не принят.

Проверены реальные sockets/CLI helper: отдельные USB/Network, два телефона,
переиспользование DeviceID, исчезновение во время очереди и после intent,
копирование payload, запрет Listen/чужого pairing, EOF частичного envelope при
cancel, private permissions и mDNS identity/IP. Journal tests подтвердили
transport conflict/reservation/recovery и invalid enum до runner. Новый
`scripts/test-device-transport.py` на собранном core и fake mux/go-ios прошёл:
info/fit, два install по выбранным маршрутам, conflict и missing USB без fallback.
Прежний install smoke также прошёл; реальных install эти скрипты не выполняют.

Read-only live USB probe сначала получил отказ соединения: usbmuxd был inactive.
Служба запущена с разрешением, после чего scoped info/battery/disk прошли на
подключённом USB iPhone. Первый прогон выявил старую ошибку disk parser: exit=0,
но TotalBytes/FreeBytes не распознавались. Алиасы исправлены и покрыты fixture;
live probe подтвердил результат. Сырые ответы/идентификаторы не выводились.
На реальном телефоне не выполнялись install, uninstall или pairing mutation.

Прошли полный Go test suite, race devices/jobs/service, go vet, CGO_ENABLED=0
Windows core build, Flutter analyze без замечаний, 39 Flutter tests и Linux
release build. Windows runtime и реальная Wi-Fi установка не проверены.
Следом — account/library locks и безопасный native lifetime перед XKit install.

Linux-архив обновлён: `dist/naga-reapp-linux-x64.zip`, 35 841 343 байта.
Проверены CRC, корень naga-reapp/, lib/data, текущий core, инструменты и execute bits.
На core из готового bundle прошли оба smoke: install jobs/legacy и explicit
transport. Бинарники не добавлялись в git; коммит и push не выполнялись.

## Пятый блок — store account leases и принадлежность IPA

`apple.SessionLease` закрепляет текущую сессию ipatool перед чтением auth info.
Совпадение owner сверяется при подготовке и перед effect; lease живёт до возврата
backend, включая cancel/error/panic. Несколько телефонов одного аккаунта могут
держать leases; login/logout дают `ACCOUNT_BUSY` до освобождения последнего.
Готовый собственный импорт не получает lease и работает без Apple login.
Pending 2FA запрещает новый store lease, но submitCode/cancel доступны. Отмена
не освобождает mutation guard до возврата вызова. Таймер login очищает pending
сессию; код наследует её отмену. StoreQ не удерживается на всю установку.

Manager открывает библиотеку через `os.Root`, открывает IPA и sidecar из одного
закреплённого parent до ack. Path confinement сохраняется при подмене symlink
или directory. До snapshot контролируются file/directory identity, size/mtime,
Linux ctime и identity/bytes/absence metadata. Подмена owner, удаление/появление
sidecar, замена файла или каталога дают `IPA_CHANGED` до backend. `null`/corrupt
metadata и store AppID/versionID без email отвергнуты, собственный импорт допустим.

Snapshot создаётся через directory handles, копируется блоками и хешируется;
исходник повторно хешируется через FD. Info.plist читается через `InspectFile`,
перед effect проверяются identity каталога/copy и digest. Linux child go-ios
получает read-only snapshot FD через ExtraFiles и `/proc/self/fd/3`: CLI fixture
прочитала исходные bytes после замены pathname внутри BeforeCommand. chmod/sync
snapshot directories выполняются через FD. Windows ReOpenFile запрещает writes
и deletion до закрытия файла; реальный sharing/ACL/path runtime ещё не проверен.
API os.Root.Rename требует Go 1.25+, минимальная версия ядра обновлена.

Исправлена связанная гонка download: владелец берётся под lease и удерживается
до завершения worker, также во время pause. Второй download не зависает на
DownloadMu. Чужой/неизвестный готовый cache или partial не переименовывается
под новый аккаунт. Новая загрузка публикует owner metadata атомарно с Sync до
запуска ipatool; ошибка write не подавляется и запрещает download/done. Final
bundle/version читаются из IPA, раньше числовое имя cache давало неверный bundle.
Progress polling завершается вместе с download worker.

Проверены multiple leases, wrong owner/unknown info/logout, pending 2FA/code/cancel,
освобождение locks при failure/cancel, imports без аккаунта и внешняя смена session
до effect. Проверены cache с тем же/другим/неизвестным владельцем, partial, pause,
metadata write failure и фактические bundle/version при reuse. File fixtures
проверили directory/source/snapshot replacement, metadata replacement с теми же
bytes, удаление/появление owner, symlink escape и изменение с восстановленным mtime.
В public status/journal errors не попадают account/native output.

Прошли Go suite, race apple/downloads/jobs/service/devices/execx, go vet,
CGO_ENABLED=0 Windows cross-build, Flutter analyze и 39 Flutter tests.
Linux release собран: `dist/naga-reapp-linux-x64.zip`, **35 307 120 байт**.
CRC, single naga-reapp root, lib/data, execute bits, соответствие core и отсутствие
IPA/keychain/accounts/exe в архиве проверены. Оба RPC smoke прошли на bundled core.
Настоящий телефон и Apple Account этим блоком не изменялись; живая установка с
новым FD path ещё требует проверки. Native XKit install остаётся выключен.

X1.13 принят для Linux/go-ios fixtures; X1.08 частично выполнен для store session.
Developer account/team transaction locks, native callback lifetime и Windows
runtime остаются открытыми. Sidecar — локальная метка, не доказательство покупки;
его намеренное удаление до begin неотличимо от импорта. Этот блок не закрывает M1.
Следом — X1.07/X1.18 (native ownership/deadlines/callback lifetime), затем storage
и оставшаяся интеграционная приёмка. Коммит и push не выполнялись; чужие изменения
`research/canary-log.csv` не редактировались.

## Шестой блок — время жизни installation_proxy callbacks

2026-10-14. Добавлен patch SwiftyMobileDevice 1.7.0
(`1f6e4cc614a31953bda5d1092a747cfdea90916f`): callback userData остаётся в
registry клиента до возврата `instproxy_client_free`, который дожидается receiver.
Сам клиент удерживается до выхода из callback-команды, включая отмену.
Terminal status или завершение Swift Task не считаются остановкой C-потока.
Cancel бросает `CancellationError`, даже если AsyncThrowingStream завершился
нормально; поздние callbacks после cancel/terminal не публикуют progress.

Registry имеет бюджет 64 попыток callback-команд на service client; превышение
даёт `requestLimitReached` до native call. Контексты освобождаются после close,
для следующей задачи открывается новый proxy. Это ограничение памяти без
предположения о том, что terminal callback доказывает остановку receiver.
У browse устранён внутренний retain cycle через decoder; немедленная ошибка
`instproxy_browse_with_callback` теперь проверяется и не превращается в ожидание.

Сборка выполняет pinned resolve и сверяет SHA исходной зависимости, SHA-256 патча
и точные bytes до/после изменения. Повторное применение идемпотентно; mismatch
останавливает сборку и не затирает локальный исходник. xtool-core 1.5.0 указан
явно для C test target; существующие pins Package.resolved не изменились.

Linux C fixture подменяет native symbols только в тестовом executable.
Проверены cancel для install/upgrade/uninstall/archive/restore/removeArchive/browse,
нормальное завершение, late callbacks из pthread во время client_free до join,
освобождение contexts и отсутствие browse-cycle, немедленный C failure и лимит
registry. Weak references проверяют lifetime независимо от отсутствия crash.
Прошли 8 Swift test functions (17 parameterized cases вместе с протоколом),
5 проверок patch application, полный Go suite и штатная сборка bridge.
Проверка symbols подтвердила отсутствие C fixture в рабочем bridge.
Оба protocol smoke прошли: Swift напрямую (9 проверок) и через Go RPC (7),
с чистым EOF. AddressSanitizer также прошёл с включённым leak detection:
запускаются обе Swift Testing suites с `--disable-xctest`; пустой XCTest runner
Swift 6.4 исключён из-за 432 байт утечек в самом XCTMain. Обычный Swift test
с обоими runners прошёл до sanitizer-прогона. C fixture ограничен Linux в manifest.

Песочница заблокировала служебный сокет сборщика Swift; повтор штатной сборки
вне песочницы прошёл. Приложения/аккаунт не изменялись. Native install остаётся
выключен. X1.18 частично выполнен для callback lifetime на Linux fixture;
stage/user-wait deadlines, зависший receiver, developer callbacks и Windows
runtime остаются открытыми. X1.07 и M1 этим блоком не закрываются.
