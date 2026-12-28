# TailDesk

Tailscale × RustDesk 的轻量连接器：在同一个 Tailscale 尾网内列出设备，检查 RustDesk 直连端口，用系统钥匙串/用户文件里的密码启动官方 RustDesk 直连。

它**不是**把 Tailscale 编译进 RustDesk 的二进制。Tailscale 的 `tsnet` 是 Go 的，RustDesk 核心是 Rust/Flutter；Tailscale 还需要守护进程和系统扩展/服务。TailDesk 的方案是“官方客户端 + 官方 RustDesk + 一个编排器”的安装/启动包，方便更新和排障。

## 功能

- 设备列表：Tailscale Self 按 IP 集合排除；显示在线/离线、OS、21118 是否可达。
- 单目标连接：`taildesk connect <host|ip>`；自动连接只针对一个默认目标。
- 密码：macOS 登录钥匙串；Linux/Windows 用户-only 文件。不写日志/README。
- 本地 Web UI：状态、设备、活动、诊断、更新检查、设置默认目标/自动连接。
- 诊断：Tailscale 运行/登录、RustDesk 安装、密码、默认目标、21118、版本契约。
- 更新检查：TailDesk、Tailscale、RustDesk 的 GitHub Releases；只提示，不自动安装。
- CLI JSON 输出，适合脚本/CI。

## 快速开始（macOS）

```bash
# 1. 确认 Tailscale 已登录，RustDesk 已安装并开启 Direct IP（21118）
taildesk status
taildesk list

# 2. 设置 RustDesk 永久密码（和 RustDesk 侧同一密码）
taildesk password --set
# 或在 UI 中设置

# 3. 连接某台设备
taildesk connect <hostname-or-100.x.x.x>

# 4. 开机/启动时只自动连接一个目标
taildesk set <hostname-or-100.x.x.x> on
taildesk ui
```

`taildesk ui` 只监听 `127.0.0.1:7777`，打开本地面板。自动连接在服务/UI 运行后延迟尝试，之后每 60 秒检查；成功后 2 分钟内不重复启动。目标离线/端口不通/密码缺失时不会连其他设备。

## 安装

发布资产在 GitHub Releases：

- Linux：`taildesk_<version>_amd64.deb` / `_arm64.deb`，以及 tarball。
- Windows：`taildesk_<version>_windows_amd64.zip`（含 `taildesk.exe`、`install.ps1`、说明）。
- macOS：`taildesk_<version>_darwin_arm64.zip` / `_darwin_amd64.zip`（含二进制、启动命令、说明）。

macOS 示例：

```bash
# 解压后把 taildesk 放到 /usr/local/bin（需 sudo）或 ~/.local/bin
./taildesk ui
```

Windows 示例（PowerShell）：

```powershell
.\install.ps1
# 安装器会检查/安装 Tailscale、RustDesk（winget），安装 exe 并创建登录任务
```

Linux 示例（Debian/Ubuntu 系）：

```bash
sudo apt install ./taildesk_1.0.0_amd64.deb
# 或使用 scripts/install-linux.sh
systemctl --user enable --now taildesk.service   # 安装器会创建 user unit
```

安装/自启细节和回滚见 `docs/implementation.md`。Windows/Linux 的服务名称/包路径因发行版/版本不同，安装器会探测，不假定统一。

## 构建与测试

要求 Go 1.23+（本轮用 1.27.5）。

```bash
go test ./...
go vet ./...
go build -o taildesk ./cmd/taildesk
bash scripts/integration.sh
```

`scripts/integration.sh` 用 fake `tailscale`/`rustdesk` 和本地 TCP 监听器测试：列表/端口、密码文件、set/auto/connect 参数。真实远程会话需要在目标设备上设置 RustDesk Direct IP + 永久密码。

CI 见 `.github/workflows/ci.yml`；Release 见 `.github/workflows/release.yml`（tag 触发，跨平台构建、`.deb`、checksums）。

## 更新与“不二次打包”

- TailDesk 更新：GitHub Release；UI/CLI 检查官方 release。
- Tailscale/RustDesk 更新：用官方渠道/包管理器更新；大多数情况 TailDesk 无需重建。
- 稳定契约：`tailscale status --json`（Self/Peer、100.x）、`rustdesk --connect <ip> --password`、TCP 21118。
- 契约变化时：adapter 更新 + 集成测试 + 版本/发布说明；不是每次上游发布都重新打包。
- 详见 `docs/update-strategy.md`。

## 安全与限制

- UI 只绑定回环；API 需要 Bearer token；密码不进日志。
- `rustdesk --connect` 通过参数传密码，本地进程可能短暂可见；单用户机器可接受，共享机器应关注。后续可评估更安全的参数注入。
- 端口通不代表会话成功；最终以 RustDesk 实际连接/错误为准。
- Tailscale 密钥到期会让设备不可达；常开设备建议在控制台禁用到期。ACL/防火墙需允许 21118/tcp。
- 发布版本目前未做 Apple 公证/Windows 签名；公开分发前应补签名/公证。不要用移除 quarantine 绕过 Gatekeeper。
- 本项目不包含 Tailscale/RustDesk 二进制；安装器调用官方渠道/包管理器或用户自行安装。

## 许可

TailDesk 代码 MIT（见 `LICENSE`）。Tailscale 客户端 BSD-3-Clause；RustDesk AGPL-3.0。见 `THIRD_PARTY_NOTICES.md`。分发捆绑件需逐项满足许可/签名/源码义务；本仓库不分发上游二进制。

## 状态

- 已实现：CLI、Web UI、测试、跨平台构建、安装脚本/打包流程。
- 已验证：Go 测试/集成（fake）、macOS 状态/列表、5 目标交叉构建；GitHub Actions CI/Release 通过；v1.0.0/v1.0.1 资产已校验；v1.0.2 含 Web UI 解包修复与 Linux 安装脚本修复；v1.0.3 修复密码字段与活动日志选择器，并在假环境验证“已设置/21118 可达/连接/暂无活动”。
- 待实机：真实 RustDesk 会话、Windows/Linux 安装与登录后自启、签名/公证。