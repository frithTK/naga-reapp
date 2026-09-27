# MinimumOSVersion и Range Info.plist

Дата: 2026-09-20.

## 8.2 Метаданные версии

`ipatool version meta -i 564177498 --version-id 887160195` (VK): 42 поля в
`extra`, **MinimumOSVersion нет**. Полный JSON: `research/raw/json-version-meta.json`.

В `Info.plist` того же пакета значение есть: `17.6`. Apple отдаёт его только
внутри архива. Ревизия 2026-09-20: форк ipatool читает `MinimumOSVersion` из
этого `Info.plist` и отдаёт поле `minimum_os_version` в JSON `version meta`.
Патч: `tools/patches/02-minimum-os.patch`. Общий размер загрузки печатается
строкой `Download size:` (`tools/patches/01-download-size.patch`).

`softwareVersionExternalIdentifiers` в meta — готовая ось для бинарного поиска
(у VK 520 идентификаторов, ~9 шагов).

## 8.3 Range

Скрипт `scripts/range-info-plist.py` повторяет алгоритм ipatool-rs
(`partial_zip.rs`): хвост → EOCD/ZIP64 → central directory → local header →
deflate `Payload/*.app/Info.plist`.

Контроль: первые 2 МБ VK **не** zip (`File is not a zip file`).

| | IPA | HTTP | запросов | байт | доля | MinimumOSVersion |
| --- | --- | --- | --- | --- | --- | --- |
| файл | VK 437 МБ | — | 4 | 854 145 | 0,20% | 17.6 |
| CDN | CamHi 67 МБ | **206** | 5 | 145 932 | 0,22% | 12.0 |

URL volumeStore подписан и живёт минуты. В продукте каждый шаг поиска обязан
запрашивать свежий URL. Стоимость шага ≈ 150–900 КБ + один POST, не полная
загрузка.

Следствие: автоподбор версии реализуем без базы совместимости, но это бинарный
поиск, не «за дни по meta».

## Прогон 2026-09-27

Сессия ipatool есть. `download --verbose` для CamHi (116 версий) доходит до
`Saved to` и не печатает подписанный адрес файла. В выводе три `https://`:
запрос volumeStore, корень того же хоста и хост раздачи без пути и без query.
Кусок IPA по Range взять не из чего. Ответ 206 после остановки не проверялся.
Range в подбор не встраивается, выбор версии остаётся ручным.
