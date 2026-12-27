# Changelog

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