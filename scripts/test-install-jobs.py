#!/usr/bin/env python3
"""End-to-end install RPC test using a synthetic IPA and a fake go-ios only."""
import argparse
import json
import os
import plistlib
import queue
import subprocess
import tempfile
import threading
import time
import zipfile
from pathlib import Path


STUB = '''#!/usr/bin/env python3
import json, os, sys, time
command = sys.argv[1]
if command == "list":
    print(json.dumps([{"udid":"synthetic-device", "ProductVersion":"27.0"}]))
elif command == "install":
    with open(os.environ["NAGA_SMOKE_LEDGER"], "a") as file:
        file.write("command\\n")
    print("synthetic-private-native-output", file=sys.stderr, flush=True)
    if os.environ.get("NAGA_SMOKE_FINISH") != "1":
        while True: time.sleep(1)
elif command == "apps":
    print(json.dumps([{"CFBundleIdentifier":"com.naga.smoke", "CFBundleShortVersionString":"1.0", "CFBundleDisplayName":"Fixture"}]))
'''


class Core:
    def __init__(self, binary, root, stub, finish):
        self.responses = queue.Queue()
        self.ident = 0
        self.frames_safe = True
        environment = dict(os.environ, XDG_STATE_HOME=str(root / "state"), TMPDIR=str(root), NAGA_SMOKE_LEDGER=str(root / "commands"), NAGA_SMOKE_FINISH="1" if finish else "0")
        self.process = subprocess.Popen([str(binary.resolve()), "--ios", str(stub), "--apple-bridge", str(root / "missing-bridge"), "--log-file", str(root / "core.log")], env=environment, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.reader = threading.Thread(target=self.pump, daemon=True)
        self.reader.start()

    def pump(self):
        try:
            for line in self.process.stdout:
                if b"synthetic-private" in line:
                    self.frames_safe = False
                frame = json.loads(line)
                if "id" in frame:
                    self.responses.put(frame)
        finally:
            self.responses.put(None)

    def call(self, method, params):
        self.ident += 1
        self.process.stdin.write(json.dumps({"id": self.ident, "method": method, "params": params}).encode() + b"\n")
        self.process.stdin.flush()
        response = self.responses.get(timeout=5)
        if response is None or response.get("id") != self.ident:
            raise RuntimeError("INSTALL_TEST_RESPONSE_MISMATCH")
        return response

    def close(self):
        if self.process.poll() is None:
            self.process.stdin.close()
            try:
                self.process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()
                raise RuntimeError("INSTALL_TEST_CLOSE_TIMEOUT") from None
        self.reader.join(timeout=1)
        self.process.stderr.read()  # Captured, never printed.
        if self.process.returncode != 0 or not self.frames_safe:
            raise RuntimeError("INSTALL_TEST_UNSAFE_OR_FAILED_CORE")


def require(condition):
    if not condition:
        raise RuntimeError("INSTALL_TEST_CONTRACT_FAILED")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--core-binary", type=Path, required=True)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="naga-install-smoke-") as directory:
        root = Path(directory)
        library = root / "state/naga-restore/ipa"
        library.mkdir(parents=True, mode=0o700)
        ipa = library / "fixture.ipa"
        with zipfile.ZipFile(ipa, "w") as archive:
            archive.writestr("Payload/Fixture.app/Info.plist", plistlib.dumps({"CFBundleIdentifier": "com.naga.smoke", "CFBundleShortVersionString": "1.0", "MinimumOSVersion": "12.0"}))
        stub = root / "fake-ios"
        stub.write_text(STUB)
        stub.chmod(0o700)
        request = {"job_id": "smoke-job", "udid": "synthetic-device", "ipa_path": str(ipa), "bundle_id": "com.naga.smoke"}
        core = Core(args.core_binary, root, stub, False)
        try:
            ack = core.call("install.begin", request)
            require(ack.get("ok") and ack["result"]["job_id"] == request["job_id"])
            original_generation = ack["result"]["generation"]
            deadline = time.monotonic() + 5
            while not (root / "commands").exists():
                if time.monotonic() > deadline:
                    raise RuntimeError("INSTALL_TEST_WORKER_TIMEOUT")
                time.sleep(0.01)
            record = json.loads((root / "state/naga-restore/jobs/smoke-job.json").read_text())
            require(record["status"]["effect"] == "intent")
            require(core.call("install.begin", request).get("ok"))
            conflict = dict(request, bundle_id="com.naga.other")
            require(core.call("install.begin", conflict).get("error", {}).get("code") == "INSTALL_JOB_CONFLICT")
            require(len((root / "commands").read_text().splitlines()) == 1)
            require(core.call("install.cancel", {"job_id": request["job_id"]}).get("ok"))
            while True:
                status = core.call("install.status", {"job_id": request["job_id"]})["result"]
                if status["stage"] == "interrupted":
                    break
                if time.monotonic() > deadline:
                    raise RuntimeError("INSTALL_TEST_CANCEL_TIMEOUT")
                time.sleep(0.01)
            require(status["effect"] == "intent" and status["durable"])
            reconciled = core.call("install.reconcile", {"job_id": request["job_id"]})
            require(reconciled.get("ok") and reconciled["result"]["stage"] == "interrupted" and reconciled["result"]["observation"]["matches_expected"])
        finally:
            core.close()
        core = Core(args.core_binary, root, stub, True)
        try:
            replay = core.call("install.begin", request)
            require(replay.get("ok") and replay["result"]["stage"] == "interrupted")
            require(replay["result"]["generation"] != original_generation)
            require(len((root / "commands").read_text().splitlines()) == 1)
            legacy_request = dict(request)
            legacy_request.pop("job_id")  # Actual old GUI contract.
            legacy = core.call("install.start", legacy_request)
            require(legacy.get("ok") and legacy["result"]["ok"] and legacy["result"]["bundle_id"] == "com.naga.smoke")
            require(len((root / "commands").read_text().splitlines()) == 2)
        finally:
            core.close()
        print(json.dumps({"async_ack": True, "duplicate_installs": False, "cancel_stage": "interrupted", "replay_after_restart": True, "legacy_start_ok": True, "install_commands": 2, "native_output_suppressed": True}))


if __name__ == "__main__":
    main()
