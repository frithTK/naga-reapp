#!/usr/bin/env python3
"""Read-only volumeStore probe with an explicitly selected saved own session.

Credentials, cookies, URLs and DRM data stay in memory. No auth/purchase,
keyring mutation, region change, alternate CDN or device operation.
"""
import argparse
import json
import plistlib
import re
import uuid
from http.cookies import SimpleCookie
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

ROOT = Path(__file__).resolve().parents[1]
UA = "Configurator/2.17 (Macintosh; OS X 15.2; 24C5089c) AppleWebKit/0620.1.16.11.6"


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, request, fp, code, message, headers, newurl):
        return None


def read_account(path):
    text = path.read_text(errors="replace")
    decoder = json.JSONDecoder()
    for index, char in enumerate(text):
        if char != "{":
            continue
        try:
            account, _ = decoder.raw_decode(text[index:])
        except ValueError:
            continue
        if isinstance(account, dict) and all(account.get(name) for name in ("email", "password_token", "directory_services_id")):
            return account
    raise ValueError("SAVED_SESSION_MISSING")


def slot_email(slot):
    for path in (Path.home()/".config/naga-restore/accounts.env", Path.home()/".config/restore/accounts.env"):
        if not path.is_file():
            continue
        for line in path.read_text().splitlines():
            line = line.strip()
            if line.startswith("#") or "=" not in line:
                continue
            key, value = line.removeprefix("export ").split("=", 1)
            if key.strip() == "RESTORE_"+slot+"_EMAIL":
                value = value.strip()
                if len(value)>1 and value[0]==value[-1] and value[0] in ("'", '"'):
                    value = value[1:-1]
                return value
        break
    return ""


def cookie_header():
    path = Path.home()/".ipatool/cookies.json"
    pairs = []
    if not path.is_file():
        return ""
    for line in path.read_text().splitlines():
        try:
            raw = json.loads(line).get("raw_cookie", "")
            cookie = SimpleCookie(raw)
            for morsel in cookie.values():
                domain = morsel["domain"].lstrip(".").lower()
                if domain and (domain == "apple.com" or domain.endswith(".apple.com")):
                    pair = morsel.OutputString(attrs=[])
                    if "\r" not in pair and "\n" not in pair:
                        pairs.append(pair)
        except (ValueError, TypeError):
            continue
    return "; ".join(pairs)


