# Restore — установка удалённых из App Store приложений на iPhone/iPad

## 1. Идея проекта

**Restore** — desktop-приложение для Windows и macOS, позволяющее пользователю устанавливать на iPhone/iPad приложения, которые больше недоступны в публичном App Store, но всё ещё доступны для загрузки через инфраструктуру Apple для соответствующего Apple Account.

Основная идея:

> Сделать технически сложный процесс получения и восстановления IPA максимально простым: пользователь подключает iPhone, выбирает приложение и нажимает «Установить».

Проект не должен требовать:

- jailbreak;
- Developer Mode;
- ручной работы с IPA;
- Xcode;
- самостоятельного ввода команд;
- ручной установки сертификатов;
- собственного сервера с пиратским архивом IPA.

Основная работа выполняется локально на компьютере пользователя.

---

# 2. Главный пользовательский сценарий

```text
Запуск Restore
      ↓
Подключение iPhone по USB
      ↓
Определение устройства
      ↓
Trust this computer
      ↓
Авторизация Apple Account
      ↓
Каталог приложений
      ↓
Выбор приложения
      ↓
Проверка доступности
      ↓
Выбор доступной версии
      ↓
Загрузка IPA с инфраструктуры Apple
      ↓
Установка на iPhone
      ↓
Готово
```

В идеальном сценарии от пользователя требуется только:

1. подключить iPhone;
2. разблокировать его;
3. подтвердить доверие компьютеру;
4. авторизоваться в Apple Account;
5. выбрать приложение;
6. нажать **«Установить»**.

---

# 3. Что именно делает Restore

Restore представляет собой оболочку над несколькими процессами.

### Apple

Отвечает за:

- авторизацию Apple Account;
- проверку доступности приложения;
- entitlement/purchase history;
- выдачу доступного IPA;
- доступные версии приложения.

### Restore Core

Отвечает за:

- взаимодействие с Apple;
- загрузку IPA;
- управление локальной библиотекой;
- определение подключённых устройств;
- установку приложения;
- диагностику ошибок.

### Restore UI

Отвечает за:

- каталог;
- поиск;
- выбор версии;
- отображение устройства;
- процесс установки;
- понятные сообщения об ошибках.

---

# 4. Основной принцип архитектуры

Apple Account пользователя **не должен проходить через backend Restore**.

```text
              RESTORE BACKEND

        каталог / лицензии / версии
                    ▲
                    │
                    │
┌───────────────────┴───────────────────┐
│                                      │
│          RESTORE DESKTOP             │
│                                      │
│  Flutter UI                          │
│       │                              │
│       ▼                              │
│    Go Core                           │
│       │                              │
└───────┼──────────────────────────────┘
        │
        │ локальная авторизация
        ▼
      APPLE
        │
        ▼
       IPA
        │
        ▼
    COMPUTER
        │
       USB
        ▼
      iPHONE
```

На сервер Restore не должны отправляться:

- пароль Apple Account;
- коды 2FA;
- authentication cookies/tokens;
- IPA пользователя;
- содержимое iPhone.

---

# 5. Технологический стек

## Desktop

### UI

**Flutter**

Целевые платформы:

- Windows 10/11;
- macOS Intel;
- macOS Apple Silicon.

Linux можно добавить позднее как техническую/экспериментальную платформу.

---

## Core

**Go**

Core запускается локально и предоставляет Flutter API.

Например:

```text
Flutter
   │
   │ local IPC
   ▼
restore-core
```

Варианты IPC:

- localhost HTTP API;
- Unix Socket / Named Pipe;
- FFI.

Для MVP проще всего:

```text
127.0.0.1:<random_port>
```

с одноразовым локальным токеном.

---

# 6. Базовые компоненты

Предварительно исследовать возможность использования:

### ipatool

Для:

- Apple Account authentication;
- поиска приложений;
- получения metadata;
- загрузки IPA.

### go-ios

Для:

