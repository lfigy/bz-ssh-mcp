package audit

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

const (
	DefaultProfileApprovalID  = "profile-default-approval"
	DefaultProfileReadonlyID  = "profile-default-readonly"
	DefaultProfileAutoAllowID = "profile-default-auto-allow"
	DefaultMCPPort            = 28080
)

// AppConfig holds persistent local configuration stored in data/config.json.
type AppConfig struct {
	MCPPort int `json:"mcp_port"`
}

// Host represents a stored SSH server configuration (secrets are DPAPI-encrypted).
type Host struct {
	ID                  string    `json:"id"`
	Alias               string    `json:"alias"`
	GroupName           string    `json:"group_name"`
	Host                string    `json:"host"`
	Port                int       `json:"port"`
	Username            string    `json:"username"`
	AuthType            string    `json:"auth_type"` // "password" or "key"
	EncryptedSecret     string    `json:"-"`
	EncryptedPassphrase string    `json:"-"`
	HasSecret           bool      `json:"has_secret"`
	HasPassphrase       bool      `json:"has_passphrase"`
	DefaultPolicyID     string    `json:"default_policy_id"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// PolicyProfile groups command evaluation rules and strictness settings.
type PolicyProfile struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	StrictReadonly     bool      `json:"strict_readonly"`
	AutoAllowAll       bool      `json:"auto_allow_all"`
	ApprovalTimeoutSec int       `json:"approval_timeout_sec"`
	CreatedAt          time.Time `json:"created_at"`
}

// PolicyRule defines a single command matching rule.
type PolicyRule struct {
	ID          string `json:"id"`
	ProfileID   string `json:"profile_id"`
	Level       string `json:"level"`      // "allow", "approve", "block"
	MatchType   string `json:"match_type"` // "prefix", "regex"
	Pattern     string `json:"pattern"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
}

