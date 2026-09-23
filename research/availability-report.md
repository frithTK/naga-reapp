# Доступность приложений

Статус: первый прогон 2026-09-20, аккаунт A. Полная матрица ещё не снята,
но **главный вопрос проекта уже получил положительный ответ**.

## Витрина аккаунта: TR, а не RU

Определяющий факт, найденный до всяких измерений: `store_front` аккаунта A —
`143480-2,34`, то есть **Турция**. В `accounts.env` при этом стояло
`RESTORE_COUNTRY=RU`, а первый засев тестового набора искал приложения в
российской витрине.

Почему это не мелочь. Резолв `bundle id → app id` работает **только в витрине
аккаунта**: на не-той витрине ipatool отвечает `app not found for bundle
identifier … in storefront TR`. Ошибка в стране превращается в ложный вывод
«приложения нет в магазине». При поиске в RU «пропавшими» выглядели 21
приложение, при поиске в TR — 9. Двенадцать приложений (LinkedIn, ChatGPT,
Spotify, Clash Royale, Amazon и др.) были ложно записаны в удалённые просто
потому, что их нет в России.

Требование к продукту: страну для любых каталожных запросов брать из
`store_front` аккаунта, никогда не из настроек пользователя и не из локали
системы. Числовой app id при этом глобален и от витрины не зависит — именно он
годится как устойчивый идентификатор.

## Как собран тестовый набор

Эндпоинт покупок недоступен (`purchases-recon.md`), поэтому набор засеян с
устройства: `scripts/seed-test-set.py`.

| Показатель | Значение |
| --- | --- |
| Пользовательских приложений на iPhone | 93 |
| Из них лицензировано аккаунтом A (`ApplicationDSID`) | **90** |
| Есть в витрине TR | 84 |
| Нет в витрине TR (`gone_from_store`) | **9** |

`ApplicationDSID` в ответе `ios apps` — готовый признак владельца лицензии, без
всякого обращения к Apple. Для продукта это способ показать «это приложение
принадлежит другому аккаунту» ещё до попытки установки.

Девять отсутствующих: VK, Яндекс Пэй, Я.Музыка, v2RayTun, а также `Онлайн`,
`GarageT`, `Temperology`, `T`, `OpenFlux` — последние пять по виду ровно те
самые приложения-заглушки банков, о которых речь в разборе конкурентов.

## Главный результат: удалённое Apple приложение отдаётся владельцу лицензии

VK удалён Apple из App Store глобально. Аккаунт A лицензию имеет.

```
$ ipatool version list -i 564177498
520 версий, последняя 887160195

$ ipatool download -i 564177498 -o VK-887160195.ipa
Saved to research/raw/ipa/VK-887160195.ipa    # 437 МБ
```

Пакет полноценный и пригоден к установке:

| Проверка | Значение |
| --- | --- |
| `iTunesMetadata.plist` | есть, `itemId` 564177498, `softwareVersionExternalIdentifier` 887160195 |
| `SC_Info/VKClient.sinf` | **есть** — лицензионный блоб на месте |
| Версия | 8.183.1 (build 8165) |
| `MinimumOSVersion` в `Info.plist` | 17.6 |
| Размер | 437 МБ |

**Это подтверждает центральное обещание концепции** на реальном примере
приложения, удалённого Apple принудительно: лицензия переживает удаление, и все
520 исторических версий остаются доступны.

Важная оговорка: ответ получен на **одном** приложении. Яндекс Музыка
(`520797969`), тоже удалённая и тоже с лицензией, отвечает
`unexpected response: empty songList`. То есть доля внутри группы «удалённые» не
равна ни 0%, ни 100%, и её ещё предстоит измерить.

## Второй режим отказа: `empty songList` — разобран 2026-09-20

Это не код Apple и не `failureType`. `volumeStoreDownloadProduct` отвечает
HTTP 200, `status=0`, `jingleDocType=purchaseSuccess`, `authorized=false`,
`songList=[]`. ipatool-rs трактует пустой массив как
`UnexpectedResponse("empty songList")` и **не повторяет** запрос (ретраи только
на просроченный токен).

