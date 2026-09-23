#!/usr/bin/env python3
"""Range-чтение Info.plist из IPA.

ZIP держит центральный каталог в конце, поэтому префикс в 2 МБ почти никогда
не является валидным архивом. Алгоритм совпадает с ipatool-rs
`crates/ipatool-core/src/ipa/partial_zip.rs`:

1. Range на хвост (до 64 КБ + 22 байта) → EOCD / ZIP64 EOCD
2. Range на центральный каталог → запись Payload/*.app/Info.plist
3. Range на local header + сжатые данные → inflate

Использование:
  python3 scripts/range-info-plist.py --file research/raw/ipa/VK-887160195.ipa
  python3 scripts/range-info-plist.py --url '<свежий cdn-url>'
"""
from __future__ import annotations

import argparse
import plistlib
import struct
import sys
import zlib
from pathlib import Path
from urllib.request import Request, urlopen

LOCAL_SIG = 0x04034B50
CENTRAL_SIG = 0x02014B50
EOCD_SIG = 0x06054B50
ZIP64_EOCD_SIG = 0x06064B50
ZIP64_LOCATOR_SIG = 0x07064B50
EOCD_MIN = 22
ZIP64_LOCATOR = 20
ZIP64_EOCD_MIN = 56
MAX_COMMENT = 65535
ZIP32_MAX = 0xFFFFFFFF
ZIP16_MAX = 0xFFFF


class Reader:
    def __init__(self, size: int):
        self.size = size
        self.bytes_fetched = 0
        self.requests = 0

    def read(self, start: int, length: int) -> bytes:
        raise NotImplementedError


class FileReader(Reader):
    def __init__(self, path: Path):
        super().__init__(path.stat().st_size)
        self.path = path

    def read(self, start: int, length: int) -> bytes:
        self.requests += 1
        with self.path.open("rb") as fh:
            fh.seek(start)
            data = fh.read(length)
        self.bytes_fetched += len(data)
        return data


class UrlReader(Reader):
    def __init__(self, url: str):
        req = Request(url, headers={"Range": "bytes=0-0", "Accept-Encoding": "identity"})
        with urlopen(req, timeout=60) as resp:
            cr = resp.headers.get("Content-Range") or ""
            status = resp.status
            if status != 206:
                raise SystemExit(f"ожидали 206, получили {status}")
            try:
                size = int(cr.rsplit("/", 1)[1])
            except Exception as exc:
                raise SystemExit(f"нет Content-Range: {cr!r}") from exc
        super().__init__(size)
        self.url = url
        self.requests = 1
        self.bytes_fetched = 1  # bytes=0-0
        print(f"CDN 206, size={size}")

    def read(self, start: int, length: int) -> bytes:
        if length <= 0:
            return b""
        end = min(start + length - 1, self.size - 1)
        req = Request(
            self.url,
            headers={
                "Range": f"bytes={start}-{end}",
                "Accept-Encoding": "identity",
            },
        )
        with urlopen(req, timeout=60) as resp:
            if resp.status != 206:
                raise SystemExit(f"range {start}-{end}: HTTP {resp.status}")
            data = resp.read()
        self.requests += 1
        self.bytes_fetched += len(data)
        return data


def u16(buf: bytes, off: int) -> int:
    return struct.unpack_from("<H", buf, off)[0]


def u32(buf: bytes, off: int) -> int:
    return struct.unpack_from("<I", buf, off)[0]


def u64(buf: bytes, off: int) -> int:
    return struct.unpack_from("<Q", buf, off)[0]


def find_eocd(tail: bytes, tail_start: int) -> dict:
    if len(tail) < EOCD_MIN:
        raise SystemExit("хвост короче EOCD")
    for pos in range(len(tail) - EOCD_MIN, -1, -1):
        if u32(tail, pos) != EOCD_SIG:
            continue
        comment_len = u16(tail, pos + 20)
        if pos + EOCD_MIN + comment_len != len(tail):
            continue
        return {
            "offset": tail_start + pos,
            "entries": u16(tail, pos + 10),
            "cd_size": u32(tail, pos + 12),
            "cd_offset": u32(tail, pos + 16),
        }
    raise SystemExit("EOCD не найден")


def zip64_directory(reader: Reader, eocd: dict) -> tuple[int, int]:
    loc = reader.read(eocd["offset"] - ZIP64_LOCATOR, ZIP64_LOCATOR)
    if u32(loc, 0) != ZIP64_LOCATOR_SIG:
        raise SystemExit("нет ZIP64 locator")
    eocd64_off = u64(loc, 8)
    rec = reader.read(eocd64_off, ZIP64_EOCD_MIN)
    if u32(rec, 0) != ZIP64_EOCD_SIG:
        raise SystemExit("нет ZIP64 EOCD")
    return u64(rec, 40), u64(rec, 48)  # size, offset


def is_target(name: str) -> bool:
    return (
        name.startswith("Payload/")
        and name.endswith(".app/Info.plist")
        and "Watch/" not in name
        and name.count("/") == 2
    )


