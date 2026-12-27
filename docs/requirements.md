# TailDesk 需求文档

> 版本：1.0  
> 状态：需求已确认，已落地到 Go 工具链与 CI 发布流程；真实远程会话和 Windows/Linux 安装器仍需按本文档逐项验证。

## 1. 结论（先给结论）

**可行，但不是“把 Tailscale 链接进 RustDesk 二进制”那种意义上的二次开发。**

- Tailscale 的可嵌入库 `tsnet` 是 Go 的；RustDesk 核心是 Rust、UI 是 Flutter。不能通过编译标志把 Tailscale 嵌进 RustDesk。
- Tailscale 还需要常驻守护进程，并在 macOS 用网络扩展、Windows 用服务、Linux 用 systemd；这些不是普通库依赖。
- 真正可行、也最适合更新的是：**官方 Tailscale + 官方 RustDesk + 一个轻量 orchestrator（TailDesk）的一体化安装/启动**。TailDesk 读取 Tailscale 设备列表、筛掉本机、检查目标的 21118 端口、用系统钥匙串/用户文件里的密码启动官方 RustDesk 直连。
- 这能“有机结合”：Tailscale 提供私有加密网络和稳定 100.x 地址；RustDesk 提供屏幕控制；TailDesk 负责发现、校验、连接和自动化。
- 这不等于“合并成一个二进制”，也不应假装修改了 RustDesk。对外发布的是 TailDesk 本身；Tailscale/RustDesk 继续用官方渠道/包管理器更新。

## 2. 背景与问题

用户有多台自己的设备（Mac、Windows、Linux、Android/iOS），希望：

1. 只在同一个 Tailscale 尾网内连接，避免公开中继和公网暴露。
2. 每台设备开机/登录后可用，尤其是无人值守的 NAS/服务器。
3. 不用手动查找 100.x 地址、不要每次都开 RustDesk 找设备。
4. 一个面板列出在线/离线、21118 是否可达，点击即可连接。
5. 只对一个默认目标自动连接，避免误开所有设备。
6. 能在其他系统（Windows/Linux）安装和使用，并能随 Tailscale/RustDesk 更新，不必每次都重新“打包一个新软件”。

现有问题：

- RustDesk 默认依赖公开/自建服务器；Tailscale 直连需要开启 Direct IP 并用 100.x 地址。
- 密码、服务自启、Direct IP 设置分散在各系统，容易漏。
- 设备在线/端口不可达的诊断不直观。
- 自动连接如果对所有设备做，会意外弹窗/开会话。

## 3. 目标与非目标

### 目标

- 一个跨平台连接器（macOS/Windows/Linux），CLI + 本地 Web UI。
- 基于 Tailscale 100.x 直连 RustDesk 21118，不依赖公开 relay。
- 设备列表、自我筛选、在线/端口状态、单目标连接。
- 密码只存在 OS 钥匙串（macOS）或用户-only 文件（Linux/Windows），不进日志/README。
- 单默认目标自动连接；可关闭；失败给出可行动建议。
- 诊断命令/面板：Tailscale 是否运行/登录、RustDesk 是否安装、21118 是否通、密码是否设置、默认目标状态。
- 更新检查：TailDesk、Tailscale、RustDesk 的官方 release；只提示，不自动覆盖安装。
- 为 Windows/Linux 提供安装器/包；GitHub Actions 跨平台构建与发布。

### 非目标

- 修改/重新打包 RustDesk 核心二进制，把 Tailscale 编译进去。
- 自建 RustDesk 中继/控制面（本方案用 Tailscale 直连，除非用户另需）。
- 控制他人设备或绕过 RustDesk/Tailscale 的认证。
- 自动安装/自动覆盖上游软件（安全与审计原因；只提供官方链接与检查）。
- 把本地 Web UI 暴露到公网/局域网（默认只监听 127.0.0.1）。
- 代理/转发 RustDesk 全部功能；只做连接编排。

## 4. 用户与场景

