#!/usr/bin/env python3
"""Probe the pinned Apple redownload route for an explicitly selected own session.

No login, purchase, account-region change or device operation. Store responses
and secrets stay in memory; optional original IPA and delivery data are private.
Protocol reference: majd/ipatool b0fe32d8a1499c91969a490288cb32b30abd6072.
"""
import argparse
import base64
import hashlib
import importlib.util
import json
import os
import plistlib
import re
import subprocess
import tempfile
import time
import uuid
import zipfile
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import parse_qs, urlencode, urlsplit
from urllib.request import Request, build_opener

SPEC = importlib.util.spec_from_file_location("saved_session_probe", Path(__file__).with_name("probe-saved-store-session.py"))
SAVED = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SAVED)
COUNTRIES = {"143480":"TR", "143469":"RU", "143441":"US"}
DISPATCH_HOST = "downloaddispatch.itunes.apple.com"
ROUTES = {"redownload":"/r/redownload", "update":"/up/updateProduct",
          "ent":"/WebObjects/DownloadDispatch.woa/wa/ent/download"}
MAX_RESPONSE = 4*1024*1024
MAX_PACKAGE = 1024*1024*1024


class ProbeError(Exception):
    pass


def emit(stage, **fields):
    print(json.dumps(dict(stage=stage, **fields), ensure_ascii=False), flush=True)


def exchange(opener, request):
    try:
        response = opener.open(request, timeout=45)
    except HTTPError as error:
        response = error
    with response:
        blob = response.read(MAX_RESPONSE+1)
        status = response.code
        backend = any(response.headers.get(name) for name in ("Apple-Originating-System", "X-Responding-Instance"))
    if len(blob) > MAX_RESPONSE:
        raise ProbeError("RESPONSE_TOO_LARGE")
    return status, blob, backend


def dispatch_endpoint(value, route):
    if not isinstance(value,str):
        raise ProbeError("DISPATCH_ENDPOINT_MISSING")
    parsed = urlsplit(value)
    if parsed.scheme != "https" or parsed.netloc != DISPATCH_HOST or parsed.path != ROUTES[route] or parsed.query or parsed.fragment or "?" in value:
        raise ProbeError("DISPATCH_ENDPOINT_REJECTED")
    return value


def fetch_routes(opener, guid):
    request = Request("https://init.itunes.apple.com/bag.xml?"+urlencode({"guid":guid}), headers={"User-Agent":SAVED.UA,"Accept":"application/xml"})
    status, blob, _ = exchange(opener,request)
    if status != 200:
        raise ProbeError("BAG_HTTP_ERROR")
    outer = plistlib.loads(blob)
    bag = plistlib.loads(outer["bag"]) if isinstance(outer.get("bag"),bytes) else outer.get("urlBag",outer)
    result = {"redownload":dispatch_endpoint(bag.get("redownloadProduct"),"redownload")}
    if bag.get("updateProduct"):
        result["update"] = dispatch_endpoint(bag["updateProduct"],"update")
    if bag.get("volumeStoreDownloadProduct"):
        result["ent"] = dispatch_endpoint(bag["volumeStoreDownloadProduct"],"ent")
    return result


def lookup(opener, app_id, country, expected_bundle):
    for platform in ("enterprisestore","iphone","ipad"):
        query = urlencode({"version":"2","id":app_id,"p":"mdm-lockup","caller":"MDM","platform":platform,"cc":country.lower(),"l":"en"})
        request = Request("https://uclient-api.itunes.apple.com/WebObjects/MZStorePlatform.woa/wa/lookup?"+query,headers={"User-Agent":SAVED.UA})
        status, blob, _ = exchange(opener,request)
        if status != 200:
            raise ProbeError("CATALOG_HTTP_ERROR")
        item = json.loads(blob).get("results",{}).get(str(app_id))
        if not isinstance(item,dict) or not item.get("offers"):
            continue
        if item.get("bundleId") != expected_bundle:
            raise ProbeError("CATALOG_BUNDLE_MISMATCH")
        offer = item["offers"][0]
        version = str((offer.get("version") or {}).get("externalId") or "")
        if not version:
            version = parse_qs(offer.get("buyParams") or "").get("appExtVrsId",[""])[0]
        if not re.fullmatch(r"[1-9]\d{0,19}",version):
            raise ProbeError("CATALOG_VERSION_MISSING")
        emit("catalog", app_id=app_id,country=country,platform=platform,version_id=version,bundle_matches=True)
        return version
    raise ProbeError("CATALOG_APP_NOT_FOUND")


