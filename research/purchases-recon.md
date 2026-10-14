# Разведка: список покупок, MinimumOSVersion, Range Info.plist

## 8.1 Purchases

Без токена (2026-09-20) bag уже отдал рабочие ключи — это больше, чем было в
концепции. Легаси `MZStoreElements.woa/wa/purchases` по-прежнему в bag как
`dt-purchases-page`. Плюс более новый `getPurchasesSrv` на
`buy.itunes.apple.com/commerce/account/purchases`.

Скрипт: `python3 scripts/purchases-probe.py` — учётку берёт сам из
`ipatool auth info`, передавать ничего не нужно. `--cookie` остался для случая
снятого трафика, `--no-session` печатает только URL из bag.

### Прогон 2026-09-20 с живой сессией аккаунта A

Ответ «да/нет»: **нет.** Эндпоинт существует и отвечает, но сессию магазина не
принимает.

| Эндпоинт | метод | статус | тело |
| --- | --- | --- | --- |
| `commerce/account/purchases` | POST | 405 | пусто — метод неверный |
| `commerce/account/purchases` | GET | **403** | `{"status":-1,"errors":[{"code":"authentication"}]}` |
| `commerce/account/purchases/count` | GET | 403 | то же |
| `MZStoreElements.woa/wa/purchases` (se-edge) | GET и POST | 403 | пусто, `Content-Type: application/json` |
| `finance-app.itunes.apple.com/purchases` | GET | 200 | 32 КБ **HTML-оболочки** SPA, не данные |

Перебраны: заголовки `X-Dsid` / `iCloud-DSID` / `X-Token` / `X-Apple-Store-Front`,
User-Agent Configurator и iTunes, параметры `restoreMode=true&filtered=false&mode=UNHIDDEN&mt=12`,
а также **настоящая кука сессии** из `~/.ipatool/cookies.json` — все 9 значений,
включая `mz_at_ssl-<dsid>`, `mz_at0_fr` и `ampsc`. Результат не меняется.

### Что это значит

`commerce/account/purchases` живёт на другом контуре аутентификации, чем
MZFinance. Токен магазина (`passwordToken`), которым проходят `authenticate`,
`volumeStore` и `download`, для него не является удостоверением. Судя по коду
ошибки, ему нужен токен Apple ID уровня GSA/AuthKit — отдельный стек с anisette,
а не переиспользование сессии ipatool.

Отсюда три пути, по возрастанию цены:

1. **Сеять тестовый набор с устройства.** `ios apps --list` уже отдаёт
   установленные приложения, а установленное приложение почти всегда
   лицензировано этим аккаунтом. Для шага 5 это готовая контрольная группа и
   ноль стоимости. Не даёт удалённых приложений — только то, что стоит сейчас.
2. **Перехват трафика штатного клиента** (iMazing / iTunes через прокси) —
   узнать точную схему. Это прямо предписанный методикой fallback шага 8.1.
3. **Свой GSA/anisette-стек** — недели работы, за пределами Phase 0.

Вывод для роадмапа: экран «Ваши приложения» **не получается бесплатно** из
интеграции ipatool-rs, как предполагалось. До перехвата трафика его нельзя
планировать в Phase 2 с высоким приоритетом.

Сырые ответы: `research/raw/purchases-*.bin`, `purchases-summary.json`.

## 8.2 MinimumOSVersion в version meta — ответ: НЕТ

Прогон 2026-09-20, VK `564177498`, версия `887160195`. Полный ответ сохранён в
`research/raw/json-version-meta.json`.

В `extra` **42 поля**, минимальной версии iOS среди них нет. Есть только
косвенные признаки совместимости:

| Поле | Значение | Годится для подбора? |
| --- | --- | --- |
| `UIRequiredDeviceCapabilities` | `{arm64: true}` | нет, слишком грубо |
| `softwareSupportedDeviceIds` | `[13, 2, 9, 4]` | семейства устройств, не версия ОС |
| `versionRestrictions` | `0` | не заполнено |
| `drmVersionNumber` | `0` | не о том |
| `softwareVersionExternalIdentifiers` | список всех 520 версий | **полезно**: готовая ось для бинарного поиска |

