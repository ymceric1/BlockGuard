#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-2.0-only
set -eu
src=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d)
trap 'rm -r -- "$root"' EXIT
mkdir -p "$root"/{bin,proc,sys,dev}
cp "$src/init" "$root"
cp "${BUSYBOX:-$(command -v busybox)}" "$root/bin/busybox"
cp "$src/../../out/bgctl-arm64" "$root/bin/bgctl"
"${CC:-musl-gcc}" -static -Os "$src/check.c" -o "$root/check"
(cd "$root" && find . -print0 | cpio --null -o -H newc 2>/dev/null) > "$root.cpio"
trap 'rm -r -- "$root"; rm -- "$root.cpio"' EXIT
timeout 60 qemu-system-aarch64 -M virt -cpu max -m 384M -smp 2 -nodefaults -nographic -serial stdio -no-reboot \
 -kernel "$1" -initrd "$root.cpio" -append 'console=ttyAMA0 loglevel=5 panic=-1' | tee "$root/log"
grep -q BLOCKGUARD_GUEST_PASS "$root/log"
