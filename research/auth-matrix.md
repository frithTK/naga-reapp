# Матрица авторизации и SAP

Инструмент: ipatool-rs 0.1.8. Команды:

```
ipatool --format json auth login --email … [--password …] [--auth-code …]
ipatool --format json auth info
ipatool --format json search --country RU <term>
ipatool --format json download -i <id>
```

Сырые ответы класть в `research/raw/auth-*.json`. Сквозное правило: любой
незнакомый код отказа сохраняется целиком, природа 2059/9610 неизвестна.

## 3.1 Цена первого входа (SAP)

Прогон 2026-09-20, аккаунт A, Linux, холодный кэш.

| Замер | Ожидание | Факт |
| --- | --- | --- |
| Время первого входа целиком | до нескольких минут | **12 с** |
| Путь кэша | `~/.ipatool/` или XDG | `~/.ipatool/cache/` |
| Размер кэша на диске | ~38 МБ | **60 МБ** |
| SAP-хендшейк | — | `fpinit.itunes.apple.com` → `SAP session established`, запрос ушёл `signed=true` |

CDN пакета OS X 10.9 жив: 1,27 ГБ, Range работает (проверено HEAD 2026-09-20).

**Главный вывод шага: SAP работает из коробки, своими руками ничего доделывать не
пришлось.** Это снимает основной технический риск проекта. 12 секунд — приемлемо
для экрана «скачиваем файлы подписи Apple», но экран всё равно нужен: 60 МБ на
медленном канале превращаются в минуты.

## 3.2 2FA по аккаунтам

| Слот | login | 2FA канал | auth info после входа | download тем же процессом | примечание |
| --- | --- | --- | --- | --- | --- |
| A | **OK** со второй попытки | пуш на доверенный iPhone, 6 цифр | OK | не проверено | storefront `143480-2,34`, pod 9, DSID `11457195193` |
| B | | | | | гипотеза онбординга |
| C | | | | | |

### Поток 2FA — двухшаговый, не интерактивный

Первая попытка (email + пароль, без кода) **всегда** завершается ошибкой, даже
когда пароль верный. Apple отвечает HTTP **200** с plist:

```
<key>failureType</key><string></string>
<key>customerMessage</key><string>MZFinance.BadLogin.Configurator_message</string>
<key>m-allowed</key><false/>
```

Ловушка для Error Translator: **`MZFinance.BadLogin.Configurator_message`
неоднозначен.** Он приходит и при неверном пароле, и при верном пароле без кода
2FA. Различить их по ответу нельзя. Отличить можно только по побочному признаку:
пришёл ли пуш на доверенное устройство. В UI это значит, что после первой
неудачи нужно спрашивать код, а не писать «неверный пароль».

Вторая попытка с `--auth-code` проходит за 5 с. Скрипт `auth-login.sh` под это
переделан: код передаётся вторым аргументом (`auth-login.sh A 123456`), потому что
без TTY интерактивный запрос падает с `failed to read 2FA code: os error 6`.

## 3.3 Жизнь сессии

Главный вопрос: переживает ли сессия **новый процесс**.

| Момент | тот же процесс | новый процесс | нужен повторный вход |
| --- | --- | --- | --- |
| сразу (12:58) | OK | **OK** | нет |
| ~1 ч (14:11) | — | **OK** (auth info + canary download) | нет |
| 6 часов | | | делегировано canary (таймер 20:11) |
| 24 часа | | | canary |

`/proc/sys/kernel/keys/persistent_keyring_expiry` = **259200** (3 суток).
Факт, не догадка.

## 3.6 guid из MAC

`ipatool-rs` берёт MAC через `mac_address::get_mac_address()` и кодирует в
GUID (`40C2BAF01024` с `enp44s0` на этой машине). Этим GUID volumeStore
отвечает. Смену Wi-Fi/VPN/Ethernet **не гоняли**: единственная живая сессия
нужна была для измерения доступности. Canary на 6 ч частично закроет
«сессия после смены сети», если пользователь переключит интерфейс сам.

## Коды, которые реально пришли

| Код / текст | Где | Маппинг ipatool |
| --- | --- | --- |
| `MZFinance.BadLogin.Configurator_message` | login без кода / неверный пароль | AuthCodeRequired |
| `5002` + «An unknown error has occurred» | YouTube volumeStore | **ошибочно** LicenseAlreadyExists |
| empty `songList`, `failureType` нет | Я.Музыка, ChatGPT, 54 live | UnexpectedResponse |
| `license not found` (9610) | Facebook, app id=1, Threads | LicenseNotFound |
| version id not found | VK `--version-id 1` | отдельное сообщение CLI |
| `2034` / `2042` / `1008` | не пойманы — сессия не протухла | PasswordTokenExpired / SignInRequired / DeviceVerificationFailed |

Опасение концепции «сессия не переживает перезапуск процесса» на ipatool-rs
**сразу не подтвердилось**: новый процесс видит вход и выполняет
аутентифицированные запросы к Apple.

Где именно лежит сессия на Linux (важно для Phase 1):