| 用户/场景 | 需求 |
|---|---|
| 给家中 NAS/服务器远程桌面 | 常开、无人值守；服务自启；固定默认目标；21118 可达 |
| 多台 Mac/Windows 互访 | 设备列表、在线状态、按名称/IP 连接；不自动连所有人 |
| 开发/运维多设备 | CLI 可脚本化；JSON 输出；诊断；CI |
| 隐私敏感 | 只走 Tailscale 加密链路；密码不进日志；UI 只在回环 |
| 非技术用户 | Web UI 面板；设置密码/默认目标；明确下一步 |

## 5. 功能需求

### FR-1 设备发现与自我过滤

- 执行 `tailscale status --json`，解析 Self/Peer。
- 必须用 Tailscale IP 集合筛掉 Self，不能只按 HostName（同名/别名可能导致误删）。
- 输出在线/离线、OS、一个或多个 100.x 地址；连接时优先第一个 IP。
- 验收：Peer 中含 Self 且 IP 相同的条目时不出现；离线设备仍可列出，但不能连接。

### FR-2 端口预检

- 连接前检查目标 `21118/tcp`（可配置/测试覆盖），超时约 0.7–1.5 秒。
- 区分“离线”“在线但端口不通”“密码未设置”“Tailscale 未运行”，给出不同原因和建议。
- 端口通不代表会话成功；最终以 RustDesk 进程启动/错误信息为准。
- 验收：虚拟监听器可模拟 open/closed；真实设备显示 open/closed。

### FR-3 密码存储

- macOS：login keychain 通用项目（`taildesk.rustdesk.password`），不回显。
- Linux：`~/.config/taildesk/password`，mode 0600；Windows：用户配置目录文件/受限存储。
- 支持设置/清除；UI 密码输入不写入日志；CLI 支持交互/管道（便于自动化，但警告回显）。
- 验收：无密码时连接返回明确错误；设置后状态显示“已设置”且不显示值；文件权限 0600（非 Windows）。

### FR-4 连接

- `rustdesk --connect <ip> --password <pw>`（或等价官方调用），启动官方 RustDesk。
- 支持指定主机名或 IP；多 IP 时用第一个可达/列表顺序。
- 连接成功返回目标/IP/进程信息；失败保留错误摘要。
- 只启动一个目标；不批量连接。
- 验收：用 fake `rustdesk` 校验参数不经过 shell、密码作为独立参数；真实设备可选（见验证限制）。

### FR-5 单目标自动连接

- 配置 `default_target` + `auto_connect`；只有一个目标。
- 服务/UI 启动后延迟几秒尝试，之后每 60 秒检查；成功后至少 2 分钟内不重复启动。
- 目标离线/端口不通/密码缺失时记录失败，不连其他设备。
- 退出/停止时停止尝试；不要求用户每次登录手动点。
- 验收：自动连接测试用 fake engine 在启动后触发；关闭开关后不触发；重复成功不频繁启动（可检查时间/调用次数）。

### FR-6 本地 Web UI

- 展示 Tailscale 状态/在线总数/版本/本机、RustDesk 安装/版本/端口/密码是否设置、自动连接默认目标/开关。
- 设备卡片：名称、IP、OS、在线/离线、21118 可达/不可达、连接/设为默认按钮；可筛选。
- 密码设置/清除模态；诊断面板；更新面板；活动日志（最近 50 条）。
- 只监听回环；Bearer token 通过 HTML meta 传递；API 校验。
- 连接按钮在未设置密码时打开密码框；已设且端口不可达时不伪装成功。
- 验收：浏览器加载设备/活动/诊断/更新；连接调用 API；筛选/刷新/自动开关可用。

### FR-7 诊断

- `taildesk doctor` 与 UI 诊断：Tailscale、RustDesk、密码、默认目标、自动连接、版本契约。
- 失败/警告给出下一步（开 Direct IP、设密码、检查 ACL/防火墙、确认在线）。
- 验收：在 fake 场景下各状态产生 ok/warn/fail；真实机器不应因“密码未设置”而崩溃。