// Session represents an AI SSH session lifecycle record.
type Session struct {
	ID              string     `json:"id"`
	HostID          string     `json:"host_id"`
	HostAlias       string     `json:"host_alias"`
	TokenHash       string     `json:"token_hash"`
	PolicyProfileID string     `json:"policy_profile_id"`
	PolicyName      string     `json:"policy_name"`
	Status          string     `json:"status"` // pending, active, closed, killed, expired
	CommandCount    int        `json:"command_count"`
	BlockedCount    int        `json:"blocked_count"`
	CreatedAt       time.Time  `json:"created_at"`
	ActivatedAt     *time.Time `json:"activated_at,omitempty"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	ExpiresAt       time.Time  `json:"expires_at"`
}

// CommandLog stores a single command invocation, policy decision, and output.
type CommandLog struct {
	ID               string    `json:"id"`
	SessionID        string    `json:"session_id"`
	Seq              int       `json:"seq"`
	Command          string    `json:"command"`
	EffectiveCommand string    `json:"effective_command"`
	Reason           string    `json:"reason"`
	MatchedRule      string    `json:"matched_rule"`
	Decision         string    `json:"decision"` // auto_allowed, approved, modified_approved, rejected, blocked, timeout
	RejectNote       string    `json:"reject_note"`
	ExitCode         int       `json:"exit_code"`
	Stdout           string    `json:"stdout"`
	Stderr           string    `json:"stderr"`
	DurationMs       int64     `json:"duration_ms"`
	CreatedAt        time.Time `json:"created_at"`
}

// Store wraps SQLite persistence for hosts, policies, sessions, and command logs.
type Store struct {
	db *sql.DB
}

// DefaultDataDir returns the data directory located next to the current executable (<exeDir>\data).
func DefaultDataDir() (string, error) {
	if exePath, err := os.Executable(); err == nil && strings.TrimSpace(exePath) != "" {
		if resolved, err2 := filepath.EvalSymlinks(exePath); err2 == nil {
			exePath = resolved
		}
		return filepath.Join(filepath.Dir(exePath), "data"), nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, "data"), nil
}

// DefaultDBPath returns <exeDir>\data\bzssh.db.
func DefaultDBPath() (string, error) {
	dataDir, err := DefaultDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "bzssh.db"), nil
}

// DefaultConfigPath returns <exeDir>\data\config.json.
func DefaultConfigPath() (string, error) {
	dataDir, err := DefaultDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "config.json"), nil
}

// LoadOrCreateConfig reads config.json (creating it with defaults if missing).
func LoadOrCreateConfig(cfgPath string) (AppConfig, error) {
	if strings.TrimSpace(cfgPath) == "" {
		var err error
		cfgPath, err = DefaultConfigPath()
		if err != nil {
			return AppConfig{MCPPort: DefaultMCPPort}, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return AppConfig{MCPPort: DefaultMCPPort}, fmt.Errorf("create config dir: %w", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := AppConfig{MCPPort: DefaultMCPPort}
			if saveErr := SaveConfig(cfgPath, cfg); saveErr != nil {
				return cfg, saveErr
			}
			return cfg, nil
		}
		return AppConfig{MCPPort: DefaultMCPPort}, fmt.Errorf("read config: %w", err)
	}

	var cfg AppConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return AppConfig{MCPPort: DefaultMCPPort}, fmt.Errorf("parse config: %w", err)
	}
	if cfg.MCPPort < 1 || cfg.MCPPort > 65535 {
		cfg.MCPPort = DefaultMCPPort
	}
	return cfg, nil
}

// SaveConfig validates and persists AppConfig to cfgPath.
func SaveConfig(cfgPath string, cfg AppConfig) error {
	if cfg.MCPPort < 1 || cfg.MCPPort > 65535 {
		return fmt.Errorf("invalid mcp_port %d: must be between 1 and 65535", cfg.MCPPort)
	}
	if strings.TrimSpace(cfgPath) == "" {
		var err error
		cfgPath, err = DefaultConfigPath()
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(cfgPath, append(data, '\n'), 0o644)
}

func legacyDBPaths() []string {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(cfgDir, "BzSSHMCP", "bzssh.db"),
		filepath.Join(cfgDir, "BastionMCP", "bastion.db"),
	}
}

func migrateLegacyDB(legacyPath, targetPath string) error {
	if _, err := os.Stat(targetPath); err == nil {
		return nil
	}
	if _, err := os.Stat(legacyPath); err != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("create target db dir: %w", err)
	}

	srcDB, err := sql.Open("sqlite", legacyPath)
	if err == nil {
		escapedTarget := strings.ReplaceAll(targetPath, "'", "''")
		_, vacuumErr := srcDB.Exec(fmt.Sprintf("VACUUM INTO '%s'", escapedTarget))
		_ = srcDB.Close()
		if vacuumErr == nil {
			return nil
		}
		_ = os.Remove(targetPath)
	}

	if err := copyFile(legacyPath, targetPath); err != nil {
		return fmt.Errorf("copy legacy db: %w", err)
	}
	if _, err := os.Stat(legacyPath + "-wal"); err == nil {
		_ = copyFile(legacyPath+"-wal", targetPath+"-wal")
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// Open initializes the SQLite database at dbPath, creates schemas, and seeds default policies.
func Open(dbPath string) (*Store, error) {
	defaultPath, defErr := DefaultDBPath()
	if dbPath == "" {
		if defErr != nil {
			return nil, defErr
		}
		dbPath = defaultPath
	}
	if defErr == nil && filepath.Clean(dbPath) == filepath.Clean(defaultPath) {
		if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
			for _, legPath := range legacyDBPaths() {
				if _, err := os.Stat(legPath); err == nil {
					_ = migrateLegacyDB(legPath, dbPath)
					break
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("configure pragmas: %w", err)
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.seedDefaults(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS hosts (
	id TEXT PRIMARY KEY,
	alias TEXT NOT NULL UNIQUE,
	group_name TEXT NOT NULL DEFAULT '默认分组',
	host TEXT NOT NULL,
	port INTEGER NOT NULL DEFAULT 22,
	username TEXT NOT NULL,
	auth_type TEXT NOT NULL,
	encrypted_secret TEXT NOT NULL DEFAULT '',
	encrypted_passphrase TEXT NOT NULL DEFAULT '',
	default_policy_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS policy_profiles (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	strict_readonly INTEGER NOT NULL DEFAULT 0,
	auto_allow_all INTEGER NOT NULL DEFAULT 0,
	approval_timeout_sec INTEGER NOT NULL DEFAULT 120,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS policy_rules (
	id TEXT PRIMARY KEY,
	profile_id TEXT NOT NULL,
	level TEXT NOT NULL,
	match_type TEXT NOT NULL,
	pattern TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	FOREIGN KEY(profile_id) REFERENCES policy_profiles(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS sessions (
	id TEXT PRIMARY KEY,
	host_id TEXT NOT NULL,
	host_alias TEXT NOT NULL,
	token_hash TEXT NOT NULL,
	policy_profile_id TEXT NOT NULL,
	policy_name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	created_at TEXT NOT NULL,
	activated_at TEXT,
	ended_at TEXT,
	expires_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS command_logs (
	id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL,
	seq INTEGER NOT NULL,
	command TEXT NOT NULL,
	effective_command TEXT NOT NULL DEFAULT '',
	reason TEXT NOT NULL DEFAULT '',
	matched_rule TEXT NOT NULL DEFAULT '',
	decision TEXT NOT NULL,
	reject_note TEXT NOT NULL DEFAULT '',
	exit_code INTEGER NOT NULL DEFAULT 0,
	stdout TEXT NOT NULL DEFAULT '',
	stderr TEXT NOT NULL DEFAULT '',
	duration_ms INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	FOREIGN KEY(session_id) REFERENCES sessions(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_command_logs_session_seq ON command_logs(session_id, seq);
CREATE INDEX IF NOT EXISTS idx_policy_rules_profile ON policy_rules(profile_id);
CREATE INDEX IF NOT EXISTS idx_sessions_status ON sessions(status);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	if err := s.ensurePolicyProfilesAutoAllowColumn(); err != nil {
		return fmt.Errorf("migrate policy_profiles column: %w", err)
	}
	return nil
}

func (s *Store) ensurePolicyProfilesAutoAllowColumn() error {
	rows, err := s.db.Query(`PRAGMA table_info(policy_profiles)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	hasCol := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return err
		}
		if name == "auto_allow_all" {
			hasCol = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasCol {
		_, err := s.db.Exec(`ALTER TABLE policy_profiles ADD COLUMN auto_allow_all INTEGER NOT NULL DEFAULT 0`)
		return err
	}
	return nil
}