- обнаружения iPhone/iPad;
- pairing;
- получения информации об устройстве;
- установки IPA;
- отслеживания состояния устройства.

Важно: перед коммерческим релизом отдельно проверить актуальные лицензии всех зависимостей и допустимость выбранного способа распространения.

---

# 7. Структура проекта

```text
restore/
│
├── client/
│   └── Flutter application
│
├── core/
│   ├── apple/
│   ├── apps/
│   ├── devices/
│   ├── downloader/
│   ├── installer/
│   ├── ipa/
│   ├── diagnostics/
│   └── storage/
│
├── backend/
│   ├── catalog/
│   ├── compatibility/
│   ├── auth/
│   ├── licenses/
│   └── payments/
│
└── docs/
```

---

# 8. Restore Core

Это главный компонент проекта.

## Device Manager

Функции:

```text
device.list()
device.info()
device.pair()
device.watch()
```

Получаем:

- название устройства;
- модель;
- iOS;
- UDID;
- connection status;
- pairing status.

UI:

```text
┌──────────────────────────────┐
│ 📱 iPhone 17 Pro            │
│                              │
│ iOS 26.1                    │
│ USB                         │
│                              │
│ ● Подключён                 │
└──────────────────────────────┘
```

---

# 9. Apple Account Manager

Функции:

```text
apple.login()
apple.verify2FA()
apple.session()
apple.logout()
```

Сценарий:

```text
Apple Account
      ↓
password
      ↓
2FA
      ↓
local session
```

Сессию желательно хранить в системном защищённом хранилище:

### Windows

Credential Manager / DPAPI.

### macOS

Keychain.

Никогда не хранить пароль обычным текстом.

---

# 10. App Store Manager

Функции:

```text
apps.search()
apps.lookup()
apps.checkOwnership()
apps.getVersions()
apps.download()
```

Приложение идентифицируется прежде всего через:

```text
Adam ID / App Store ID
Bundle ID
```

---

# 11. Каталог Restore

Главный экран:

```text
Restore

[ 🔎 Найти приложение ]

Популярные

┌──────────┐ ┌──────────┐
│ App A    │ │ App B    │
│          │ │          │
│ Установ. │ │ Установ. │
└──────────┘ └──────────┘
```

Категории:

```text
Все
Банки
Финансы
Социальные сети
Сервисы
Медиа
Другое
```

---

# 12. Карточка приложения

Пример:

```text
Название приложения

Последняя проверка:
18 сентября 2026

Совместимость:

iOS 18      ✓
iOS 26      ✓
iOS 27      ?

Push         ✓
Face ID      ✓
Deep Links   ✓

Доступные версии:

8.1.2
8.1.1
8.0.4

        [ Установить ]
```

Статусы должны основываться на проверяемых данных/тестировании, а не обещаться автоматически.

---

# 13. Установка по ссылке

Пользователь может вставить:

```text
https://apps.apple.com/.../id123456789
```

Restore извлекает:

```text
123456789
```

и выполняет lookup.

Также предусмотреть ручной ввод App Store ID.

---

# 14. Процесс установки

После нажатия:

**Установить**

запускается state machine:

```text
CHECK_DEVICE
      ↓
CHECK_PAIRING
      ↓
CHECK_ACCOUNT
      ↓
CHECK_APP
      ↓
CHECK_OWNERSHIP
      ↓
GET_VERSION
      ↓
DOWNLOAD
      ↓
VERIFY_IPA
      ↓
INSTALL
      ↓
VERIFY_INSTALLATION
      ↓
DONE
```

Это лучше делать именно как state machine, а не как одну огромную функцию.

---

# 15. UI установки

Пользователь не должен видеть:

```text
ERROR LOCKDOWN_E_MUX
```

Вместо этого:

```text
Устанавливаем приложение

✓ iPhone подключён
✓ Apple Account подтверждён
✓ Приложение найдено
✓ IPA загружен

● Устанавливаем на iPhone...

████████████████░░░ 82%
```

После:

