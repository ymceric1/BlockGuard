#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-2.0-only
# Build only on a disposable cloud runner. All inputs are data, never shell code.
set -euo pipefail
project=$(cd "$(dirname "$0")/.." && pwd)
: "${BUILD_ROOT:?BUILD_ROOT must name a disposable build directory}"
export KERNEL_URL KERNEL_REF KERNEL_SUBDIR DEFCONFIG TOOLCHAIN_URL EXTRA_CONFIG
export IMAGE_TARGET BUILD_MODULES LLVM_VERSION
export ANYKERNEL_DEVICES="${ANYKERNEL_DEVICES:-}"
python3 "$project/scripts/cloud-build-inputs.py"
mkdir -p "$BUILD_ROOT/artifacts"
build=$(realpath "$BUILD_ROOT")
artifact="$build/artifacts"
repo="$build/source"
obj="$build/obj"
trap 'rc=$?; if [[ -f "$obj/.config" ]]; then cp "$obj/.config" "$artifact/kernel.config"; fi; exit "$rc"' EXIT

git init "$repo"
git -C "$repo" remote add origin "$KERNEL_URL"
git -C "$repo" -c protocol.file.allow=never fetch --depth=1 --no-tags origin "$KERNEL_REF"
git -C "$repo" checkout --detach FETCH_HEAD
src=$(realpath "$repo/$KERNEL_SUBDIR")
[[ "$src" == "$repo" || "$src" == "$repo/"* ]] || { echo "Kernel path escapes checkout"; exit 1; }
[[ -f "$src/Makefile" && -f "$src/security/security.c" ]] || { echo "Not a Linux kernel source tree"; exit 1; }
[[ -f "$src/arch/arm64/configs/$DEFCONFIG" ]] || { echo "ARM64 defconfig not found"; exit 1; }
{
  echo "kernel_url=$KERNEL_URL"
  echo "requested_ref=$KERNEL_REF"
  echo "kernel_commit=$(git -C "$repo" rev-parse HEAD)"
  echo "blockguard_commit=$(git -C "$project" rev-parse HEAD)"
  echo "defconfig=$DEFCONFIG"
  echo "image_target=$IMAGE_TARGET"
  echo "build_modules=$BUILD_MODULES"
  echo "toolchain_url=$TOOLCHAIN_URL"
} > "$artifact/build-info.txt"

