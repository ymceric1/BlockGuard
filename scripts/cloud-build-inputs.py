#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-only
"""Validate manual cloud build inputs before running source-controlled commands."""
import os
from pathlib import PurePosixPath
import re
from urllib.parse import urlsplit


def validate(values):
    def https(name, optional=False):
        value = values.get(name, "")
        if optional and not value:
            return
        parsed = urlsplit(value)
        if (parsed.scheme != "https" or not parsed.hostname or parsed.username
                or parsed.password or parsed.query or parsed.fragment
                or any(c.isspace() or ord(c) < 32 for c in value)):
            raise ValueError(f"{name} must be a plain HTTPS URL without credentials or query")

    https("KERNEL_URL")
    https("TOOLCHAIN_URL", optional=True)
    ref = values.get("KERNEL_REF", "")
    if (not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_./+-]{0,199}", ref)
            or ".." in ref or "//" in ref or ref.endswith(("/", "."))):
        raise ValueError("KERNEL_REF must be a branch, tag, or full commit SHA")
    for name in ("KERNEL_SUBDIR", "DEFCONFIG"):
        value = values.get(name, "")
        path = PurePosixPath(value)
        if (not value or path.is_absolute() or ".." in path.parts
                or not re.fullmatch(r"[A-Za-z0-9_./+-]+", value)):
            raise ValueError(f"Invalid relative path: {name}")
    if values.get("DEFCONFIG") in (".", ".."):
        raise ValueError("DEFCONFIG must name a config file")
    if values.get("IMAGE_TARGET") not in ("Image", "Image.gz", "Image.lz4"):
        raise ValueError("Unsupported image target")
    if values.get("BUILD_MODULES") not in ("true", "false"):
        raise ValueError("BUILD_MODULES must be true or false")
    if values.get("LLVM_VERSION") not in ("14", "15", "16", "17", "18", "19"):
        raise ValueError("Unsupported Ubuntu LLVM version")
    devices = values.get("ANYKERNEL_DEVICES", "")
    if devices.strip():
        names = [d.strip() for d in devices.split(",")]
        if (len(names) > 32 or len(names) != len(set(names))
                or any(not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,79}", d) for d in names)):
            raise ValueError("ANYKERNEL_DEVICES must contain unique device codenames")
    extra = values.get("EXTRA_CONFIG", "")
    if len(extra) > 16384:
        raise ValueError("EXTRA_CONFIG exceeds 16 KiB")
    for line in extra.splitlines():
        if not line:
            continue
        if not re.fullmatch(r'CONFIG_[A-Z0-9_]+=(?:y|m|n|0x[0-9a-fA-F]+|[0-9]+|"[^"\r\n]*")', line):
            raise ValueError("Each extra config line must be CONFIG_NAME=value")


if __name__ == "__main__":
    try:
        validate(os.environ)
    except ValueError as error:
        raise SystemExit(str(error))