def message_class(message):
    text = str(message or "").lower()
    if "no longer available" in text or "removed" in text:
        return "AVAILABILITY_MESSAGE"
    if "terms" in text or "conditions" in text:
        return "TERMS_MESSAGE"
    if "sign in" in text or "login" in text:
        return "SIGN_IN_MESSAGE"
    return "OTHER" if text else "NONE"


def summarize(status, blob, backend, app_id, version, bundle):
    result = {"app_id":app_id,"version_id":version,"http_status":status,"response_bytes":len(blob),"has_backend_header":backend}
    try:
        payload = plistlib.loads(blob)
    except (ValueError,plistlib.InvalidFileException):
        result.update(outcome="NO_STORE_VERDICT",plist=False)
        return result,None
    if not isinstance(payload,dict):
        result.update(outcome="UNKNOWN_RESPONSE",plist=True)
        return result,None
    failure = str(payload.get("failureType") or "")
    songs = payload.get("songList")
    category = message_class(payload.get("customerMessage"))
    result.update(plist=True,failure_type=failure if re.fullmatch(r"-?\d{0,5}",failure) else "OTHER",
                  message_class=category,song_list_count=len(songs) if isinstance(songs,list) else None)
    if failure:
        outcomes = {"2034":"SESSION_NOT_USABLE","2042":"SESSION_NOT_USABLE","1008":"DEVICE_VERIFICATION_REQUIRED",
                    "3038":"TERMS_REQUIRED","9610":"LICENSE_NOT_CONFIRMED"}
        result["outcome"] = outcomes.get(failure,"STORE_ERROR")
    elif status != 200:
        result["outcome"] = "HTTP_ERROR"
    elif category != "NONE":
        result["outcome"] = "STORE_AVAILABILITY_MESSAGE" if category=="AVAILABILITY_MESSAGE" else "STORE_MESSAGE"
    elif not isinstance(songs,list) or len(songs)!=1 or not isinstance(songs[0],dict):
        result["outcome"] = "EMPTY_SONGLIST" if songs==[] else "UNKNOWN_RESPONSE"
    else:
        item = songs[0]
        metadata = item.get("metadata")
        if not isinstance(metadata,dict) or str(metadata.get("itemId")) != str(app_id) or str(metadata.get("softwareVersionExternalIdentifier")) != version or metadata.get("softwareVersionBundleId") != bundle:
            result["outcome"] = "DELIVERY_IDENTITY_MISMATCH"
            return result,None
        sinfs = item.get("sinfs")
        has_url = isinstance(item.get("URL"),str) and bool(item["URL"])
        valid_sinfs = isinstance(sinfs,list) and bool(sinfs) and all(isinstance(x,dict) and isinstance(x.get("sinf"),bytes) and x["sinf"] for x in sinfs)
        result.update(has_url=has_url,sinf_count=len(sinfs) if isinstance(sinfs,list) else 0)
        result["outcome"] = "DOWNLOAD_INFO_AVAILABLE" if has_url and valid_sinfs else "DOWNLOAD_INFO_INCOMPLETE"
        if result["outcome"] == "DOWNLOAD_INFO_AVAILABLE":
            return result,item
    return result,None


