# BlockGuard
KernelSU 块设备与特殊路径读写保护模块，支持中文 WebUI、按应用设置权限和可复用模板。

当前是开发版本。内核后端为内置的 stackable LSM，需集成到目标内核源码后构建。安装管理界面的 ZIP 本身不会启用内核保护。GKI 不同 KMI 分支须分别构建，尚未提供跨分支通用的可加载 ko。

## 功能
- 按来源 UID 区分应用，提权后继续沿用规则
- 模板、应用覆盖、默认权限与手动关闭
- 块设备按设备号匹配，路径按解析后的目标匹配
- 管理器绑定、完整策略校验和原子更新

## 构建与测试
需要 Go 1.24.4、Python 3、Node.js。执行 make test 和 make all。
WebUI 测试另需 playwright-core 与 Chromium，通过 CHROME_PATH 指定浏览器，然后执行 make test-ui。

内核源码集成示例
```sh
python3 scripts/integrate.py /path/to/common
```
使用对应 GKI 分支的工具链和配置构建内核。scripts/build-test-kernel.sh 用于测试源码树，生成的测试内核不能用于手机刷入。

## 验证范围
Go 测试、WebUI 360/980 宽度交互测试已通过。Android 12 / 5.10 的 GKI 配置下保护代码编译通过，隔离 QEMU 内核的读写权限、来源继承、别名、文件描述符、工作资料、ADB 与关闭保护测试通过。其他分支和真机尚未验证。BPF 后端尚未实现。
已存在的映射、特权服务代理与完全不受限的内核级攻击仍需评估。

开发进度和剩余工作参见 HANDOFF.md。项目使用 GPL-2.0-only。

## GitHub Actions 云端内核构建
在 Actions → Build BlockGuard kernel → Run workflow 填写源码地址和分支即可启动云端编译。填写 anykernel_devices 可同时生成带设备检查的 AnyKernel3 测试包。参数、工具链要求和产物说明见 [云端构建指南](docs/cloud-build.md)。


AnyKernel3 安装包、KernelSU 管理模块 ZIP 和原始内核镜像是不同产物。AnyKernel3 包只替换当前槽位 boot 内核，测试前需要确认设备兼容性并备份启动镜像。源码和打包测试通过不代表真机可启动。测试说明见构建指南。

第三方打包框架来源为 [osm0sis/AnyKernel3](https://github.com/osm0sis/AnyKernel3)，由工作流按固定提交下载，分发包保留上游工具及其许可证。BlockGuard 源码许可证见 LICENSE。
