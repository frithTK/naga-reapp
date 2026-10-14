#!/usr/bin/env python3
"""Offline regression checks for redownload request, privacy and IPA validation."""
import contextlib
import base64
import importlib.util
import io
import json
import plistlib
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import patch
from types import SimpleNamespace
from urllib.parse import urlsplit

SPEC = importlib.util.spec_from_file_location("redownload_probe",Path(__file__).with_name("probe-redownload.py"))
PROBE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PROBE)
PRIVATE = "synthetic-private"
ACCOUNT = {"email":PRIVATE+"@example.invalid","password_token":PRIVATE,"directory_services_id":PRIVATE,"store_front":"143480-1,34"}
BUNDLE = "com.naga.fixture"
ENDPOINT = "https://downloaddispatch.itunes.apple.com/r/redownload"
GUID = "001122334455"


def delivery(app_id=42,version="123",bundle=BUNDLE):
    return {"URL":"https://iosapps.itunes.apple.com/"+PRIVATE,"sinfs":[{"id":1,"sinf":PRIVATE.encode()}],
            "metadata":{"itemId":app_id,"softwareVersionExternalIdentifier":version,"softwareVersionBundleId":bundle,"userName":PRIVATE}}


class Response:
    def __init__(self,blob,status=200):
        self.code = status
        self.headers = {"Content-Length":str(len(blob)),"Apple-Originating-System":"MZFinance"}
        self.data = io.BytesIO(blob)

    def read(self,limit):
        return self.data.read(limit)

    def __enter__(self):
        return self

    def __exit__(self,*args):
        self.data.close()


