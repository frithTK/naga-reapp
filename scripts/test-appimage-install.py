#!/usr/bin/env python3
"""Check per-user install/update and the desktop Exec parser in private temp dirs."""
import ctypes
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

root = Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory(prefix='naga-install-test-') as folder:
    private = Path(folder)
    appdir = private / 'AppDir'
    appdir.mkdir()
    shutil.copy(root / 'packaging/linux/install.sh', appdir / 'install.sh')
    shutil.copy(root / 'packaging/naga-reapp.png', appdir / 'naga-reapp.png')
    (appdir / 'VERSION').write_text('0.3.0\n')
    image = private / 'test.AppImage'
    image.write_text('#!/bin/sh\nprintf "%s\\n" "$@" > "$NAGA_INSTALL_TEST_LOG"\n')
    image.chmod(0o755)
    data = private / 'профиль с пробелом $\'"%'
    binary = private / 'bin'
    log = private / 'launch.log'
    environment = dict(os.environ, XDG_DATA_HOME=str(data), NAGA_INSTALL_BIN_DIR=str(binary), NAGA_INSTALL_TEST_LOG=str(log))
    sentinel = data / 'state-preserved.txt'
    data.mkdir()
    sentinel.write_text('keep this user state\n')
    for _ in range(2):
        subprocess.run(['sh', str(appdir / 'install.sh'), str(image)], env=environment, check=True, capture_output=True)
    installed = data / 'naga-reapp/NagaReapp-x86_64.AppImage'
    assert installed.read_bytes() == image.read_bytes()
    assert os.access(installed, os.X_OK)
    assert sentinel.read_text() == 'keep this user state\n'
    desktop = data / 'applications/naga-reapp.desktop'
    subprocess.run(['desktop-file-validate', str(desktop)], check=True, capture_output=True)
    subprocess.run([str(binary / 'naga-reapp'), '--version'], env=environment, check=True, capture_output=True)
    assert log.read_text().splitlines() == ['--appimage-extract-and-run', '--version']
    log.unlink()
    gio = ctypes.CDLL('libgio-2.0.so.0')
    gio.g_desktop_app_info_new_from_filename.argtypes = [ctypes.c_char_p]
    gio.g_desktop_app_info_new_from_filename.restype = ctypes.c_void_p
    gio.g_app_info_launch.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_void_p, ctypes.c_void_p]
    gio.g_app_info_launch.restype = ctypes.c_int
    app = gio.g_desktop_app_info_new_from_filename(str(desktop).encode())
    assert app, 'desktop entry could not be parsed'
    os.environ['NAGA_INSTALL_TEST_LOG'] = str(log)
    assert gio.g_app_info_launch(app, None, None, None), 'desktop entry could not launch'
    deadline = time.monotonic() + 3
    while not log.exists() and time.monotonic() < deadline:
        time.sleep(0.05)
    assert log.read_text().splitlines() == ['--appimage-extract-and-run']
    print(json.dumps({'ok': True, 'install_and_update': True, 'desktop_launcher': True, 'special_paths': True, 'state_preserved': True}))
