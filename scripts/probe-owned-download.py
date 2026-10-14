#!/usr/bin/env python3
"""Probe an already acquired app through Reapp; print only safe summaries.

No purchase, region change, device operation or raw auth dump. Login is opt-in
and uses an existing configured slot; passwords/codes never enter argv here.
IPA, metadata and core logs remain in a private temporary probe directory.
"""
import argparse
import collections
import json
import os
import plistlib
import queue
import re
import signal
import subprocess
import tempfile
import threading
import time
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ERROR_CODES = {
    "NOT_LOGGED_IN", "NEEDS_2FA", "BAD_CREDENTIALS", "SESSION_EXPIRED",
    "APP_NOT_OWNED", "APP_UNAVAILABLE", "OWNED_BUT_NOT_SERVED", "STORE_FORBIDDEN",
    "TRANSIENT_STORE_ERROR", "APPLE_SERVICE_CHANGED", "ACCOUNT_BUSY",
    "ACCOUNT_MISMATCH_LIBRARY", "INVALID_PATH", "DISK_FULL", "CANCELLED", "INTERNAL",
}


def safe_error(error):
    error = error if isinstance(error, dict) else {}
    code = error.get("code")
    raw = str(error.get("raw", "")).lower()
    raw = re.sub(r"\x1b\[[0-9;]*[a-zA-Z]", "", raw)
    lines = raw.splitlines()
    start = next((index for index, line in enumerate(lines) if "error:" in line or "caused by:" in line), len(lines))
    errors = "\n".join(lines[start:])
    statuses = sorted({int(status) for status in re.findall(r"(?:http(?:\s+status)?[ :=]*|auth response status[^\n]*?status=)(\d{3})", raw) if 100 <= int(status) <= 599})
    return {
        "code": code if code in ERROR_CODES else "UNCLASSIFIED",
        "permission_denied": any(x in raw for x in ("operation not permitted", "permission denied", "read-only file system")),
        "network_error": any(x in raw for x in ("dns error", "failed to lookup", "connection refused", "network is unreachable", "error sending request")),
        "http_statuses": statuses,
        "auth_signature_unsupported": "action signature" in raw and any(x in raw for x in ("cannot produce", "no action signature")),
        "auth_request_sent": "sending auth request" in raw,
        "sap_established": "sap session established" in raw,
        "sap_certificate_received": "fetched sap setup certificate" in raw,
        "error_categories": [name for name, phrases in {
            "tls": ("tls", "ssl", "certificate"), "connection": ("connection", "connect", "tcp", "network"),
            "sap": ("sap", "unicorn", "emulat"), "storage": ("keychain", "keyring", "write", "store cookie"),
            "http": ("http", "request", "response", "status"), "parse": ("parse", "plist", "deserialize"),
            "signature": ("signature", "signsap", "sign-sap"), "timeout": ("timeout", "timed out"),
            "system": ("file", "directory", "os error", "errno"),
        }.items() if any(phrase in errors for phrase in phrases)],
    }


def diagnose_tool_login(slot):
    """Compare direct tool exit with the core's mapped error; never dump auth."""
    values = {}
    for path in (Path.home() / ".config/naga-restore/accounts.env", Path.home() / ".config/restore/accounts.env"):
        if not path.is_file():
            continue
        for line in path.read_text().splitlines():
            line = line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            key, value = line.removeprefix("export ").split("=", 1)
            value = value.strip()
            if len(value) > 1 and value[0] == value[-1] and value[0] in ("'", '"'):
                value = value[1:-1]
            values[key.strip()] = value
        break
    email, password = values.get("RESTORE_" + slot + "_EMAIL"), values.get("RESTORE_" + slot + "_PASSWORD")
    if not email or not password:
        return {"ok": False, "code": "CONFIGURED_SLOT_MISSING"}
    passphrase = os.environ.get("RESTORE_KEYCHAIN_PASSPHRASE") or values.get("RESTORE_KEYCHAIN_PASSPHRASE") or "restore-local-keychain"
    process = subprocess.Popen(
        [str(ROOT / "tools/bin/ipatool"), "--format", "json", "--verbose", "--keychain-passphrase", passphrase,
         "auth", "login", "--email", email, "--password", password],
        stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, start_new_session=True,
    )
    try:
        stdout, stderr = process.communicate(timeout=150)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
        process.communicate()
        return {"ok": False, "code": "TOOL_TIMEOUT"}
    return {"ok": process.returncode == 0, "exit_code": process.returncode,
            "signal": -process.returncode if process.returncode < 0 else None,
            "stdout_bytes": len(stdout), "stderr_bytes": len(stderr),
            "error": safe_error({"raw": (stdout + b"\n" + stderr).decode(errors="replace")}) if process.returncode else None,
            "stderr_categories": [name for name in ("sap", "failed", "error", "http", "connection", "plist", "unicorn", "buffer", "missing", "rejected", "signature", "2fa", "code", "password", "timeout", "certificate", "setup", "invalid", "traceback", "fault", "panic") if name in stderr.decode(errors="replace").lower()]}