def parse_cd(cd: bytes) -> dict:
    pos = 0
    while pos < len(cd):
        if u32(cd, pos) != CENTRAL_SIG:
            raise SystemExit(f"битый central directory at {pos}")
        flags = u16(cd, pos + 8)
        method = u16(cd, pos + 10)
        name_len = u16(cd, pos + 28)
        extra_len = u16(cd, pos + 30)
        comment_len = u16(cd, pos + 32)
        name = cd[pos + 46 : pos + 46 + name_len].decode("utf-8", "replace")
        extra = cd[pos + 46 + name_len : pos + 46 + name_len + extra_len]
        entry = {
            "name": name,
            "method": method,
            "flags": flags,
            "comp": u32(cd, pos + 20),
            "uncomp": u32(cd, pos + 24),
            "local": u32(cd, pos + 42),
        }
        # ZIP64 extra
        if (
            entry["comp"] == ZIP32_MAX
            or entry["uncomp"] == ZIP32_MAX
            or entry["local"] == ZIP32_MAX
        ):
            epos = 0
            while epos + 4 <= len(extra):
                hid = u16(extra, epos)
                dsz = u16(extra, epos + 2)
                data = extra[epos + 4 : epos + 4 + dsz]
                if hid == 1:
                    dpos = 0
                    if entry["uncomp"] == ZIP32_MAX:
                        entry["uncomp"] = u64(data, dpos)
                        dpos += 8
                    if entry["comp"] == ZIP32_MAX:
                        entry["comp"] = u64(data, dpos)
                        dpos += 8
                    if entry["local"] == ZIP32_MAX:
                        entry["local"] = u64(data, dpos)
                    break
                epos += 4 + dsz
        if is_target(name):
            return entry
        pos = pos + 46 + name_len + extra_len + comment_len
    raise SystemExit("Payload/*.app/Info.plist не найден")


def extract_plist(reader: Reader) -> tuple[dict, dict]:
    tail_len = min(reader.size, MAX_COMMENT + EOCD_MIN)
    tail = reader.read(reader.size - tail_len, tail_len)
    eocd = find_eocd(tail, reader.size - tail_len)
    if (
        eocd["entries"] == ZIP16_MAX
        or eocd["cd_size"] == ZIP32_MAX
        or eocd["cd_offset"] == ZIP32_MAX
    ):
        cd_size, cd_off = zip64_directory(reader, eocd)
    else:
        cd_size, cd_off = eocd["cd_size"], eocd["cd_offset"]
    cd = reader.read(cd_off, cd_size)
    entry = parse_cd(cd)
    local = reader.read(entry["local"], 30)
    if u32(local, 0) != LOCAL_SIG:
        raise SystemExit("битый local header")
    name_len = u16(local, 26)
    extra_len = u16(local, 28)
    data_off = entry["local"] + 30 + name_len + extra_len
    compressed = reader.read(data_off, entry["comp"])
    if entry["flags"] & 1:
        raise SystemExit("зашифрованный Info.plist")
    if entry["method"] == 0:
        raw = compressed
    elif entry["method"] == 8:
        raw = zlib.decompress(compressed, -15)
    else:
        raise SystemExit(f"сжатие {entry['method']} не поддержано")
    plist = plistlib.loads(raw)
    stats = {
        "ipa_size": reader.size,
        "requests": reader.requests,
        "bytes_fetched": reader.bytes_fetched,
        "cd_size": cd_size,
        "entry": entry["name"],
        "plist_bytes": len(raw),
        "share": round(100 * reader.bytes_fetched / reader.size, 4),
    }
    return plist, stats


def main() -> int:
    p = argparse.ArgumentParser()
    p.add_argument("--file")
    p.add_argument("--url")
    p.add_argument("--prefix-bytes", type=int, default=2_000_000,
                   help="контрольный прогон «прочитать префикс как zip»")
    args = p.parse_args()
    if bool(args.file) == bool(args.url):
        print("укажите ровно один из --file / --url", file=sys.stderr)
        return 2

    if args.file:
        path = Path(args.file)
        # контрольный префикс
        blob = path.read_bytes()[: args.prefix_bytes]
        import io, zipfile
        try:
            zipfile.ZipFile(io.BytesIO(blob))
            print(f"префикс {len(blob)} байт оказался валидным zip (нетипично)")
        except zipfile.BadZipFile as exc:
            print(f"префикс {len(blob)} байт не zip: {exc}")
        reader = FileReader(path)
    else:
        reader = UrlReader(args.url)

    plist, stats = extract_plist(reader)
    interesting = {
        k: plist.get(k)
        for k in (
            "CFBundleIdentifier",
            "CFBundleDisplayName",
            "CFBundleShortVersionString",
            "CFBundleVersion",
            "MinimumOSVersion",
            "UIDeviceFamily",
        )
        if k in plist
    }
    print("stats", stats)
    print("plist", interesting)
    return 0


if __name__ == "__main__":
    # Fix FileReader: I used a broken open. Rewrite read method cleanly via class.
    raise SystemExit(main())
