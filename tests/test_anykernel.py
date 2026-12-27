# SPDX-License-Identifier: GPL-2.0-only
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
import zipfile

SCRIPT = Path(__file__).resolve().parents[1] / "scripts/package-anykernel.py"
SPEC = importlib.util.spec_from_file_location("anykernel", SCRIPT)
ak3 = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(ak3)


class AnyKernelTest(unittest.TestCase):
    def test_device_validation(self):
        self.assertEqual(ak3.devices_list(" device_a, device-b "), ["device_a", "device-b"])
        self.assertEqual(ak3.devices_list(""), [])
        for value in ("a,a", "a,,b", "../boot", "name;id", "x'$(id)", "a\nname", ",".join(f"d{i}" for i in range(33))):
            with self.subTest(value=value), self.assertRaises(ValueError):
                ak3.devices_list(value)

    def template(self, root):
        template = root / "upstream"
        template.mkdir()
        for name in ("tools/ak3-core.sh", "tools/busybox", "tools/magiskboot",
                     "META-INF/com/google/android/update-binary",
                     "META-INF/com/google/android/updater-script", "LICENSE", "README.md"):
            p = template / name
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text("upstream fixture\n")
            p.chmod(0o755 if name.startswith("tools/") or name.endswith("update-binary") else 0o644)
        for args in (["init", "-q"], ["add", "."],
                     ["-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "fixture"]):
            subprocess.run(["git", "-C", str(template), *args], check=True, capture_output=True)
        commit = subprocess.check_output(["git", "-C", str(template), "rev-parse", "HEAD"], text=True).strip()
        return template, commit

    def test_package_structure_and_metadata(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            template, commit = self.template(root)
            image = root / "Image"
            image.write_bytes(b"test kernel fixture only")
            config = root / "kernel.config"
            config.write_text("CONFIG_ARM64=y\nCONFIG_SECURITY_BLOCKGUARD=y\n")
            output = root / "package.zip"
            # Dirty upstream files must not be redistributed by accident.
            (template / "tools/ak3-core.sh").write_text("unexpected local modification")
            with patch.object(ak3, "UPSTREAM_COMMIT", commit):
                metadata = ak3.package(template, image, output, ["test_device"], "5.15-test", config)
            self.assertEqual(metadata["image_sha256"], hashlib.sha256(image.read_bytes()).hexdigest())
            with zipfile.ZipFile(output) as z:
                names = set(z.namelist())
                self.assertIn("META-INF/com/google/android/update-binary", names)
                self.assertIn("README.AnyKernel3.md", names)
                self.assertIn("LICENSE.BlockGuard", names)
                self.assertFalse(any(name.startswith((".git/", "modules/", "ramdisk/", "patch/")) for name in names))
                self.assertEqual(z.read("Image"), image.read_bytes())
                self.assertEqual(z.read("tools/ak3-core.sh"), b"upstream fixture\n")
                self.assertEqual(z.getinfo("META-INF/com/google/android/update-binary").external_attr >> 16 & 0o777, 0o755)
                installer = z.read("anykernel.sh").decode()
                self.assertIn("do.devicecheck=1", installer)
                self.assertIn("device.name1=test_device", installer)
                self.assertNotIn("@DEVICES@", installer)
                self.assertEqual(json.loads(z.read("BlockGuard-build.json"))["slot"], "active")
                self.assertNotIn("init_boot", installer)
                self.assertNotIn("vendor_boot", installer)
                self.assertNotIn("dump_boot", installer)
                self.assertNotIn("write_boot", installer)
            # Same inputs must produce the same ZIP bytes.
            second = root / "package2.zip"
            with patch.object(ak3, "UPSTREAM_COMMIT", commit):
                ak3.package(template, image, second, ["test_device"], "5.15-test", config)
            self.assertEqual(output.read_bytes(), second.read_bytes())

    def test_reject_wrong_framework_and_empty_targets(self):
        with self.assertRaises(ValueError):
            ak3.installer([])
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            template, _ = self.template(root)
            image = root / "Image.gz"
            image.write_bytes(b"test")
            config = root / "config"
            config.touch()
            with self.assertRaisesRegex(ValueError, "pinned commit"):
                ak3.package(template, image, root / "bad.zip", ["device"], "", config)

    def test_installer_control_flow_without_real_devices(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "tools").mkdir()
            (root / "anykernel.sh").write_bytes(ak3.installer(["test_device"]))
            (root / "tools/ak3-core.sh").write_text(
                'ui_print() { :; }\n'
                'split_boot() { echo split >> calls; }\n'
                'flash_boot() { echo "flash:$BLOCK:$IS_SLOT_DEVICE:$SLOT_SELECT:$PATCH_VBMETA_FLAG:$NO_VBMETA_PARTITION_PATCH" >> calls; }\n')
            subprocess.run(["sh", "-n", str(root / "anykernel.sh")], check=True)
            subprocess.run(["sh", "anykernel.sh"], cwd=root, check=True,
                           env={**os.environ, "PATH": os.defpath})
            self.assertEqual((root / "calls").read_text().splitlines(), ["split", "flash:boot:auto:active:0:1"])
