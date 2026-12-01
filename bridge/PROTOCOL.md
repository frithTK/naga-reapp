# Naga Apple Bridge: протокол 1

Состояние на 2026-10-13: рабочая Linux-диагностика. `naga-core` запускает один
`naga-apple-bridge` и сохраняет его stdin/stdout открытыми. Flutter обращается
только к ядру. Исходники XKit закреплены в `Package.swift`, все зависимости —
в `Package.resolved`. Сейчас Swift 6.4.x и системный стек libimobiledevice.

## Кадры

UTF-8 JSON, один объект на строку, конец LF. Порядок ключей не имеет значения.
Запрос не больше 16 KiB без LF. Ответ меньше 1 MiB без LF. Пустые строки
игнорируются; незавершённая строка при EOF отбрасывается. Слишком длинный запрос
отбрасывается до LF с безопасной ошибкой, следующий кадр снова разбирается.
Повреждённый или слишком длинный ответ завершает сессию в Go.

```json
{"id":1,"method":"bridge.ping","params":{}}
{"id":1,"ok":true,"result":{"protocol_version":1,"upstream_revision":"d802c719e43fb2d66a7c7879f7dff75bfdd96a27","capabilities":{"device_probe":true,"install":false,"upgrade":false,"device_events":false,"developer_auth":false,"sms":false,"sign":false,"local_anisette":false}}}
{"id":2,"ok":false,"error":{"code":"DEVICE_LOCKED","message":"разблокируйте телефон"}}
```

`id`: целое от 0 до 2^53−1 или непустая ASCII-строка до 128 байт из букв,
цифр, `_` и `-`. Go использует возрастающие числа и не переиспользует их при
restart. `params`: объект, null или отсутствует. `method`: непустая строка
до 128 UTF-8 байт. Неверный запрос получает `id:null`, без отражения его текста.
Один `id` принадлежит одному вызову: это корреляция ответа, а не идентификатор
операции и не ключ идемпотентности. Ответы могут приходить вне порядка.
Не помещать секреты или идентификаторы устройств/аккаунтов в `id`.

Go выполняет `bridge.ping` перед первым рабочим вызовом и проверяет версию
протокола и закреплённый upstream SHA. Ядро включает только поддержанные им
capabilities, сейчас это `device_probe`.
Неизвестный или недоступный бинарник выключает capabilities. Поиск: явный
`--apple-bridge`, затем `NAGA_APPLE_BRIDGE`, затем файл рядом с корнем бандла
или в `tools/bin`. На Windows имя с `.exe`; запуск Windows bridge пока запрещён.
PATH не используется. Неверный явный путь не заменяется найденным в бандле.

## Методы текущего среза

| Go → Swift | Flutter/диагностика → Go | Результат |
| --- | --- | --- |
| `bridge.ping` | `bridge.ping` | Версия, закреплённый upstream, capabilities; Go добавляет `available` и безопасную ошибку при недоступности |
| `device.probe` | `bridge.deviceProbe` | `transport:"usb"`, `handshake:true`, `afc:true`, `installation_proxy:true` |

`device.probe` проверяет ровно один подключённый по USB телефон. Несколько
телефонов дают `DEVICE_SELECTION_REQUIRED`; ни один — `DEVICE_NOT_FOUND`.
Открываются сервисы, приложения не устанавливаются. UDID/DSID, имя телефона,
учётка и сырой native error не возвращаются. Состояние телефона не сохраняется.
`install.start` продолжает пользоваться go-ios; доступ к сервису не включает
capability установки автоматически.

## Владение и отмена

Swift допускает до 16 параллельных worker. Reader продолжает принимать кадры,
writer сериализует ответы. При EOF все worker получают отмену. Блокирующая
native-функция может её не заметить; Go после EOF ждёт 1 секунду, затем
уничтожает группу процесса Linux. Ядро использует SIGKILL parent-death для
bridge. Полная гарантия для будущих native потомков и Windows Job Object ещё
не проверена, задача X1.07 остаётся открытой.

Go допускает до 64 pending запросов и столько же элементов в writer/event
очередях. Отдельный caller deadline удаляет pending request; поздний ответ
игнорируется. Deadline не означает отмену удалённой операции и не запускает
повтор с побочным эффектом. Handshake: 5 секунд, read-only probe в ядре:
30 секунд. Новый вызов после падения может явно вызвать `Start`, создавая новую
generation. EOF старой generation не закрывает новую сессию.

С 2026-10-14 сборка применяет проверенный патч SwiftyMobileDevice 1.7.0:
callback userData удерживается до возврата `instproxy_client_free`, включая
поздние callbacks после cancel/terminal. Swift-отмена не сообщает успех и не
доказывает отмену эффекта на устройстве. Детали и ограничение 64 callback-команд
на один service client — в [patches/README.md](patches/README.md).
Это подготовка X1.18: native install ещё не включён, stage/user-wait deadlines
и остановка зависшего C-кода остаются открытыми.

До реализации задач `job_id` и `auth_attempt_id` не создаются и не принимаются.
Будущий `job_id` связывает begin/status/cancel и durable intent; будущий
`auth_attempt_id` связывает challenge/submitCode/cancel одного входа. Их
жизненный цикл будет описан перед включением install/developer_auth.

## Ошибки и события

Ошибка содержит только код и фиксированное сообщение. Известные коды:
`BRIDGE_INVALID_REQUEST`, `BRIDGE_UNKNOWN_METHOD`, `BRIDGE_BUSY`,
`BRIDGE_INTERNAL`, `CANCELLED`, `DEVICE_NOT_FOUND`, `DEVICE_SELECTION_REQUIRED`,
`DEVICE_LOCKED`, `DEVICE_NOT_PAIRED`, `DEVICE_CONNECTION_FAILED`,
`ENV_MISSING_DEVICE_STACK`. Go игнорирует remote message/raw и строит свой
allowlist. Сбой процесса, протокола или deadline имеет собственный безопасный
код. Stderr не журналируется; bridge перенаправляет upstream stdout/stderr в
`/dev/null`, protocol writer владеет отдельным fd.

Транспорт Go резервирует кадр `{"event":"name","params":{}}`, добавляет
generation и завершает сессию при переполнении очереди (`BRIDGE_BACKPRESSURE`).
Текущий Swift bridge событий не выпускает (`device_events:false`); ядро не
передаёт эту очередь в GUI. Coalescing progress, terminal events, status/cancel
и сохранение задач пока не реализованы. Это незавершённая часть X1.01–02/08/17,
а не готовый контракт долгих операций.

## Проверка

```sh
bash scripts/build-apple-bridge.sh
python3 scripts/test-apple-bridge.py
python3 scripts/test-apple-bridge.py --probe-device
# После сборки Go core — та же диагностика через его RPC:
python3 scripts/test-apple-bridge.py --probe-device --core-binary /absolute/path/to/naga-core
```

Последняя команда только читает состояние; ей нужен доступ к USBMux-сокету.
Для разработки: `NAGA_APPLE_BRIDGE=/absolute/path/to/bridge/.build/debug/naga-apple-bridge`.
Релизное включение Swift runtime и native библиотек в архив выполняется на M7,
текущий build script не меняет Linux/Windows установщики.
