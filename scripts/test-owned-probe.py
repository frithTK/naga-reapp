#!/usr/bin/env python3
"""Validate owned-app probe sequencing and privacy against a synthetic core."""
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PROBE = ROOT / "scripts/probe-owned-download.py"
FAKE = r'''#!/usr/bin/env python3
import json, os, plistlib, sys, zipfile
from pathlib import Path
scenario = os.environ["NAGA_OWNED_PROBE_CASE"]
for line in sys.stdin:
    request = json.loads(line)
    method = request["method"]
    with open(os.environ["NAGA_OWNED_PROBE_CALLS"], "a") as file:
        file.write(method + "\n")
    response = {"id":request["id"], "ok":True}
    if method == "auth.slots":
        response["result"] = {"slots":[{"name":"A", "email":"synthetic-private@example.invalid"}]}
    elif method == "auth.status":
        response["result"] = {"logged_in":scenario not in ("needs_2fa", "auth_204"),
            "email":"synthetic-private@example.invalid", "country":"RU" if scenario=="wrong_country" else "TR",
            "password":"synthetic-private-password", "password_token":"synthetic-private-token", "directory_services_id":"synthetic-private-id"}
    elif method == "auth.login":
        if scenario == "auth_204":
            response.update(ok=False, error={"code":"APPLE_SERVICE_CHANGED", "message":"synthetic-private-message",
                "raw":"Error: login failed\n\nCaused by:\n    unexpected response: empty response (HTTP 204 No Content)\nsynthetic-private-token"})
        else:
            response["result"] = {"state":"needs_2fa"}
    elif method == "app.versions":
        response.update(ok=False, error={"code":"OWNED_BUT_NOT_SERVED", "raw":"synthetic-private-token"})
    elif method == "download.start":
        response["result"] = {"job_id":"synthetic-job"}
    else:
        raise SystemExit(3)
    print(json.dumps(response), flush=True)
    if method == "download.start":
        folder = Path(os.environ["XDG_STATE_HOME"])/"naga-restore/ipa"
        folder.mkdir(parents=True)
        path=folder/"synthetic.ipa"
        with zipfile.ZipFile(path,"w") as file:
            file.writestr("Payload/Test.app/Info.plist", plistlib.dumps({"CFBundleIdentifier":"com.naga.fixture","CFBundleShortVersionString":"1.0","CFBundleVersion":"1"}))
        print(json.dumps({"event":"download.done","params":{"job":"synthetic-job","path":str(path)}}), flush=True)
'''


def main():
    spec = importlib.util.spec_from_file_location("owned_probe", PROBE)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    error = module.safe_error({"code":"APPLE_SERVICE_CHANGED", "raw":"Error: login failed\nCaused by:\n empty response (HTTP 204 No Content)\nsynthetic-private-token"})
    assert error["http_statuses"] == [204] and "synthetic-private" not in json.dumps(error)
    with tempfile.TemporaryDirectory(prefix="naga-owned-fixture-") as directory:
        root = Path(directory)
        fake = root/"core"
        fake.write_text(FAKE)
        fake.chmod(0o700)
        for scenario in ("needs_2fa", "auth_204", "wrong_country", "versions_empty"):
            ledger = root/(scenario+".calls")
            result = subprocess.run([sys.executable,str(PROBE),"--core-binary",str(fake),"--app-id","985746746","--login-slot","A","--expected-country","TR","--download"],
                env=dict(os.environ,NAGA_OWNED_PROBE_CASE=scenario,NAGA_OWNED_PROBE_CALLS=str(ledger)),capture_output=True,text=True,timeout=10)
            assert "synthetic-private" not in result.stdout + result.stderr
            frames = [json.loads(line) for line in result.stdout.splitlines()]
            summary = json.loads(Path(frames[-1]["summary_file"]).read_text())
            assert "synthetic-private" not in json.dumps(summary)
            calls = ledger.read_text().splitlines()
            assert not any(method.startswith(("device.", "install.")) or method=="app.claimLicense" for method in calls)
            if scenario == "versions_empty":
                assert result.returncode==0 and "download.start" in calls
                assert any(frame.get("stage")=="download" and frame.get("ok") is True for frame in frames)
            else:
                assert result.returncode==2 and "app.versions" not in calls and "download.start" not in calls
            if scenario == "auth_204":
                assert next(frame["error"]["http_statuses"] for frame in frames if frame.get("stage")=="login" and frame.get("ok") is False)==[204]
    print(json.dumps({"privacy":True,"auth_gate":True,"country_gate":True,"empty_versions_direct_download":True,"device_and_purchase_calls":False}))


if __name__=="__main__":
    main()
