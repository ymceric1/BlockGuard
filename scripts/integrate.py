#!/usr/bin/env python3
"""Install a built-in LSM in a Linux/Android common kernel source tree."""
# SPDX-License-Identifier: GPL-2.0-only
import argparse
from pathlib import Path
import re
import sys

SOURCE = Path(__file__).resolve().parents[1] / "kernel"
CONFIG = "CONFIG_SECURITY_BLOCKGUARD"
COUNT_MACRO = """
#if IS_ENABLED(CONFIG_SECURITY_BLOCKGUARD)
#define BLOCKGUARD_ENABLED 1,
#else
#define BLOCKGUARD_ENABLED
#endif
"""


def update_defconfig(text, kconfig):
    lsm = re.search(r'^CONFIG_LSM="([^"]*)"$', text, re.M)
    if not lsm:
        section = kconfig.split("\nconfig LSM\n", 1)[1].split("\n\n", 1)[0]
        lsm = re.search(r'^\s*default "([^"]+)"[ \t]*$', section, re.M)
    if not lsm:
        raise ValueError("No unconditional CONFIG_LSM default. Set it explicitly first.")
    order = [x for x in lsm[1].split(",") if x and x != "blockguard"]
    order.append("blockguard")
    text = re.sub(r'^(?:# )?CONFIG_(?:LSM|SECURITY_BLOCKGUARD)(?:=.*| is not set)\n?', "", text, flags=re.M)
    return text.rstrip("\n") + f'\n{CONFIG}=y\nCONFIG_LSM="{",".join(order)}"\n'


def integrate(root, defconfig):
    def read(name):
        return (root / name).read_text(encoding="utf-8")

    def set_once(name, extra):
        s = read(name)
        return s if extra in s.splitlines() else s.rstrip("\n") + "\n" + extra + "\n"

    hooks = read("include/linux/lsm_hook_defs.h")
    api = read("include/linux/lsm_hooks.h")
    options = {
        "BG_HAS_LSM_ID": r"security_add_hooks\([^;]+struct lsm_id",
        "BG_HAS_IDMAP": r"inode_setattr,\s*struct mnt_idmap",
        "BG_HAS_COMPAT_IOCTL": r",\s*file_ioctl_compat,",
        "BG_HAS_TRUNCATE": r",\s*file_truncate,",
        "BG_XATTR_IDMAP": r"inode_setxattr,\s*struct mnt_idmap",
        "BG_XATTR_USERNS": r"inode_setxattr,\s*struct user_namespace",
    }
    flags = [k for k, v in options.items() if re.search(v, api if k == "BG_HAS_LSM_ID" else hooks)]
    for hook in ("cred_prepare", "cred_transfer", "file_permission", "file_open", "inode_setattr"):
        if not re.search(r",\s*" + hook + ",", hooks):
            raise ValueError(f"missing required hook {hook}")
    kconfig = read("security/Kconfig")
    updates = {
        "security/Kconfig": set_once("security/Kconfig", 'source "security/blockguard/Kconfig"'),
        "security/Makefile": set_once("security/Makefile", "obj-$(CONFIG_SECURITY_BLOCKGUARD) += blockguard/"),
        "security/blockguard/compat.h": "/* Generated from the target kernel's LSM headers. */\n" +
        "".join(f"#define {k} 1\n" for k in flags),
    }
    count = "include/linux/lsm_count.h"
    if (root / count).is_file():
        s = read(count)
        if "BLOCKGUARD_ENABLED" not in s:
            marker = "#define MAX_LSM_COUNT"
            if marker not in s or not re.search(r"^\s*CAPABILITIES_ENABLED\s*\\", s, re.M):
                raise ValueError("unknown MAX_LSM_COUNT layout, review the target header")
            s = s.replace(marker, COUNT_MACRO + "\n" + marker, 1)
            s = re.sub(r"^(\s*)CAPABILITIES_ENABLED(\s*\\)", r"\g<0>\n\1BLOCKGUARD_ENABLED\2", s, count=1, flags=re.M)
        updates[count] = s
    if defconfig:
        updates[defconfig] = update_defconfig(read(defconfig), kconfig)
    for filename in ("Kconfig", "Makefile", "guard.h", "control.c", "hooks.c"):
        updates[f"security/blockguard/{filename}"] = (SOURCE / filename).read_text(encoding="utf-8")
    for name, contents in updates.items():
        p = root / name
        if p.exists() and p.read_text(encoding="utf-8") == contents:
            continue
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(contents, encoding="utf-8")
        print("Updated", p)
    print("LSM interface:", ", ".join(flags) or "base")
    if not defconfig:
        print("Enable CONFIG_SECURITY_BLOCKGUARD=y and append blockguard to CONFIG_LSM before building.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("kernel", type=Path, help="kernel source tree (common/ for GKI)")
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--defconfig", default="arch/arm64/configs/gki_defconfig", help="defconfig relative to the kernel source")
    group.add_argument("--source-only", action="store_true", help="leave the kernel configuration alone")
    args = parser.parse_args()
    root = args.kernel.resolve()
    if not (root / "security/security.c").is_file():
        parser.error("expected a kernel source tree containing security/security.c")
    try:
        integrate(root, None if args.source_only else args.defconfig)
    except (ValueError, OSError, IndexError) as e:
        sys.exit(f"Integration failed: {e}")


if __name__ == "__main__":
    main()
