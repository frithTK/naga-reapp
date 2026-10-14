#!/usr/bin/env python3
"""Exercise explicit transports through a built core, fake mux and fake go-ios."""
import argparse
import importlib.util
import json
import os
import plistlib
import socket
import struct
import tempfile
import threading
import time
import zipfile
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("install_smoke", Path(__file__).with_name("test-install-jobs.py"))
helpers = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helpers)


def receive(conn, length):
    data = b""
    while len(data) < length:
        part = conn.recv(length - len(data))
        if not part:
            raise EOFError()
        data += part
    return data


def read_frame(conn):
    header = receive(conn, 16)
    length, version, kind, tag = struct.unpack("<IIII", header)
    if not 16 <= length <= 1 << 20 or version != 1 or kind != 8:
        raise ValueError("INVALID_TEST_FRAME")
    return tag, plistlib.loads(receive(conn, length - 16))


def reply(conn, tag, message):
    body = plistlib.dumps(message)
    conn.sendall(struct.pack("<IIII", 16 + len(body), 1, 8, tag) + body)


class Mux:
    def __init__(self, path):
        self.lock = threading.Lock()
        self.entries = [self.entry(11, "USB"), self.entry(12, "Network")]
        self.connected = []
        self.clients = set()
        self.threads = []
        self.closed = False
        self.listener = socket.socket(socket.AF_UNIX)
        self.listener.bind(str(path))
        self.listener.listen()
        self.listener.settimeout(0.1)
        self.thread = threading.Thread(target=self.accept, daemon=True)
        self.thread.start()

    @staticmethod
    def entry(ident, kind):
        return {"DeviceID": ident, "Properties": {"DeviceID": ident,
                "SerialNumber": "synthetic-device", "ConnectionType": kind}}

    def accept(self):
        while not self.closed:
            try:
                conn, _ = self.listener.accept()
            except socket.timeout:
                continue
            except OSError:
                return
            with self.lock:
                if self.closed:
                    conn.close()
                    return
                self.clients.add(conn)
                worker = threading.Thread(target=self.serve, args=(conn,), daemon=True)
                self.threads.append(worker)
            worker.start()

    def serve(self, conn):
        try:
            while True:
                tag, request = read_frame(conn)
                if request["MessageType"] == "ListDevices":
                    with self.lock:
                        entries = list(self.entries)
                    reply(conn, tag, {"DeviceList": entries})
                elif request["MessageType"] == "Connect":
                    with self.lock:
                        self.connected.append(request["DeviceID"])
                    reply(conn, tag, {"Number": 0})
                    while True:
                        data = conn.recv(4096)
                        if not data:
                            return
                        conn.sendall(data)
                else:
                    reply(conn, tag, {"Number": 1})
        except (OSError, EOFError, ValueError):
            pass
        finally:
            with self.lock:
                self.clients.discard(conn)
            conn.close()

    def close(self):
        with self.lock:
            self.closed = True
            clients = list(self.clients)
        self.listener.close()
        for conn in clients:
            try:
                conn.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass
            conn.close()
        self.thread.join(timeout=1)
        for worker in self.threads:
            worker.join(timeout=1)


STUB = '''#!/usr/bin/env python3
import json, os, plistlib, socket, struct, sys
def receive(conn,n):
    data=b""
    while len(data)<n:
        part=conn.recv(n-len(data))
        if not part: sys.exit(3)
        data+=part
    return data
def call(conn,msg):
    body=plistlib.dumps(msg)
    conn.sendall(struct.pack("<IIII",16+len(body),1,8,7)+body)
    size,_,_,tag=struct.unpack("<IIII",receive(conn,16))
    if tag!=7: sys.exit(4)
    return plistlib.loads(receive(conn,size-16))
scheme,address=os.environ["USBMUXD_SOCKET_ADDRESS"].split("://",1)
if scheme!="unix": sys.exit(5)
with socket.socket(socket.AF_UNIX) as conn:
    conn.settimeout(2)
    conn.connect(address)
    rows=call(conn,{"MessageType":"ListDevices"})["DeviceList"]
    if len(rows)!=1: sys.exit(6)
    entry=rows[0]
    prop=entry["Properties"]
    if prop["SerialNumber"]!="synthetic-device": sys.exit(7)
    command=sys.argv[1]
    if command=="list":
        print(json.dumps([{"udid":prop["SerialNumber"],"ConnectionType":prop["ConnectionType"],"ProductVersion":"27.0"}]))
    elif command=="info":
        print(json.dumps({"UniqueDeviceID":prop["SerialNumber"],"DeviceClass":"iPhone","ProductVersion":"27.0"}))
    elif command=="batterycheck":
        print(json.dumps({"BatteryCurrentCapacity":75}))
    elif command=="diskspace":
        print(json.dumps({"TotalBytes":128000000000,"FreeBytes":40000000000}))
    elif command=="apps":
        print(json.dumps([{"CFBundleIdentifier":"com.naga.transport","CFBundleShortVersionString":"1.0"}]))
    elif command in ("install","uninstall"):
        response=call(conn,{"MessageType":"Connect","DeviceID":entry["DeviceID"],"PortNumber":32498})
        if response["Number"]!=0: sys.exit(8)
        conn.sendall(b"bound")
        if receive(conn,5)!=b"bound": sys.exit(9)
    else: sys.exit(10)
'''


