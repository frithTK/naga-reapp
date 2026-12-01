# Патчи закреплённых зависимостей

Исходная ревизия xtool: `d802c719e43fb2d66a7c7879f7dff75bfdd96a27`.
Фактические ревизии всех зависимостей фиксирует `../Package.resolved`.

Подключены ping и read-only probe; установка, события устройств,
developer-вход и подпись выключены в capabilities.

Каждый будущий patch содержит исходную ревизию, причину и проверку. Применение
должно отказывать при несовпадении ревизии/контекста; непроверенные изменения
не включаются в автоматический выбор backend. LICENSE источника сохраняется.

## 0001 — время жизни installation_proxy callbacks

SwiftyMobileDevice 1.7.0, ревизия `1f6e4cc614a31953bda5d1092a747cfdea90916f`.
Исходный `RequestUserData` передавался C как не удерживаемый указатель. После
отмены `AsyncThrowingStream` Swift мог освободить объект до завершения receiver.
Патч удерживает все callback contexts в клиенте до возврата
`instproxy_client_free`, а сам клиент — до выхода из async метода.
В [исходниках libimobiledevice](https://github.com/libimobiledevice/libimobiledevice/blob/1.3.0/src/installation_proxy.c)
этот вызов дожидается receiver thread; один terminal status такой гарантии не даёт.

После cancel/terminal новые callbacks не публикуют progress; отмена бросает
`CancellationError`, даже если stream завершился нормально. Во внутреннем browse
callback используется отдельный decoder, чтобы registry не удерживал свой
клиент через цикл. Немедленная C-ошибка browse теперь проверяется.

Registry ограничен **64 попытками callback-команд на клиент**, включая ошибки
запуска: затем `requestLimitReached` до вызова C. Для следующей задачи нужно
открыть новый installation_proxy client. Это консервативная граница памяти до
появления отдельного API подтверждённой остановки receiver; terminal/cancel
не освобождают context досрочно. Synchronous lookup не расходует этот бюджет.

`build-apple-bridge.sh` сначала разрешает зависимости по lockfile, затем
`scripts/apply-bridge-patches.py` сверяет upstream SHA, checksum патча и точные
исходные/результирующие bytes из `manifest.json`. Повторный запуск идемпотентен;
изменённые исходники не перезаписываются. После сборки проверка повторяется.

Проверка после сборки:

```sh
python3 scripts/test-bridge-patches.py
cd bridge
swift test --only-use-versions-from-resolved-file -j 4
# Проверка памяти без неиспользуемого XCTest runner (тесты на Swift Testing):
swift test --only-use-versions-from-resolved-file --disable-xctest --sanitize=address -j 4
```

Linux C fixture подменяет только тестовые symbols `instproxy_*`: вызывает поздние
callbacks, в том числе из pthread внутри client_free до join. Weak references
проверяют удержание и освобождение контекста, browse — отсутствие цикла.
В исполняемый bridge fixture не входит; в нём остаётся системная C-библиотека.
Проверки не устанавливают приложения и не обращаются к устройству/аккаунту.
Обычный прогон и AddressSanitizer с включённой проверкой утечек прошли.
Пустой XCTest runner Swift 6.4 отдельно сообщает 432 байта утечек внутри XCTMain;
`--disable-xctest` исключает этот runner, обе используемые Swift Testing suites
продолжают выполняться. Leak detection не отключается.
Остановка зависшего native receiver, stage deadlines и Windows runtime остаются
отдельными незакрытыми частями X1.07/X1.18.
