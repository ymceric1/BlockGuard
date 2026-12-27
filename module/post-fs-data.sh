#!/system/bin/sh
# SPDX-License-Identifier: GPL-2.0-only
MODDIR=${0%/*}
umask 077
"$MODDIR/bin/bgctl" boot || echo "BlockGuard 启动未完整应用，请查看 WebUI" >&2
exit 0