def terminal(core, ident):
    deadline = time.monotonic() + 5
    while True:
        result = core.call("install.status", {"job_id": ident})
        helpers.require(result.get("ok"))
        status = result["result"]
        if status["stage"] in ("done", "failed", "cancelled", "interrupted"):
            return status
        if time.monotonic() > deadline:
            raise RuntimeError("TRANSPORT_TEST_TIMEOUT")
        time.sleep(0.01)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--core-binary", type=Path, required=True)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="naga-transport-smoke-") as directory:
        root = Path(directory)
        library = root / "state/naga-restore/ipa"
        library.mkdir(parents=True, mode=0o700)
        ipa = library / "fixture.ipa"
        with zipfile.ZipFile(ipa, "w") as archive:
            archive.writestr("Payload/Fixture.app/Info.plist", plistlib.dumps({
                "CFBundleIdentifier": "com.naga.transport", "CFBundleShortVersionString": "1.0"}))
        stub = root / "fake-ios"
        stub.write_text(STUB)
        stub.chmod(0o700)
        mux = Mux(root / "physical-mux.sock")
        try:
            with patch.dict(os.environ, {"USBMUXD_SOCKET_ADDRESS": "unix://" + str(root / "physical-mux.sock")}):
                core = helpers.Core(args.core_binary, root, stub, True)
                try:
                    base = {"udid": "synthetic-device", "ipa_path": str(ipa), "bundle_id": "com.naga.transport"}
                    for transport in ("usb", "network"):
                        target = {"udid": base["udid"], "transport": transport}
                        info = core.call("device.info", target)
                        helpers.require(info.get("ok") and info["result"]["network"] == (transport == "network"))
                        helpers.require(info["result"]["disk_free"] == 40000000000)
                        helpers.require(core.call("app.fit", dict(target, ipa_path=str(ipa))).get("ok"))
                        request = dict(base, job_id="transport-" + transport, transport=transport)
                        ack = core.call("install.begin", request)
                        helpers.require(ack.get("ok") and ack["result"]["transport"] == transport)
                        status = terminal(core, request["job_id"])
                        helpers.require(status["stage"] == "done" and status["transport"] == transport and status["effect"] == "confirmed")
                        conflict = core.call("install.begin", dict(request, transport="network" if transport == "usb" else "usb"))
                        helpers.require(conflict.get("error", {}).get("code") == "INSTALL_JOB_CONFLICT")
                    with mux.lock:
                        helpers.require(mux.connected == [11, 12])
                        mux.entries = [mux.entry(12, "Network")]
                    request = dict(base, job_id="missing-usb", transport="usb")
                    helpers.require(core.call("install.begin", request).get("ok"))
                    status = terminal(core, request["job_id"])
                    helpers.require(status["stage"] == "failed" and status["effect"] == "none")
                    helpers.require(status["error"]["code"] == "DEVICE_TRANSPORT_UNAVAILABLE")
                    with mux.lock:
                        helpers.require(mux.connected == [11, 12])
                    print(json.dumps({"usb_route": True, "network_route": True, "transport_conflict": True,
                                      "missing_usb_no_fallback": True, "scoped_info": True, "install_commands": 2}))
                finally:
                    core.close()
        finally:
            mux.close()


if __name__ == "__main__":
    main()