def probe(opener, endpoint, account, cookies, app_id, version, bundle, guid, route):
    endpoint = dispatch_endpoint(endpoint,route)
    headers = {"User-Agent":SAVED.UA,"Content-Type":"application/x-apple-plist",
               "iCloud-DSID":str(account["directory_services_id"]),"X-Dsid":str(account["directory_services_id"])}
    if cookies:
        headers["Cookie"] = cookies
    body = plistlib.dumps({"creditDisplay":"","guid":guid,"salableAdamId":app_id,"serialNumber":"0","appExtVrsId":version})
    request = Request(endpoint+"?"+urlencode({"guid":guid}),data=body,headers=headers,method="POST")
    status, blob, backend = exchange(opener,request)
    result,item = summarize(status,blob,backend,app_id,version,bundle)
    result["route"] = route
    return result,item


def generate_auth_data(helper,account,guid,root):
    progress = root/"native-progress.json"
    environment = dict(os.environ,XDG_CACHE_HOME=str(root/"cache"),TMPDIR=str(root),NAGA_REDOWNLOAD_PROGRESS=str(progress))
    emit("native",outcome="PREPARING_DOWNLOAD_AUTH_DATA",progress_file=str(progress))
    result = subprocess.run([str(helper.resolve())],input=json.dumps({"guid":guid,"dsid":str(account["directory_services_id"])}).encode(),
                            capture_output=True,timeout=390,cwd=root,env=environment)
    if result.returncode!=0 or len(result.stdout)>128*1024:
        raise ProbeError("NATIVE_HELPER_FAILED")
    payload = json.loads(result.stdout)
    if not payload.get("ok"):
        allowed = {"APPLE_ASSET_LOAD_FAILED","APPLE_ASSET_TIMEOUT","DOWNLOAD_AUTH_DATA_FAILED","NATIVE_PANIC","INVALID_HARDWARE_ID","INVALID_ACCOUNT_ID","INVALID_INPUT"}
        raise ProbeError(payload.get("code") if payload.get("code") in allowed else "NATIVE_HELPER_FAILED")
    blob = payload.get("blob")
    if not isinstance(blob,str) or not 0 < len(base64.b64decode(blob,validate=True)) <= 65536:
        raise ProbeError("NATIVE_HELPER_DATA_INVALID")
    emit("native",outcome="DOWNLOAD_AUTH_DATA_READY")
    return blob


def probe_ent(opener,endpoint,account,cookies,app_id,version,bundle,guid,blob):
    endpoint = dispatch_endpoint(endpoint,"ent")
    hardware = bytes.fromhex(guid)
    serial = base64.b64encode(bytes((0x54,0xc8,0xb0,0xa9,0x88))+hardware[2:]).decode()
    headers = {"User-Agent":"Configurator/2.18 (Macintosh; OS X 15.3.2; 24D81) AppleWebKit/0620.2.4.11.6",
               "Content-Type":"application/x-www-form-urlencoded; charset=utf-8","X-Apple-Store-Front":str(account["store_front"]),
               "X-Token":str(account["password_token"]),"iCloud-DSID":str(account["directory_services_id"]),"X-Dsid":str(account["directory_services_id"])}
    if cookies:
        headers["Cookie"] = cookies
    body = plistlib.dumps({"creditDisplay":"","guid":guid,"salableAdamId":str(app_id),"serialNumber":serial,"kbsync":blob,"externalVersionId":version})
    request = Request(endpoint+"?"+urlencode({"guid":guid}),data=body,headers=headers,method="POST")
    status, response, backend = exchange(opener,request)
    result,item = summarize(status,response,backend,app_id,version,bundle)
    result["route"] = "ent"
    return result,item


