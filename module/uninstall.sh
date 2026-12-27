#!/system/bin/sh
# SPDX-License-Identifier: GPL-2.0-only
# Remove only our own persisted configuration. No recursive directory removal.
if [ -d /data/adb/blockguard ] && [ ! -L /data/adb/blockguard ]; then
  rm -f /data/adb/blockguard/policy.json
  rmdir /data/adb/blockguard 2>/dev/null || :
fi
