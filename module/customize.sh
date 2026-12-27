#!/system/bin/sh
# SPDX-License-Identifier: GPL-2.0-only
[ "$KSU" = true ] || abort "请从 KernelSU 管理器安装"
case "$(uname -m)" in
  aarch64|arm64) ABI=arm64 ;;
  x86_64) ABI=amd64 ;;
  *) abort "需要 64 位 arm64 或 x86_64 内核" ;;
esac
mv "$MODPATH/bin/bgctl-$ABI" "$MODPATH/bin/bgctl" || abort "缺少 $ABI 控制程序"
rm -f "$MODPATH/bin/bgctl-arm64" "$MODPATH/bin/bgctl-amd64"
set_perm "$MODPATH/bin/bgctl" 0 0 0700
set_perm "$MODPATH/post-fs-data.sh" 0 0 0755
ui_print "BlockGuard · $(uname -r)"
if [ ! -f /proc/blockguard ]; then
  ui_print "当前内核没有内置 BlockGuard 接口。"
  ui_print "仅安装管理界面不会自动拦截读写。"
fi
ui_print "首次安装默认关闭。重启后在 WebUI 查看状态。"