```text
✓ Готово

Приложение установлено на ваш iPhone.

[Открыть каталог]
```

---

# 16. Error Translator

Очень важная часть продукта.

Core может получить:

```text
DEVICE_LOCKED
PAIRING_REQUIRED
ACCOUNT_AUTH_FAILED
APP_NOT_OWNED
APP_UNAVAILABLE
VERSION_UNAVAILABLE
IOS_INCOMPATIBLE
DOWNLOAD_FAILED
INSTALL_FAILED
```

UI преобразует их.

Например:

### DEVICE_LOCKED

```text
Разблокируйте iPhone

Для продолжения разблокируйте устройство
и не отключайте кабель.
```

### PAIRING_REQUIRED

```text
Подтвердите доверие

На iPhone появилось сообщение
«Доверять этому компьютеру?».

Нажмите «Доверять».
```

### APP_NOT_OWNED

```text
Приложение недоступно для этого Apple Account

Apple не разрешила загрузку приложения
для текущего аккаунта.
```

---

# 17. Предварительная диагностика

До установки Restore должен проверить окружение.

```text
Диагностика

✓ iPhone найден
✓ USB работает
✓ Pairing работает
✓ необходимые компоненты установлены
✓ Apple Account активен
✓ доступ к Apple работает
```

На Windows особенно важно автоматически диагностировать необходимые драйверы/службы взаимодействия с устройствами Apple.

---

# 18. Локальная IPA-библиотека

После загрузки IPA можно предложить:

```text
Настройки
→ Хранить загруженные приложения
```

Структура:

```text
Library/

com.example.app/
    8.1.2.ipa
    metadata.json
```

Пользователь сможет:

```text
Моя библиотека

App A
8.1.2
420 MB

[Установить]
[Удалить файл]
```

При проектировании этой функции отдельно проверить правовые и технические ограничения на хранение/повторное использование защищённых App Store-пакетов.

---

# 19. Backend

Для первого прототипа backend **вообще не обязателен**.

Позже:

```text
api.restore.example
```

Backend отвечает только за сервисные функции.

---

# 20. Что хранит backend

```text
apps
app_versions
compatibility_reports
recommendations
users
licenses
payments
client_versions
```

---

# 21. Чего backend НЕ хранит

Принципиально:

```text
❌ Apple Account password
❌ Apple 2FA
❌ Apple auth session
❌ пользовательские IPA
```

---

# 22. Модель каталога

```json
{
  "id": "example-bank",
  "name": "Example Bank",
  "app_store_id": "123456789",
  "bundle_id": "com.example.bank",
  "category": "finance",
  "recommended_version": "8.1.2",
  "compatibility": {
    "ios_18": "working",
    "ios_26": "working",
    "ios_27": "unknown"
  }
}
```

---

# 23. Compatibility Database

Это может стать одним из главных преимуществ Restore.

Пользователь должен видеть не просто IPA, а:

> Какая версия реально работает на моей iOS?

Например:

```text
App A

8.4.0
iOS 26
⚠ запускается, но требует обновления

8.1.2
iOS 26
✓ работает

7.9.4
iOS 26
⚠ проблемы с авторизацией
```

---

# 24. Автоматический подбор версии

В перспективе:

```text
iPhone
iOS 26.3
   ↓

Restore Compatibility DB
   ↓

App A
   ↓

Recommended:
8.1.2
```

Пользователь вообще не выбирает версию.

Просто:

```text
[Установить рекомендуемую]
```

А для продвинутых пользователей:

```text
Другие версии →
```

---

# 25. Telemetry

Только с прозрачным согласием пользователя.

Можно собирать обезличенные технические события:

```text
app_id
app_version
ios_version
device_model
install_success
error_code
restore_version
```

Не собирать:

```text
Apple Account
UDID
пароли
2FA
IPA
```

Это позволит автоматически видеть:

```text
App A 8.1.2
iOS 26.3

124 установки
119 успешных

96% success
```

---

# 26. MVP 0 — Proof of Concept