func (s *Store) seedDefaults() error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM policy_profiles`).Scan(&count); err != nil {
		return fmt.Errorf("count policy_profiles: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if count > 0 {
		var autoCount int
		if err := s.db.QueryRow(
			`SELECT COUNT(*) FROM policy_profiles WHERE id = ? OR name = ?`,
			DefaultProfileAutoAllowID, "全部自动放行",
		).Scan(&autoCount); err != nil {
			return fmt.Errorf("check auto_allow profile: %w", err)
		}
		if autoCount == 0 {
			if _, err := s.db.Exec(
				`INSERT INTO policy_profiles (id, name, strict_readonly, auto_allow_all, approval_timeout_sec, created_at) VALUES (?, ?, 0, 1, 120, ?)`,
				DefaultProfileAutoAllowID, "全部自动放行", now,
			); err != nil {
				return fmt.Errorf("seed upgraded auto_allow profile: %w", err)
			}
		}
		return nil
	}

	profiles := []PolicyProfile{
		{
			ID:                 DefaultProfileApprovalID,
			Name:               "常规审批（推荐）",
			StrictReadonly:     false,
			AutoAllowAll:       false,
			ApprovalTimeoutSec: 120,
		},
		{
			ID:                 DefaultProfileReadonlyID,
			Name:               "生产严格只读",
			StrictReadonly:     true,
			AutoAllowAll:       false,
			ApprovalTimeoutSec: 60,
		},
		{
			ID:                 DefaultProfileAutoAllowID,
			Name:               "全部自动放行",
			StrictReadonly:     false,
			AutoAllowAll:       true,
			ApprovalTimeoutSec: 120,
		},
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, p := range profiles {
		strict := 0
		if p.StrictReadonly {
			strict = 1
		}
		autoAllow := 0
		if p.AutoAllowAll {
			autoAllow = 1
		}
		if _, err := tx.Exec(
			`INSERT INTO policy_profiles (id, name, strict_readonly, auto_allow_all, approval_timeout_sec, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			p.ID, p.Name, strict, autoAllow, p.ApprovalTimeoutSec, now,
		); err != nil {
			return fmt.Errorf("seed profile %s: %w", p.ID, err)
		}

		for _, r := range defaultRulesForProfile(p.ID) {
			if _, err := tx.Exec(
				`INSERT INTO policy_rules (id, profile_id, level, match_type, pattern, description, enabled) VALUES (?, ?, ?, ?, ?, ?, 1)`,
				uuid.NewString(), p.ID, r.Level, r.MatchType, r.Pattern, r.Description,
			); err != nil {
				return fmt.Errorf("seed rule %s: %w", r.Pattern, err)
			}
		}
	}

	return tx.Commit()
}