### FR-8 更新检查

- 检查 GitHub Releases：TailDesk（本仓库）、Tailscale（tailscale/tailscale）、RustDesk（rustdesk/rustdesk）。
- 展示当前/最新/有无更新/发布页；不自动下载/安装。
- 缓存 6 小时；`?refresh=true` 强制刷新；CLI 每次获取。
- 验收：无网络/404/解析错误时展示友好错误，不影响主功能。

### FR-9 安装与分发

- macOS：提供二进制/启动脚本；用户可放到 `/Applications` 或登录项；签名/公证说明。
- Windows：PowerShell 安装器（winget 安装/检查 Tailscale/RustDesk，安装 exe，创建登录任务）。
- Linux：deb（amd64/arm64）+ 安装脚本；系统/用户服务说明；不假定服务名跨发行版。
- GitHub Actions 构建与发布；checksums；源码由 GitHub 自动提供。
- 验收：CI 在 Ubuntu/Windows/macOS 运行测试；发布资产可下载、校验；安装器语法/至少解析通过。

### FR-10 更新与“不二次打包”

- TailDesk 是轻量 orchestrator；上游更新通常只需更新官方客户端，不重新构建 TailDesk。
- 定义稳定契约：`tailscale status --json`、`rustdesk --connect <ip> --password`、TCP 21118、`tailscale status` 的 Self/Peer 结构。
- 契约变化时：adapter 更新 + 集成测试 + 版本/发布说明；不是每次上游发布都重新打包。
- 更新检查提示上游新版本；诊断检查版本/端口/CLI。
- 验收：文档给出契约、兼容矩阵、升级流程；CI 构建/测试；发布说明说明“上游更新不要求重新打包”的条件。

### FR-11 配置与持久化

- 配置文件：默认目标、自动开关、端口；mode 0600；原子替换。
- 迁移/损坏配置：明确错误，不静默覆盖密码。
- 支持 `TAILDESK_CONFIG_DIR` 测试/高级覆盖（文档标注）。
- 验收：round-trip 测试；损坏 JSON 返回错误；保存后重启生效。

### FR-12 日志与活动

- 活动日志保存连接/密码/设置/自动连接成功与失败（最近 50 条），含时间。
- 不记录密码/密钥；不记录完整环境变量。
- CLI 错误给出可操作摘要。
- 验收：活动 API/UI 显示；密码不出现在响应/日志。

## 6. 非功能需求

| 类别 | 要求 |
|---|---|
| 安全 | UI 仅 127.0.0.1；API Bearer token；密码钥匙串/0600；不日志密钥；不 shell 拼接；不把密钥写入二进制/README |
| 隐私 | 不上传设备清单/密码到第三方；仅访问本地 Tailscale/RustDesk 与 GitHub release API |
| 可靠性 | 离线/端口不通/密码缺失分别提示；自动连接限一个目标；失败不堆叠 |
| 兼容性 | macOS 12+（Apple Silicon/Intel）、Windows 10+ x64、Linux glibc（amd64/arm64）；Tailscale/RustDesk 官方当前版本；不跨架构乱发 |
| 性能 | 设备列表端口检查并发/有限等待；UI 5 秒刷新；诊断可手动；不阻塞 UI 超过合理时间 |
| 可访问性 | 键盘可操作、表单标签、错误/状态文字；色彩不唯一表达 |
| 可维护性 | Go 测试、CI、跨平台构建、版本号 ldflags、检查sum |
| 本地化 | 界面中文（可扩展英文）；错误信息中文 |

## 7. UI/交互设计要求

