# 云端编译内核

在本仓库的 **Actions → Build BlockGuard kernel → Run workflow** 中填写内核源码的 HTTPS Git 地址和分支，点击 Run workflow 开始。手机无需下载工具链或编译源码。

必填信息为仓库地址和分支、标签或完整提交 SHA。源码默认使用独立 Linux/Android common 源码树，内核根目录为仓库根目录，defconfig 为 gki_defconfig。如果仓库内核位于 common 子目录，填写 kernel_subdir 为 common。

| 输入 | 用途 |
| --- | --- |
| kernel_url | 公开内核 Git HTTPS 地址，不含凭据 |
| kernel_ref | 分支、标签或完整提交 SHA |
| kernel_subdir | 仓库内的内核根目录，默认 . |
| defconfig | 相对于 arch/arm64/configs 的配置文件名 |
| llvm_version | Ubuntu 的 LLVM 主版本，默认 18 |
| toolchain_url | 可选工具链 tar.gz/tar.xz HTTPS 下载地址，解压后需唯一 bin/clang |
| extra_config | 可选多行 CONFIG_NAME=value，例 CONFIG_LOCALVERSION="-blockguard" |
| image_target | Image、Image.gz 或 Image.lz4，需目标源码支持 |
| build_modules | 是否同时编译全部内核模块 |
| anykernel_devices | AnyKernel3 允许的设备代号，逗号分隔；留空不生成刷机包 |

例如源码地址 https://github.com/aosp-mirror/kernel_common.git，分支 android13-5.15，defconfig 为 gki_defconfig。若实际分支要求 Android 预编译 Clang，应在 toolchain_url 填对应版本归档地址。默认 Ubuntu LLVM 18 提供通用构建环境，无法保证兼容所有厂商分支。

工作流会检出具体源码提交，集成 BlockGuard LSM，生成配置，确认 CONFIG_SECURITY_BLOCKGUARD=y 且 CONFIG_LSM 含 blockguard，再执行完整镜像编译。不会为了通过编译自动关闭 CFI、LTO、模块签名等配置。若必须调整配置，请显式填写 extra_config。

成功后在本次运行页面的 Artifacts 下载 blockguard-kernel-运行编号-尝试编号，其中包含镜像、kernel.config、System.map、源码提交信息、工具链版本、集成补丁、BlockGuard 源码归档和 SHA256SUMS。勾选模块构建时还有 modules.tar.gz。SHA256SUMS 不包含持续写入的 build.log。失败时已有日志、配置和元数据也会上传。

该工作流当前使用 ARM64、Ubuntu 24.04 和 make 构建。需要 repo manifest、Bazel/Kleaf、厂商额外脚本或子模块的源码暂不支持仅填地址直接构建。输入仓库应当包含完整源码，工具链也需匹配分支。源码仓库已有 KernelSU 时会随源码构建，工作流不额外安装 KernelSU。填写 anykernel_devices 后还会生成下述 AnyKernel3 刷机包；留空时原始镜像仍需另行打包。

单次超时为 180 分钟，Artifact 默认保存 14 天。私有仓库的实际执行额度由 GitHub 账号与仓库账单设置决定。本工作流仅手动触发，不会在每次推送时重复编译内核。


## AnyKernel3 测试包

填写 anykernel_devices，例如 test_device,test_device_pro。应填测试者设备的实际代号，不是营销名称。可以使用 adb shell getprop ro.product.device 查看，并参考上游支持的 ro.build.product、ro.product.vendor.device 和 ro.vendor.product.device 属性。该字段留空时只生成原始镜像。设备代号最多 32 个且不重复。

成功后 Artifacts 内会增加 BlockGuard-AnyKernel3-运行编号-尝试编号.zip，解开外层 Artifact ZIP 后取出这个内层 ZIP 交给测试者。它可用于兼容的自定义 Recovery 或明确支持 AnyKernel3 的内核刷写工具；它不是 KernelSU 的管理模块 ZIP。

安装器开启设备代号检查，自动识别槽位并明确选择 active，仅针对 boot 分区，调用上游 split_boot 和 flash_boot 保留 ramdisk，不安装 modules.tar.gz，也不改写 init_boot 或 vendor_boot。包内保留 AnyKernel3 原始许可证、工具与源码链接，BlockGuard 使用单独的 LICENSE.BlockGuard。AnyKernel3 固定在提交 41f04bdb4ee30a44e429c2c1131d5e8bb32b15f1；发布时可通过 BlockGuard-build.json 追溯。

设备代号检查不验证全部 KMI、页大小、厂商模块和安全补丁兼容性。测试者仍需使用与设备匹配的源码及工具链，备份可启动的 boot 镜像并保留恢复方式。AnyKernel3 打包通过不代表刷入或启动已经实测。KernelSU 和 BlockGuard 管理模块需要分别确认，刷入此 ZIP 不会额外安装它们。

首次验证建议先只读查看 /proc/blockguard 和 WebUI 状态，在设备的普通临时文件上验证权限，不使用关键分区做写入测试。反馈时提供机型、设备代号、原 uname -r、源码提交、工作流运行链接和问题日志。
