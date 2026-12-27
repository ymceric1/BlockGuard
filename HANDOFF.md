# 用户请求与交接
用户要开发 KernelSU 块设备/特殊路径读写保护模块，带 WebUI，手动关闭、每应用独立规则、模板创建复用。对手为 root 脚本。面向不同 GKI 2.0 设备，不绑定单一机型。
用户要求整个项目和本会话交给 Codex Cloud，手机停止重型编译，额度紧张，尽量不再追问。
云端会话 ID 6b2fcf06-fd80-83e8-b542-e4c8be4bc030，目录 /workspace/BlockGuard。按批上传，首批内核 6 文件哈希全部通过，第二批 Go 7 文件上传中。
本地项目位于另一个 codex-webui 仓库的 blockguard 子目录。该仓库远端不是本项目，请勿推送到 lezi-fun/codex-webui。未创建或连接项目 GitHub 仓库。当前仅云端会话存储，永久托管需后续持久化仓库。
实现方案为 built-in stackable LSM，跨目标源码头文件探测兼容，非跨所有 KMI 单个 ko。BPF 后端只研究过，尚未实现，勿声称支持。
已实现内核读写检查、来源 UID 保留、管理器绑定、原子策略更新、控制程序、模块安装脚本、中文 WebUI 和模板。
验证通过 Go test、Go vet、JS 语法、360/980 宽度浏览器交互测试。
Android12 5.10 GKI 配置下 security/security.o 与 blockguard 全部编译通过。5.10 小型测试内核启动 QEMU 通过 BLOCKGUARD_GUEST_PASS，包含 UID 提权继承、子进程 exec、读/写独立权限、设备别名、mmap、传入 fd、工作资料默认规则、ADB、管理配置限制和关闭保护。
其他内核版本尚未编译验证。真机未安装。手机下载及编译缓存已清理约2.1GB，保留测试产物在 /tmp/kguard-work/test510。请在云端继续后续重型工作。
待办
- 完成项目文件导入，按源 SHA256 校验。
- README、AGENTS 文档尚未写，package.py source 需要这些文件。
- 内核 bg_target_parse 对截短恶意输入需要复查空指针边界，安全评审与更多内核分支测试仍需做。
- WebUI / devices 已实现，preview tests通过。tests/ui.cjs 依赖 playwright-core 和 CHROME_PATH。
- Makefile test-ui 和 source 构建、跨分支云端 CI 尚需完善。
- 不要声称抗完全不受限 root 或内核攻击，不要声称所有设备已兼容。
请节省用户额度，先确认完整接收和可恢复会话入口，用户将在云端继续。
