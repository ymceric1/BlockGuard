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

例如源码地址 https://github.com/aosp-mirror/kernel_common.git，分支 android13-5.15，defconfig 为 gki_defconfig。若实际分支要求 Android 预编译 Clang，应在 toolchain_url 填对应版本归档地址。默认 Ubuntu LLVM 18 提供通用构建环境，无法保证兼容所有厂商分支。

工作流会检出具体源码提交，集成 BlockGuard LSM，生成配置，确认 CONFIG_SECURITY_BLOCKGUARD=y 且 CONFIG_LSM 含 blockguard，再执行完整镜像编译。不会为了通过编译自动关闭 CFI、LTO、模块签名等配置。若必须调整配置，请显式填写 extra_config。

成功后在本次运行页面的 Artifacts 下载 blockguard-kernel-运行编号-尝试编号，其中包含镜像、kernel.config、System.map、源码提交信息、工具链版本、集成补丁、BlockGuard 源码归档和 SHA256SUMS。勾选模块构建时还有 modules.tar.gz。SHA256SUMS 不包含持续写入的 build.log。失败时已有日志、配置和元数据也会上传。

该工作流当前使用 ARM64、Ubuntu 24.04 和 make 构建。需要 repo manifest、Bazel/Kleaf、厂商额外脚本或子模块的源码暂不支持仅填地址直接构建。输入仓库应当包含完整源码，工具链也需匹配分支。源码仓库已有 KernelSU 时会随源码构建，工作流不额外安装 KernelSU。输出的原始镜像仍需按设备 boot 布局打包后才能刷入。

单次超时为 180 分钟，Artifact 默认保存 14 天。私有仓库的实际执行额度由 GitHub 账号与仓库账单设置决定。本工作流仅手动触发，不会在每次推送时重复编译内核。
