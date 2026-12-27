#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-only
"""Package a compiled ARM64 kernel using a pinned, unmodified AnyKernel3 framework."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import zipfile

UPSTREAM_URL = "https://github.com/osm0sis/AnyKernel3.git"
UPSTREAM_COMMIT = "41f04bdb4ee30a44e429c2c1131d5e8bb32b15f1"
ROOT = Path(__file__).resolve().parents[1]


def devices_list(value):
    if not value.strip():
        return []
    devices = [entry.strip() for entry in value.split(",")]
    if (len(devices) > 32 or len(devices) != len(set(devices))
            or any(not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,79}", d) for d in devices)):
        raise ValueError("Use 1–32 unique device codenames separated by commas")
    return devices


def installer(devices):
    if not devices:
        raise ValueError("AnyKernel3 packaging requires at least one device codename")
    props = "\n".join(f"device.name{i}={d}" for i, d in enumerate(devices, 1))
    return (ROOT / "packaging/anykernel.sh.in").read_text().replace("@DEVICES@", props).encode()


def package(template, image, output, devices, kernel_release, config, build_info=None):
    template, image, output = map(Path, (template, image, output))
    if image.name not in ("Image", "Image.gz", "Image.lz4") or not image.is_file() or image.stat().st_size == 0:
        raise ValueError("Expected nonempty Image, Image.gz or Image.lz4")
    head = subprocess.check_output(
        ["git", "-C", str(template), "rev-parse", "HEAD"], text=True).strip()
    if head != UPSTREAM_COMMIT:
        raise ValueError("AnyKernel3 checkout does not match the pinned commit")
    # Use committed upstream blobs, so local edits and checkout permissions
    # cannot silently change the redistributed framework or installer tools.
    records = subprocess.check_output(
        ["git", "-C", str(template), "ls-tree", "-rz", "HEAD"]).split(b"\0")
    entries = {}
    for record in records:
        if not record:
            continue
        meta, raw_name = record.split(b"\t", 1)
        mode, kind, sha = meta.decode().split()
        name = raw_name.decode()
        if not (name.startswith(("tools/", "META-INF/")) or name in ("LICENSE", "README.md")):
            continue
        if kind != "blob" or mode not in ("100644", "100755"):
            raise ValueError(f"Unexpected upstream entry: {name}")
        data = subprocess.check_output(["git", "-C", str(template), "cat-file", "blob", sha])
        entries[name] = (data, int(mode[-3:], 8))
    required = ("tools/ak3-core.sh", "tools/busybox", "tools/magiskboot",
                "META-INF/com/google/android/update-binary",
                "META-INF/com/google/android/updater-script", "LICENSE")
    if any(name not in entries for name in required):
        raise ValueError("Incomplete AnyKernel3 framework")
    if "README.md" in entries:
        entries["README.AnyKernel3.md"] = entries.pop("README.md")
    if not entries["META-INF/com/google/android/update-binary"][1] & 0o111:
        raise ValueError("Upstream update-binary is not executable")
    entries["anykernel.sh"] = (installer(devices), 0o755)
    entries[image.name] = (image.read_bytes(), 0o644)
    entries["LICENSE.BlockGuard"] = ((ROOT / "LICENSE").read_bytes(), 0o644)
    entries["kernel.config"] = (Path(config).read_bytes(), 0o644)
    manifest = {
        "anykernel3_url": UPSTREAM_URL,
        "anykernel3_commit": head,
        "devices": devices,
        "partition": "boot", "slot": "active",
        "kernel_release": kernel_release.strip(),
        "image": image.name,
        "image_sha256": hashlib.sha256(image.read_bytes()).hexdigest(),
        "modules_installed": False,
        "ramdisk_modified": False,
    }
    entries["BlockGuard-build.json"] = (
        (json.dumps(manifest, ensure_ascii=False, indent=2) + "\n").encode(), 0o644)
    if build_info:
        entries["build-info.txt"] = (Path(build_info).read_bytes(), 0o644)
    entries["TESTING.txt"] = (
        ("BlockGuard experimental kernel package\n"
         "Allowed device codenames: " + ", ".join(devices) + "\n"
         "Kernel release: " + kernel_release.strip() + "\n"
         "Device-name matching alone does not prove kernel/KMI compatibility.\n"
         "Use a compatible recovery or an AnyKernel3-capable flashing tool.\n"
         "Keep a known working boot image and a recovery method.\n"
         "Targets the active slot boot partition and preserves its ramdisk.\n"
         "Does not install KernelSU, vendor modules, or the BlockGuard management module.\n"
         "Install the separate BlockGuard module ZIP in KernelSU after boot.\n"
         "AnyKernel3 and tool licenses/source links are in LICENSE and README.AnyKernel3.md.\n").encode(), 0o644)
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, (data, mode) in sorted(entries.items()):
            info = zipfile.ZipInfo(name, (2026, 1, 1, 0, 0, 0))
            info.create_system = 3
            info.external_attr = (0o100000 | mode) << 16
            archive.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
    with zipfile.ZipFile(output) as archive:
        if archive.testzip():
            raise ValueError("Invalid ZIP")
    return manifest


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--template", type=Path, required=True)
    parser.add_argument("--image", type=Path, required=True)
    parser.add_argument("--config", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--devices", required=True)
    parser.add_argument("--kernel-release", required=True)
    parser.add_argument("--build-info", type=Path)
    args = parser.parse_args()
    try:
        info = package(args.template, args.image, args.output,
                       devices_list(args.devices), args.kernel_release, args.config, args.build_info)
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error))
    print(json.dumps({"output": str(args.output), **info}, ensure_ascii=False))


if __name__ == "__main__":
    main()
