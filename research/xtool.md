# xtool — источники для установки и подписи с Linux

Дата разбора: 2026-10-13. Пользователь сообщил, что xtool уже помог получить
работающую установку приложения с Linux. Этот разбор фиксирует устройство
текущего upstream; повторная установка на телефон здесь не выполнялась.

Изучена ветка `main`, коммит
[`d802c719e43fb2d66a7c7879f7dff75bfdd96a27`](https://github.com/xtool-org/xtool/tree/d802c719e43fb2d66a7c7879f7dff75bfdd96a27)
от 2026-10-06. Зависимости сверены с `Package.resolved`: SwiftyMobileDevice
1.7.0, xtool-core 1.5.0, zsign 1.9.0, xadi 0.4.2. Для SwiftyMobileDevice и zsign
прочитаны исходники соответствующих тегов.

## Два разных установочных пути

| Путь xtool | Поведение | Применимость к Naga Reapp |
| --- | --- | --- |
| CLI `xtool install` → `IntegratedInstaller` | Читает сохранённую developer-сессию, распаковывает приложение, готовит устройство, вызывает подпись, упаковывает и устанавливает | Кандидат для отдельной функции «Подписать и поставить» |
| XKit `AppInstaller` → `IPAUploader` → `IPAInstaller` | Передаёт уже готовый IPA через AFC и вызывает `installation_proxy`; собственная переподпись в этом пути отсутствует | Источник для обычной установки IPA с сохранением его подписи |

Источники:
[InstallCommand.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XToolSupport/InstallCommand.swift),
[IntegratedInstaller.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Integration/IntegratedInstaller.swift),
[AppInstaller.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Installation/AppInstaller.swift),
[IPAUploader.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Installation/IPAUploader.swift),
[IPAInstaller.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Installation/IPAInstaller.swift).

Подмена нашего `ios install` командой `xtool install` изменит смысл обычной
установки. `AutoSigner` переписывает `CFBundleIdentifier`, вставляет новый
`embedded.mobileprovision` и подписывает приложение сертификатом разработчика.
Идентификаторы получают префикс `XTL-…`.
Источники: [AutoSigner.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Signer/AutoSigner.swift),
[ProvisioningIdentifiers.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Utilities/ProvisioningIdentifiers.swift).

## Что полезно для текущего ядра

- **Последовательность установки.** `AppInstaller` открывает клиент
  `installation_proxy` до передачи IPA: авторы отмечают сбои при позднем
  открытии. После передачи временный файл на телефоне удаляется через `defer`.
  Наш аналог — `core/devices/install.go`, сейчас делегирующий эти действия go-ios.
- **Прогресс и ошибки.** SwiftyMobileDevice возвращает стадию, долю выполнения,
  имя ошибки, числовой код и описание. Есть отдельные состояния несовместимой
  iOS, неподдерживаемого семейства, неверной архитектуры и проверки приложения.
  Это ориентир для `core/errors/device_map.go` и события `install.progress`.
- **Install и Upgrade.** Низкий уровень имеет аргумент `upgrade`, который выбирает
  `instproxy_upgrade` вместо `instproxy_install`. Однако XKit `IPAInstaller`
  вызывает обычную установку. Наличие API само по себе не доказывает сохранность
  данных при обновлении; нужен отдельный прогон того же bundle ID на телефоне.
- **Доверие и разблокировка.** `IntegratedInstaller.performWithRecovery`
  различает ожидающий ответ на диалог доверия и заблокированный телефон,
  обновляет сообщение и повторяет handshake с поддержкой отмены. Полезная модель
  для состояния окна вместо немедленной общей ошибки.
- **USB и Wi-Fi.** `ConnectionManager` хранит тип соединения и получает события
  подключения/отключения через подписку USBMux. `ConnectionOptions` позволяет
  явно выбирать устройство и транспорт. У нас уже есть сетевой мост и опрос
  устройств; подписка — возможное направление развития.

Источники:
[InstallationProxyClient.swift, SwiftyMobileDevice 1.7.0](https://github.com/xtool-org/SwiftyMobileDevice/blob/1f6e4cc614a31953bda5d1092a747cfdea90916f/Sources/SwiftyMobileDevice/Device/Lockdown/Clients/InstallationProxyClient.swift),
[ConnectionManager.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Installation/ConnectionManager.swift),
[ConnectionOptions.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XToolSupport/ConnectionOptions.swift).

## Подпись и вход: отдельная линия исследования

XKit содержит регистрацию устройства, получение сертификата, регистрацию App ID,
создание профиля и подпись через zsign. Это конкретный источник для плана 12 в
`docs/07-Планы функций.md`; подключение этой функции требует отдельной задачи.
Для бесплатной команды замена сертификатов может отзывать существующие
сертификаты, поэтому CLI спрашивает подтверждение. При переносе в GUI нужно
сохранить этот смысл. Источник:
[DeveloperServicesFetchCertificateOperation.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/DeveloperServices/Certificates/DeveloperServicesFetchCertificateOperation.swift).

GrandSlam/SRP, Anisette и двухфакторный вход реализованы своим кодом. В 2FA есть
ветки доверенного устройства и SMS, причём SMS пока использует фиксированный
идентификатор номера `1`. На Linux `XADIProvider` получает ADI-библиотеки из
официального Apple Music APK. Это источник для изучения GSA, но изученный login
получает именно `com.apple.gs.xcode.auth` для Developer Services. Пригодность
такой сессии для MZFinance, списка покупок или `redownloadProduct` не доказана.

Источники:
[DeveloperServicesLoginManager.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/DeveloperServices/DeveloperServicesLoginManager.swift),
[GrandSlamTwoFactorAuthenticateOperation.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/GrandSlam/Operations/GrandSlamTwoFactorAuthenticateOperation.swift),
[XADIProvider.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/GrandSlam/Anisette/XADIProvider.swift).

В изученном пути подписи не обнаружено расшифровки магазинного исполняемого файла.
zsign распознаёт `LC_ENCRYPTION_INFO` и `cryptid`, но успешная установка своего
development-приложения не подтверждает работоспособность зашифрованного IPA после
переподписи. Источник: [archo.cpp, zsign 1.9.0](https://github.com/xtool-org/zsign/blob/f6158be9e62a5ce2a53d72b1a6d880880da956c8/src/archo.cpp).

## Практические границы интеграции

XKit — Swift-библиотека поверх SwiftyMobileDevice и libimobiledevice. Для нашего
Go-ядра возможен отдельный небольшой Swift-процесс с NDJSON, если понадобится
именно этот установочный backend. Прямое использование CLI потребует адаптации:
его сообщения предназначены для человека, часть сценариев интерактивна, вывод
устройств содержит их идентификаторы. Встроенного JSON-протокола в изученных
командах нет.

Официальная инструкция описывает Windows через WSL и USB-проброс/ретрансляцию
usbmuxd. Release workflow собирает Linux AppImage и macOS app, поэтому готовой
нативной Windows-заменой нашему `ios.exe` этот путь не является.
Источники: [Installation-Linux.md](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Documentation/xtool.docc/Installation-Linux.md),
[release.yml](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/.github/workflows/release.yml).

Текущий разбор не меняет цепочку Naga Reapp `ipatool-rs → IPA → go-ios` и не
подключает developer-авторизацию, подпись или новые магазинные запросы.

План внедрения всех четырёх направлений по просьбе пользователя:
[docs/08-План внедрения xtool.md](../docs/08-План%20внедрения%20xtool.md).