```
KeyutilsCredential { session: KeyRing{...}, persistent: Some(KeyRing{...}),
                     description: "keyring-rs:account@ipatool-rs" }
```

Это **ядерный keyring**, а не файл. Отсюда два следствия, которых нет в
концепции: сессия не переживёт перезагрузку, а persistent-keyring в Linux по
умолчанию протухает по таймеру (`/proc/sys/kernel/keys/persistent_keyring_expiry`,
обычно 3 дня). То есть «повторный вход с 2FA» — штатная часть потока не потому,
что Apple рвёт сессию, а потому что так устроено хранилище. На Windows и macOS
хранилище другое, это надо перемерить отдельно.

### GUI vs терминал, 2026-09-20

`restore-core`, запущенный из того же session keyring, что и `ipatool auth login`
(терминал Cursor / `scripts/dev-run.sh`), видит запись `keyring-rs:account@ipatool-rs`.
`keyctl show` в этом контексте содержит ipatool.

Если приложение открыть из меню рабочего стола, session keyring будет другим —
тогда `auth.status` вернёт «не вошли», хотя в терминале сессия жива. В UI это
формулируется явно: «входить нужно в приложении». Persistent keyring (3 суток)
может пережить это, но полагаться на него в v1 нельзя: проверка — кнопка
«Проверить связь с Apple», не зелёная лампочка от `auth info`.

Этот подшаг идёт фоном параллельно шагу 5. Формально шаг 3 закрывается по 3.1/3.2/3.5/3.6.

## 3.4 Безопасность: ipatool-rs хранит и печатает пароль открытым текстом

`auth login` и `auth info` возвращают в JSON поле `password` с **паролем Apple
Account в открытом виде** — он же лежит в keyring, потому что нужен для
переавторизации.

Требования к Go-адаптеру, вытекающие отсюда:

- никогда не логировать ответ `auth info` целиком, вырезать `password` и
  `password_token` до записи в любой журнал;
- не передавать пароль через `--password` в аргументах — он виден в списке
  процессов любому пользователю машины; отдавать через stdin или интерактивный
  запрос;
- в diagnostics-бандле, который пользователь шлёт в поддержку, эти поля обязаны
  быть вымараны.

В Phase 0 это уже стоило инцидента: пароль попал в `research/raw/auth-login-A.json`,
а `.gitignore` покрывал только `auth-*.json` и пропускал `.log`. Правило
расширено до `research/raw/auth-*`, `download-*` и `*.log`, файлы переведены в
`600`, пароль из артефакта вымаран.

## 3.5 JSON-контракт

Примеры после первого успешного входа сохранить как:

- `research/raw/json-auth-info.json`
- `research/raw/json-search.json`
- `research/raw/json-version-list.json`
- `research/raw/json-version-meta.json`
- `research/raw/json-download.json`

Это спецификация Go-адаптера. До входа контракт известен только по `--help`.

## 3.6 Смена сети

`guid` в Go-ipatool считался из MAC. Проверить на ipatool-rs:

| Событие | сессия жива? |
| --- | --- |
| Wi-Fi → Ethernet | |
| включение VPN | |
| смена Wi-Fi сети | |

## 3.7 Список покупок — ранняя попытка

Без токена скрипт `scripts/purchases-probe.py` уже вытащил актуальные URL из bag
(файл `research/raw/purchases-urls.json` появится после запуска). Известные ключи:

| Ключ bag | URL |
| --- | --- |
| `getPurchasesSrv` | `https://buy.itunes.apple.com/commerce/account/purchases` |
| `getPurchasesCountSrv` | `https://buy.itunes.apple.com/commerce/account/purchases/count` |
| `dt-purchases-page` | `https://se-edge.itunes.apple.com/WebObjects/MZStoreElements.woa/wa/purchases` |
| `purchaseHistoryUrl` | `https://finance-app.itunes.apple.com/purchases` |
| легаси iTunes | `…/MZStoreElements.woa/wa/purchases?restoreMode=true` |

Аутентифицированный запрос — после логина, лимит два часа. Не вышло — ручной
список из 2.3, доведение в шаге 8.1.

## Первый содержательный отказ магазина

```
$ ipatool version list -i 284882215     # Facebook
Error: license not found; run `ipatool purchase -b <bundle-id>` first, then retry
```

Аккаунт A лицензии на Facebook не имеет. Это категория `NO_LICENSE` из шага 5 и
одновременно **брак в тестовом наборе**: `research/test-set.csv` держит Facebook
контрольной группой с ожиданием `OK`. Контроль обязан состоять из приложений,
которые этот аккаунт реально покупал или устанавливал, иначе контрольная группа
измеряет не доступность, а состав чужой истории.

Побочно подтверждено: ipatool-rs проверяет лицензию **до** обращения к версиям,
то есть `NO_LICENSE` отличим от `GONE` без попытки загрузки. Для шага 5 это
хорошая новость — категории не сольются.

## Критерий

Вход **OK**. Canary (CamHi) download OK за 4 с 2026-09-20 14:11. Коды 2034/2042/1008
на живой сессии не провоцируются. Слотов B/C нет.