func defaultRulesForProfile(profileID string) []PolicyRule {
	if profileID == DefaultProfileAutoAllowID {
		return nil
	}
	blockPatterns := []struct {
		matchType string
		pattern   string
		desc      string
	}{
		{"regex", `(?i)\brm\s+-[a-zA-Z]*[rf][a-zA-Z]*\s+(/|\*|\.\.)`, "禁止递归/强制删除根目录或通配路径"},
		{"regex", `(?i)\brm\s+-rf\b`, "禁止使用 rm -rf 递归强删"},
		{"regex", `(?i)\bmkfs(\.[a-z0-9]+)?\b`, "禁止格式化文件系统"},
		{"regex", `(?i)\bdd\s+if=`, "禁止 dd 底层块写入"},
		{"regex", `(?i)\b(shutdown|reboot|poweroff|halt|init\s+0|init\s+6)\b`, "禁止关机或重启主机"},
		{"regex", `(?i)\biptables\s+(-F|--flush)\b`, "禁止清空防火墙规则"},
		{"regex", `(?i)\b(DROP\s+DATABASE|DROP\s+TABLE|TRUNCATE\s+TABLE)\b`, "禁止删库或清空数据表"},
		{"regex", `/etc/shadow\b`, "禁止读取系统密码哈希文件"},
		{"regex", `(~?/\.ssh/id_|/root/\.ssh/id_)`, "禁止读取 SSH 私钥文件"},
		{"regex", `(?i)\bchmod\s+(-R\s+)?777\s+/`, "禁止修改系统根目录权限为 777"},
	}

	allowPrefixes := []struct {
		pattern string
		desc    string
	}{
		{"ls", "列出目录内容"},
		{"pwd", "查看当前工作目录"},
		{"whoami", "查看当前用户"},
		{"id", "查看用户 UID/GID"},
		{"uname", "查看系统内核信息"},
		{"uptime", "查看系统运行时间与负载"},
		{"df", "查看磁盘空间使用"},
		{"free", "查看内存使用情况"},
		{"ps", "查看运行进程"},
		{"ss", "查看网络连接与端口监听"},
		{"netstat", "查看网络连接状态"},
		{"cat", "查看文件内容"},
		{"head", "查看文件头部内容"},
		{"tail", "查看文件尾部日志"},
		{"grep", "搜索文本内容"},
		{"wc", "统计行数与字数"},
		{"stat", "查看文件元信息"},
		{"systemctl status", "查看 systemd 服务状态"},
		{"docker ps", "查看运行中的容器"},
		{"docker logs", "查看容器日志"},
		{"journalctl", "查看 systemd 日志"},
	}

	var rules []PolicyRule
	for _, b := range blockPatterns {
		rules = append(rules, PolicyRule{
			ProfileID:   profileID,
			Level:       "block",
			MatchType:   b.matchType,
			Pattern:     b.pattern,
			Description: b.desc,
			Enabled:     true,
		})
	}
	for _, a := range allowPrefixes {
		rules = append(rules, PolicyRule{
			ProfileID:   profileID,
			Level:       "allow",
			MatchType:   "prefix",
			Pattern:     a.pattern,
			Description: a.desc,
			Enabled:     true,
		})
	}
	return rules
}

// --- Hosts CRUD ---