- 首屏：一个清晰的“连接就绪/待设置密码/Tailscale 未运行”状态；不用用户先读说明。
- 设备：在线优先、名称/IP/OS/端口；“连接”是主要动作，“设为默认”次要；离线/端口不可达禁用或明确提示。
- 密码：设置/更改/清除；密码输入类型 password；保存成功/失败 toast；不回显。
- 自动连接：明确“只对一个目标”；开启时要求选默认目标；显示当前默认目标。
- 诊断：状态点 + 原因 + 下一步；失败可复制/展开（视实现）。
- 更新：当前/最新/链接；不自动安装；说明“上游更新不等于重新打包 TailDesk”。
- 活动：最近 50 条，成功/失败可区分；时间本地化。
- 移动/窄窗口：栅格变单列；按钮不重叠；不横向滚动。
- 错误：不抛出堆栈给用户；CLI 可显示技术细节；UI 显示可操作文本。

## 8. 安全与隐私

1. **网络**：Tailscale 尾网；RustDesk 直连 21118；ACL 需允许端口；不要把 RustDesk 公开端口暴露在公网。
2. **UI 绑定**：默认/强制 127.0.0.1（或 ::1）；拒绝 0.0.0.0/局域网地址；本地 token 随机 32 字节。
3. **密码**：macOS 钥匙串；Linux 0600；Windows 用户配置/受限 ACL；不写日志/截图/README；`--password` 可能出现在进程列表（本地单用户可接受，共享机器应关注；后续可评估 RustDesk 安全传输/配置注入）。
4. **更新**：只查 GitHub API，不自动安装；HTTPS；校验 release/asset 建议；不 curl | sh。
5. **安装**：优先官方包管理器/官方渠道；安装器不覆盖用户配置；回滚/卸载说明。
6. **签名**：macOS 分发需 Developer ID + 公证；Windows 需签名/SmartScreen；本地 ad-hoc 仅开发；不移除 quarantine 当策略。
7. **许可**：见 §11；分发打包件逐项合规。

## 9. 兼容性与版本

- 测试基线（本轮）：macOS 27.3.1 arm64、Go 1.27.5、Tailscale 1.106.7、RustDesk 1.5.5。
- 支持矩阵（目标）：macOS 12+ arm64/amd64；Windows 10+ amd64；Linux amd64/arm64（glibc；如需 musl 另做）。
- Tailscale：`status --json`、Self/Peer、100.x；RustDesk：Direct IP 21118、`--connect <ip> --password`。
- 若上游改 CLI/端口/JSON，adapter 必须更新并重新验证；不假设旧格式。
- Tailscale 密钥到期：常开设备在控制台禁用到期；ACL/防火墙检查。
- 架构：Go 交叉编译；Windows cgo 关闭；macOS 二进制签名/公证另论。

## 10. 更新与分发策略

- **TailDesk 更新**：Git tag → Actions 构建/测试 → GitHub Release（二进制、deb、zip、checksums）→ 用户下载/安装器更新；UI 检查提示。
- **Tailscale/RustDesk 更新**：官方渠道/包管理器；更新后 `doctor`/刷新；若契约不变，TailDesk 无需重包。
- **同步更新**：更新检查 + 兼容诊断 + 发布说明；不是“上游一有新版本就重建所有安装包”。
- **回滚**：保留上一版本二进制/安装包；配置可迁移；安装器可卸载/备份。
- **版本**：语义化；构建时注入 `version.Version`；CI tag 校验。

## 11. 许可与法律

- TailDesk 代码：MIT（见 LICENSE）。
- Tailscale 客户端：BSD-3-Clause（见 tailscale/tailscale LICENSE）；Tailscale 控制面/服务另有条款。
- RustDesk：AGPL-3.0（见 rustdesk/rustdesk LICENSE）；修改/分发 RustDesk 需满足 AGPL 源码/许可义务。
- 本仓库/发布包**不包含** Tailscale/RustDesk 二进制；安装器调用官方渠道/包管理器或由用户自行安装。若你选择分发捆绑件，需逐项确认许可/源码/署名/签名义务，并取得必要授权；不要把“有 AGPL/BSD 许可”等同于“可以随意打包分发”。
- 商标/名称：Tailscale、RustDesk 为各自权利人的商标；TailDesk 名称/标识使用需注意；本项目不声明与 Tailscale/RustDesk 官方隶属。

