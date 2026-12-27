#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-2.0-only
# Run only on a disposable source tree. The virtual test kernel is NOT for phones.
set -euo pipefail
mode=${1:?choose gki, vm or bpf-vm}
src=$(realpath "${2:?path to Android common source}")
obj=$(realpath -m "${3:?dedicated empty output directory}")
project=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$obj"
km=(make -C "$src" ARCH=arm64 LLVM=1 LLVM_IAS=1 O="$obj" -j"${JOBS:-4}")
case "$mode" in
  gki)
    python3 "$project/scripts/integrate.py" "$src"
    "${km[@]}" gki_defconfig
    grep -q '^CONFIG_SECURITY_BLOCKGUARD=y' "$obj/.config"
    grep -q '^CONFIG_LSM=.*blockguard' "$obj/.config"
    "${km[@]}" security/blockguard/ security/security.o
    exit 0
    ;;
  vm)
    python3 "$project/scripts/integrate.py" "$src" --source-only
    ;;
  bpf-vm) ;;
  *) echo "Expected gki, vm or bpf-vm" >&2; exit 1 ;;
esac
"${km[@]}" tinyconfig
cfg=("$src/scripts/config" --file "$obj/.config")
for name in 64BIT PRINTK BUG MULTIUSER EXPERT POSIX_TIMERS FUTEX ADVISE_SYSCALLS \
    SYSCTL PROC_FS PROC_SYSCTL SYSFS FILE_LOCKING SHMEM TMPFS KALLSYMS \
    BLK_DEV_INITRD RD_GZIP BINFMT_ELF BINFMT_SCRIPT TTY SERIAL_AMBA_PL011 \
    SERIAL_AMBA_PL011_CONSOLE SERIAL_EARLYCON ARCH_VIRT DEVTMPFS \
    BLOCK BLK_DEV BLK_DEV_RAM SECURITY SECURITYFS INOTIFY_USER \
    EPOLL EVENTFD SIGNALFD TIMERFD HZ_250 HIGH_RES_TIMERS ANON_VMA_NAME \
    FHANDLE MEMBARRIER UNIX NET NAMESPACES UTS_NS USER_NS KERNEL_GZIP; do
    "${cfg[@]}" -e "$name"
done
"${cfg[@]}" --set-val BLK_DEV_RAM_COUNT 1 --set-val BLK_DEV_RAM_SIZE 4096 \
    --set-val NR_CPUS 4 -d LOCALVERSION_AUTO -d WERROR
if [[ $mode == vm ]]; then
    "${cfg[@]}" -e SECURITY_BLOCKGUARD --set-str LSM blockguard
else
    "${cfg[@]}" -d SECURITY_BLOCKGUARD --set-str LSM bpf
    for name in BPF BPF_SYSCALL BPF_JIT BPF_EVENTS PERF_EVENTS KPROBES \
        DEBUG_KERNEL FTRACE FUNCTION_TRACER DYNAMIC_FTRACE BPF_LSM \
        DEBUG_INFO DEBUG_INFO_DWARF4 DEBUG_INFO_BTF; do
        "${cfg[@]}" -e "$name"
    done
    "${cfg[@]}" -d DEBUG_INFO_NONE -d DEBUG_INFO_REDUCED
fi
"${km[@]}" olddefconfig
if [[ $mode == vm ]]; then
    grep -q '^CONFIG_SECURITY_BLOCKGUARD=y' "$obj/.config"
else
    grep -q '^CONFIG_BPF_LSM=y' "$obj/.config"
    grep -q '^CONFIG_DEBUG_INFO_BTF=y' "$obj/.config"
fi
"${km[@]}" Image
