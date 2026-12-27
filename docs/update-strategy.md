# 更新策略与“不二次打包”

## 1. 核心判断

Tailscale 与 RustDesk 都在快速/不定期更新。把它们二次打包成一个“新软件”的维护成本高，且容易落后：

- Tailscale 客户端/守护进程/系统扩展/服务频繁更新；RustDesk 客户端/服务/协议/设置也会变。
- TailDesk 只依赖少量稳定接口：`tailscale status --json`、`rustdesk --connect <ip> --password`、TCP 21118。
- 因此策略是 **adapter/编排 + 上游官方更新**，不是“每次上游发布都重新打包一个合并二进制”。

“同步推进”理解为：

1. 能检测上游新版本；
2. 能诊断当前兼容性；
3. 只有契约变化时才改 adapter/安装包；
4. 发布/回滚可追踪。

## 2. 稳定契约

- Tailscale：
  - `tailscale status --json`
  - `Self` / `Peer` 结构；用 Tailscale IP 集合排除 Self（不要只看 HostName）。
  - 设备 IP 形态 `100.x.x.x`（Tailscale；其他 IP 可能来自 subnet/exit node，需按策略处理）。
  - 需要 Tailscale 运行/登录；ACL 允许目标 21118/tcp。
- RustDesk：
  - Direct IP access 开启，默认 TCP 21118（可配置，但本实现默认/假设 21118）。
  - `rustdesk --connect <ip> --password <pw>`（官方 CLI 行为；以安装版本实际支持为准）。
  - 永久密码（不是临时一次性密码）。
- 端口/传输：21118/TCP；Tailscale 加密传输。
- 进程：`rustdesk` 启动 GUI/会话；TailDesk 不劫持协议。

契约变化示例（必须 adapter 更新/验证）：JSON 字段改名/结构、`--connect` 标志/参数顺序、端口默认值、Tailscale 自我过滤语义、RustDesk 认证方式。

## 3. 兼容矩阵（本轮测试）

| 组件 | 版本 | 验证 |
|---|---|---|
| TailDesk | 1.0.0（dev 构建） | Go tests/integration/cross-build |
| Tailscale | 1.106.7 | 真实 macOS status/list |
| RustDesk | 1.5.5 | 安装/21118 监听；真实会话待 |
| OS | macOS 27.3.1 arm64 | status/list/build |

目标支持：macOS 12+ arm64/amd64；Windows 10+ amd64；Linux amd64/arm64（glibc）。不保证未测试的发行版/架构。

## 4. 更新流程

### 4.1 TailDesk 自身

1. 开发/测试 → `go test/vet` → integration → cross-build。
2. 版本号/CHANGELOG；tag `vX.Y.Z`。
3. GitHub Actions 构建/测试/打包；Release 资产 + checksums。
4. 用户下载/安装器更新；UI/CLI 检查提示。
5. 安装后 `doctor`/状态；必要时回滚上一版本。

### 4.2 Tailscale / RustDesk 上游

1. 用官方渠道/包管理器更新（Tailscale 升级/重启；RustDesk 应用/服务更新）。
2. 运行 `taildesk doctor` / UI 诊断：
   - Tailscale 是否运行/登录、Self IP；
   - RustDesk 是否安装、21118 是否可达；
   - 密码/默认目标。
3. 若只要更新客户端：通常无需重建 TailDesk；刷新/重连即可。
4. 若 CLI/JSON/端口/认证变化：
   - 写/改 adapter（`internal/tailscale`/`internal/rustdesk`）；
   - 更新 fake 集成 fixtures/测试；
   - 真实设备至少一个“列表/端口/真实会话”验证；
   - 版本/发布说明说明契约变化；必要时同时发 TailDesk 补丁。
5. 安装器/打包：如果只是上游客户端更新，安装器无需重包；如果安装器逻辑/服务路径变化，再发 TailDesk 安装包。

### 4.3 “自动更新”边界

- TailDesk 检查 release，不自动下载/安装/执行（安全/审计）。
- 上游更新交给官方更新器/包管理器；TailDesk 不接管。
- 若未来需要自动更新，应：签名校验、回滚、用户确认、离线/策略；当前未实现。

## 5. 版本/发布

- 语义化版本：`MAJOR.MINOR.PATCH`；契约破坏/新功能/修复。
- 构建时 `-X .../internal/version.Version=...`；`dev` 仅本地。
- CI: push/ PR 测试；tag 发布。
- Release assets：Linux amd64/arm64（deb/tarball）、Windows amd64 zip、macOS arm64/amd64 zip、checksums；源码由 GitHub 自动提供。
- 发布说明：包含变更、已验证版本/平台、安装/回滚、已知限制、签名/公证状态。
- 回滚：保留上一 Release；配置可迁移；安装器可卸载/备份。

## 6. 风险/不该做

- 不要为了“同步”每次上游发布都重新构建/重新打包；会制造错误/延迟。
- 不要把 Tailscale 强行链接进 RustDesk 核心；tsnet Go-only/系统扩展/服务模型不兼容。
- 不要自动执行未经校验的 release/安装脚本；不 curl | sh。
- 不要把密码/密钥写进版本/发布/日志；即使测试数据也要清理。
- 不要假定 Windows/Linux 服务名/路径完全一致；按平台探测。

## 7. 文档/清单

- `README.md`：用途/安装/构建/状态。
- `docs/requirements.md`：需求/验收。
- `docs/technical-validation.md`：实际测试/未验证。
- `docs/implementation.md`：架构/文件/安装。
- `THIRD_PARTY_NOTICES.md`：许可/商标。
- CI/release workflows：测试/构建/发布。