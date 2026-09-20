#!/usr/bin/env python3
"""Проверка Range-чтения IPA: забрать только начало ZIP и найти Info.plist.

Использование после download:
  scripts/range-info-plist.py --file research/raw/dl-XXXX.ipa
  scripts/range-info-plist.py --url <cdn-url>
"""
from __future__ import annotations

import argparse
import io
import sys
import zipfile
from pathlib import Path
from urllib.request import Request, urlopen


def read_local(path: Path, nbytes: int) -> bytes:
    with path.open("rb") as f:
        return f.read(nbytes)


def read_range(url: str, nbytes: int) -> bytes:
    req = Request(url, headers={"Range": f"bytes=0-{nbytes-1}"})
    with urlopen(req, timeout=60) as resp:
        print("status", resp.status, "content-range", resp.headers.get("Content-Range"))
        return resp.read()


def try_plist(blob: bytes) -> None:
    bio = io.BytesIO(blob)
    try:
        with zipfile.ZipFile(bio) as zf:
            names = zf.namelist()
            plists = [n for n in names if n.endswith("Info.plist")]
            print("zip members in prefix:", len(names))
            print("Info.plist candidates:", plists[:10])
            if plists:
                data = zf.read(plists[0])
                print("read", plists[0], "bytes", len(data), "magic", data[:8])
    except zipfile.BadZipFile as exc:
        print("prefix is not a complete zip yet:", exc)
        print("это нормально: центральный каталог ZIP в конце файла.")
        print("практичный путь: локальный header + поиск PK\\x03\\x04 на Payload/*.app/Info.plist")


def main() -> int:
    p = argparse.ArgumentParser()
    p.add_argument("--file")
    p.add_argument("--url")
    p.add_argument("--bytes", type=int, default=2_000_000)
    args = p.parse_args()
    if bool(args.file) == bool(args.url):
        print("укажите ровно один из --file / --url", file=sys.stderr)
        return 2
    blob = read_local(Path(args.file), args.bytes) if args.file else read_range(args.url, args.bytes)
    print("got", len(blob), "bytes")
    try_plist(blob)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
