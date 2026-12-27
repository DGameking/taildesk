# 实现说明

## 1. 架构

```
┌──────────────┐   tailscale status --json   ┌───────────────┐
│ Tailscale    │────────────────────────────▶│               │
│ daemon/CLI   │   Self/Peer, 100.x, online   │   TailDesk    │
└──────────────┘                             │  (Go orchestr.）│
                                             │               │
┌──────────────┐   TCP 21118 check            │               │
│ 目标设备      │◀────────────────────────────▶│               │
│ RustDesk     │                              │               │
│ service/gui  │   rustdesk --connect <ip>    │               │
└──────────────┘   --password <pw>             └───────┬───────┘
                                                       │
                                            ┌──────────▼──────────┐
                                            │ 本地 Web UI / CLI    │
                                            │ 127.0.0.1:7777      │
                                            └─────────────────────┘
```

TailDesk 只做编排：不实现远程桌面协议，不修改 RustDesk，不自建中继。Tailscale 提供传输/地址；RustDesk 提供屏幕控制。

## 2. 数据流

1. `status`：`tailscale status --json` → `tailscale.Fetch` → `Peers()` 按 IP 集合排除 Self → 计数/版本。
2. `list`：对每个在线 peer 尝试 TCP 21118（0.7s），输出 host/IP/OS/state/port。
3. `connect`：按 hostname/IP 解析（优先在线），检查在线、密码、21118；`rustdesk.Connect` 执行 `rustdesk --connect <ip> --password <pw>`（`exec.Command`，不经过 shell），返回 PID/消息。
4. 自动：配置 `default_target`/`auto_connect`；server 启动/设置后 `tryAuto` 延迟 3s，每 60s；成功后 2min 冷却；只连一个目标。
5. 密码：macOS Keychain（`security`）；Linux/Windows 用户 config 目录 0600 文件；API/UI 不返回密码值。
6. UI：服务端 embed `web/static`，HTML 替换 token/version，API 提供 status/devices/connect/password/settings/doctor/updates/activity；JS 5s 刷新。
7. 更新：GitHub `/repos/{owner}/{repo}/releases/latest`；TailDesk 用本仓库，Tailscale/RustDesk 用上游；缓存 6h；只提示。

## 3. 文件/职责

- `cmd/taildesk/main.go`：CLI 解析、状态/列表/连接/密码/设置/诊断/更新、UI 服务、回环地址校验、随机 token。
- `internal/tailscale`：`tailscale status --json`、Self/Peer 过滤、version。
- `internal/rustdesk`：二进制定位、`--connect` 参数（无 shell）、21118 端口检查（可测试覆盖端口）。
- `internal/secret`：Keychain/file 抽象；0600/Keychain；不泄露。
- `internal/config`：默认目标/自动开关/端口；原子写、0600；`TAILDESK_CONFIG_DIR` 覆盖（测试/高级）。
- `internal/engine`：组合适配器；Status/Devices/ConnectTarget/Auto/Doctor；错误消息。
- `internal/server`：HTTP API、静态 UI、认证、活动日志、自动循环、更新缓存。
- `internal/update`：GitHub releases 检查/版本比较；不安装。
- `internal/version`：ldflags 注入版本。
- `scripts/integration.sh`：fake 端到端。
- `scripts/install-linux.sh` / `scripts/install-windows.ps1`：安装/自启（见下）。
- `.github/workflows`：CI + release。

## 4. 安全实现

- UI 强制回环：`--addr` 若 host 为 `0.0.0.0`/`::`/非回环，拒绝；`127.0.0.1:0` 可查实际端口。
- API：`Authorization: Bearer <32-byte random token>`；HTML meta 注入；`Cache-Control: no-store`。
- 密码：Keychain/file；文件 0600；API 只返回 `password_set`；日志不打印。
- 参数：`exec.Command` 直接传 argv，不 `sh -c`；目标/密码不拼接 shell。
- 更新：HTTPS GitHub API；不自动安装/执行 release 二进制。
- 安装器：不覆盖用户配置；检查依赖；给出回滚/卸载。

## 5. 构建/测试

```bash
go test ./...
go vet ./...
go build -o taildesk ./cmd/taildesk
bash scripts/integration.sh
```

交叉构建（CGO_ENABLED=0）：

```bash
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
  os=${target%/*}; arch=${target#*/}
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -o "dist/taildesk-$os-$arch" ./cmd/taildesk
done
```

CI 在 Ubuntu/Windows/macOS 运行测试；release 构建 5 个目标、deb、zip/tarball、checksums。

## 6. 安装/自启

### macOS

- 把 `taildesk` 放 `/usr/local/bin`（sudo）或 `~/.local/bin`。
- 设置密码/默认目标：`taildesk password --set`，`taildesk set <target> on`。
- 启动 UI：`taildesk ui`；加登录项（系统设置 → 通用 → 登录项）或用现有菜单栏 App。
- Tailscale/RustDesk 自启：分别依赖它们的登录项/服务；不要用 TailDesk 替代 Tailscale 网络扩展。
- 分发签名/公证：Developer ID + notarytool；本地 ad-hoc 仅开发。

### Linux（Debian/Ubuntu 系）

```bash
sudo apt install ./taildesk_1.0.0_amd64.deb
# 安装器会创建 user unit：
systemctl --user enable --now taildesk.service
systemctl --user status taildesk.service
```

- Tailscale：官方仓库/package，`systemctl enable --now tailscaled`。
- RustDesk：官方 .deb/包，启用其服务/桌面入口；Direct IP/密码在应用设置。
- 自动连接：TailDesk user unit 启动 `taildesk serve`；配置 auto 后每 60s 尝试。若需无登录开机，需评估 linger/系统服务与 keychain/文件权限；当前以用户会话/登录后自启为默认。
- 卸载：`systemctl --user disable --now taildesk.service`；移除 binary/config（可选）。

### Windows

- `install.ps1`：winget 安装/检查 Tailscale/RustDesk，安装 exe，创建 logon 任务运行 `taildesk ui`。
- Tailscale/RustDesk 服务设为自动；RustDesk Direct IP/永久密码在应用设置。
- 密码文件位于用户配置/受限位置；任务以当前用户运行。
- 卸载：删除任务/二进制/配置；winget 卸载上游（可选）。
- 服务名/安装路径因版本变化；安装器探测并报错，不静默假设。

## 7. 更新策略（摘要）

- 上游更新优先用官方渠道；TailDesk 只做 adapter。
- 契约：`tailscale status --json`、`rustdesk --connect <ip> --password`、TCP 21118。
- 检查 `doctor`/UI；若版本/CLI/端口变化，更新 adapter 并跑集成测试。
- 版本/发布：semver，tag 触发 CI，checksum；保留上一版本回滚。
- 详见 `docs/update-strategy.md`。

## 8. 已知实现细节/限制

- `rustdesk --connect` 打开 GUI 进程；PID 是该进程的子/启动句柄，具体生命周期以 RustDesk 为准。
- 端口检查是 TCP 连通性，不是应用认证。
- 自动连接不做“会话已存在”判断；如果目标已有 RustDesk 会话，重复启动可能出现多窗口/提示；用户可关 auto。
- 浏览器 UI 依赖最新 HTML/JS；部署/构建需重新构建 embed（`go:embed` 不热重载）。
- 没有多目标排队/审计/远程 UI 暴露；这些是可选扩展。
- Windows/Linux 安装器未在实机完整验证；CI 仅构建/测试，需实机回填。