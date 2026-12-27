# SPDX-License-Identifier: GPL-2.0-only
import importlib.util
from pathlib import Path
import unittest

script = Path(__file__).resolve().parents[1] / "scripts/cloud-build-inputs.py"
spec = importlib.util.spec_from_file_location("inputs", script)
inputs = importlib.util.module_from_spec(spec)
spec.loader.exec_module(inputs)


class InputsTest(unittest.TestCase):
    def values(self):
        return dict(KERNEL_URL="https://github.com/aosp-mirror/kernel_common.git",
                    KERNEL_REF="android13-5.15", KERNEL_SUBDIR=".",
                    DEFCONFIG="gki_defconfig", TOOLCHAIN_URL="",
                    IMAGE_TARGET="Image", BUILD_MODULES="false", LLVM_VERSION="18",
                    EXTRA_CONFIG='CONFIG_LOCALVERSION="-blockguard"\nCONFIG_MODULES=y')

    def test_branch_tag_and_sha(self):
        for ref in ("android13-5.15", "refs/tags/android13-5.15-2024-01_r1", "a" * 40):
            v = self.values()
            v["KERNEL_REF"] = ref
            inputs.validate(v)

    def test_toolchain_and_nested_source(self):
        v = self.values()
        v.update(ANYKERNEL_DEVICES="test_a,test_b", KERNEL_SUBDIR="common", TOOLCHAIN_URL="https://example.com/clang.tar.xz",
                 IMAGE_TARGET="Image.lz4", BUILD_MODULES="true",
                 EXTRA_CONFIG='CONFIG_LOCALVERSION="-test"; touch /tmp/injected')
        with self.assertRaises(ValueError):
            inputs.validate(v)
        v["EXTRA_CONFIG"] = 'CONFIG_LOCALVERSION="-test"'
        inputs.validate(v)

    def test_reject_bad_inputs(self):
        for key, bad in (
            ("KERNEL_URL", "https://user:password@github.com/a/b"),
            ("KERNEL_URL", "file:///tmp/repo"),
            ("KERNEL_URL", "https://github.com/a/b?token=secret"),
            ("KERNEL_REF", "--upload-pack=command"),
            ("KERNEL_REF", "main;echo injected"),
            ("KERNEL_SUBDIR", "../../escape"),
            ("DEFCONFIG", "/tmp/config"),
            ("IMAGE_TARGET", "Image; uname"),
            ("EXTRA_CONFIG", "CONFIG_SECURITY_BLOCKGUARD=n\n$(id)"),
            ("BUILD_MODULES", "yes"),
            ("ANYKERNEL_DEVICES", "device;id"),
            ("ANYKERNEL_DEVICES", "same,same"),
        ):
            with self.subTest(key=key, value=bad):
                v = self.values()
                v[key] = bad
                with self.assertRaises(ValueError):
                    inputs.validate(v)