class RedownloadTests(unittest.TestCase):
    def test_strict_dispatch_endpoints(self):
        self.assertEqual(PROBE.dispatch_endpoint(ENDPOINT,"redownload"),ENDPOINT)
        for url in (ENDPOINT+"?",ENDPOINT+"?token="+PRIVATE,ENDPOINT+"#secret",ENDPOINT.replace("https:","http:"),
                    ENDPOINT.replace("apple.com","apple.com.example.invalid"),ENDPOINT.replace("/r/redownload","/r/buyProduct"),
                    ENDPOINT.replace("//","//user:password@"),ENDPOINT.replace(".com/",".com:443/")):
            with self.subTest(url=url):
                with self.assertRaises(PROBE.ProbeError):
                    PROBE.dispatch_endpoint(url,"redownload")

    def test_pinned_request_without_purchase_or_login(self):
        item = delivery()
        with patch.object(PROBE,"exchange",return_value=(200,plistlib.dumps({"songList":[item]}),True)) as http:
            result,actual = PROBE.probe(None,ENDPOINT,ACCOUNT,PRIVATE,42,"123",BUNDLE,GUID,"redownload")
        self.assertEqual(actual,item)
        self.assertEqual(result["outcome"],"DOWNLOAD_INFO_AVAILABLE")
        self.assertNotIn(PRIVATE,json.dumps(result))
        request = http.call_args.args[1]
        self.assertEqual(request.full_url,ENDPOINT+"?guid="+GUID)
        body = plistlib.loads(request.data)
        self.assertEqual(body,{"salableAdamId":42,"guid":GUID,"creditDisplay":"","serialNumber":"0","appExtVrsId":"123"})
        self.assertIsNone(request.get_header("X-token"))
        self.assertIsNone(request.get_header("X-apple-store-front"))

    def test_response_verdicts_and_privacy(self):
        cases = [("2034","SESSION_NOT_USABLE"),("1008","DEVICE_VERIFICATION_REQUIRED"),("3038","TERMS_REQUIRED"),
                 ("9610","LICENSE_NOT_CONFIRMED"),("5002","STORE_ERROR"),(PRIVATE,"STORE_ERROR")]
        for failure,outcome in cases:
            blob = plistlib.dumps({"failureType":failure,"customerMessage":PRIVATE,"songList":[delivery()]})
            result,item = PROBE.summarize(200,blob,True,42,"123",BUNDLE)
            self.assertEqual(result["outcome"],outcome)
            self.assertIsNone(item)
            self.assertNotIn(PRIVATE,json.dumps(result))
        result,item = PROBE.summarize(200,plistlib.dumps({"songList":[]}),True,42,"123",BUNDLE)
        self.assertEqual(result["outcome"],"EMPTY_SONGLIST")
        self.assertIsNone(item)

    def test_other_app_or_version_is_not_accepted(self):
        for item in (delivery(app_id=43),delivery(version="456"),delivery(bundle="com.other.app")):
            result,actual = PROBE.summarize(200,plistlib.dumps({"songList":[item]}),True,42,"123",BUNDLE)
            self.assertEqual(result["outcome"],"DELIVERY_IDENTITY_MISMATCH")
            self.assertIsNone(actual)

    def test_catalog_has_no_auth_and_selects_version(self):
        blobs = [json.dumps({"results":{}}).encode(),json.dumps({"results":{"42":{"bundleId":BUNDLE,"offers":[{"buyParams":"appExtVrsId=123&token="+PRIVATE}]}}}).encode()]
        output = io.StringIO()
        with patch.object(PROBE,"exchange",side_effect=[(200,x,False) for x in blobs]) as http,contextlib.redirect_stdout(output):
            version = PROBE.lookup(None,42,"US",BUNDLE)
        self.assertEqual(version,"123")
        self.assertNotIn(PRIVATE,output.getvalue())
        for call in http.call_args_list:
            request = call.args[1]
            self.assertIsNone(request.get_header("Cookie"))
            self.assertIsNone(request.get_header("X-dsid"))
            self.assertEqual(urlsplit(request.full_url).hostname,"uclient-api.itunes.apple.com")

    def test_account_and_country_gate_before_network(self):
        arguments = ["--session-file","unused","--expected-country","TR"]
        for account,email in ((ACCOUNT,"other@example.invalid"),(dict(ACCOUNT,store_front="143469-1,34"),ACCOUNT["email"])):
            output = io.StringIO()
            with patch.object(PROBE.SAVED,"read_account",return_value=account),patch.object(PROBE.SAVED,"slot_email",return_value=email), \
                 patch.object(PROBE,"build_opener") as network,contextlib.redirect_stdout(output):
                self.assertEqual(PROBE.main(arguments),2)
            network.assert_not_called()
            self.assertNotIn(PRIVATE,output.getvalue())

    def test_failed_control_stops_before_target(self):
        output = io.StringIO()
        arguments = ["--session-file","unused","--expected-country","TR","--target-catalog-country","US"]
        with tempfile.TemporaryDirectory(prefix="naga-redownload-fixture-") as directory, \
             patch.object(PROBE.SAVED,"read_account",return_value=ACCOUNT),patch.object(PROBE.SAVED,"slot_email",return_value=ACCOUNT["email"]), \
             patch.object(PROBE.SAVED,"cookie_header",return_value=PRIVATE),patch.object(PROBE.tempfile,"mkdtemp",return_value=directory), \
             patch.object(PROBE,"fetch_routes",return_value={"redownload":ENDPOINT}),patch.object(PROBE,"lookup",return_value="123") as lookup, \
             patch.object(PROBE,"probe",return_value=({"outcome":"DEVICE_VERIFICATION_REQUIRED"},None)) as request, \
             contextlib.redirect_stdout(output):
            self.assertEqual(PROBE.main(arguments),2)
        self.assertEqual(lookup.call_count,1)
        self.assertEqual(request.call_count,1)
        self.assertNotIn(PRIVATE,output.getvalue())

    def test_update_fallback_is_bounded_and_preserves_pin(self):
        routes = {"redownload":ENDPOINT,"update":"https://downloaddispatch.itunes.apple.com/up/updateProduct"}
        cases = [({"outcome":"NO_STORE_VERDICT","http_status":500,"response_bytes":0},2),
                 ({"outcome":"STORE_AVAILABILITY_MESSAGE","http_status":200},2),
                 ({"outcome":"SESSION_NOT_USABLE","http_status":200},1),
                 ({"outcome":"NO_STORE_VERDICT","http_status":403,"response_bytes":0},1),
                 ({"outcome":"EMPTY_SONGLIST","http_status":200},1)]
        for initial,count in cases:
            with self.subTest(initial=initial),patch.object(PROBE,"probe",side_effect=[(initial,None),({"outcome":"DOWNLOAD_INFO_AVAILABLE"},delivery())]) as request,contextlib.redirect_stdout(io.StringIO()):
                PROBE.probe_chain(None,routes,ACCOUNT,PRIVATE,42,"123",BUNDLE,GUID,"auto","target","TR","US")
            self.assertEqual(request.call_count,count)
            for call in request.call_args_list:
                self.assertEqual(call.args[4:8],(42,"123",BUNDLE,GUID))

    def test_native_auth_data_stays_in_private_process_io(self):
        blob = base64.b64encode(PRIVATE.encode()).decode()
        helper_result = SimpleNamespace(returncode=0,stdout=json.dumps({"ok":True,"blob":blob}).encode())
        output = io.StringIO()
        with tempfile.TemporaryDirectory(prefix="naga-native-fixture-") as directory, \
             patch.object(PROBE.subprocess,"run",return_value=helper_result) as process,contextlib.redirect_stdout(output):
            actual = PROBE.generate_auth_data(Path(directory)/"helper",ACCOUNT,GUID,Path(directory))
        self.assertEqual(actual,blob)
        self.assertNotIn(PRIVATE,output.getvalue())
        self.assertNotIn(blob,output.getvalue())
        self.assertNotIn(PRIVATE,str(process.call_args.args))
        private_input = json.loads(process.call_args.kwargs["input"])
        self.assertEqual(private_input["dsid"],PRIVATE)
        self.assertTrue(process.call_args.kwargs["capture_output"])
        self.assertEqual(process.call_args.kwargs["timeout"],390)

    def test_ent_request_uses_bound_auth_and_keeps_summary_private(self):
        endpoint = "https://downloaddispatch.itunes.apple.com/WebObjects/DownloadDispatch.woa/wa/ent/download"
        blob = base64.b64encode(PRIVATE.encode()).decode()
        with patch.object(PROBE,"exchange",return_value=(200,plistlib.dumps({"songList":[delivery()]}),True)) as http:
            result,item = PROBE.probe_ent(None,endpoint,ACCOUNT,PRIVATE,42,"123",BUNDLE,GUID,blob)
        self.assertEqual(result["outcome"],"DOWNLOAD_INFO_AVAILABLE")
        self.assertNotIn(PRIVATE,json.dumps(result))
        self.assertNotIn(blob,json.dumps(result))
        request = http.call_args.args[1]
        self.assertEqual(request.get_header("X-token"),PRIVATE)
        self.assertEqual(request.get_header("X-apple-store-front"),ACCOUNT["store_front"])
        body = plistlib.loads(request.data)
        self.assertEqual(body["externalVersionId"],"123")
        self.assertNotIn("appExtVrsId",body)
        self.assertEqual(body["kbsync"],blob)

    def test_download_checks_bundle_platform_crc_and_no_credentials(self):
        for platform,expected_success in (("iPhoneOS",True),("AppleTVOS",False)):
            buffer = io.BytesIO()
            with zipfile.ZipFile(buffer,"w") as archive:
                archive.writestr("Payload/Fixture.app/Info.plist",plistlib.dumps({"CFBundleIdentifier":BUNDLE,"CFBundleSupportedPlatforms":[platform]}))
                archive.writestr("Payload/Fixture.app/Fixture",b"fixture")
            with tempfile.TemporaryDirectory(prefix="naga-package-fixture-") as directory,patch.object(PROBE,"build_opener") as factory:
                opener = factory.return_value
                opener.open.return_value = Response(buffer.getvalue())
                if expected_success:
                    result = PROBE.download_original(opener,delivery(),42,BUNDLE,Path(directory))
                    self.assertTrue(result["crc_ok"])
                    self.assertNotIn(PRIVATE,json.dumps(result))
                    self.assertEqual(Path(result["original_file"]).stat().st_mode&0o777,0o600)
                    self.assertEqual(Path(result["delivery_file"]).stat().st_mode&0o777,0o600)
                else:
                    with self.assertRaisesRegex(PROBE.ProbeError,"PACKAGE_PLATFORM_OR_BUNDLE_MISMATCH"):
                        PROBE.download_original(opener,delivery(),42,BUNDLE,Path(directory))
                request = opener.open.call_args.args[0]
                self.assertIsNone(request.get_header("Cookie"))
                self.assertIsNone(request.get_header("X-dsid"))

    def test_untrusted_package_host_is_rejected(self):
        for url in ("https://iosapps.itunes.apple.com.example.invalid/file.ipa","http://iosapps.itunes.apple.com/file.ipa","https://user:secret@iosapps.itunes.apple.com/file.ipa"):
            with self.assertRaises(PROBE.ProbeError):
                PROBE.package_url(url)


if __name__=="__main__":
    unittest.main()
