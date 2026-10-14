#!/usr/bin/env python3
"""Exercise the actual persistent bridge; never print raw native responses."""
import argparse
import json
import os
import re
import selectors
import subprocess
import time
import tempfile
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, default=Path(__file__).resolve().parent.parent / "bridge/.build/debug/naga-apple-bridge")
    parser.add_argument("--probe-device", action="store_true", help="open handshake, AFC and installation_proxy without installing anything")
    parser.add_argument("--core-binary", type=Path, help="exercise the Go RPC facade instead of calling Swift directly")
    parser.add_argument("--compare-goios", type=Path, help="run the pinned read-only Go comparison probe after the Swift probe")
    args = parser.parse_args()
    if args.compare_goios and not args.probe_device:
        parser.error("--compare-goios requires --probe-device")
    temporary = tempfile.TemporaryDirectory(prefix="naga-bridge-smoke-")
    command = [str(args.binary.resolve())]
    environment = None
    if args.core_binary:
        command = [str(args.core_binary.resolve()), "--apple-bridge", str(args.binary.resolve()), "--log-file", str(Path(temporary.name) / "core.log")]
        environment = dict(os.environ, XDG_STATE_HOME=temporary.name, NAGA_ROOT=str(Path(__file__).resolve().parent.parent))
    process = subprocess.Popen(command, env=environment, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    selector = selectors.DefaultSelector()
    selector.register(process.stdout, selectors.EVENT_READ)
    buffered = bytearray()
    checks = 0

    def send(value):
        process.stdin.write(json.dumps(value).encode() + b"\n")
        process.stdin.flush()

    def receive(timeout=5):
        deadline = time.monotonic() + timeout
        while b"\n" not in buffered:
            remaining = deadline - time.monotonic()
            if remaining <= 0 or not selector.select(remaining):
                raise RuntimeError("BRIDGE_TEST_TIMEOUT")
            chunk = os.read(process.stdout.fileno(), 4096)
            if not chunk:
                raise RuntimeError("BRIDGE_TEST_UNEXPECTED_EOF")
            buffered.extend(chunk)
            if len(buffered) > 1024 * 1024:
                raise RuntimeError("BRIDGE_TEST_RESPONSE_LIMIT")
        line, _, rest = buffered.partition(b"\n")
        buffered[:] = rest
        if b"synthetic-private" in line:
            raise RuntimeError("BRIDGE_TEST_SECRET_ECHO")
        try:
            return json.loads(line)
        except (ValueError, UnicodeDecodeError):
            raise RuntimeError("BRIDGE_TEST_INVALID_JSON") from None

    def check(condition):
        nonlocal checks
        if not condition:
            raise RuntimeError("BRIDGE_TEST_CONTRACT_FAILED")
        checks += 1

    try:
        send({"id": 1, "method": "bridge.ping"})
        pong = receive()
        check(pong.get("id") == 1 and pong.get("ok") is True)
        result = pong.get("result", {})
        if args.core_binary:
            check(result.get("available") is True)
        check(result.get("protocol_version") == 1)
        check(result.get("capabilities", {}).get("device_probe") is True)
        check(all(result.get("capabilities", {}).get(name) is False for name in ["install", "upgrade", "device_events", "developer_auth", "sms", "sign", "local_anisette"]))
        for ident in [2, 3]:
            send({"id": ident, "method": "bridge.ping"})
        replies = [receive(), receive()]
        check({reply.get("id") for reply in replies} == {2, 3} and all(reply.get("ok") is True for reply in replies))
        if not args.core_binary:
            send({"id": 4, "method": "synthetic-private-method", "params": {"password": "synthetic-private-password"}})
            reply = receive()
            check(reply.get("id") == 4 and reply.get("error", {}).get("code") == "BRIDGE_UNKNOWN_METHOD")
            process.stdin.write(b"synthetic-private-invalid-json\n")
            process.stdin.flush()
            reply = receive()
            check(reply.get("id") is None and reply.get("error", {}).get("code") == "BRIDGE_INVALID_REQUEST")
            process.stdin.write(b"x" * (16 * 1024 + 1) + b"\n")
            process.stdin.flush()
            check(receive().get("error", {}).get("code") == "BRIDGE_INVALID_REQUEST")
        send({"id": 5, "method": "bridge.ping"})
        check(receive().get("id") == 5)
        print(json.dumps({"protocol_checks_passed": checks, "through_core": bool(args.core_binary)}))
        if args.probe_device:
            send({"id": 6, "method": "bridge.deviceProbe" if args.core_binary else "device.probe"})
            probe = receive(timeout=30)
            check(probe.get("id") == 6)
            safe = {"probe_ok": probe.get("ok") is True}
            if safe["probe_ok"]:
                value = probe.get("result", {})
                check(value.get("transport") == "usb" and all(value.get(key) is True for key in ["handshake", "afc", "installation_proxy"]))
                safe.update({"transport": "usb", "handshake": True, "afc": True, "installation_proxy": True})
            else:
                code = probe.get("error", {}).get("code")
                allowed = {"DEVICE_NOT_FOUND", "DEVICE_SELECTION_REQUIRED", "DEVICE_LOCKED", "DEVICE_NOT_PAIRED", "DEVICE_CONNECTION_FAILED", "ENV_MISSING_DEVICE_STACK", "CANCELLED"}
                check(code in allowed)
                safe["error_code"] = code
            print(json.dumps(safe))
            if args.compare_goios:
                comparison = subprocess.run([str(args.compare_goios.resolve())], capture_output=True, timeout=30, check=False)
                try:
                    value = json.loads(comparison.stdout)
                except (ValueError, UnicodeDecodeError):
                    raise RuntimeError("GO_IOS_TEST_INVALID_RESPONSE") from None
                check(comparison.returncode == 0 and value.get("probe_ok") is True and value.get("transport") == "usb" and all(value.get(key) is True for key in ["handshake", "afc", "installation_proxy"]))
                safe = {"comparison_ok": True, "backend": "go-ios", "handshake": True, "afc": True, "installation_proxy": True}
                version = value.get("ios_version", "")
                if isinstance(version, str) and re.fullmatch(r"[0-9]+\.[0-9]+(?:\.[0-9]+)?", version):
                    safe["ios_version"] = version
                print(json.dumps(safe))
        process.stdin.close()
        process.wait(timeout=2)
        stderr = process.stderr.read()
        check(process.returncode == 0 and (args.core_binary or not stderr))
        print(json.dumps({"clean_eof": True, "stderr_empty": not stderr, "core_stderr_captured": bool(args.core_binary)}))
    finally:
        selector.close()
        if process.poll() is None:
            process.kill()
        process.wait()
        temporary.cleanup()


if __name__ == "__main__":
    main()
