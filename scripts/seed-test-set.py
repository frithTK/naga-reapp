#!/usr/bin/env python3
"""Засев research/test-set.csv с подключённого iPhone (обход шага 2.3).

Эндпоинт покупок аккаунта недоступен (см. purchases-recon.md), но устройство
знает, что на нём стоит, и знает DSID владельца лицензии. Установленное
приложение лицензировано по определению — это готовая контрольная группа.

Приложения, которые стоят на телефоне, но которых уже нет в App Store, — это
как раз группа «удалённые», причём с гарантированной лицензией.

Запуск: python3 scripts/seed-test-set.py [--out research/test-set.csv]
"""
from __future__ import annotations

import argparse
import csv
import json
import subprocess
import sys
import time
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
IOS = ROOT / "tools" / "bin" / "ios"
IPATOOL = ROOT / "tools" / "bin" / "ipatool"
LOOKUP = "https://itunes.apple.com/lookup"

# Витрина аккаунта, а не страна пользователя: resolve bundle id → app id
# работает только в витрине аккаунта. Ошибка в стране = ложный «нет в магазине».
STOREFRONTS = {
    "143441": "us", "143444": "gb", "143442": "fr", "143443": "de",
    "143445": "at", "143446": "be", "143447": "fi", "143448": "gr",
    "143450": "ie", "143451": "it", "143452": "lu", "143453": "nl",
    "143454": "pt", "143455": "es", "143457": "no", "143458": "dk",
    "143459": "ch", "143460": "au", "143461": "nz", "143462": "jp",
    "143463": "hk", "143464": "sg", "143465": "cn", "143466": "kr",
    "143467": "in", "143468": "mx", "143469": "ru", "143470": "tw",
    "143471": "vn", "143472": "za", "143473": "my", "143474": "ph",
    "143475": "id", "143476": "pk", "143477": "pl", "143478": "sa",
    "143479": "ae", "143480": "tr", "143481": "il", "143482": "cz",
    "143483": "hu", "143484": "se", "143485": "br", "143486": "ca",
    "143489": "ua", "143495": "kz", "143518": "ge", "143519": "am",
}


def device_apps() -> list[dict]:
    proc = subprocess.run([str(IOS), "apps"], capture_output=True, text=True, timeout=120)
    if proc.returncode != 0:
        raise SystemExit(f"ios apps не отработал: {proc.stderr.strip()}")
    apps = json.loads(proc.stdout)
    return [a for a in apps if a.get("ApplicationType") == "User"]


def account_info(passphrase: str) -> tuple[str, str]:
    """Возвращает (dsid, код страны витрины). Пустые строки, если входа нет."""
    proc = subprocess.run(
        [str(IPATOOL), "--format", "json", "--keychain-passphrase", passphrase,
         "auth", "info"], capture_output=True, text=True, timeout=60)
    if proc.returncode != 0:
        print("нет входа в ipatool — license и страна не определятся", file=sys.stderr)
        return "", ""
    info = json.loads(proc.stdout)
    dsid = str(info.get("directory_services_id", ""))
    sf_id = str(info.get("store_front", "")).split("-")[0]
    country = STOREFRONTS.get(sf_id, "")
    if not country:
        print(f"неизвестная витрина {sf_id}, укажите --country вручную", file=sys.stderr)
    return dsid, country


def lookup(bundle_ids: list[str], country: str) -> dict[str, dict]:
    """Резолв bundle id → карточка App Store. Пачками, чтобы не долбить API."""
    found: dict[str, dict] = {}
    for i in range(0, len(bundle_ids), 20):
        chunk = bundle_ids[i:i + 20]
        url = f"{LOOKUP}?" + urllib.parse.urlencode(
            {"bundleId": ",".join(chunk), "country": country, "entity": "software"})
        try:
            with urllib.request.urlopen(url, timeout=30) as resp:
                data = json.loads(resp.read().decode("utf-8"))
        except Exception as exc:
            print(f"lookup пачки {i // 20 + 1} не удался: {exc}", file=sys.stderr)
            continue
        for item in data.get("results", []):
            if item.get("bundleId"):
                found[item["bundleId"]] = item
        time.sleep(1.0)
    return found


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", default=str(ROOT / "research" / "test-set.csv"))
    parser.add_argument("--country", default="",
                        help="по умолчанию берётся из витрины аккаунта")
    parser.add_argument("--keychain-passphrase", default="restore-local-keychain")
    args = parser.parse_args()

    apps = device_apps()
    dsid, account_country = account_info(args.keychain_passphrase)
    country = args.country or account_country
    if not country:
        raise SystemExit("страну витрины определить не удалось, задайте --country")

    print(f"пользовательских приложений на устройстве: {len(apps)}")
    print(f"витрина аккаунта: {country.upper()}")
    if dsid:
        mine = sum(1 for a in apps if str(a.get("ApplicationDSID", "")) == dsid)
        print(f"из них лицензировано текущим аккаунтом (DSID {dsid}): {mine}")

    bundles = [a["CFBundleIdentifier"] for a in apps if a.get("CFBundleIdentifier")]
    store = lookup(bundles, country)
    print(f"найдено в App Store ({country}): {len(store)} из {len(bundles)}")

    rows = []
    for a in sorted(apps, key=lambda x: x.get("CFBundleIdentifier", "")):
        bundle = a.get("CFBundleIdentifier", "")
        if not bundle:
            continue
        card = store.get(bundle)
        # Запятая в имени сломала бы CSV, который availability.sh читает через IFS.
        name = (a.get("CFBundleDisplayName") or a.get("CFBundleName") or bundle).replace(",", " ")
        owner = str(a.get("ApplicationDSID", ""))
        license_col = "own" if dsid and owner == dsid else ("other" if owner else "")
        if card:
            group, expected, app_id = "live", "OK", str(card.get("trackId", ""))
            store_version = card.get("version", "")
            min_store = card.get("minimumOsVersion", "")
        else:
            # Стоит на телефоне, но в витрине страны его нет: снято или удалено.
            group, expected, app_id = "gone_from_store", "unknown", ""
            store_version = min_store = ""
        rows.append({
            "group": group,
            "app_id": app_id,
            "bundle_id": bundle,
            "name": name,
            "expected": expected,
            "device_version": a.get("CFBundleShortVersionString", ""),
            "min_ios_device": a.get("MinimumOSVersion", ""),
            "store_version": store_version,
            "min_ios_store": min_store,
            "license": license_col,
        })

    out = Path(args.out)
    fields = ["group", "app_id", "bundle_id", "name", "expected", "device_version",
              "min_ios_device", "store_version", "min_ios_store", "license"]
    with out.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(fh, fieldnames=fields)
        writer.writeheader()
        writer.writerows(rows)

    gone = [r for r in rows if r["group"] == "gone_from_store"]
    print(f"\nзаписано {len(rows)} строк в {out}")
    print(f"  live:            {len(rows) - len(gone)}")
    print(f"  gone_from_store: {len(gone)}  ← самая интересная группа")
    for r in gone:
        print(f"    {r['bundle_id']:45} {r['name']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
