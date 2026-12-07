English | [简体中文](./README_ZH.md)

# BzSSHMCP

**BzSSHMCP** is a Windows desktop **AI SSH Security Bastion** and local **Streamable HTTP MCP Server** built with Wails, Go, and Vue 3. It lets AI assistants (Cursor, Claude Code, Antigravity, Codex, Windsurf, Cline, etc.) safely inspect and operate remote Linux/Unix servers without ever exposing server IPs, usernames, passwords, or private keys.

---

## Core Features

- **Zero Credential Exposure**: Server passwords and SSH private keys are encrypted locally using **Windows DPAPI** (`%LOCALAPPDATA%` / user-scoped protection). The AI only sees host aliases and an opaque `session_id`.
- **Single-Use Session Tokens (`bzssh_...`) & Session Isolation**: Every AI session must be authorized with a one-time, time-limited token generated in the desktop app and redeemed via `open_session`, returning an unguessable 128-bit `session_id`. Global session listing is disabled so separate AI clients/conversations cannot discover or hijack each other's active sessions.
- **Three Risk Control Policy Modes**:
  - **Regular Approval (`常规审批（推荐）`)**: Read-only allowlisted commands auto-run; unsafe constructs (redirection `>`, command substitution `$()` / `` ` ``, inline interpreters) or unknown commands trigger a desktop approval popup where you can approve, edit, or reject.
  - **Strict Read-Only (`生产严格只读`)**: Only safe allowlisted read-only commands are permitted; everything else is blocked.
  - **Auto-Allow All (`全部自动放行`)**: Auto-allows commands without popup prompts (custom enabled red-list block rules, if added, still apply).
- **Live Monitoring & Kill Switch**: Watch executed commands, reasons, exit codes, and outputs in real time, or terminate an active SSH session immediately with one click.
- **Full Audit Replay & Export**: Every session and command invocation is persisted in SQLite and can be exported to **Markdown** or **JSON**.
- **Portable Storage & Configurable Port**: Stores data by default in `./data/` (`bzssh.db` and `config.json`) next to `BzSSHMCP.exe`, and supports live MCP port switching (default `127.0.0.1:28080`).

---

## Quick Start Tutorial

### Step 1: Launch BzSSHMCP
Run `BzSSHMCP.exe`. On first launch, it automatically creates a `data/` folder in the same directory as the executable (`data/bzssh.db` and `data/config.json`) and starts the local MCP server at:

```text
http://127.0.0.1:28080/mcp
```

> **Change Listening Port (Optional)**: Open the **MCP 接入 (MCP Integration)** tab to change the port live and save it to `data/config.json` (no restart required).

### Step 2: Register BzSSHMCP in Your AI Client
Open the **MCP 接入 (MCP Integration)** tab to copy the ready-to-use auto-install prompt, or add the configuration manually:

- **Antigravity / Cursor / Windsurf / Cline** (`mcp_config.json` or `~/.cursor/mcp.json`):
  ```json
  {
    "mcpServers": {
      "BzSSHMCP": {
        "url": "http://127.0.0.1:28080/mcp"
      }
    }
  }
  ```
- **Claude Code CLI**:
  ```bash
  claude mcp add --transport http BzSSHMCP http://127.0.0.1:28080/mcp
  ```
- **Codex** (`~/.codex/config.toml`):
  ```toml
  [mcp_servers.BzSSHMCP]
  url = "http://127.0.0.1:28080/mcp"
  ```

### Step 3: Add a Target Server
Go to **主机与密钥库 (Hosts & Vault)** -> **+ 新增主机 (Add Host)**, fill in the host alias, group, IP/domain, SSH port, username, password or private key, and default policy profile, then click **测试连通性 (Test Connection)** and **保存主机 (Save Host)**.

### Step 4: Issue a One-Time Session Token
1. Click **生成一次性密钥 (Generate One-Time Token)** on the target host card.
2. Choose the session risk control policy (`常规审批（推荐）`, `生产严格只读`, or `全部自动放行`), token redeem TTL, and session max TTL.
3. Click **立即生成随机密钥 (Generate Token)** and copy the `bzssh_...` token (or the full instruction snippet) to your AI assistant.
4. The AI calls `open_session(token)` to establish an audited SSH session.

### Step 5: Approve, Monitor & Audit
- **Desktop Approval Popup**: When a command requires manual confirmation, BzSSHMCP pops up to show the AI's `reason` and exact command. You can approve, modify the command before running, or reject with feedback.
- **Active Sessions (`活跃会话监控`)**: View live command streams or click **一键急停 (Kill Switch)** to disconnect the SSH session immediately.
- **Audit Replay (`审计回放`)**: Search historical sessions/commands and export **Markdown** or **JSON** audit reports.

---

## MCP Tools Reference

| Tool | Parameters | Description |
| :--- | :--- | :--- |
| `open_session` | `token` | Redeems a one-time `bzssh_...` token from the desktop app to open an audited SSH session. Never exposes host IP, username, or credentials. |
| `execute_command` | `session_id`, `command`, `reason` | Evaluates and runs a single non-interactive shell command inside an authorized session under the active 3-tier policy. |
| `get_session_status` | `session_id` | Checks whether a specific `session_id` is still active and valid. Enforces session isolation so other AI clients cannot enumerate active sessions. |
| `close_session` | `session_id` | Closes an active SSH session and archives its audit summary. |

---

## Build from Source

### Prerequisites
- Windows (required for Windows DPAPI vault encryption and WebView2)
- [Go](https://go.dev/) 1.24+
- [Node.js](https://nodejs.org/) 20+
- [Wails CLI v2](https://wails.io/) (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)

### Commands

```bash
# Run Go backend tests
go test -v ./...

# Run frontend type-check & build
cd frontend && npm install && npm run build

# Live development mode
wails dev

# Build production Windows binary (outputs to build/bin/BzSSHMCP.exe)
wails build
```

---

## License

This project is licensed under the [MIT License](./LICENSE).