**Цель:** вообще забыть про красивый интерфейс.

Нужно доказать:

```text
Apple Account
      ↓
получение приложения
      ↓
IPA
      ↓
USB
      ↓
iPhone
      ↓
приложение запускается
```

CLI:

```text
restore login

restore device

restore download 123456789

restore install app.ipa
```

Если этот этап работает стабильно — фундамент проекта существует.

---

# 27. MVP 1 — Desktop Prototype

Добавляем Flutter.

Функции:

- обнаружение iPhone;
- Apple Account login;
- 2FA;
- ввод App Store URL/ID;
- проверка приложения;
- загрузка;
- установка;
- progress;
- нормальные ошибки.

Без:

- аккаунта Restore;
- оплаты;
- большого каталога;
- аналитики.

---

# 28. MVP 2 — Каталог

Добавить backend.

```text
Главная
Каталог
Поиск
Карточка приложения
Совместимость
Установка
```

Backend предоставляет:

```text
GET /apps
GET /apps/{id}
GET /apps/{id}/versions
GET /compatibility
```

---

# 29. MVP 3 — One-click Restore

Цель:

> Пользователь вообще не должен понимать, что такое IPA.

Он видит:

```text
Ваш iPhone

iPhone 17 Pro
iOS 26.3

        ↓

App A

✓ Совместимо

[ Установить ]
```

Всё остальное выполняется автоматически.

---

# 30. MVP 4 — Коммерческий продукт

Добавить:

- аккаунты Restore;
- лицензирование;
- платежи;
- подписку;
- автоматические обновления клиента;
- crash reporting;
- telemetry;
- compatibility database;
- поддержку пользователей.

---

# 31. Возможная монетизация

Вариант №1:

```text
Одна установка

99–199 ₽
```

Вариант №2:

```text
Restore Pro

199–299 ₽ / месяц

✓ неограниченные установки
✓ библиотека
✓ выбор версий
✓ автоматический подбор
```

Вариант №3:

```text
Lifetime

990–1990 ₽
```

Цены здесь — продуктовые гипотезы, а не рекомендация по рынку.

---

# 32. Что НЕ стоит делать

Не строить сервис вокруг собственного огромного:

```text
IPA Archive
```

если приложение можно получать непосредственно через инфраструктуру Apple для аккаунта пользователя.

Это создаёт дополнительные:

- расходы;
- вопросы безопасности;
- вопросы лицензирования;
- юридические риски;
- проблемы актуальности файлов.

---

# 33. Security Model

Главное правило:

> Apple Account взаимодействует с Apple локально.

Архитектура:

```text
Apple Account
     │
     ▼
Restore Core
     │
     ▼
Apple
```

НЕ:

```text
Apple Account
     │
     ▼
Restore Server
     │
     ▼
Apple
```

---

# 34. Privacy

В приложении прямо объяснить:

```text
Ваш Apple Account используется только
локально для связи с сервисами Apple.

Restore не получает и не хранит ваш пароль.
```

И архитектура действительно должна соответствовать этому утверждению.

---

# 35. Обновление Core

Поскольку используемые механизмы Apple могут меняться, Core необходимо сделать модульным.

```text
AppleProvider

interface {
    Login()
    Search()
    GetVersions()
    Download()
}
```

Тогда при изменении механизма Apple заменяется:

```text
apple/provider_v1
```

на:

```text
apple/provider_v2
```

без переписывания UI.

---

# 36. Абстракция Device Provider

Аналогично:

```text
DeviceProvider

ListDevices()
Pair()
GetInfo()
Install()
VerifyInstallation()
```

Сегодня внутри может использоваться один инструмент, завтра другой.

Flutter ничего об этом знать не должен.

---

# 37. Главные технические риски

## №1 — Apple меняет внутренние API

Поэтому Apple integration должна быть изолированным модулем.

## №2 — приложение нельзя получить

Нельзя обещать:

> «Установим любое удалённое приложение».

Правильнее:

