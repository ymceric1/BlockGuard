# BlockGuard development
Read README.md and HANDOFF.md first. This is a security-sensitive KernelSU module in development.
Use make test for changes to the controller and UI. Use make all to build module ZIP and preview.
Kernel changes need target branch compilation and isolated guest tests. tests/qemu is guest-only and must use disposable paths and devices.
Keep actual enforcement status distinct from saved configuration. Do not claim a feature or kernel branch supported before verifying it.
The built-in LSM is implemented. The BPF backend remains a proposal.
Keep credentials out of repository files, logs, remotes and documentation.
