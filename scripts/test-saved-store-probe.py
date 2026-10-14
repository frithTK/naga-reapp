#!/usr/bin/env python3
"""Offline checks for saved-session probe privacy, account gates and requests."""
import contextlib
import importlib.util
import io
import json
import plistlib
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.parse import urlsplit

SPEC = importlib.util.spec_from_file_location("saved_store_probe", Path(__file__).with_name("probe-saved-store-session.py"))
PROBE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PROBE)
PRIVATE = "synthetic-private"
ACCOUNT = {"email":PRIVATE+"@example.invalid", "password_token":PRIVATE+"-token",
           "directory_services_id":PRIVATE+"-dsid", "store_front":"143480-1,34", "pod":"9"}
ARGS = ["--session-file","unused.json","--app-id","985746746","--expected-country","TR"]


class Response:
    def __init__(self, payload, status=200):
        self.code = status
        self.headers = {"Apple-Originating-System":"MZFinance", "X-Token":PRIVATE}
        self.blob = plistlib.dumps(payload)

    def read(self, limit):
        return self.blob[:limit]

    def __enter__(self):
        return self

    def __exit__(self, *args):
        pass


class SavedProbeTests(unittest.TestCase):
    def invoke(self, account=ACCOUNT, email=ACCOUNT["email"], args=ARGS, results=()):
        output = io.StringIO()
        with patch.object(PROBE,"read_account",return_value=account), \
             patch.object(PROBE,"slot_email",return_value=email), \
             patch.object(PROBE,"cookie_header",return_value=PRIVATE), \
             patch.object(PROBE,"probe",side_effect=results) as network, \
             contextlib.redirect_stdout(output):
            code = PROBE.main(args)
        self.assertNotIn(PRIVATE, output.getvalue())
        return code, network.call_args_list, output.getvalue()

    def test_account_and_country_gate_before_network(self):
        for account,email in ((ACCOUNT,"different@example.invalid"), (dict(ACCOUNT,store_front="143469-1,34"),ACCOUNT["email"])):
            with self.subTest(account=account["store_front"]):
                code,calls,_ = self.invoke(account,email)
                self.assertEqual(code,2)
                self.assertEqual(calls,[])

    def test_control_uses_session_then_only_target_overrides_header(self):
        code,calls,_ = self.invoke(args=ARGS+["--control-app-id","564177498","--compare-storefront","RU"],
                                  results=[{"outcome":"DOWNLOAD_INFO_AVAILABLE"},{"outcome":"EMPTY_SONGLIST"}])
        self.assertEqual(code,0)
        self.assertEqual([call.args[2:] for call in calls],[(564177498,False,None),(985746746,True,"RU")])
        self.assertEqual(ACCOUNT["store_front"],"143480-1,34")

    def test_session_failure_stops_before_target(self):
        code,calls,_ = self.invoke(args=ARGS+["--control-app-id","564177498"],results=[{"outcome":"SESSION_NOT_USABLE"}])
        self.assertEqual(code,2)
        self.assertEqual(len(calls),1)

    def test_exceptions_hide_private_message(self):
        code,_,output = self.invoke(results=ValueError(PRIVATE))
        self.assertEqual(code,3)
        self.assertIn("PROBE_FAILED",output)

    def test_saved_debug_prefix_is_parsed_without_output(self):
        with tempfile.TemporaryDirectory(prefix="naga-saved-fixture-") as directory:
            path = Path(directory)/"session.json"
            path.write_text('debug {invalid}\n'+json.dumps(ACCOUNT)+'\n')
            self.assertEqual(PROBE.read_account(path),ACCOUNT)

    def test_cookie_domains_and_pod_are_constrained(self):
        with tempfile.TemporaryDirectory(prefix="naga-cookie-fixture-") as directory:
            home = Path(directory)
            (home/".ipatool").mkdir()
            values = ["fixture="+PRIVATE+"; Domain=.apple.com; Path=/",
                      "untrusted="+PRIVATE+"; Domain=apple.com.example.invalid; Path=/"]
            (home/".ipatool/cookies.json").write_text("\n".join(json.dumps({"raw_cookie":value}) for value in values))
            with patch.object(PROBE.Path,"home",return_value=home):
                cookies = PROBE.cookie_header()
            self.assertIn("fixture=",cookies)
            self.assertNotIn("untrusted=",cookies)
        with patch.object(PROBE,"build_opener") as network:
            with self.assertRaisesRegex(ValueError,"INVALID_POD"):
                PROBE.probe(dict(ACCOUNT,pod="9.example.invalid"),PRIVATE,985746746,True)
            network.assert_not_called()

    def test_summaries_and_request_destination(self):
        song = {"URL":"https://example.invalid/"+PRIVATE,"sinfs":[{"sinf":PRIVATE}],
                "metadata":{"softwareVersionExternalIdentifiers":[1,2],"softwareVersionBundleId":PRIVATE}}
        cases = [({"songList":[song]},200,"DOWNLOAD_INFO_AVAILABLE"),
                 ({"songList":[]},200,"EMPTY_SONGLIST"),
                 ({"songList":[{"metadata":PRIVATE}]},200,"DOWNLOAD_INFO_INCOMPLETE"),
                 ({"songList":[],"failureType":"9610"},200,"LICENSE_NOT_CONFIRMED"),
                 ({"songList":[song],"failureType":"2034"},200,"SESSION_NOT_USABLE"),
                 ({"songList":[],"failureType":PRIVATE},200,"STORE_ERROR"),
                 ({"songList":[song]},403,"HTTP_ERROR")]
        for payload,status,outcome in cases:
            with self.subTest(outcome=outcome):
                payload["customerMessage"] = PRIVATE
                with patch.object(PROBE,"build_opener") as factory:
                    factory.return_value.open.return_value = Response(payload,status)
                    result = PROBE.probe(ACCOUNT,PRIVATE,985746746,True,"RU")
                self.assertNotIn(PRIVATE,json.dumps(result))
                self.assertEqual(result["outcome"],outcome)
                request = factory.return_value.open.call_args.args[0]
                url = urlsplit(request.full_url)
                self.assertEqual((url.scheme,url.hostname,url.path),("https","p9-buy.itunes.apple.com","/WebObjects/MZFinance.woa/wa/volumeStoreDownloadProduct"))
                self.assertEqual(request.get_header("X-apple-store-front"),"143469-1,34")
                body = plistlib.loads(request.data)
                self.assertEqual(body["salableAdamId"],"985746746")
                self.assertNotIn("externalVersionId",body)

    def test_redirects_are_not_followed(self):
        self.assertIsNone(PROBE.NoRedirect().redirect_request(None,None,302,"",{},"https://example.invalid"))
        error = HTTPError("https://p9-buy.itunes.apple.com",302,"redirect",{},io.BytesIO(b""))
        with patch.object(PROBE,"build_opener") as factory:
            factory.return_value.open.side_effect = error
            result = PROBE.probe(ACCOUNT,PRIVATE,985746746,False)
        self.assertEqual(result["http_status"],302)
        self.assertEqual(result["outcome"],"NO_STORE_VERDICT")


if __name__ == "__main__":
    unittest.main()
