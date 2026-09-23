#!/usr/bin/env python3
"""Прямой POST в MZFinance / downloaddispatch без участия ipatool.

Нужен, потому что ipatool-rs 0.1.8 не дампит тело version list и не знает
redownloadProduct. SAP для этих эндпоинтов не требуется: ipatool шлёт только
куки + X-Dsid / iCloud-DSID.

Использование:
  python3 scripts/store-probe.py --app-id 520797969
  python3 scripts/store-probe.py --app-id 520797969 --action redownload
"""
from __future__ import annotations

import argparse
import json
import plistlib
import subprocess
import sys
import uuid
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
IPATOOL = ROOT / "tools" / "bin" / "ipatool"
OUT = ROOT / "research" / "raw"
UA = "Configurator/2.17 (Macintosh; OS X 15.2; 24C5089c) AppleWebKit/0620.1.16.11.6"


def mac_guids() -> list[str]:
    """Все ненулевые MAC хоста в формате Apple GUID (AABBCCDDEEFF)."""
    seen: list[str] = []
    try:
        import netifaces  # type: ignore
        for iface in netifaces.interfaces():
            addrs = netifaces.ifaddresses(iface).get(netifaces.AF_LINK, [])
            for a in addrs:
                raw = a.get("addr", "").replace(":", "").replace("-", "").upper()
                if len(raw) == 12 and raw != "000000000000" and raw not in seen:
                    seen.append(raw)
    except Exception:
        pass
    node = f"{uuid.getnode():012X}"
    if node not in seen and node != "000000000000":
        seen.append(node)
    return seen or ["AABBCCDDEEFF"]


def load_session(passphrase: str) -> dict:
    proc = subprocess.run(
        [str(IPATOOL), "--format", "json", "--keychain-passphrase", passphrase,
         "auth", "info"],
        capture_output=True, text=True, timeout=60,
    )
    if proc.returncode != 0:
        raise SystemExit(f"нет сессии: {proc.stderr.strip()}")
    info = json.loads(proc.stdout)
    return {
        "dsid": str(info["directory_services_id"]),
        "token": info["password_token"],
        "storefront": info["store_front"],
        "pod": str(info.get("pod") or "9"),
        "email": info.get("email", ""),
    }


def load_cookie() -> str:
    pairs = []
    p = Path.home() / ".ipatool" / "cookies.json"
    if not p.exists():
        return ""
    for line in p.read_text(encoding="utf-8").splitlines():
        if not line.strip():
            continue
        raw = json.loads(line).get("raw_cookie", "")
        nv = raw.split(";", 1)[0].strip()
        if "=" in nv:
            pairs.append(nv)
    return "; ".join(pairs)


def plist_body(app_id: int, guid: str, extra: dict | None = None) -> bytes:
    body = {
        "salableAdamId": str(app_id),
        "guid": guid,
        "creditDisplay": "",
    }
    if extra:
        body.update(extra)
    return plistlib.dumps(body, fmt=plistlib.FMT_XML)


def post(url: str, headers: dict, body: bytes) -> tuple[int, bytes, str]:
    req = Request(url, data=body, headers=headers, method="POST")
    try:
        with urlopen(req, timeout=45) as resp:
            return resp.status, resp.read(), resp.headers.get("Content-Type", "")
    except HTTPError as exc:
        return exc.code, exc.read(), exc.headers.get("Content-Type", "") if exc.headers else ""


def summarize(blob: bytes) -> dict:
    out: dict = {"bytes": len(blob)}
    if not blob:
        return out
    try:
        d = plistlib.loads(blob)
    except Exception:
        out["preview"] = blob[:300].decode("utf-8", "replace")
        return out
    if not isinstance(d, dict):
        out["type"] = type(d).__name__
        return out
    sl = d.get("songList")
    out["failureType"] = d.get("failureType")
    out["customerMessage"] = d.get("customerMessage")
    out["keys"] = sorted(str(k) for k in d)
    if isinstance(sl, list):
        out["songList_len"] = len(sl)
        if sl and isinstance(sl[0], dict):
            meta = sl[0].get("metadata") or {}
            out["itemName"] = meta.get("itemName") or sl[0].get("itemName")
            out["bundle"] = meta.get("softwareVersionBundleId")
            ids = meta.get("softwareVersionExternalIdentifiers")
            if isinstance(ids, list):
                out["n_versions"] = len(ids)
            url = sl[0].get("URL")
            if url:
                out["has_url"] = True
    elif isinstance(sl, dict):
        out["songList_map_keys"] = len(sl)
    else:
        out["songList"] = None if sl is None else type(sl).__name__
    return out


def main() -> int:
    p = argparse.ArgumentParser()
    p.add_argument("--app-id", type=int, required=True)
    p.add_argument("--keychain-passphrase", default="restore-local-keychain")
    p.add_argument("--tag", default="", help="суффикс имени файла")
    args = p.parse_args()

    session = load_session(args.keychain_passphrase)
    cookie = load_cookie()
    guids = mac_guids()
    print(f"dsid={session['dsid']} pod={session['pod']} sf={session['storefront']}")
    print(f"guids={guids}")

    host = f"p{session['pod']}-buy.itunes.apple.com"
    cases = []
    guid = guids[0]
    extra_headers_variants = [
        ("dsid", {}),
        ("dsid+token+sf", {
            "X-Apple-Store-Front": session["storefront"],
            "X-Token": session["token"],
        }),
    ]
    for hname, extra_h in extra_headers_variants:
        cases.append((
            f"volumeStore-{hname}",
            f"https://{host}/WebObjects/MZFinance.woa/wa/volumeStoreDownloadProduct?guid={guid}",
            extra_h, {},
        ))
        cases.append((
            f"redownload-mz-{hname}",
            f"https://{host}/WebObjects/MZFinance.woa/wa/redownloadProduct?guid={guid}",
            extra_h, {"appExtVrsId": "0"},
        ))
        cases.append((
            f"redownload-mz-noext-{hname}",
            f"https://{host}/WebObjects/MZFinance.woa/wa/redownloadProduct?guid={guid}",
            extra_h, {},
        ))
        cases.append((
            f"dispatch-{hname}",
            "https://downloaddispatch.itunes.apple.com/r/redownload",
            extra_h, {"appExtVrsId": "0"},
        ))

    tag = args.tag or str(args.app_id)
    results = {}
    for name, url, extra_h, extra_body in cases:
        headers = {
            "User-Agent": UA,
            "Content-Type": "application/x-apple-plist",
            "Accept": "*/*",
            "iCloud-DSID": session["dsid"],
            "X-Dsid": session["dsid"],
        }
        if cookie:
            headers["Cookie"] = cookie
        headers.update(extra_h)
        body = plist_body(args.app_id, guid, extra_body)
        status, blob, ctype = post(url, headers, body)
        summary = summarize(blob)
        summary.update(status=status, content_type=ctype, url=url)
        results[name] = {k: v for k, v in summary.items() if k != "keys" or True}
        (OUT / f"probe-{tag}-{name}.bin").write_bytes(blob)
        print(f"{name:28} HTTP {status}  {json.dumps({k:v for k,v in summary.items() if k!='keys'}, ensure_ascii=False)[:240]}")

    (OUT / f"probe-{tag}-summary.json").write_text(
        json.dumps(results, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    sys.exit(main())