class Core:
    def __init__(self, binary, directory):
        environment = dict(os.environ, XDG_STATE_HOME=str(directory / "state"), NAGA_ROOT=str(ROOT))
        self.events = collections.deque(maxlen=512)
        self.event_lock = threading.Lock()
        self.responses = queue.Queue()
        self.ident = 0
        self.log = open(directory / "process.log", "xb")
        os.chmod(directory / "process.log", 0o600)
        self.process = subprocess.Popen(
            [str(binary), "--ipatool", str(ROOT / "tools/bin/ipatool"),
             "--ios", str(directory / "disabled-ios"), "--apple-bridge", str(directory / "disabled-bridge"),
             "--log-file", str(directory / "core.log")],
            env=environment, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=self.log,
            start_new_session=True,
        )
        self.reader = threading.Thread(target=self.read, daemon=True)
        self.reader.start()

    def read(self):
        try:
            for line in self.process.stdout:
                try:
                    frame = json.loads(line)
                except (ValueError, UnicodeError):
                    continue  # Never forward an unexpected native line.
                if "id" in frame:
                    self.responses.put(frame)
                elif "event" in frame:
                    with self.event_lock:
                        self.events.append(frame)
        finally:
            self.responses.put(None)

    def call(self, method, params=None, timeout=60):
        self.ident += 1
        self.process.stdin.write(json.dumps({"id": self.ident, "method": method, "params": params or {}}).encode() + b"\n")
        self.process.stdin.flush()
        frame = self.responses.get(timeout=timeout)
        if frame is None or frame.get("id") != self.ident:
            raise RuntimeError("CORE_RESPONSE_MISSING")
        return frame

    def download_result(self, job_id, timeout):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            with self.event_lock:
                frames = list(self.events)
                self.events.clear()
            for frame in frames:
                params = frame.get("params") or {}
                if params.get("job") != job_id:
                    continue
                if frame["event"] in {"download.done", "download.failed", "download.cancelled"}:
                    return frame
            if self.process.poll() is not None:
                raise RuntimeError("CORE_EXITED")
            time.sleep(0.1)
        self.call("download.cancel", {"job_id": job_id}, timeout=10)
        raise RuntimeError("DOWNLOAD_DEADLINE")

    def close(self):
        if self.process.poll() is None:
            self.process.stdin.close()
            try:
                self.process.wait(timeout=15)
            except subprocess.TimeoutExpired:
                os.killpg(self.process.pid, signal.SIGKILL)
                self.process.wait(timeout=5)
        self.reader.join(timeout=1)
        self.log.close()


