# 技术验证与测试报告

> 验证日期：2026-12-27（UTC+8）  
> 环境：macOS 27.3.1 (arm64), Go 1.27.5, Tailscale 1.106.7, RustDesk 1.5.5  
> 说明：本报告只写实际执行过的命令/结果；fake 测试证明编排逻辑，不等于真实远程桌面会话。

## 1. 结论摘要

| 项目 | 结果 | 证据 |
|---|---|---|
| Go 单元/集成测试 | 通过 | `go test ./...` |
| 静态检查 | 通过 | `go vet ./...` |
| fake 端到端 | 通过 | `scripts/integration.sh` → `INTEGRATION_OK` |
| 真实 macOS 状态/列表 | 通过 | `taildesk status/list` |
| 跨平台构建 | 通过 | 5 个目标交叉构建 |
| Web API（fake） | 通过 | status/devices/connect 返回预期 JSON |
| 浏览器完整交互 | 待复查/部分 | 页面可加载，API 可用；本轮浏览器会话出现陈旧/不可达，不能据此宣称完整交互已验证 |
| 真实 RustDesk 远程会话 | 未验证 | 未在目标侧设置/填永久密码 |
| Windows/Linux 安装/自启 | 未实机验证 | 脚本/包已写，CI 仅构建/测试；需实机 |
| 签名/公证 | 未完成 | 需 Apple Developer/Windows 签名 |

## 2. 测试目标

1. 设备发现：`tailscale status --json` 解析，Self 按 IP 集合排除，离线设备可列但不能连。
2. 端口预检：21118 open/closed 能区分，不把“通”当“会话成功”。
3. 密码：设置/清除、无密码失败、文件权限 0600（非 Windows）、不打印值。
4. 连接：参数不经 shell、目标/IP/密码作为独立参数、只连接一个目标。
5. 自动连接：启动后触发、默认目标、冷却/失败不连其他。
6. Web API：status/devices/connect/password/settings/doctor/updates 的认证与错误。
7. 安装/构建：交叉编译、CI、deb/zip 资产（发布后）。

## 3. 实际执行

### 3.1 测试/静态检查

命令：

```bash
cd /Users/mac/Documents/Agent/Hermes/taildesk
gofmt -w $(find . -name '*.go')
go test ./...
go vet ./...
```

结果（截取）：

```
ok  github.com/DGameking/taildesk/internal/config
ok  github.com/DGameking/taildesk/internal/rustdesk
ok  github.com/DGameking/taildesk/internal/secret
ok  github.com/DGameking/taildesk/internal/server	3.481s
ok  github.com/DGameking/taildesk/internal/tailscale
ok  github.com/DGameking/taildesk/internal/update
go vet ./... → OK
```

服务器测试含自动连接启动后 3 秒触发的场景；总耗时约 3.5 秒。

### 3.2 fake 端到端

`scripts/integration.sh` 构建二进制，安装 fake `tailscale`（返回 test-target/127.0.0.1/online）与 fake `rustdesk`（记录 argv），启动 127.0.0.1:21119 监听器，设置 `TAILDESK_DIRECT_PORT=21119`，然后：

```bash
taildesk password --set
taildesk list
taildesk set 127.0.0.1 on
taildesk auto
taildesk connect 127.0.0.1
taildesk status --json
```

结果：`INTEGRATION_OK`。验证点：

- 列表显示 test-target，端口 open。
- 密码文件存在，状态 `password_set=true`。
- `auto` 后 fake rustdesk 收到 `--connect 127.0.0.1 --password ...`（密码不打印到报告）。
- 按 IP connect 参数正确。
- `status --json` 的 Tailscale/RustDesk/配置字段正确。

注意：fake rustdesk 立即 exit 0，只验证参数/编排，不验证 RustDesk 实际 UI/会话。

### 3.3 Web API（fake 后端）

用 fake tailscale/rustdesk 启动 `taildesk ui`，curl 页面/API：

- `GET /api/status`：`tailscale.running=true`, `rustdesk.installed=true`, `config.password_set=true`, 设备 test-target/127.0.0.1/port_open=true。
- `POST /api/connect {"target":"127.0.0.1"}`：`ok=true`, `target=test-target`, `ip=127.0.0.1`, fake rustdesk 收到 `--connect 127.0.0.1 --password ...`。
- 无 token → 401；无密码 → 502；设置/清除密码 → 200；设置默认目标/自动开关 → 配置落盘。

这个结果证明 HTTP 路由/编排与 UI 数据契约；UI 页面渲染的完整交互（点击、筛选、活动）需要浏览器会话复测。

### 3.4 真实 macOS

```bash
/tmp/taildesk-new status
/tmp/taildesk-new list
```

结果：

```
Tailscale: 已运行/已登录 (1.106.7)
  self: mac的MacBook Air (100.69.79.81)
  online/offline: 6/15
RustDesk: 已安装 (1.5.5), direct port 21118
Password: 未设置
Default target: 未设置
Auto connect: 已关闭
```

`list` 显示 6 台在线；`fnos-nas` (100.109.48.35) 与 `mukui-win` (100.74.237.70) 的 21118 为 open；其他在线设备在该时刻为 closed。未设置密码，所以不能做真实会话。

