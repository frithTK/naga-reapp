#!/usr/bin/env python3
"""Эндпоинт списка покупок (шаг 3.7 / 8.1).

Без сессии печатает актуальные URL из bag. С сессией — ходит по ним от имени
аккаунта. Учётка берётся из `ipatool auth info`, руками ничего передавать не
нужно; --cookie остаётся на случай снятого трафика штатного клиента.

Пароль из `auth info` не читается и никуда не пишется: нужны только DSID,
passwordToken и storefront.
"""
from __future__ import annotations

import argparse
import json
import plistlib
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BAG_PATH = ROOT / "research" / "raw" / "bag.xml"
OUT_DIR = ROOT / "research" / "raw"
IPATOOL = ROOT / "tools" / "bin" / "ipatool"

# Тот же User-Agent, что шлёт Apple Configurator: легаси-эндпоинты MZFinance
# отвечают не всем клиентам.
UA = "Configurator/2.15 (Macintosh; OS X 11.0.0; 16G29) AppleWebKit/2603.3.8"


def load_bag() -> dict:
    outer = plistlib.loads(BAG_PATH.read_bytes())
    return plistlib.loads(outer["bag"])


def load_session(passphrase: str) -> dict | None:
    """Достаёт DSID/token/storefront из ipatool. None, если входа нет."""
    try:
        proc = subprocess.run(
            [str(IPATOOL), "--format", "json", "--keychain-passphrase", passphrase,
             "auth", "info"],
            capture_output=True, text=True, timeout=60,
        )
    except (OSError, subprocess.SubprocessError) as exc:
        print(f"ipatool не запустился: {exc}", file=sys.stderr)
        return None
    if proc.returncode != 0:
        print(f"ipatool auth info: {proc.stderr.strip()}", file=sys.stderr)
        return None
    try:
        info = json.loads(proc.stdout)
    except json.JSONDecodeError:
        print("ipatool auth info вернул не JSON", file=sys.stderr)
        return None
    return {
        "dsid": info.get("directory_services_id", ""),
        "token": info.get("password_token", ""),
        "storefront": info.get("store_front", ""),
        "email": info.get("email", ""),
    }


def build_headers(session: dict, cookie: str | None) -> dict:
    headers = {
        "User-Agent": UA,
        "Accept": "application/json, text/xml, application/xml, */*",
        "Accept-Language": "en-us, en;q=0.50",
        "X-Apple-Store-Front": session["storefront"],
        "X-Dsid": session["dsid"],
        "iCloud-DSID": session["dsid"],
        "X-Token": session["token"],
    }
    if cookie:
        headers["Cookie"] = cookie
    return headers


def probe(name: str, url: str, headers: dict, method: str, body: bytes | None) -> dict:
    req = urllib.request.Request(url, headers=headers, method=method, data=body)
    record: dict = {"url": url, "method": method}
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            payload = resp.read()
            record.update(status=resp.status,
                          content_type=resp.headers.get("Content-Type"),
                          bytes=len(payload))
    except urllib.error.HTTPError as exc:
        payload = exc.read()
        record.update(status=exc.code,
                      content_type=exc.headers.get("Content-Type"),
                      bytes=len(payload))
    except Exception as exc:  # сеть, TLS, таймаут
        record.update(status=None, error=str(exc))
        (OUT_DIR / f"purchases-{name}.error.txt").write_text(str(exc), encoding="utf-8")
        return record

    (OUT_DIR / f"purchases-{name}.bin").write_bytes(payload)
    record["preview"] = payload[:400].decode("utf-8", errors="replace")
    (OUT_DIR / f"purchases-{name}.meta.json").write_text(
        json.dumps(record, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    return record


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--cookie", help="Cookie header со снятого трафика")
    parser.add_argument("--keychain-passphrase", default="restore-local-keychain")
    parser.add_argument("--no-session", action="store_true",
                        help="только показать URL из bag")
    args = parser.parse_args()

    bag = load_bag()
    targets = {
        "getPurchasesSrv": bag.get("getPurchasesSrv"),
        "getPurchasesCountSrv": bag.get("getPurchasesCountSrv"),
        "dt-purchases-page": bag.get("dt-purchases-page"),
        "purchaseHistoryUrl": bag.get("purchaseHistoryUrl"),
        "legacy_hint": "https://se-edge.itunes.apple.com/WebObjects/MZStoreElements.woa/wa/purchases",
    }
    (OUT_DIR / "purchases-urls.json").write_text(
        json.dumps(targets, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(json.dumps(targets, indent=2, ensure_ascii=False))

    if args.no_session:
        return 0

    session = load_session(args.keychain_passphrase)
    if not session or not session["token"]:
        print("\nСессии нет — сначала scripts/auth-login.sh A <код>.", file=sys.stderr)
        return 1

    print(f"\nсессия: {session['email']} dsid={session['dsid']} "
          f"storefront={session['storefront']} token={session['token'][:12]}…\n")
    headers = build_headers(session, args.cookie)

    results = {}
    for name, url in targets.items():
        if not isinstance(url, str) or not url.startswith("http"):
            continue
        if "commerce/account/purchases" in url:
            # Новый сервис: JSON-POST.
            body = json.dumps({"dsid": session["dsid"], "startIndex": 0,
                               "batchSize": 50}).encode()
            hdrs = dict(headers, **{"Content-Type": "application/json"})
            results[name] = probe(name, url, hdrs, "POST", body)
        else:
            # Легаси MZStoreElements: GET с параметрами iTunes.
            params = urllib.parse.urlencode({
                "restoreMode": "true", "filtered": "false",
                "mode": "UNHIDDEN", "mt": "12", "startIndex": "0",
            })
            sep = "&" if "?" in url else "?"
            results[name] = probe(name, f"{url}{sep}{params}", headers, "GET", None)
        print(name, json.dumps(results[name], ensure_ascii=False)[:600])

    (OUT_DIR / "purchases-summary.json").write_text(
        json.dumps(results, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    ok = [n for n, r in results.items() if r.get("status") == 200 and r.get("bytes", 0) > 0]
    print("\nответили 200:", ok or "ни один")
    return 0


if __name__ == "__main__":
    sys.exit(main())