def inspect(path):
    with zipfile.ZipFile(path) as archive:
        names = archive.namelist()
        main = next(name for name in names if name.startswith("Payload/") and name.endswith(".app/Info.plist") and name.count("/") == 2)
        info = plistlib.loads(archive.read(main))
        return {"bundle_id": info.get("CFBundleIdentifier"), "version": info.get("CFBundleShortVersionString"),
                "build": info.get("CFBundleVersion"), "minimum_ios": info.get("MinimumOSVersion"),
                "bytes": path.stat().st_size, "has_sinf": any(name.lower().endswith(".sinf") for name in names)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--app-id", type=int, required=True)
    parser.add_argument("--core-binary", type=Path, default=ROOT / "core/bin/naga-core")
    parser.add_argument("--login-slot", choices=("A", "B", "C"))
    parser.add_argument("--expected-slot", choices=("A", "B", "C"), help="check the configured account without starting login")
    parser.add_argument("--diagnose-tool-login", action="store_true")
    parser.add_argument("--download", action="store_true")
    parser.add_argument("--expected-country", choices=("TR", "RU", "US"))
    parser.add_argument("--download-timeout", type=int, default=300)
    args = parser.parse_args()
    if args.app_id <= 0 or not 1 <= args.download_timeout <= 900:
        parser.error("use a positive app ID and a download timeout of 1..900 seconds")
    if args.diagnose_tool_login and not args.login_slot:
        parser.error("--diagnose-tool-login requires --login-slot")
    os.umask(0o077)
    directory = Path(tempfile.mkdtemp(prefix="naga-owned-probe-"))
    report = {"app_id": args.app_id, "steps": []}

    def record(stage, **values):
        item = dict(stage=stage, **values)
        report["steps"].append(item)
        print(json.dumps(item, ensure_ascii=False), flush=True)
        (directory / "summary.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")

    core = None
    try:
        if args.diagnose_tool_login:
            result = diagnose_tool_login(args.login_slot)
            record("tool_login_diagnostic", **result)
            if not result.get("ok"):
                return 2
        core = Core(args.core_binary.resolve(), directory)
        slots_response = core.call("auth.slots")
        slots = (slots_response.get("result") or {}).get("slots", [])
        expected_slot = args.expected_slot or args.login_slot
        expected_email = next((slot.get("email") for slot in slots if slot.get("name") == expected_slot), None)
        if args.expected_slot and not expected_email:
            record("auth", ok=False, code="CONFIGURED_SLOT_MISSING")
            return 2
        response = core.call("auth.status")
        account = response.get("result") or {}
        if not response.get("ok"):
            record("auth_status", ok=False, error=safe_error(response.get("error")))
            return 2
        record("auth_status", logged_in=bool(account.get("logged_in")), country=account.get("country") or "UNKNOWN")
        if not account.get("logged_in"):
            if not args.login_slot:
                record("auth", ok=False, code="LOGIN_REQUIRED")
                return 2
            if not expected_email:
                record("auth", ok=False, code="CONFIGURED_SLOT_MISSING")
                return 2
            record("login", state="STARTED", slot=args.login_slot)
            response = core.call("auth.login", {"slot": args.login_slot, "use_slot_password": True}, timeout=150)
            if not response.get("ok"):
                record("login", ok=False, error=safe_error(response.get("error")))
                return 2
            state = (response.get("result") or {}).get("state")
            record("login", state=state if state in {"needs_2fa", "logged_in"} else "UNKNOWN")
            if state != "logged_in":
                return 2
            response = core.call("auth.status")
            if not response.get("ok"):
                record("auth_status", ok=False, error=safe_error(response.get("error")))
                return 2
            account = response.get("result") or {}
            record("auth_status", logged_in=bool(account.get("logged_in")), country=account.get("country") or "UNKNOWN")
        if expected_email and str(account.get("email", "")).lower() != expected_email.lower():
            record("auth", ok=False, code="ACCOUNT_SLOT_MISMATCH")
            return 2
        if args.expected_country and account.get("country") != args.expected_country:
            record("auth", ok=False, code="STOREFRONT_MISMATCH")
            return 2

        response = core.call("app.versions", {"app_id": args.app_id}, timeout=90)
        if response.get("ok"):
            versions = (response.get("result") or {}).get("versions", [])
            record("versions", ok=True, count=len(versions))
        else:
            record("versions", ok=False, error=safe_error(response.get("error")))
        if not args.download:
            return 0

        # A failed version list does not replace the direct download experiment.
        record("download", state="STARTED")
        response = core.call("download.start", {"app_id": args.app_id}, timeout=60)
        if not response.get("ok"):
            record("download", ok=False, error=safe_error(response.get("error")))
            return 1
        job_id = (response.get("result") or {}).get("job_id")
        frame = core.download_result(job_id, args.download_timeout)
        if frame["event"] != "download.done":
            record("download", ok=False, error=safe_error((frame.get("params") or {}).get("error")))
            return 1
        path = Path(frame["params"]["path"])
        if not path.is_relative_to(directory):
            raise RuntimeError("DOWNLOAD_OUTSIDE_PROBE_DIRECTORY")
        record("download", ok=True, package=inspect(path), artifact=str(path))
        return 0
    except (OSError, ValueError, RuntimeError, queue.Empty, StopIteration, zipfile.BadZipFile, subprocess.TimeoutExpired) as error:
        record("probe", ok=False, code="PROBE_TIMEOUT" if isinstance(error, (queue.Empty, subprocess.TimeoutExpired)) else "PROBE_FAILED", error_type=type(error).__name__)
        return 3
    finally:
        if core is not None:
            core.close()
        print(json.dumps({"summary_file": str(directory / "summary.json")}), flush=True)


if __name__ == "__main__":
    raise SystemExit(main())