Сырой plist: `research/raw/probe-yandex-music-volumeStore-dsid.bin`.

### Транзиторность: нет

20 вызовов подряд, пауза 1,5 с:

| Приложение | app_id | EMPTY | другое |
| --- | --- | --- | --- |
| Яндекс Музыка (удалена из TR) | 520797969 | **20/20** | 0 |
| ChatGPT (живёт в TR) | 6448311069 | **20/20** | 0 |

CSV: `research/raw/transient-emptysonglist-520797969.csv`,
`transient-emptysonglist-6448311069.csv`.

Перепроверка 11 приложений из первого прогона **по числовому id** ничего не
сняла: все 11 по-прежнему EMPTY. VK (удалён глобально) — 520 версий. CamHi —
116 версий. YouTube — `5002` / `license already exists` (см. ниже).

### Гипотеза расхождения витрин — отклонена

VK отсутствует в lookup TR, но volumeStore отдаёт 520 версий. ChatGPT в lookup
TR есть, volumeStore отдаёт пустой список. Для «лицензия из прежней витрины»
картина обратная. В `iTunesMetadata.plist` VK поле `s = 143441` (US), тогда как
аккаунт на `143480` (TR) — и загрузка при этом прошла. Даты установки в
`ios apps` нет, проверять «давние vs недавние» по устройству нечем.

### `redownloadProduct` — не спасает с сессией ipatool

| Куда | Результат |
| --- | --- |
| `MZFinance.woa/wa/redownloadProduct` | **HTTP 404** `[newNullResponse]` — пути нет |
| bag `downloaddispatch.itunes.apple.com/r/redownload` | HTTP 200, `customerMessage`: «No Longer Available», `dialog.explanation`: «The developer has removed this app from the App Store» — **на YouTube, VK и Яндекс Музыке одинаково** |
| bag | `serverDrivenAuthForRedownloadEnabled = true` |

Значит dispatch без GSA/server-driven auth отвечает заглушкой. Сессии магазина
(куки `mz_at_ssl`, `X-Dsid`, `passwordToken`) недостаточно. Число, измеренное
через ipatool, — **нижняя граница того, что отдаёт VPP-эндпоинт**, а не
потребительская доступность.

Скрипт: `scripts/store-probe.py`.

### Как ipatool врёт про `5002`

В [`error.rs`](../tools/src/ipatool-rs/crates/ipatool-core/src/error.rs):
`"5002" => LicenseAlreadyExists`. Сырой ответ YouTube:

```
failureType = 5002
customerMessage = An unknown error has occurred
```

В отчёте availability это поле `LICENSE_EXISTS` (YouTube, Maps, Zoom). Для Error
Translator **нельзя** показывать «лицензия уже есть»: Apple так не говорит.
Сообщество считало 5002 транзиторным; на одном живом приложении он приходил
то как 5002, то как LICENSE_EXISTS — это один и тот же код, пропущенный через
маппинг инструмента.

## Измерение доступности 2026-09-20

Скрипт: `scripts/availability.sh`. Ходит только в `version list -i`. Загрузка
пакетов выключена (`AVAIL_DOWNLOAD=0`), чтобы не сжечь аккаунт A.

### Группа `gone_from_store` (9 на устройстве)

Числовые id восстановлены для 4 из 9: VK и Я.Музыка из каталога конкурента,
Яндекс Пэй `1634422317` и Toast/`com.toastmaster.app` `6774629936` — по
`version meta` bundle id совпал с устройством (версии 0.234.4 и 2.0.1).

Пять без id: `Онлайн`, v2RayTun, GarageT, OpenFlux, Temperology. Lookup в
us/ru/kz/am/ge/ua/az/by/tr/ae/de/gb пуст. AFC `/Purchases` — рингтоны,
`--container` требует `UIFileSharingEnabled`. GarageT и Temperology ещё и
`license=other`.