> «Restore проверит, доступно ли приложение для вашего Apple Account».

## №3 — конкретная версия исчезает

Compatibility DB должна различать:

```text
WORKING
BROKEN
UNKNOWN
UNAVAILABLE
```

## №4 — Windows USB stack

Нужно много тестировать:

- разные версии Windows;
- драйверы Apple;
- USB-A;
- USB-C;
- разные iPhone;
- pairing;
- переподключение.

## №5 — изменение iOS

Тестировать минимум:

```text
iOS 18
iOS 26
iOS 27
```

по мере актуальности этих веток.

---

# 38. Главная ценность продукта

Технология загрузки IPA сама по себе не является продуктом.

Продукт — это:

```text
сложный технический процесс

            ↓

        одна кнопка
```

Пользователь не должен знать слова:

- IPA;
- FairPlay;
- Bundle ID;
- Adam ID;
- pairing;
- lockdown;
- AFC;
- Developer Mode.

Он должен знать только:

```text
Подключить iPhone

→ выбрать приложение

→ Установить
```

---

# 39. Отличия от универсального iPhone Manager

Не пытаться сделать аналог всего iMazing.

Restore должен специализироваться на одной задаче:

> Восстановление недоступных в публичном App Store приложений, которые Apple позволяет получить соответствующему аккаунту.

Не нужны на старте:

- фотографии;
- музыка;
- сообщения;
- контакты;
- backup manager;
- файловый менеджер;
- миграция iPhone.

Это сильно уменьшает объём разработки.

---

# 40. Roadmap

```text
PHASE 0
Исследование
↓
Проверить ipatool
Проверить device stack
Проверить Apple auth
Проверить получение IPA
Проверить установку


PHASE 1
CLI PoC
↓
device
login
lookup
download
install


PHASE 2
Flutter MVP
↓
GUI
device detection
login
2FA
install progress
error handling


PHASE 3
Catalog
↓
backend
apps
metadata
compatibility


PHASE 4
One Click
↓
automatic version selection
diagnostics
self-healing
automatic dependencies


PHASE 5
Production
↓
payments
licenses
updates
telemetry
support


PHASE 6
Scale
↓
compatibility database
community reports
automatic testing
additional platforms
```

---

# 41. Первый технический milestone

Не начинать с дизайна.

Первый milestone должен звучать так:

> На чистом компьютере подключить реальный iPhone и одной CLI-командой получить разрешённое Apple Account приложение из инфраструктуры Apple и установить его на устройство.

Например:

```text
restore install 123456789
```

А внутри:

```text
Detect device
      ↓
Check pairing
      ↓
Check authentication
      ↓
Lookup app
      ↓
Check availability
      ↓
Download
      ↓
Install
      ↓
Verify
```

Результат:

```text
Device:
iPhone 17 Pro
iOS 26.3

Application:
Example App
8.1.2

Downloading...
100%

Installing...
100%

✓ Successfully installed
```

**Только после успешного PoC имеет смысл инвестировать время в полноценный интерфейс, каталог, backend и монетизацию.**

---

# 42. Конечная концепция

Restore должен ощущаться не как инструмент разработчика:

```text
ipatool + go-ios + IPA manager
```

а как обычный consumer-продукт:

```text
┌───────────────────────────────────┐
│             Restore               │
│                                   │
│ 📱 iPhone 17 Pro                  │
│    iOS 26.3                       │
│    ● Подключён                    │
│                                   │
│ 🔎 Найти приложение               │
│                                   │
│ Ваши приложения                   │
│                                   │
│ [App A]       [Установить]        │
│ [App B]       [Установить]        │
│ [App C]       [Установить]        │
│                                   │
└───────────────────────────────────┘
```

## Формула продукта

**Apple infrastructure + локальный Restore Core + понятный каталог + база совместимости + one-click UX.**

Главная инженерная задача проекта — не изобрести новый способ установки приложений, а надёжно обернуть существующие механизмы в продукт, которым сможет пользоваться человек без технических знаний.