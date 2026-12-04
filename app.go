package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"bzsshmcp/internal/approval"
	"bzsshmcp/internal/audit"
	"bzsshmcp/internal/mcpserver"
	"bzsshmcp/internal/policy"
	"bzsshmcp/internal/sshclient"
	"bzsshmcp/internal/ticket"
	"bzsshmcp/internal/vault"
)

// SaveHostRequest carries host details and optional plaintext secret/passphrase from the UI.
type SaveHostRequest struct {
	ID              string `json:"id"`
	Alias           string `json:"alias"`
	GroupName       string `json:"group_name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	AuthType        string `json:"auth_type"`
	Secret          string `json:"secret"`
	Passphrase      string `json:"passphrase"`
	DefaultPolicyID string `json:"default_policy_id"`
}

// MCPInfo summarizes the local MCP server status and client configuration snippets.
type MCPInfo struct {
	Running            bool   `json:"running"`
	Port               int    `json:"port"`
	DataDir            string `json:"data_dir"`
	ConfigPath         string `json:"config_path"`
	EndpointURL        string `json:"endpoint_url"`
	Error              string `json:"error"`
	Warning            string `json:"warning"`
	DBPath             string `json:"db_path"`
	AntigravityConfig  string `json:"antigravity_config"`
	CursorConfig       string `json:"cursor_config"`
	ClaudeCodeCommand  string `json:"claude_code_command"`
	AutoInstallPrompt  string `json:"auto_install_prompt"`
	ConnectUsagePrompt string `json:"connect_usage_prompt"`
}

// App is the main Wails application bound to the Vue 3 frontend.
type App struct {
	ctx       context.Context
	store     *audit.Store
	tickets   *ticket.Manager
	approvals *approval.Queue
	sshMgr    *sshclient.Manager
	mcpSrv    *mcpserver.Server
	mcpURL    string
	mcpErr    string
	mcpWarn   string
	mcpPort   int
	dataDir   string
	cfgPath   string
	dbPath    string
}

// NewApp creates a new App instance.
func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	dataDir, err := audit.DefaultDataDir()
	if err != nil {
		a.mcpErr = fmt.Sprintf("resolve data dir: %v", err)
		return
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		a.mcpErr = fmt.Sprintf("create data dir: %v", err)
		return
	}
	a.dataDir = dataDir
	a.cfgPath = filepath.Join(dataDir, "config.json")
	a.dbPath = filepath.Join(dataDir, "bzssh.db")

	cfg, cfgErr := audit.LoadOrCreateConfig(a.cfgPath)
	a.mcpPort = cfg.MCPPort
	if a.mcpPort < 1 || a.mcpPort > 65535 {
		a.mcpPort = audit.DefaultMCPPort
	}
	if cfgErr != nil {
		a.mcpWarn = fmt.Sprintf("读取配置文件失败（已回退默认端口 %d）: %v", a.mcpPort, cfgErr)
	}

	store, err := audit.Open(a.dbPath)
	if err != nil {
		a.mcpErr = fmt.Sprintf("open sqlite: %v", err)
		return
	}
	a.store = store
	a.tickets = ticket.NewManager()
	a.approvals = approval.NewQueue()
	a.sshMgr = sshclient.NewManager()
	_ = a.store.ReconcileSessions(nil, time.Now().UTC())

	a.mcpSrv = mcpserver.New(mcpserver.Deps{
		Store:         a.store,
		Tickets:       a.tickets,
		Approvals:     a.approvals,
		SSH:           a.sshMgr,
		DecryptSecret: vault.DecryptString,
		OnApprovalRequested: func(req approval.ApprovalRequest) {
			if a.ctx != nil {
				runtime.WindowUnminimise(a.ctx)
				runtime.WindowShow(a.ctx)
				runtime.EventsEmit(a.ctx, "approval:requested", req)
			}
		},
		OnApprovalResolved: func(approvalID string, resp approval.ApprovalResponse) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "approval:resolved", map[string]any{
					"id":       approvalID,
					"response": resp,
				})
			}
		},
		OnSessionUpdated: func(sessionID string) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "session:updated", sessionID)
			}
		},
		OnCommandLogged: func(entry audit.CommandLog) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "command:logged", entry)
			}
		},
	})

	addr, err := a.mcpSrv.Start(fmt.Sprintf("127.0.0.1:%d", a.mcpPort))
	if err != nil {
		configuredPort := a.mcpPort
		// Fall back to an ephemeral port if configured port is already taken.
		addr, err = a.mcpSrv.Start("127.0.0.1:0")
		if err == nil {
			a.mcpWarn = fmt.Sprintf("配置的端口 %d 已被占用，当前临时使用随机端口监听；可在下方修改为其他可用端口", configuredPort)
		}
	}
	if err != nil {
		a.mcpErr = fmt.Sprintf("start mcp server: %v", err)
	} else {
		a.mcpURL = "http://" + addr + "/mcp"
	}
}

func (a *App) shutdown(ctx context.Context) {
	if a.sshMgr != nil {
		a.sshMgr.CloseAll()
	}
	if a.store != nil {
		_ = a.store.ReconcileSessions(nil, time.Now().UTC())
	}
	if a.mcpSrv != nil {
		_ = a.mcpSrv.Shutdown(ctx)
	}
	if a.store != nil {
		_ = a.store.Close()
	}
}

func (a *App) syncSessionStatuses() {
	if a.store == nil {
		return
	}
	var activeIDs []string
	if a.sshMgr != nil {
		active := a.sshMgr.ListActive()
		activeIDs = make([]string, 0, len(active))
		for _, s := range active {
			activeIDs = append(activeIDs, s.SessionID)
		}
	}
	_ = a.store.ReconcileSessions(activeIDs, time.Now().UTC())
}

func (a *App) ensureReady() error {
	if a.store == nil {
		if a.mcpErr != "" {
			return errors.New(a.mcpErr)
		}
		return errors.New("application backend is not initialized")
	}
	return nil
}

// --- Hosts ---

func (a *App) ListHosts() ([]audit.Host, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	return a.store.ListHosts()
}

func (a *App) SaveHost(req SaveHostRequest) (audit.Host, error) {
	if err := a.ensureReady(); err != nil {
		return audit.Host{}, err
	}
	encSecret := ""
	if req.Secret != "" {
		var err error
		encSecret, err = vault.EncryptString(req.Secret)
		if err != nil {
			return audit.Host{}, err
		}
	}
	encPass := ""
	if req.Passphrase != "" {
		var err error
		encPass, err = vault.EncryptString(req.Passphrase)
		if err != nil {
			return audit.Host{}, err
		}
	}

	return a.store.SaveHost(audit.Host{
		ID:                  req.ID,
		Alias:               strings.TrimSpace(req.Alias),
		GroupName:           strings.TrimSpace(req.GroupName),
		Host:                strings.TrimSpace(req.Host),
		Port:                req.Port,
		Username:            strings.TrimSpace(req.Username),
		AuthType:            req.AuthType,
		EncryptedSecret:     encSecret,
		EncryptedPassphrase: encPass,
		DefaultPolicyID:     req.DefaultPolicyID,
	})
}

func (a *App) DeleteHost(id string) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	return a.store.DeleteHost(id)
}

func (a *App) TestHostConnection(req SaveHostRequest) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	secret := req.Secret
	passphrase := req.Passphrase
	if req.ID != "" && (secret == "" || (req.AuthType == "key" && passphrase == "")) {
		existing, err := a.store.GetHost(req.ID)
		if err != nil {
			return err
		}
		if secret == "" && existing.EncryptedSecret != "" {
			secret, err = vault.DecryptString(existing.EncryptedSecret)
			if err != nil {
				return err
			}
		}
		if passphrase == "" && existing.EncryptedPassphrase != "" {
			passphrase, err = vault.DecryptString(existing.EncryptedPassphrase)
			if err != nil {
				return err
			}
		}
	}
	return sshclient.TestConnection(sshclient.ConnectConfig{
		Host:       strings.TrimSpace(req.Host),
		Port:       req.Port,
		Username:   strings.TrimSpace(req.Username),
		AuthType:   req.AuthType,
		Secret:     secret,
		Passphrase: passphrase,
	})
}

// --- Tickets & Sessions ---

func (a *App) IssueSessionToken(hostID, policyProfileID string, tokenTTLMinutes, sessionTTLMinutes int) (ticket.IssuedTicket, error) {
	if err := a.ensureReady(); err != nil {
		return ticket.IssuedTicket{}, err
	}
	host, err := a.store.GetHost(hostID)
	if err != nil {
		return ticket.IssuedTicket{}, err
	}
	if strings.TrimSpace(policyProfileID) == "" {
		policyProfileID = host.DefaultPolicyID
	}
	if strings.TrimSpace(policyProfileID) == "" {
		policyProfileID = audit.DefaultProfileApprovalID
	}
	profile, err := a.store.GetPolicyProfile(policyProfileID)
	if err != nil {
		return ticket.IssuedTicket{}, err
	}
	if tokenTTLMinutes <= 0 {
		tokenTTLMinutes = 5
	}
	if sessionTTLMinutes <= 0 {
		sessionTTLMinutes = 30
	}
	return a.tickets.Issue(
		host.ID,
		host.Alias,
		profile.ID,
		profile.Name,
		time.Duration(tokenTTLMinutes)*time.Minute,
		time.Duration(sessionTTLMinutes)*time.Minute,
	)
}

func (a *App) ListActiveSessions() []sshclient.ActiveSession {
	if a.sshMgr == nil {
		return nil
	}
	active := a.sshMgr.ListActive()
	if a.store != nil {
		activeIDs := make([]string, 0, len(active))
		for _, s := range active {
			activeIDs = append(activeIDs, s.SessionID)
		}
		_ = a.store.ReconcileSessions(activeIDs, time.Now().UTC())
	}
	return active
}

func (a *App) KillSession(sessionID string) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	err := a.sshMgr.Close(sessionID)
	now := time.Now().UTC()
	_ = a.store.UpdateSessionStatus(sessionID, "killed", nil, &now)
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "session:updated", sessionID)
	}
	return err
}

// --- Approvals ---

func (a *App) ListPendingApprovals() []approval.ApprovalRequest {
	if a.approvals == nil {
		return nil
	}
	return a.approvals.ListPending()
}

func (a *App) ResolveApproval(approvalID string, approved bool, modifiedCommand, note string) error {
	if a.approvals == nil {
		return errors.New("approval queue unavailable")
	}
	return a.approvals.Resolve(approvalID, approval.ApprovalResponse{
		Approved:        approved,
		ModifiedCommand: modifiedCommand,
		Note:            note,
	})
}

// --- Policies ---

func (a *App) ListPolicyProfiles() ([]audit.PolicyProfile, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	return a.store.ListPolicyProfiles()
}

func (a *App) ListPolicyRules(profileID string) ([]audit.PolicyRule, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	return a.store.ListPolicyRules(profileID)
}

func (a *App) SavePolicyRule(rule audit.PolicyRule) (audit.PolicyRule, error) {
	if err := a.ensureReady(); err != nil {
		return audit.PolicyRule{}, err
	}
	return a.store.SavePolicyRule(rule)
}

func (a *App) DeletePolicyRule(ruleID string) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	return a.store.DeletePolicyRule(ruleID)
}

func (a *App) TestPolicyCommand(profileID, command string) (policy.Result, error) {
	if err := a.ensureReady(); err != nil {
		return policy.Result{}, err
	}
	profile, err := a.store.GetPolicyProfile(profileID)
	if err != nil {
		return policy.Result{}, err
	}
	rules, err := a.store.ListPolicyRules(profileID)
	if err != nil {
		return policy.Result{}, err
	}
	return policy.Evaluate(command, profile, rules), nil
}

// --- Audit ---

func (a *App) ListAuditSessions(limit int) ([]audit.Session, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	a.syncSessionStatuses()
	return a.store.ListAuditSessions(limit)
}

func (a *App) ListSessionCommands(sessionID string) ([]audit.CommandLog, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	return a.store.ListSessionCommands(sessionID)
}

func (a *App) ExportSessionAudit(sessionID, format string) (string, error) {
	if err := a.ensureReady(); err != nil {
		return "", err
	}
	a.syncSessionStatuses()
	return a.store.ExportSessionAudit(sessionID, format)
}

func (a *App) SaveExportToFile(defaultFilename, content string) (string, error) {
	if a.ctx == nil {
		return "", errors.New("window context unavailable")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出审计报告",
		DefaultFilename: defaultFilename,
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// --- Settings / MCP ---

func (a *App) UpdateMCPPort(port int) (MCPInfo, error) {
	if port < 1 || port > 65535 {
		return MCPInfo{}, errors.New("端口号必须在 1 到 65535 之间")
	}
	if err := a.ensureReady(); err != nil {
		return MCPInfo{}, err
	}
	if a.mcpSrv == nil {
		return MCPInfo{}, errors.New("MCP 服务未初始化")
	}

	addr, err := a.mcpSrv.Rebind(fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return MCPInfo{}, fmt.Errorf("端口 %d 监听失败（可能已被其他程序占用）: %w", port, err)
	}
	if err := audit.SaveConfig(a.cfgPath, audit.AppConfig{MCPPort: port}); err != nil {
		return MCPInfo{}, fmt.Errorf("保存配置文件失败: %w", err)
	}

	a.mcpPort = port
	a.mcpURL = "http://" + addr + "/mcp"
	a.mcpErr = ""
	a.mcpWarn = ""

	info := a.GetMCPInfo()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "mcp:updated", info)
	}
	return info, nil
}

func (a *App) GetMCPInfo() MCPInfo {
	port := a.mcpPort
	if port <= 0 {
		port = audit.DefaultMCPPort
	}
	url := a.mcpURL
	if url == "" {
		url = fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
	}

	agySnippet, _ := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{
			"BzSSHMCP": map[string]any{
				"url": url,
			},
		},
	}, "", "  ")

	cursorSnippet, _ := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{
			"BzSSHMCP": map[string]any{
				"url": url,
			},
		},
	}, "", "  ")

	autoInstallPrompt := fmt.Sprintf(`请帮我自动接入本地运行的 BzSSHMCP 服务（AI SSH 安全堡垒机）：
1. MCP 服务端点（Streamable HTTP）：%s
2. 请根据你当前所属的 AI 客户端/工具环境，自动将名为 BzSSHMCP 的 MCP Server 添加到你的 MCP 配置中，并保留我现有的其他 MCP 配置不要覆盖：
   - 如果支持 mcpServers JSON 配置（如 Antigravity 的 mcp_config.json、Cursor 的 ~/.cursor/mcp.json、Windsurf、Cline 等），请在 mcpServers 下添加：
     "BzSSHMCP": { "url": "%s" }
   - 如果你是 Claude Code CLI，可直接执行：claude mcp add --transport http BzSSHMCP %s
   - 如果你是 Codex（~/.codex/config.toml），请添加：
     [mcp_servers.BzSSHMCP]
     url = "%s"
   - 如果你当前无法直接修改自身配置，请告诉我你的 MCP 配置文件位置以及需要粘贴的完整内容。
3. 添加完成后，请刷新/检查 MCP 工具列表，并确认能够看到以下 4 个工具：open_session、execute_command、get_session_status、close_session。`, url, url, url, url)

	connectUsagePrompt := `你已经接入了 BzSSHMCP MCP 服务，接下来请通过它协助我安全连接并操作远端服务器，严格遵守以下规则：
1. 为保证多 AI 会话隔离，服务不提供全局会话列表查询：如果本轮对话已有 session_id，可先调用 get_session_status(session_id) 检查该会话是否仍然有效。
2. 如果当前对话没有 session_id 或原会话已失效，请向我索取我在 BzSSHMCP 桌面端生成的【一次性会话密钥】（格式如 bzssh_...）；拿到密钥后立即调用 open_session(token) 建立专属连接（该密钥单次有效，请记录返回的 session_id 供后续命令使用）。
3. 每次调用 execute_command(session_id, command, reason) 时，必须用简洁清晰的中文填写 reason 说明执行目的（桌面端审批弹窗会直接展示给我确认）。
4. 优先使用只读命令排查问题；如果某条命令被风控拦截或被我人工拒绝，严禁尝试通过脚本包装、编码等方式绕过策略，请直接向我说明原因并等待指示。
5. 操作完成后，询问我是否需要调用 close_session 断开本次会话并归档审计记录。`

	return MCPInfo{
		Running:            a.mcpURL != "" && a.mcpErr == "",
		Port:               port,
		DataDir:            a.dataDir,
		ConfigPath:         a.cfgPath,
		EndpointURL:        url,
		Error:              a.mcpErr,
		Warning:            a.mcpWarn,
		DBPath:             a.dbPath,
		AntigravityConfig:  string(agySnippet),
		CursorConfig:       string(cursorSnippet),
		ClaudeCodeCommand:  fmt.Sprintf("claude mcp add --transport http BzSSHMCP %s", url),
		AutoInstallPrompt:  autoInstallPrompt,
		ConnectUsagePrompt: connectUsagePrompt,
	}
}