// SaveHost inserts or updates a host entry.
func (s *Store) SaveHost(h Host) (Host, error) {
	if strings.TrimSpace(h.Alias) == "" {
		return Host{}, errors.New("alias is required")
	}
	if strings.TrimSpace(h.Host) == "" {
		return Host{}, errors.New("host address is required")
	}
	if strings.TrimSpace(h.Username) == "" {
		return Host{}, errors.New("username is required")
	}
	if h.Port <= 0 {
		h.Port = 22
	}
	if strings.TrimSpace(h.GroupName) == "" {
		h.GroupName = "默认分组"
	}
	if h.AuthType != "key" {
		h.AuthType = "password"
	}
	if strings.TrimSpace(h.DefaultPolicyID) == "" {
		h.DefaultPolicyID = DefaultProfileApprovalID
	}

	now := time.Now().UTC()
	if strings.TrimSpace(h.ID) == "" {
		h.ID = uuid.NewString()
		h.CreatedAt = now
		h.UpdatedAt = now
		_, err := s.db.Exec(
			`INSERT INTO hosts (id, alias, group_name, host, port, username, auth_type, encrypted_secret, encrypted_passphrase, default_policy_id, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			h.ID, h.Alias, h.GroupName, h.Host, h.Port, h.Username, h.AuthType,
			h.EncryptedSecret, h.EncryptedPassphrase, h.DefaultPolicyID,
			h.CreatedAt.Format(time.RFC3339Nano), h.UpdatedAt.Format(time.RFC3339Nano),
		)
		if err != nil {
			return Host{}, fmt.Errorf("insert host: %w", err)
		}
		h.HasSecret = h.EncryptedSecret != ""
		h.HasPassphrase = h.EncryptedPassphrase != ""
		return h, nil
	}

	existing, err := s.GetHost(h.ID)
	if err != nil {
		return Host{}, err
	}
	if h.EncryptedSecret == "" {
		h.EncryptedSecret = existing.EncryptedSecret
	}
	if h.EncryptedPassphrase == "" && h.AuthType == "key" {
		h.EncryptedPassphrase = existing.EncryptedPassphrase
	}
	h.CreatedAt = existing.CreatedAt
	h.UpdatedAt = now

	_, err = s.db.Exec(
		`UPDATE hosts SET alias=?, group_name=?, host=?, port=?, username=?, auth_type=?, encrypted_secret=?, encrypted_passphrase=?, default_policy_id=?, updated_at=? WHERE id=?`,
		h.Alias, h.GroupName, h.Host, h.Port, h.Username, h.AuthType,
		h.EncryptedSecret, h.EncryptedPassphrase, h.DefaultPolicyID,
		h.UpdatedAt.Format(time.RFC3339Nano), h.ID,
	)
	if err != nil {
		return Host{}, fmt.Errorf("update host: %w", err)
	}
	h.HasSecret = h.EncryptedSecret != ""
	h.HasPassphrase = h.EncryptedPassphrase != ""
	return h, nil
}

// GetHost returns a single host by ID.
func (s *Store) GetHost(id string) (Host, error) {
	row := s.db.QueryRow(
		`SELECT id, alias, group_name, host, port, username, auth_type, encrypted_secret, encrypted_passphrase, default_policy_id, created_at, updated_at
		 FROM hosts WHERE id = ?`, id,
	)
	return scanHost(row)
}

// ListHosts returns all configured hosts ordered by group and alias.
func (s *Store) ListHosts() ([]Host, error) {
	rows, err := s.db.Query(
		`SELECT id, alias, group_name, host, port, username, auth_type, encrypted_secret, encrypted_passphrase, default_policy_id, created_at, updated_at
		 FROM hosts ORDER BY group_name ASC, alias ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hosts []Host
	for rows.Next() {
		h, err := scanHost(rows)
		if err != nil {
			return nil, err
		}
		hosts = append(hosts, h)
	}
	return hosts, rows.Err()
}

// DeleteHost removes a host by ID.
func (s *Store) DeleteHost(id string) error {
	_, err := s.db.Exec(`DELETE FROM hosts WHERE id = ?`, id)
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanHost(sc scanner) (Host, error) {
	var h Host
	var createdStr, updatedStr string
	err := sc.Scan(
		&h.ID, &h.Alias, &h.GroupName, &h.Host, &h.Port, &h.Username, &h.AuthType,
		&h.EncryptedSecret, &h.EncryptedPassphrase, &h.DefaultPolicyID,
		&createdStr, &updatedStr,
	)
	if err != nil {
		return Host{}, err
	}
	h.HasSecret = h.EncryptedSecret != ""
	h.HasPassphrase = h.EncryptedPassphrase != ""
	h.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	h.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
	return h, nil
}

// --- Policies CRUD ---

// ListPolicyProfiles returns all policy profiles.
func (s *Store) ListPolicyProfiles() ([]PolicyProfile, error) {
	rows, err := s.db.Query(`SELECT id, name, strict_readonly, auto_allow_all, approval_timeout_sec, created_at FROM policy_profiles ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PolicyProfile
	for rows.Next() {
		var p PolicyProfile
		var strict, autoAllow int
		var createdStr string
		if err := rows.Scan(&p.ID, &p.Name, &strict, &autoAllow, &p.ApprovalTimeoutSec, &createdStr); err != nil {
			return nil, err
		}
		p.StrictReadonly = strict != 0
		p.AutoAllowAll = autoAllow != 0
		p.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPolicyProfile fetches a single profile by ID.
func (s *Store) GetPolicyProfile(id string) (PolicyProfile, error) {
	var p PolicyProfile
	var strict, autoAllow int
	var createdStr string
	err := s.db.QueryRow(
		`SELECT id, name, strict_readonly, auto_allow_all, approval_timeout_sec, created_at FROM policy_profiles WHERE id = ?`, id,
	).Scan(&p.ID, &p.Name, &strict, &autoAllow, &p.ApprovalTimeoutSec, &createdStr)
	if err != nil {
		return PolicyProfile{}, err
	}
	p.StrictReadonly = strict != 0
	p.AutoAllowAll = autoAllow != 0
	p.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	return p, nil
}

// ListPolicyRules returns all rules belonging to a profile.
func (s *Store) ListPolicyRules(profileID string) ([]PolicyRule, error) {
	rows, err := s.db.Query(
		`SELECT id, profile_id, level, match_type, pattern, description, enabled FROM policy_rules WHERE profile_id = ? ORDER BY level DESC, pattern ASC`,
		profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PolicyRule
	for rows.Next() {
		var r PolicyRule
		var enabled int
		if err := rows.Scan(&r.ID, &r.ProfileID, &r.Level, &r.MatchType, &r.Pattern, &r.Description, &enabled); err != nil {
			return nil, err
		}
		r.Enabled = enabled != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// SavePolicyRule inserts or updates a policy rule.
func (s *Store) SavePolicyRule(r PolicyRule) (PolicyRule, error) {
	if strings.TrimSpace(r.ProfileID) == "" {
		return PolicyRule{}, errors.New("profile_id is required")
	}
	if strings.TrimSpace(r.Pattern) == "" {
		return PolicyRule{}, errors.New("pattern is required")
	}
	if r.Level != "allow" && r.Level != "approve" && r.Level != "block" {
		return PolicyRule{}, errors.New("level must be allow, approve, or block")
	}
	if r.MatchType != "prefix" && r.MatchType != "regex" {
		return PolicyRule{}, errors.New("match_type must be prefix or regex")
	}
	enabled := 0
	if r.Enabled {
		enabled = 1
	}

	if strings.TrimSpace(r.ID) == "" {
		r.ID = uuid.NewString()
		_, err := s.db.Exec(
			`INSERT INTO policy_rules (id, profile_id, level, match_type, pattern, description, enabled) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			r.ID, r.ProfileID, r.Level, r.MatchType, r.Pattern, r.Description, enabled,
		)
		return r, err
	}
	_, err := s.db.Exec(
		`UPDATE policy_rules SET level=?, match_type=?, pattern=?, description=?, enabled=? WHERE id=?`,
		r.Level, r.MatchType, r.Pattern, r.Description, enabled, r.ID,
	)
	return r, err
}

// DeletePolicyRule removes a policy rule by ID.
func (s *Store) DeletePolicyRule(id string) error {
	_, err := s.db.Exec(`DELETE FROM policy_rules WHERE id = ?`, id)
	return err
}

// --- Sessions & Command Logs ---

// CreateSession inserts a session audit record.
func (s *Store) CreateSession(sess Session) error {
	var activatedAt, endedAt sql.NullString
	if sess.ActivatedAt != nil {
		activatedAt = sql.NullString{String: sess.ActivatedAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}
	if sess.EndedAt != nil {
		endedAt = sql.NullString{String: sess.EndedAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}
	_, err := s.db.Exec(
		`INSERT INTO sessions (id, host_id, host_alias, token_hash, policy_profile_id, policy_name, status, created_at, activated_at, ended_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.HostID, sess.HostAlias, sess.TokenHash, sess.PolicyProfileID, sess.PolicyName, sess.Status,
		sess.CreatedAt.UTC().Format(time.RFC3339Nano), activatedAt, endedAt, sess.ExpiresAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

// UpdateSessionStatus updates the session status and timestamps.
func (s *Store) UpdateSessionStatus(id, status string, activatedAt, endedAt *time.Time) error {
	var actStr, endStr sql.NullString
	if activatedAt != nil {
		actStr = sql.NullString{String: activatedAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}
	if endedAt != nil {
		endStr = sql.NullString{String: endedAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}
	_, err := s.db.Exec(
		`UPDATE sessions SET status = ?, activated_at = COALESCE(?, activated_at), ended_at = COALESCE(?, ended_at) WHERE id = ?`,
		status, actStr, endStr, id,
	)
	return err
}

// ReconcileSessions marks persisted "active" sessions that are no longer live in memory as
// "expired" (if past expires_at) or "closed" (otherwise).
func (s *Store) ReconcileSessions(activeIDs []string, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()

	live := make(map[string]struct{}, len(activeIDs))
	for _, id := range activeIDs {
		if id != "" {
			live[id] = struct{}{}
		}
	}

	rows, err := s.db.Query(`SELECT id, expires_at FROM sessions WHERE status = 'active'`)
	if err != nil {
		return err
	}

	type staleRow struct {
		id         string
		expiresStr string
	}
	var stale []staleRow
	for rows.Next() {
		var r staleRow
		if err := rows.Scan(&r.id, &r.expiresStr); err != nil {
			_ = rows.Close()
			return err
		}
		if _, ok := live[r.id]; !ok {
			stale = append(stale, r)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	// Close rows before issuing UPDATEs because MaxOpenConns is 1.
	_ = rows.Close()

	for _, r := range stale {
		newStatus := "closed"
		endAt := now.Format(time.RFC3339Nano)
		if exp, err := time.Parse(time.RFC3339Nano, r.expiresStr); err == nil && !exp.IsZero() && !now.Before(exp) {
			newStatus = "expired"
			endAt = exp.UTC().Format(time.RFC3339Nano)
		}
		if _, err := s.db.Exec(
			`UPDATE sessions SET status = ?, ended_at = COALESCE(ended_at, ?) WHERE id = ?`,
			newStatus, endAt, r.id,
		); err != nil {
			return err
		}
	}
	return nil
}

// GetSession returns a session by ID.
func (s *Store) GetSession(id string) (Session, error) {
	row := s.db.QueryRow(
		`SELECT s.id, s.host_id, s.host_alias, s.token_hash, s.policy_profile_id, s.policy_name, s.status,
		        (SELECT COUNT(*) FROM command_logs c WHERE c.session_id = s.id) AS cmd_cnt,
		        (SELECT COUNT(*) FROM command_logs c WHERE c.session_id = s.id AND c.decision IN ('blocked','rejected','timeout')) AS blk_cnt,
		        s.created_at, s.activated_at, s.ended_at, s.expires_at
		 FROM sessions s WHERE s.id = ?`, id,
	)
	return scanSession(row)
}

// ListAuditSessions returns recent sessions ordered newest first.
func (s *Store) ListAuditSessions(limit int) ([]Session, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT s.id, s.host_id, s.host_alias, s.token_hash, s.policy_profile_id, s.policy_name, s.status,
		        (SELECT COUNT(*) FROM command_logs c WHERE c.session_id = s.id) AS cmd_cnt,
		        (SELECT COUNT(*) FROM command_logs c WHERE c.session_id = s.id AND c.decision IN ('blocked','rejected','timeout')) AS blk_cnt,
		        s.created_at, s.activated_at, s.ended_at, s.expires_at
		 FROM sessions s ORDER BY s.created_at DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

func scanSession(sc scanner) (Session, error) {
	var sess Session
	var createdStr, expiresStr string
	var actStr, endStr sql.NullString
	err := sc.Scan(
		&sess.ID, &sess.HostID, &sess.HostAlias, &sess.TokenHash, &sess.PolicyProfileID, &sess.PolicyName, &sess.Status,
		&sess.CommandCount, &sess.BlockedCount,
		&createdStr, &actStr, &endStr, &expiresStr,
	)
	if err != nil {
		return Session{}, err
	}
	sess.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	sess.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expiresStr)
	if actStr.Valid && actStr.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, actStr.String)
		sess.ActivatedAt = &t
	}
	if endStr.Valid && endStr.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, endStr.String)
		sess.EndedAt = &t
	}
	return sess, nil
}

// AppendCommandLog records a command execution result in sequential order for a session.
func (s *Store) AppendCommandLog(entry CommandLog) (CommandLog, error) {
	if strings.TrimSpace(entry.ID) == "" {
		entry.ID = uuid.NewString()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	if entry.Seq <= 0 {
		var maxSeq int
		_ = s.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM command_logs WHERE session_id = ?`, entry.SessionID).Scan(&maxSeq)
		entry.Seq = maxSeq + 1
	}

	_, err := s.db.Exec(
		`INSERT INTO command_logs (id, session_id, seq, command, effective_command, reason, matched_rule, decision, reject_note, exit_code, stdout, stderr, duration_ms, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ID, entry.SessionID, entry.Seq, entry.Command, entry.EffectiveCommand, entry.Reason,
		entry.MatchedRule, entry.Decision, entry.RejectNote, entry.ExitCode, entry.Stdout, entry.Stderr,
		entry.DurationMs, entry.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return entry, err
}

// ListSessionCommands returns all command logs for a session ordered by sequence.
func (s *Store) ListSessionCommands(sessionID string) ([]CommandLog, error) {
	rows, err := s.db.Query(
		`SELECT id, session_id, seq, command, effective_command, reason, matched_rule, decision, reject_note, exit_code, stdout, stderr, duration_ms, created_at
		 FROM command_logs WHERE session_id = ? ORDER BY seq ASC`, sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CommandLog
	for rows.Next() {
		var l CommandLog
		var createdStr string
		if err := rows.Scan(
			&l.ID, &l.SessionID, &l.Seq, &l.Command, &l.EffectiveCommand, &l.Reason, &l.MatchedRule,
			&l.Decision, &l.RejectNote, &l.ExitCode, &l.Stdout, &l.Stderr, &l.DurationMs, &createdStr,
		); err != nil {
			return nil, err
		}
		l.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		out = append(out, l)
	}
	return out, rows.Err()
}

// ExportSessionAudit renders a session and all its commands as "markdown" or "json".
func (s *Store) ExportSessionAudit(sessionID, format string) (string, error) {
	sess, err := s.GetSession(sessionID)
	if err != nil {
		return "", err
	}
	logs, err := s.ListSessionCommands(sessionID)
	if err != nil {
		return "", err
	}

	if strings.EqualFold(format, "json") {
		payload := struct {
			Session  Session      `json:"session"`
			Commands []CommandLog `json:"commands"`
		}{
			Session:  sess,
			Commands: logs,
		}
		b, err := json.MarshalIndent(payload, "", "  ")
		return string(b), err
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "# BzSSHMCP 会话审计报告\n\n")
	fmt.Fprintf(&sb, "- **会话 ID**: `%s`\n", sess.ID)
	fmt.Fprintf(&sb, "- **目标主机**: %s\n", sess.HostAlias)
	fmt.Fprintf(&sb, "- **策略模板**: %s\n", sess.PolicyName)
	fmt.Fprintf(&sb, "- **会话状态**: %s\n", sess.Status)
	fmt.Fprintf(&sb, "- **创建时间**: %s\n", sess.CreatedAt.Local().Format("2006-01-02 15:04:05"))
	if sess.EndedAt != nil {
		fmt.Fprintf(&sb, "- **结束时间**: %s\n", sess.EndedAt.Local().Format("2006-01-02 15:04:05"))
	}
	fmt.Fprintf(&sb, "- **命令总数**: %d（拦截/拒绝 %d）\n\n---\n\n", sess.CommandCount, sess.BlockedCount)

	for _, l := range logs {
		fmt.Fprintf(&sb, "## #%d `%s`\n", l.Seq, l.Command)
		if l.EffectiveCommand != "" && l.EffectiveCommand != l.Command {
			fmt.Fprintf(&sb, "- **人工修改后执行**: `%s`\n", l.EffectiveCommand)
		}
		fmt.Fprintf(&sb, "- **时间**: %s\n", l.CreatedAt.Local().Format("2006-01-02 15:04:05"))
		fmt.Fprintf(&sb, "- **AI 理由**: %s\n", l.Reason)
		fmt.Fprintf(&sb, "- **风控判定**: `%s`（规则：%s）\n", l.Decision, l.MatchedRule)
		if l.RejectNote != "" {
			fmt.Fprintf(&sb, "- **拒绝/备注**: %s\n", l.RejectNote)
		}
		fmt.Fprintf(&sb, "- **退出码**: %d | **耗时**: %d ms\n", l.ExitCode, l.DurationMs)
		if l.Stdout != "" {
			fmt.Fprintf(&sb, "\n**标准输出 (`stdout`)**:\n```text\n%s\n```\n", strings.TrimRight(l.Stdout, "\n"))
		}
		if l.Stderr != "" {
			fmt.Fprintf(&sb, "\n**标准错误 (`stderr`)**:\n```text\n%s\n```\n", strings.TrimRight(l.Stderr, "\n"))
		}
		sb.WriteString("\n")
	}
	return sb.String(), nil
}
