# Changelog

## 1.0.3

- 修复 Web UI 读取 `config.passwordSet` 但 API 返回 `password_set` 导致的“密码未设置/待设置”假状态；改为读取 `password_set`，连接按钮与就绪判断同步修正。
- 修复活动日志选择器 `$("#activity")`（`$` 只按 id 查找），导致活动区长期显示“正在读取…”；改为 `$("activity")`。
- 资源版本提升至 `?v=3`，避免浏览器继续使用旧 JS/CSS。
- 不改变后端 API/程序行为；UI 状态与活动日志修复。

## 1.0.2

- Web UI 修复：API 返回 `{"ok":true,"data":...}` 封层时未解包，导致仪表盘保持空/旧状态；现在 `api()` 统一解包，真实/假环境均可渲染设备与状态。
- Web UI 资源增加 `?v=2` 和 `no-store`，避免浏览器缓存旧 JS/CSS。
- Linux 安装脚本修复 checksum URL（`/releases/download/...`），去掉会触发下载挂起的 `curl --retry`，并在非 Linux 环境避免误调用 systemd。
- 不改变程序行为；Web UI 与安装脚本修复。

## 1.0.1

- Release 打包修正：`.deb` 只保留 `/usr/bin/taildesk` 和文档，移除根目录冗余二进制/README。
- 补充 GitHub Release/CI 验证记录。
- 未改变程序行为。

## 1.0.0

- Tailscale peer discovery with Self filtering by Tailscale IP sets.
- RustDesk direct-IP port check and single-target connect via official CLI.
- Secure password storage: macOS Keychain, user-only file on Linux/Windows.
- Local web UI with devices, filtering, activity, doctor, updates, settings.
- One default target with auto-connect and cooldown.
- GitHub release update checks for TailDesk/Tailscale/RustDesk (no auto-install).
- Cross-platform builds, integration tests, CI, Linux/Windows packaging scripts.
- Requirements, technical validation, implementation and update-strategy docs.