def probe_chain(opener,routes,account,cookies,app_id,version,bundle,guid,route,role,country,catalog_country):
    current = "redownload" if route=="auto" else route
    result,item = probe(opener,routes[current],account,cookies,app_id,version,bundle,guid,current)
    emit("store",role=role,session_country=country,catalog_country=catalog_country,**result)
    eligible = result.get("outcome")=="STORE_AVAILABILITY_MESSAGE" or (
        result.get("outcome")=="NO_STORE_VERDICT" and result.get("http_status")==500 and result.get("response_bytes")==0)
    if route=="auto" and item is None and eligible and "update" in routes:
        result,item = probe(opener,routes["update"],account,cookies,app_id,version,bundle,guid,"update")
        emit("store",role=role,session_country=country,catalog_country=catalog_country,**result)
    return result,item


def package_url(value):
    parsed = urlsplit(value)
    host = parsed.hostname or ""
    if parsed.scheme != "https" or parsed.username or parsed.password or parsed.port not in (None,443) or parsed.fragment or not any(host==domain or host.endswith("."+domain) for domain in ("apple.com","itunes.apple.com","mzstatic.com")):
        raise ProbeError("PACKAGE_URL_REJECTED")
    return value


def download_original(opener,item,app_id,bundle,root):
    # Deliberately use a fresh request with no cookies, DSID or account token.
    request = Request(package_url(item["URL"]),headers={"User-Agent":SAVED.UA})
    destination = root/(str(app_id)+".original.ipa")
    temporary = root/(str(app_id)+".partial")
    digest = hashlib.sha256()
    count = 0
    deadline = time.monotonic()+600
    with opener.open(request,timeout=45) as response:
        if response.code != 200:
            raise ProbeError("PACKAGE_HTTP_ERROR")
        declared = response.headers.get("Content-Length")
        expected = int(declared) if declared is not None else None
        if expected is not None and expected > MAX_PACKAGE:
            raise ProbeError("PACKAGE_TOO_LARGE")
        with temporary.open("xb") as output:
            os.chmod(temporary,0o600)
            while True:
                chunk = response.read(1024*1024)
                if not chunk:
                    break
                count += len(chunk)
                if count > MAX_PACKAGE or time.monotonic() > deadline:
                    raise ProbeError("PACKAGE_LIMIT_EXCEEDED")
                digest.update(chunk)
                output.write(chunk)
        if expected is not None and count != expected:
            raise ProbeError("PACKAGE_INCOMPLETE")
    with zipfile.ZipFile(temporary) as archive:
        roots = [name for name in archive.namelist() if re.fullmatch(r"Payload/[^/]+\.app/Info\.plist",name)]
        if len(roots)!=1 or archive.getinfo(roots[0]).file_size > 1024*1024:
            raise ProbeError("PACKAGE_MAIN_BUNDLE_INVALID")
        info = plistlib.loads(archive.read(roots[0]))
        if info.get("CFBundleIdentifier") != bundle or "iPhoneOS" not in info.get("CFBundleSupportedPlatforms",[]):
            raise ProbeError("PACKAGE_PLATFORM_OR_BUNDLE_MISMATCH")
        if archive.testzip() is not None:
            raise ProbeError("PACKAGE_CRC_FAILED")
    temporary.rename(destination)
    delivery = root/(str(app_id)+".delivery.plist")
    with delivery.open("xb") as output:
        os.chmod(delivery,0o600)
        # Preserve only the original metadata/SINF for offline IPA assembly.
        plistlib.dump({"metadata":item["metadata"],"sinfs":item["sinfs"]},output,fmt=plistlib.FMT_BINARY)
    return {"outcome":"ORIGINAL_PACKAGE_DOWNLOADED","bytes":count,"sha256":digest.hexdigest(),"crc_ok":True,
            "bundle_matches":True,"platform":"iPhoneOS","original_file":str(destination),"delivery_file":str(delivery)}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--session-file",type=Path,required=True)
    parser.add_argument("--slot",choices=("A","B","C"),default="A")
    parser.add_argument("--expected-country",choices=("TR","RU","US"),required=True)
    parser.add_argument("--target-catalog-country",choices=("TR","RU","US"),help="public metadata only; account/session country stays unchanged")
    parser.add_argument("--app-id",type=int,default=985746746)
    parser.add_argument("--bundle-id",default="com.hammerandchisel.discord")
    parser.add_argument("--control-app-id",type=int,default=979100289)
    parser.add_argument("--control-bundle-id",default="Z846JV8G4X.com.hichip.CamHi")
    parser.add_argument("--download",action="store_true",help="download the target package when Apple returns it")
    parser.add_argument("--download-control",action="store_true",help="also download the control package")
    parser.add_argument("--route",choices=("auto",)+tuple(ROUTES),default="auto")
    parser.add_argument("--native-helper",type=Path,help="locally built helper for the ent/download route; private stdin/stdout")
    args = parser.parse_args(argv)
    if min(args.app_id,args.control_app_id)<=0 or args.app_id==args.control_app_id:
        parser.error("positive, distinct app IDs required")
    for value in (args.bundle_id,args.control_bundle_id):
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9.-]{0,254}",value):
            parser.error("invalid bundle identifier")
    if args.route=="ent" and (not args.native_helper or not args.native_helper.is_file()):
        parser.error("ent route requires an existing native helper")
    try:
        account = SAVED.read_account(args.session_file)
        if account["email"].lower() != SAVED.slot_email(args.slot).lower():
            emit("session",outcome="ACCOUNT_SLOT_MISMATCH"); return 2
        sf = str(account.get("store_front","")).split("-",1)[0].split(",",1)[0]
        country = COUNTRIES.get(sf,"UNKNOWN")
        if country != args.expected_country:
            emit("session",outcome="STOREFRONT_MISMATCH"); return 2
        emit("session",country=country,same_slot=True,source="saved_own_probe")
        os.umask(0o077)
        root = Path(tempfile.mkdtemp(prefix="naga-redownload-"))
        public = build_opener(SAVED.NoRedirect())
        store = build_opener(SAVED.NoRedirect())
        guid = f"{uuid.getnode():012X}"
        routes = fetch_routes(public,guid)
        if args.route!="auto" and args.route not in routes:
            raise ProbeError("REQUESTED_ROUTE_NOT_IN_BAG")
        emit("bag",routes=sorted(routes),endpoint_host=DISPATCH_HOST)
        cookies = SAVED.cookie_header()
        blob = generate_auth_data(args.native_helper,account,guid,root) if args.route=="ent" else None
        cases = [("control",args.control_app_id,args.control_bundle_id,country),
                 ("target",args.app_id,args.bundle_id,args.target_catalog_country or country)]
        for role,app_id,bundle,catalog_country in cases:
            version = lookup(public,app_id,catalog_country,bundle)
            if args.route=="ent":
                result,item = probe_ent(store,routes["ent"],account,cookies,app_id,version,bundle,guid,blob)
                emit("store",role=role,session_country=country,catalog_country=catalog_country,**result)
            else:
                result,item = probe_chain(store,routes,account,cookies,app_id,version,bundle,guid,args.route,role,country,catalog_country)
            if item is None:
                emit("result",role=role,outcome="NO_PACKAGE",artifact_dir=str(root))
                return 2
            if args.download and (role=="target" or args.download_control):
                downloaded = download_original(public,item,app_id,bundle,root)
                emit("download",role=role,app_id=app_id,**downloaded)
        emit("result",outcome="TARGET_DOWNLOADED" if args.download else "TARGET_INFO_AVAILABLE",artifact_dir=str(root))
        return 0
    except Exception as error:
        known = error.args[0] if isinstance(error,ProbeError) and error.args and re.fullmatch(r"[A-Z_]+",str(error.args[0])) else "PROBE_FAILED"
        emit("result",outcome=known,error_type=type(error).__name__)
        return 3


if __name__=="__main__":
    raise SystemExit(main())