## 12. 验收标准

- [ ] `go test ./...`、`go vet ./...` 在 Ubuntu/Windows/macOS 通过（Windows 跳过 POSIX shell fixture）。
- [ ] `scripts/integration.sh` 用 fake tailscale/rustdesk + TCP 监听器通过：列表/端口/密码/auto/connect 参数。
- [ ] Web UI 能加载状态、设备、活动、诊断、更新；筛选/连接/设置密码/自动开关可用。
- [ ] 真实 macOS：`status` 显示 Tailscale 运行/登录、RustDesk 安装/端口；`list` 显示在线/21118 状态；`doctor` 给出清晰结果。
- [ ] 真实远程会话：在一台目标设备设置 Direct IP + 永久密码后，从客户端用 TailDesk 连接成功（本轮如未设密码，列为未验证/待办）。
- [ ] 开机/登录后：Tailscale、RustDesk 服务/登录项、TailDesk 自动启动/自动连接按预期（macOS 已验证登录项；Windows/Linux 需实机）。
- [ ] 构建：Linux amd64/arm64、Windows amd64、macOS arm64/amd64 全部交叉编译；CI 在对应 OS 跑测试/smoke。
- [ ] 发布：GitHub Release 资产、checksums、安装器/包可下载；至少 `.deb`/Windows zip/macOS zip 校验和内容正确。
- [ ] 文档：需求/验证/实现/更新策略/第三方通知/许可齐全；不泄漏密码/密钥。

## 13. 风险与缓解

| 风险 | 影响 | 缓解 |
|---|---|---|
| 误解“内嵌 Tailscale” | 过度工程/构建失败 | 明确 bundle/orchestrator；tsnet Go-only；不改 RustDesk 核心 |
| 自动连接误开 | 远程会话打扰/安全 | 只一个默认目标；成功 2 分钟冷却；离线/端口/密码拦截；可关闭 |
| 密码通过 argv 暴露 | 共享机器进程列表泄露 | 钥匙串/0600 存储；本地连接器；文档风险；后续评估安全传输 |
| 上游 CLI/端口变化 | 连接失败/静默退化 | doctor/更新检查/契约测试；adapter 更新；发布说明 |
| 安装器跨 OS 差异 | 服务名/路径/权限错误 | 分 OS 安装器；CI 测试；不假定统一服务名；文档回滚 |
| 签名/公证缺失 | Gatekeeper/SmartScreen 拦截 | 本地开发用 ad-hoc；公开发布说明签名要求；不绕过安全 |
| Tailscale 密钥到期/ACL | 设备不可达 | 控制台禁用到期/检查 ACL；诊断提示 |
| RustDesk Direct IP 未开/密码是临时密码 | 无法连接 | 安装向导/诊断；要求 permanent password；真实会话验证 |

## 14. 实现路线（本轮交付）

1. Go CLI + 本地 Web UI（设备、连接、密码、默认目标、自动、诊断、更新、活动）。
2. 单元/集成测试；fake tailscale/rustdesk 端到端；真实 macOS 状态/列表。
3. Windows/Linux 安装器与 GitHub Actions 构建/发布；deb/zip/checksums。
4. 需求/验证/实现/更新/许可文档。
5. 推送 GitHub、tag、Release、验证资产；在真实 Windows/Linux 设备上完成安装会话（需要访问/实机）后更新验证状态。

## 15. 待办/下一步

- 在真实目标设备上设置 RustDesk Direct IP + 永久密码，验证 TailDesk 真实连接（而不只是 fake/端口）。
- Windows/Linux 实机：安装、自启、登录后自动连接、卸载/回滚。
- 发布签名/公证（Apple Developer / Windows 签名）；决定公开/私有仓库与分发渠道。
- 可选：RustDesk 安全参数注入（避免 argv 暴露）、多目标排队/聊天/审计、英文 UI。