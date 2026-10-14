# Проверка плана внедрения xtool

Дата: 2026-10-13. Проверены документы 08 и 09, текущие Go/Flutter-потоки,
закреплённые исходники xtool/SwiftyMobileDevice/zsign, upstream go-ios v1.3.2
и ideviceinstaller. Это проверка плана и кода источников; новые установки,
GSA-вход и Windows-сборка в этом проходе не выполнялись.

## Найденные ошибки и исправления

| Приоритет | Пробел | Изменение плана |
| --- | --- | --- |
| Высокий | Extensions описаны как снятие Swift-фильтра, но zsign 1.9.0 использует только `entitlements[0]` | X0.11 и X5.16: ранний probe и отдельный C++-патч; X5.10 зависит от них |
| Высокий | После restart обещано восстановление job, но предусмотрен лишь registry в памяти | X1.17: защищённый durable journal, intent до эффекта, interrupted и сверка после crash |
| Высокий | Повтор job ID и потерянный RPC-ответ не определены; timeout мог оставить работающий install | X1.08–09: дедупликация, `install.begin` для нового окна, старый `install.start` сохранён; per-method/stage deadlines |
| Высокий | Не описано время жизни C-callback userData при отмене async ожидания | X1.18/X2.08: отдельный native lifetime-контракт и тест позднего callback; Task.cancel не равен прекращению device-команды |
| Высокий | Ключ сохранялся после remote создания сертификата; при crash мог остаться сертификат без ключа | X1.14/X5.07–08: постоянный storage до изменений, ключ/intent до CSR, remote reconciliation; отзыв только конкретного одобренного набора |
| Высокий | App ID upsert в закреплённом upstream ищет исходный ID, но сравнивает с итоговым префиксным ID; повтор может снова создать существующий identifier | X5.09: поиск по signed ID и тест двух provisioning без повторного создания |
| Средний | Действующая установка go-ios принята за доказательство маршрута XKit | X0.12/X2.13: go-ios v1.3.2 использует zipconduit; AFC/installation_proxy и store options проходят собственную приёмку |
| Средний | Device presence зависел от получения имени, `paired` игнорировался | X3.01: raw presence независимо от metadata/handshake, paired обновляет данные, ошибка телефона не скрывает остальные |
| Средний | Connection WeakPool сохраняет неудачный pending task | X3.11: удаление failed/cancelled entry и failure → trust/unlock → success без restart |
| Средний | План полагается на ZIP-операции, отсутствующие в библиотечном XKit без CLI-компонента | X5.03: свой Go ZIP-адаптер; AutoSigner работает с проверенным staging, упаковка сохраняет symlinks и permissions |
| Средний | «Атомарно сохранить IPA и JSON» не задаёт транзакцию двух файлов | X5.11–12: pending generation, последний commit manifest, crash recovery и сохранение прежнего готового файла |
| Средний | Повторная подпись не закрепляла ID, app groups и режим upgrade | X5.04/10/14: стабильный mapping account/team, отдельная проверка групп и вложенных подписей |
| Средний | Linux-выпуск формально зависел от M6, несмотря на заявленный отдельный Linux-результат | X7.09: Linux M1–M5 → Linux M7; Windows требует M6; непроверенные capabilities не заявляются |
| Средний | Общие сроки складывали обычную разработку с неограниченным исследованием ABI/Anisette | Суммарная оценка снята; этапы переоцениваются после probe и M1 |
| Средний | Отмена очереди описана через ctx, но текущий Serial ждёт Mutex.Lock до проверки контекста | X1.06: cancellable acquisition и тест queued cancel при занятой предыдущей операции |

Признаки возможных native lifetime-проблем выявлены по исходникам, но crash/UAF
натурно не воспроизводились. Также не доказано, что конкретной актуальной iOS
обязательно нужны все SINF/metadata options: ideviceinstaller их передаёт,
XKit поддерживает поля на низком уровне, а необходимость устанавливает probe.

## Основные свидетельства

- [zsign 1.9.0, Zupersign.cpp](https://github.com/xtool-org/zsign/blob/f6158be9e62a5ce2a53d72b1a6d880880da956c8/src/lib/Zupersign.cpp): native asset создаётся из первого элемента entitlements, несмотря на массив в ABI.
- [XKit Connection.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Installation/Connection.swift): failed task возвращается из catch, а pending entry очищается только при успехе.
- [XKit ConnectionManager.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/Installation/ConnectionManager.swift): начальный snapshot запрашивает имя каждого телефона; paired возвращается без обновления.
- [SwiftyMobileDevice InstallationProxyClient.swift](https://github.com/xtool-org/SwiftyMobileDevice/blob/1f6e4cc614a31953bda5d1092a747cfdea90916f/Sources/SwiftyMobileDevice/Device/Lockdown/Clients/InstallationProxyClient.swift): callback получает unretained userData, ожидание — через AsyncThrowingStream; также есть SINF/metadata options.
- [XKit сертификаты](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/DeveloperServices/Certificates/DeveloperServicesFetchCertificateOperation.swift): ключ создаётся перед запросом, SigningInfo сохраняется после получения сертификата.
- [XKit App ID upsert](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XKit/DeveloperServices/App%20IDs/DeveloperServicesAddAppOperation.swift): filter использует bundleID, а equality — newBundleID.
- [XToolSupport ProcessZIPCompressor.swift](https://github.com/xtool-org/xtool/blob/d802c719e43fb2d66a7c7879f7dff75bfdd96a27/Sources/XToolSupport/ProcessZIPCompressor.swift): live implementation находится в CLI-target и запускает zip/unzip; комментарий Windows содержит TODO.
- [go-ios v1.3.2 main.go](https://github.com/danielpaulus/go-ios/blob/2fb34682ef12db97c9fafdf99f1dd1d3522604ad/main.go): installApp открывает zipconduit и вызывает SendFile.
- [ideviceinstaller](https://github.com/libimobiledevice/ideviceinstaller/blob/1762d5f12fc590b48877aac644ba3bccb72f33f9/src/ideviceinstaller.c): при установке archive передаются CFBundleIdentifier, доступные SINF и iTunesMetadata.
- `app/lib/core/rpc_client.dart`: общий timeout сейчас равен 12 минутам и сам по себе операцию в ядре не отменяет.
- `core/downloads/library.go`: библиотека перечисляет `.ipa` без commit-маркера; новая транзакционная схема требует изменения reader и проверки отката.

## Что осталось неизвестным

1. Возможность нативного Windows Anisette с доступным стеком Apple и объём его ABI-порта.
2. Работа store IPA через новый AFC/installation_proxy путь на проверяемых iOS.
3. Необходимый объём исправления native signer для profiles/entitlements extensions.
4. Реальный SMS challenge и наличие подходящего тестового аккаунта.
5. Применимость developer-GSA к магазинной сессии ipatool.

Эти пункты сохранены как явные probe/критерии приёмки. Их наличие не означает
отказ от принятого объёма; полный результат считается достигнутым после проверок.

Обновлённые документы:
[08-План внедрения xtool.md](../docs/08-План%20внедрения%20xtool.md),
[09-Пошаговое внедрение xtool.md](../docs/09-Пошаговое%20внедрение%20xtool.md).