Сверка: в `Info.plist` скачанного пакета той же версии `MinimumOSVersion = 17.6`.
То есть значение существует, но Apple отдаёт его только внутри пакета.

**Следствие для роадмапа.** Реализуется худший из двух вариантов: автоподбор
последней совместимой версии требует бинарного поиска по истории с частичной
загрузкой пакетов. Оценка «автоподбор за дни» снимается. Зато `version meta`
отдаёт полный список идентификаторов версий одним запросом, так что ось поиска
достаётся бесплатно, и при 520 версиях хватит ~9 шагов.

Это поднимает 8.3 из «желательного» в **критическое**: без Range-чтения
`Info.plist` каждый шаг поиска будет стоить полной загрузки, а пакеты бывают по
437 МБ (замер на VK).

Натурно на старой iOS не проверяется, пока нет устройства (см. `old-ios-device.md`).

## 8.3 Range-чтение Info.plist — закрыто

См. `research/version-metadata-fields.md`. CDN отвечает 206, хвост архива
читается, `MinimumOSVersion` извлекается. Префикс 2 МБ не работает.

## Повтор 2026-09-27

Текущая сессия ipatool. В файл не писались URL, тело и токен.

| Куда | Код | Форма |
| --- | --- | --- |
| getPurchasesSrv | 307, затем 403 | списка нет: нет id, названия, bundle id |
| dt-purchases-page | 403 | пусто |
| purchaseHistoryUrl | 200 | HTML, не список |
| redownloadProduct с тем же version-id | 200, XML | failureType 1008, файла нет |

Разбор списка не начинался. Второго пути загрузки в окне нет.

## redownloadProduct (2026-09-20)

`ipatool-rs` 0.1.8 эндпоинт **не реализует** (поиск по исходникам — ноль
упоминаний). Ручной прогон `scripts/store-probe.py`:

- `MZFinance.woa/wa/redownloadProduct` → HTTP 404
- bag URL `https://downloaddispatch.itunes.apple.com/r/redownload` → 200, но
  «No Longer Available» / «developer has removed this app» на YouTube, VK и
  Яндекс Музыке. `serverDrivenAuthForRedownloadEnabled=true` в bag.

Сессии ipatool недостаточно. Fallback volumeStore → redownload в Phase 1
требует либо GSA/anisette, либо чужой формат тела, которого мы ещё не сняли
с трафика. До тех пор измеренная доступность — нижняя граница VPP-пути.

## 8.4 Запас по SAP

Зафиксировано в `research/sap-artifacts.md`. URL, смещения, хеши, эндпоинты
handshake. Пакет на CDN жив.

## Уточнение 2026-10-14: redownload, updateProduct и ent/download

Новая проверка по текущему коду Go ipatool не подтвердила универсальную
непригодность магазинной сессии: `updateProduct` с конкретным `appExtVrsId`
выдал CamHi, оригинальный IPA скачан и собран с SINF. Сам `redownload` для
контроля ответил пустым HTTP 500. Discord с подтверждённой исторической покупкой
дал сообщение о недоступности через оба маршрута, но **`ent/download` выдал
Discord 349.0 на той же сохранённой магазинной сессии TR** с дополнительными
данными авторизации, сформированными штатной библиотекой Go ipatool.
Оригинальный IPA скачан и собран с лицензией собственного аккаунта. Новый
вход, покупка и смена региона не потребовались. После подключения iPhone
IPA установлен через ядро Reapp на iOS 27.0 за 29 секунд; пользователь
подтвердил открытие экрана Discord. Список покупок этим исследованием
не запрашивался, необходимость
GSA для него не проверена. Новый маршрут затем подключён к штатной загрузке
и проверен обычным RPC Reapp на A/TR, без покупки или USB.
Подробности: [consumer-redownload-probe.md](consumer-redownload-probe.md).