真实 `doctor` 的判定口径：密码未设置会是 warn/失败（具体取决于检查实现），不能因为“还没设密码”误判 Tailscale/RustDesk 故障。

### 3.5 构建

```bash
go build ./...
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
  CGO_ENABLED=0 GOOS=... GOARCH=... go build -o /tmp/... ./cmd/taildesk
done
```

结果：5 个目标全部 `ok`。CI 将在 Ubuntu/Windows/macOS 运行 `go test ./...`，并在 release 流水线构建/打包。

## 4. 覆盖/不覆盖

| 风险/场景 | 状态 | 说明 |
|---|---|---|
| Self 过滤、参数化、密码文件、auto 触发 | 覆盖 | fake 单元/集成 |
| 真实 Tailscale JSON 字段 | 部分 | 真实 `status` 成功；fake 也有字段 |
| 21118 真实监听 | 部分 | 真实列表显示 open/closed；fake 监听器 |
| RustDesk 真实连接/认证/UI | 未覆盖 | 需目标侧密码 + 真实会话 |
| macOS 登录/开机自启 | 部分 | 已有登录项/服务配置；重启循环未完整做 |
| Windows/Linux 安装/服务/登录任务 | 未覆盖 | 脚本/包待实机 |
| 跨架构运行 | 构建通过，运行未全部 | 仅构建；CI smoke 待发布 |
| 签名/公证/ SmartScreen | 未完成 | 发布前 |
| 浏览器完整交互 | 待复查 | API/HTML/JS 已更新；浏览器会话曾出现陈旧/连接拒绝，需固定端口重测 |

## 5. 已知限制/解释

- **fake ≠ 真实会话**：fake rustdesk 只记录参数；不证明 RustDesk 能认证、显示桌面、输入/控制。
- **21118 open ≠ 可连接**：可能 ACL/认证/Direct IP 仍不对；最终要看 RustDesk。
- **密码通过 argv**：`rustdesk --password` 可能在本地进程表短暂可见；钥匙串/0600 降低存储风险，但不改变 argv 特性。共享机器需评估。
- **自动连接**：只一个默认目标，成功 2 分钟冷却；仍可能在用户不期待时开会话，默认应谨慎。
- **Tailscale 密钥/ACL**：到期/ACL/防火墙会导致“设备在线但 21118 不通”。
- **Windows/Linux**：服务名/包路径/登录任务行为因版本/发行版变化；安装器应探测并给出明确错误，不假定统一。
- **签名**：未公证/未签名的下载可能被 Gatekeeper/SmartScreen 拦截；不要用移除 quarantine 绕过。

## 6. GitHub 发布与 CI

- GitHub 仓库：`DGameking/taildesk`（public）。
- `v1.0.0` Release 已生成，资产包括：
  - `taildesk-linux-amd64.tar.gz`、`taildesk-linux-arm64.tar.gz`
  - `taildesk-windows-amd64.zip`（含 `taildesk.exe`、`install.ps1`、README）
  - `taildesk-darwin-arm64.zip`、`taildesk-darwin-amd64.zip`
  - `taildesk_1.0.0_amd64.deb`、`taildesk_1.0.0_arm64.deb`
  - `checksums.txt`
- 校验：`sha256sum -c checksums.txt` 全部 OK；Windows zip 含 3 个文件；deb control 版本/架构/描述正确，data 含 `/usr/bin/taildesk` 与文档。
- CI：`main` 的 `test/ubuntu-latest`、`test/windows-latest`、`test/macos-latest` 通过；release 构建/测试/打包/发布成功（v1.0.0）。
- 后续 `v1.0.1` 修正了 deb 包根目录多余的 `taildesk`/`README.txt`（只保留 `/usr/bin/taildesk` 和文档），并补充文档；不改变程序行为。
- `v1.0.2` 修复 Web UI API 封层未解包（仪表盘空白/旧状态），并为 `/app.js`、`styles.css` 加缓存版本/不缓存；Linux 安装脚本校验 URL 与 retry 行为已修正。
- 浏览器验证（假环境）：页面显示 `test-mac · 100.0.0.1`、`1/1`、RustDesk 1.5.5、1 张设备卡；活动/诊断/更新区块可渲染。真实目标会话仍未做。
- 针对用户截图修复：截图中“密码未设置/待设置”是 UI 读取 `passwordSet` 而 API 为 `password_set` 所致；“活动 正在读取…”是 `$("#activity")` 与按 id 查找的 `$` 不匹配所致；已改为 `password_set` 与 `$("activity")`，并提升资源版本。复测显示“已设置”、“21118 可达”、“连接”、“暂无活动”，无错误 toast。
- 发布资产未签名/未公证；macOS/Windows 分发前需要补签名/公证。

## 7. 复现

```bash
go test ./...
go vet ./...
bash scripts/integration.sh
go build -o /tmp/taildesk ./cmd/taildesk
/tmp/taildesk status
/tmp/taildesk list
```

真实会话复测清单：

1. 目标设备：RustDesk 开 Direct IP，设置 permanent password，确认 `21118` 监听。
2. 客户端：`taildesk password --set` 填同一密码。
3. `taildesk connect <target>`；观察 RustDesk 能否登录/显示桌面。
4. 关闭/重开 TailDesk，确认单目标自动连接/不误连其他。
5. 记录版本、ACL、防火墙、Tailscale 密钥状态。