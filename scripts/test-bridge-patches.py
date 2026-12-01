#!/usr/bin/env python3
"""Verify that bridge patches cannot silently target unreviewed sources."""
import importlib.util
import json
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location("bridge_patches", ROOT / "scripts/apply-bridge-patches.py")
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class BridgePatchTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="naga-bridge-patch-")
        self.addCleanup(temporary.cleanup)
        self.bridge = Path(temporary.name)
        shutil.copytree(ROOT / "bridge/patches", self.bridge / "patches")
        self.entry = json.loads((self.bridge / "patches/manifest.json").read_text())[0]
        self.checkout = self.bridge / ".build/checkouts" / self.entry["checkout"]
        self.sources = []
        for name in self.entry["files"]:
            source = self.checkout / name
            source.parent.mkdir(parents=True, exist_ok=True)
            source.write_bytes(subprocess.check_output(
                ["git", "show", f"{self.entry['revision']}:{name}"],
                cwd=ROOT / "bridge/.build/checkouts" / self.entry["checkout"]))
            self.sources.append(source)
        # git apply operates on ordinary files too; a repository is unnecessary.
        mocked = patch.object(module.subprocess, "check_output", return_value=self.entry["revision"] + "\n")
        self.revision = mocked.start()
        self.addCleanup(mocked.stop)

    def test_apply_is_verified_and_idempotent(self):
        module.apply_patches(self.bridge)
        applied = [source.read_bytes() for source in self.sources]
        module.apply_patches(self.bridge)
        module.apply_patches(self.bridge, check=True)
        self.assertEqual(applied, [source.read_bytes() for source in self.sources])

    def test_unapplied_check_does_not_modify_sources(self):
        original = self.sources[0].read_bytes()
        with self.assertRaisesRegex(RuntimeError, "not applied"):
            module.apply_patches(self.bridge, check=True)
        self.assertEqual(self.sources[0].read_bytes(), original)

    def test_changed_sources_are_preserved(self):
        self.sources[0].write_bytes(b"local change\n")
        with self.assertRaisesRegex(RuntimeError, "source contents"):
            module.apply_patches(self.bridge)
        self.assertEqual(self.sources[0].read_bytes(), b"local change\n")

    def test_wrong_revision_is_rejected(self):
        self.revision.return_value = "different-revision\n"
        with self.assertRaisesRegex(RuntimeError, "upstream revision"):
            module.apply_patches(self.bridge)

    def test_changed_patch_is_rejected(self):
        (self.bridge / "patches" / self.entry["patch"]).write_text("unreviewed patch\n")
        with self.assertRaisesRegex(RuntimeError, "patch checksum"):
            module.apply_patches(self.bridge)


if __name__ == "__main__":
    unittest.main()
