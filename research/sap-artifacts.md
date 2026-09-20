# SAP-артефакты ipatool-rs 0.1.8

Запас на случай ухода репозитория или смены механизма Apple.
Источник: `tools/src/ipatool-rs/crates/ipatool-core/src/sap/assets/mod.rs`.

## Пакет

```
https://swcdn.apple.com/content/downloads/27/34/041-98128-A_SYPWICN3KH/5dqkl4rqgbsr18yzy61yeie9g3cmjc5hiv/OSXUpd10.9.pkg
```

Проверка 2026-09-20:

- HTTP 200, 1_276_165_185 байт (~1.27 ГБ)
- `Accept-Ranges: bytes`, Range → 206 Partial Content
- Last-Modified: 2019-09-06

Скачивается не целиком. Range с `PAYLOAD_BZ_OFFSET = 0x352F40D5` внутри
несжатого XAR-entry `Payload` (bzip2, резюме с подставленным заголовком `BZh9`),
затем skip `0x3A4` до CPIO. Трансфер ~33 МБ, потолок 256 МБ.

## Закреплённые файлы

| Имя | Путь в CPIO | Размер | SHA-256 |
| --- | --- | --- | --- |
| CommerceKit | `./System/Library/PrivateFrameworks/CommerceKit.framework/Versions/A/CommerceKit` | 3_271_840 | `b84ff12c21987856c0a17b78f1ad82b73195a6dec5f3b208a17d245555a2c8a2` |
| CommerceCore | `…/CommerceCore.framework/Versions/A/CommerceCore` | 207_744 | `c5401e57402230f3c876409d295319ddf1e61287bc882683c5d61277be7bc1f2` |
| CoreFP | `…/CoreFP.framework/Versions/A/CoreFP` | 29_014_912 | `f19141336be4198d0f8991bb00017c915efc7aeaece36c345f7faa1237ea6074` |
| CoreFP.icxs | `…/CoreFP.framework/Versions/A/CoreFP.icxs` | 5_288_352 | `473e78af86979f5bd4f6269561caf770b3d16c098d918846eeac8cdd2fe6566a` |

Хеши проверяются и после скачивания, и при чтении кэша. Бинарники Apple в
состав ipatool-rs не входят.

## Рукопожатие

`crates/ipatool-core/src/sap/setup.rs`:

- сертификат: ключ bag `sign-sap-setup-cert` → сейчас `https://s.mzstatic.com/sap/setupCert.plist`
- обмен буфером: `sign-sap-setup` → `https://fpinit.itunes.apple.com/v1/signSapSetup/legacy`
- `sign-sap-version`: 200

Гостевой код крутится в Unicorn x86_64, шимы в `sap/machine/shims/`.
На Windows — отдельный патч `longjmp`/`VirtualAlloc` (`sap/unicorn/windows.rs`).

## Следствие для продукта

Слой Apple Store — внешний процесс ipatool-rs, не своя библиотека.
Первый запуск обязан показать экран «скачиваем файлы подписи Apple».
Антивирус может съесть Unicorn — отдельное сообщение, как у X.STORE.