if [[ -n "$TOOLCHAIN_URL" ]]; then
  curl --fail --location --retry 3 --proto '=https' --proto-redir '=https'     --max-time 1800 "$TOOLCHAIN_URL" -o "$build/toolchain.tar"
  mkdir -p "$build/toolchain"
  tar --extract --file "$build/toolchain.tar" --directory "$build/toolchain"     --no-same-owner --no-same-permissions
  mapfile -t compilers < <(find "$build/toolchain" -path '*/bin/clang' \( -type f -o -type l \) | sort)
  [[ ${#compilers[@]} -eq 1 ]] || { echo "Expected exactly one bin/clang in toolchain archive"; exit 1; }
  [[ -x "${compilers[0]}" ]] || { echo "Toolchain clang is not executable"; exit 1; }
  export PATH="$(dirname "${compilers[0]}"):$PATH"
else
  export PATH="/usr/lib/llvm-$LLVM_VERSION/bin:$PATH"
fi
clang --version | tee "$artifact/toolchain.txt"
for tool in clang ld.lld llvm-ar llvm-nm llvm-objcopy llvm-strip; do
  command -v "$tool" >/dev/null || { echo "Missing tool: $tool"; exit 1; }
done
python3 "$project/scripts/integrate.py" "$src" --defconfig "arch/arm64/configs/$DEFCONFIG"
mkdir -p "$obj"
km=(make -C "$src" O="$obj" ARCH=arm64 LLVM=1 LLVM_IAS=1
    CROSS_COMPILE=aarch64-linux-gnu- CROSS_COMPILE_COMPAT=arm-linux-gnueabi-
    CROSS_COMPILE_ARM32=arm-linux-gnueabi-)
"${km[@]}" "$DEFCONFIG"
if [[ -n "$EXTRA_CONFIG" ]]; then
  printf '%s\n' "$EXTRA_CONFIG" >> "$obj/.config"
fi
"${km[@]}" olddefconfig
grep -qx 'CONFIG_SECURITY_BLOCKGUARD=y' "$obj/.config"
python3 - "$obj/.config" <<'PY'
import pathlib,sys
config=pathlib.Path(sys.argv[1]).read_text()
order=next((line.split("=",1)[1].strip('"').split(",") for line in config.splitlines() if line.startswith("CONFIG_LSM=")),[])
if "blockguard" not in order:
    sys.exit("BlockGuard absent from CONFIG_LSM")
if "CONFIG_SECURITY=y" not in config.splitlines():
    sys.exit("CONFIG_SECURITY is disabled")
PY
git -C "$repo" diff --binary > "$artifact/integration.patch"
tar -czf "$artifact/blockguard-lsm-source.tar.gz" -C "$src/security" blockguard
targets=("$IMAGE_TARGET")
if [[ "$BUILD_MODULES" == true ]]; then targets+=(modules); fi
"${km[@]}" -j"$(nproc)" "${targets[@]}"
cp "$obj/arch/arm64/boot/$IMAGE_TARGET" "$artifact/"
for name in System.map Module.symvers modules.order; do
  if [[ -f "$obj/$name" ]]; then cp "$obj/$name" "$artifact/"; fi
done
if [[ "$BUILD_MODULES" == true ]]; then
  "${km[@]}" INSTALL_MOD_PATH="$build/modules" INSTALL_MOD_STRIP=1 DEPMOD=true modules_install
  tar -czf "$artifact/modules.tar.gz" -C "$build/modules" .
fi
# Copy the effective configuration before packaging.
cp "$obj/.config" "$artifact/kernel.config"
kernel_release=$("${km[@]}" --no-print-directory -s kernelrelease)
if [[ -n "${ANYKERNEL_DEVICES//[[:space:]]/}" ]]; then
  ak3_commit=$(python3 "$project/scripts/anykernel-pin.py")
  git init "$build/anykernel3"
  git -C "$build/anykernel3" remote add origin https://github.com/osm0sis/AnyKernel3.git
  git -C "$build/anykernel3" fetch --depth=1 origin "$ak3_commit"
  git -C "$build/anykernel3" checkout --detach FETCH_HEAD
  run_id="${GITHUB_RUN_NUMBER:-local}-${GITHUB_RUN_ATTEMPT:-1}"
  python3 "$project/scripts/package-anykernel.py" \
    --template "$build/anykernel3" --image "$artifact/$IMAGE_TARGET" \
    --config "$artifact/kernel.config" --build-info "$artifact/build-info.txt" \
    --kernel-release="$kernel_release" --devices "$ANYKERNEL_DEVICES" \
    --output "$artifact/BlockGuard-AnyKernel3-$run_id.zip"
fi
(
  cd "$artifact"
  find . -type f ! -name SHA256SUMS ! -name build.log -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS
)
if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  {
    echo "### BlockGuard kernel build completed"
    echo
    echo "- Source commit: $(git -C "$repo" rev-parse HEAD)"
    echo "- Kernel release: $kernel_release"
    echo "- Image: $IMAGE_TARGET"
    echo "- BlockGuard is built in and enabled in CONFIG_LSM."
    if [[ -n "${ANYKERNEL_DEVICES//[[:space:]]/}" ]]; then
      echo "- AnyKernel3 ZIP: enabled for device codenames $ANYKERNEL_DEVICES"
      echo "- Installer targets active-slot boot and preserves its ramdisk."
    else
      echo "- AnyKernel3 ZIP: disabled (device codenames not supplied)."
    fi
    echo "- Download the artifact on this run page."
    echo "- KernelSU is included only if present and enabled in the input source."
  } >> "$GITHUB_STEP_SUMMARY"
fi
