[English](./README.md) | 简体中文

# BzSSHMCP

**BzSSHMCP** 是一款基于 Wails + Go + Vue 3 构建的 Windows 桌面端 **AI SSH 安全堡垒机** 与本地 **Streamable HTTP MCP 服务端**。它让 AI 助手（Cursor、Claude Code、Antigravity、Codex、Windsurf、Cline 等）能够在不接触服务器真实 IP、用户名、密码或私钥的前提下，安全、可审计地排查和操作远端 Linux/Unix 服务器。

---

## 核心特性

- **凭据零暴露**：服务器密码与 SSH 私钥通过 **Windows DPAPI** 本地加密存储；AI 全程只能看到主机别名和会话 ID（`session_id`）。
- **一次性会话密钥（`bzssh_...`）与严格会话隔离**：每次连接必须由用户在桌面端按次签发随机密钥，AI 通过 `open_session` 兑换后单次作废并返回高熵 `session_id`；MCP 层不提供全局会话列表，防止其他 AI 客户端枚举或误用当前正在运行的会话。
- **三种风控策略模式**：
  - **常规审批（推荐）**：只读白名单命令自动放行；包含重定向 `>`、子命令 `$()` / `` ` ``、内联脚本解释器或未知命令时，触发桌面端弹窗人工确认（支持放行、微调命令或附带原因拒绝）。
  - **生产严格只读**：仅允许白名单内的只读命令，其余命令一律直接拦截。
  - **全部自动放行**：免弹窗直接放行命令（如在规则页额外启用了自定义红名单拦截规则，仍会生效）。
- **实时监控与一键急停**：实时查看当前会话执行的每条命令、AI 理由、退出码与输出，随时一键踢出断开 SSH 连接。
- **完整审计回放与导出**：所有会话和命令日志均持久化在本地 SQLite 数据库中，支持导出 **Markdown** 或 **JSON** 审计报告。
- **便携式数据目录与端口可配置**：默认在 `BzSSHMCP.exe` 同级目录自动创建 `data/` 存放 `bzssh.db` 和 `config.json`，支持在界面中热切换监听端口（默认 `127.0.0.1:28080`）。

---

## 快速使用教程

### 第 1 步：启动 BzSSHMCP
双击运行 `BzSSHMCP.exe`。程序会在同级目录自动创建 `data/` 文件夹（包含数据库 `bzssh.db` 与配置文件 `config.json`），并在本地回环地址启动 MCP 服务：

```text
http://127.0.0.1:28080/mcp
```

> **修改开放端口（可选）**：在桌面端 **「MCP 接入」** 页面可直接输入新端口并点击「保存并切换端口」，无需重启即可生效并写入 `data/config.json`。

### 第 2 步：在 AI 客户端接入 MCP
在桌面端 **「MCP 接入」** 页面一键复制「自动添加 MCP 提示词」发给 AI，或按对应客户端手动配置：

- **Antigravity / Cursor / Windsurf / Cline**（`mcp_config.json` 或 `~/.cursor/mcp.json`）：
  ```json
  {
    "mcpServers": {
      "BzSSHMCP": {
        "url": "http://127.0.0.1:28080/mcp"
      }
    }
  }
  ```
- **Claude Code CLI**：
  ```bash
  claude mcp add --transport http BzSSHMCP http://127.0.0.1:28080/mcp
  ```
- **Codex**（`~/.codex/config.toml`）：
  ```toml
  [mcp_servers.BzSSHMCP]
  url = "http://127.0.0.1:28080/mcp"
  ```

### 第 3 步：添加目标服务器
进入 **「主机与密钥库」** -> 点击 **「+ 新增主机」**，填写主机别名、分组、IP/域名、SSH 端口、登录用户名以及密码或私钥，并选择默认风控策略。可先点击 **「测试连通性」** 验证握手成功，再点击 **「保存主机」**。

### 第 4 步：签发一次性会话密钥
1. 在目标主机卡片上点击 **「生成一次性密钥」**。
2. 选择本次会话的风控策略（`常规审批（推荐）`、`生产严格只读` 或 `全部自动放行`），并设置密钥兑换有效期与会话存活时长。
3. 点击 **「立即生成随机密钥」**，将生成的 `bzssh_...` 密钥或完整指令复制发送给 AI。
4. AI 调用 `open_session(token)` 即可建立受审计的 SSH 会话。

### 第 5 步：审批、监控与审计导出
- **弹窗审批**：命中需要人工确认的命令时，桌面端会自动弹出审批窗口并展示 AI 理由与完整命令，支持「允许执行」「修改后允许执行」或「拒绝执行」。
- **活跃会话监控**：在 **「活跃会话监控」** 页面实时查看执行流，必要时点击 **「一键急停」** 立即切断 SSH 连接。
- **审计回放**：在 **「审计回放」** 页面搜索历史命令记录，并导出为 **Markdown** 或 **JSON** 报告。

---

## MCP 工具列表

| 工具名称 | 参数 | 说明 |
| :--- | :--- | :--- |
| `open_session` | `token` | 兑换桌面端签发的一次性 `bzssh_...` 密钥，建立受审计的 SSH 会话（不暴露 IP、用户名或凭据）。 |
| `execute_command` | `session_id`, `command`, `reason` | 在已授权会话中经三级风控策略评估后执行单条非交互式命令。 |
| `get_session_status` | `session_id` | 按指定 `session_id` 检查当前会话是否仍然有效，严格隔离各 AI 会话，防止其他 AI 获取正在使用的会话。 |
| `close_session` | `session_id` | 主动断开指定 SSH 会话并归档审计摘要。 |

---

## 从源码构建

### 环境要求
- Windows（依赖 Windows DPAPI 凭据加密与 WebView2）
- [Go](https://go.dev/) 1.24+
- [Node.js](https://nodejs.org/) 20+
- [Wails CLI v2](https://wails.io/)（`go install github.com/wailsapp/wails/v2/cmd/wails@latest`）

### 常用命令

```bash
# 运行 Go 后端单元测试
go test -v ./...

# 前端类型检查与构建
cd frontend && npm install && npm run build

# 启动热重载开发模式
wails dev

# 编译 Windows 生产安装包（产物位于 build/bin/BzSSHMCP.exe）
wails build
```

---

## 开源协议

本项目基于 [MIT License](./LICENSE) 开源。

