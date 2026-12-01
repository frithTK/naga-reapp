#!/usr/bin/env python3
"""Apply reviewed patches only to the exact resolved SwiftPM sources."""
import argparse
import hashlib
import json
import subprocess
from pathlib import Path


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def apply_patches(bridge, check=False):
    patches = bridge / "patches"
    manifest = json.loads((patches / "manifest.json").read_text())
    # Validate the entire set before modifying any checkout.
    pending = []
    for entry in manifest:
        checkout = bridge / ".build/checkouts" / entry["checkout"]
        revision = subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=checkout, text=True
        ).strip()
        if revision != entry["revision"]:
            raise RuntimeError(f"{entry['checkout']}: unexpected upstream revision")
        patch = patches / entry["patch"]
        if digest(patch) != entry["sha256"]:
            raise RuntimeError(f"{patch.name}: patch checksum mismatch")
        states = []
        for name, hashes in entry["files"].items():
            actual = digest(checkout / name)
            states.append("before" if actual == hashes["before"] else
                          "after" if actual == hashes["after"] else "changed")
        if all(state == "after" for state in states):
            continue
        if not all(state == "before" for state in states):
            raise RuntimeError(f"{entry['checkout']}: unexpected source contents")
        if check:
            raise RuntimeError(f"{entry['checkout']}: required patch is not applied")
        subprocess.run(["git", "apply", "--check", str(patch)], cwd=checkout, check=True)
        pending.append((checkout, patch, entry))
    for checkout, patch, entry in pending:
        subprocess.run(["git", "apply", str(patch)], cwd=checkout, check=True)
        for name, hashes in entry["files"].items():
            if digest(checkout / name) != hashes["after"]:
                raise RuntimeError(f"{entry['checkout']}: patched source checksum mismatch")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    apply_patches(Path(__file__).resolve().parent.parent / "bridge", args.check)
    print("Bridge dependency patches verified")


if __name__ == "__main__":
    main()