| app_id | bundle | 3 попытки |
| --- | --- | --- |
| 564177498 | com.vk.vkclient | **OK / OK / OK** (520 версий, пакет ставится) |
| 1634422317 | com.yandex.fintech.bank-app | **OK / OK / OK** (170 версий) |
| 6774629936 | com.toastmaster.app | **OK / OK / OK** (3 версии) |
| 520797969 | ru.yandex.mobile.music | EMPTY / EMPTY / EMPTY |

Среди **own + известный id**: 3 OK / 1 EMPTY → **75%**. Выборка маленькая, но
это не ноль и не «ниже 10%». Исходная концепция по развилке фазы **жива**, с
оговоркой: статус надо показывать честно, Я.Музыка — контрпример.

### Группа `live` (84 приложения, 1 попытка)

| Исход | N | доля |
| --- | --- | --- |
| OK (непустой songList) | 26 | 31,0% |
| EMPTY_SONGLIST | 54 | 64,3% |
| LICENSE_EXISTS (= raw 5002) | 3 | 3,6% |
| NO_LICENSE | 1 (Threads, `license=other`) | 1,2% |

**Главный вывод измерения:** `empty songList` — доминирующий ответ volumeStore
даже на приложениях, которые сейчас в витрине TR и лицензированы аккаунтом A.
Это не маркер «удалено Apple». Продукт, который скажет «приложение недоступно»
по пустому списку версий, будет врать примерно двум из трёх живых приложений.

OK на volumeStore, примеры: CamHi, Hiddify, AdGuard, AnyDesk, Steam, VLC,
WireGuard, Authenticator, Яндекс Карты, QIWI, iikoDashboard.

EMPTY, примеры: Instagram, WhatsApp, Telegram, Spotify, ChatGPT, Gmail,
TikTok, Госуслуги, OZON.

### Развилка фазы

- Удалённые с лицензией и известным id: **75% OK** на volumeStore → исходная
  концепция не мертва.
- Живые: только **31% OK** на том же эндпоинте → проверка доступности обязана
  быть отдельной функцией, и она не может опираться только на volumeStore.
- Центр тяжести на автоподбор версии **не** сдвигается из-за удалённых; он
  сдвигается потому, что MinimumOSVersion нет в meta и нужен бинарный поиск.

## Транзиторный 5002

Отдельный прогон 20× на живом приложении не ставился: YouTube уже дал 5002 на
сыром запросе и LICENSE_EXISTS через ipatool. 20× EMPTY на ChatGPT/Я.Музыке
показали, что пустой songList от 5002 отличается и стабилен.

| Наблюдение | Факт |
| --- | --- |
| 5002 raw | YouTube, `An unknown error has occurred` |
| маппинг ipatool | `LicenseAlreadyExists` |
| EMPTY | 20/20, другой plist |

## `--version-id`

`download -i 564177498 --version-id 1` → ipatool: `version id 1 was not found`.
Сырой plist — тот же `purchaseSuccess` + пустой songList. Неверный ключ **не**
молча отдаёт свежую версию (в отличие от того, что писали про Go-ipatool).
Ловушка закрыта в ipatool-rs 0.1.8.

## Range-чтение Info.plist — работает

`scripts/range-info-plist.py`, алгоритм ipatool-rs `partial_zip.rs`.

| Источник | размер IPA | запросов | скачано | MinimumOSVersion |
| --- | --- | --- | --- | --- |
| локальный VK | 437 МБ | 4 | 854 КБ (0,20%) | 17.6 |
| CDN CamHi (свежий URL, HTTP 206) | 67 МБ | 5 | 146 КБ (0,22%) | 12.0 |

Префикс 2 МБ валидным zip не является. URL с CDN подписан и протухает: брать
непосредственно перед Range. Цена шага бинарного поиска — сотни КБ + один
volumeStore за свежий URL, не сотни МБ.

Артефакт: `research/version-metadata-fields.md`.