def probe(account, cookies, app_id, with_token, requested_storefront=None):
    pod = str(account.get("pod") or "9")
    if not re.fullmatch(r"\d{1,3}", pod):
        raise ValueError("INVALID_POD")
    host = "p"+pod+"-buy.itunes.apple.com"
    guid = f"{uuid.getnode():012X}"
    url = "https://"+host+"/WebObjects/MZFinance.woa/wa/volumeStoreDownloadProduct?guid="+guid
    headers = {"User-Agent":UA, "Content-Type":"application/x-apple-plist", "Accept":"*/*",
               "iCloud-DSID":str(account["directory_services_id"]), "X-Dsid":str(account["directory_services_id"])}
    if cookies:
        headers["Cookie"] = cookies
    if with_token:
        storefront = str(account["store_front"])
        if requested_storefront:
            numeric = {"TR":"143480","RU":"143469","US":"143441"}[requested_storefront]
            storefront = re.sub(r"^\d+",numeric,storefront)
        headers.update({"X-Apple-Store-Front":storefront, "X-Token":str(account["password_token"])})
    body = plistlib.dumps({"salableAdamId":str(app_id), "guid":guid, "creditDisplay":""})
    request = Request(url, data=body, headers=headers, method="POST")
    opener = build_opener(NoRedirect())
    try:
        response = opener.open(request, timeout=45)
    except HTTPError as error:
        response = error
    with response:
        status = response.code
        blob = response.read(4*1024*1024+1)
        has_backend_header = any(response.headers.get(key) for key in ("Apple-Originating-System", "X-Responding-Instance"))
    result = {"app_id":app_id, "headers":"cookie_dsid_token_storefront" if with_token else "cookie_dsid",
              "requested_storefront":requested_storefront or "SESSION",
              "http_status":status, "response_bytes":len(blob), "has_backend_header":has_backend_header}
    if len(blob) > 4*1024*1024:
        result.update(plist=False, outcome="RESPONSE_TOO_LARGE")
        return result
    try:
        payload = plistlib.loads(blob)
    except (ValueError, plistlib.InvalidFileException):
        result.update(plist=False, outcome="NO_STORE_VERDICT")
        return result
    if not isinstance(payload, dict):
        result.update(plist=True, outcome="UNKNOWN_RESPONSE")
        return result
    failure = str(payload.get("failureType") or "")
    result["failure_type"] = failure if re.fullmatch(r"-?\d{0,5}", failure) else "OTHER"
    songs = payload.get("songList")
    result.update(plist=True, song_list_count=len(songs) if isinstance(songs,list) else None)
    if failure in ("2034","2042","1008"):
        result["outcome"] = "SESSION_NOT_USABLE"
    elif failure == "9610":
        result["outcome"] = "LICENSE_NOT_CONFIRMED"
    elif failure:
        result["outcome"] = "STORE_ERROR"
    elif status != 200:
        result["outcome"] = "HTTP_ERROR"
    elif isinstance(songs,list) and songs and isinstance(songs[0],dict):
        item = songs[0]
        metadata = item.get("metadata") or {}
        metadata = metadata if isinstance(metadata,dict) else {}
        sinfs = item.get("sinfs")
        versions = metadata.get("softwareVersionExternalIdentifiers")
        has_url = isinstance(item.get("URL"),str) and bool(item["URL"])
        result.update(outcome="DOWNLOAD_INFO_AVAILABLE" if has_url else "DOWNLOAD_INFO_INCOMPLETE", has_url=has_url,
                      sinf_count=len(sinfs) if isinstance(sinfs,list) else 0,
                      versions_count=len(versions) if isinstance(versions,list) else 0)
    elif isinstance(songs,list) and not songs:
        result["outcome"] = "EMPTY_SONGLIST"
    else:
        result["outcome"] = "UNKNOWN_RESPONSE"
    return result


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--session-file",type=Path,required=True)
    parser.add_argument("--slot",choices=("A","B","C"),default="A")
    parser.add_argument("--app-id",type=int,required=True)
    parser.add_argument("--expected-country",choices=("TR","RU","US"),required=True)
    parser.add_argument("--control-app-id",type=int)
    parser.add_argument("--compare-storefront",choices=("TR","RU","US"),help="override only one request header; does not change the account")
    args = parser.parse_args(argv)
    if args.app_id<=0 or args.control_app_id is not None and args.control_app_id<=0:
        parser.error("app IDs must be positive")
    if args.control_app_id == args.app_id:
        parser.error("control app ID must differ from the target")
    try:
        account = read_account(args.session_file)
        if account["email"].lower() != slot_email(args.slot).lower():
            print(json.dumps({"stage":"session","outcome":"ACCOUNT_SLOT_MISMATCH"})); return 2
        sf = str(account.get("store_front","")).split("-",1)[0].split(",",1)[0]
        country = {"143480":"TR","143469":"RU","143441":"US"}.get(sf,"UNKNOWN")
        print(json.dumps({"stage":"session","source":"saved_own_probe","country":country,"same_slot":True}),flush=True)
        if country != args.expected_country:
            print(json.dumps({"stage":"session","outcome":"STOREFRONT_MISMATCH"})); return 2
        cookies = cookie_header()
        ids = ([args.control_app_id] if args.control_app_id else [])+[args.app_id]
        for app_id in ids:
            variants = [(True,args.compare_storefront)] if args.compare_storefront and app_id==args.app_id else [(False,None),(True,None)]
            for with_token, storefront in variants:
                result = probe(account,cookies,app_id,with_token,storefront)
                print(json.dumps(result,ensure_ascii=False),flush=True)
                if result.get("outcome") == "DOWNLOAD_INFO_AVAILABLE":
                    break
                if result.get("outcome") == "SESSION_NOT_USABLE":
                    return 2
        return 0
    except Exception as error:
        print(json.dumps({"stage":"probe","outcome":"PROBE_FAILED","error_type":type(error).__name__}),flush=True)
        return 3


if __name__=="__main__":
    raise SystemExit(main())
