package audit

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreLifecycleAndExport(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	profiles, err := store.ListPolicyProfiles()
	if err != nil {
		t.Fatalf("ListPolicyProfiles failed: %v", err)
	}
	if len(profiles) != 3 {
		t.Fatalf("expected 3 seeded profiles, got %d", len(profiles))
	}
	autoProf, err := store.GetPolicyProfile(DefaultProfileAutoAllowID)
	if err != nil {
		t.Fatalf("GetPolicyProfile(auto-allow) failed: %v", err)
	}
	if !autoProf.AutoAllowAll || autoProf.Name != "全部自动放行" {
		t.Fatalf("unexpected auto-allow profile: %+v", autoProf)
	}

	rules, err := store.ListPolicyRules(DefaultProfileApprovalID)
	if err != nil || len(rules) == 0 {
		t.Fatalf("expected seeded rules, got len=%d err=%v", len(rules), err)
	}

	host, err := store.SaveHost(Host{
		Alias:           "prod-api",
		GroupName:       "生产环境",
		Host:            "10.0.0.10",
		Port:            22,
		Username:        "ops",
		AuthType:        "password",
		EncryptedSecret: "encrypted-placeholder",
		DefaultPolicyID: DefaultProfileApprovalID,
	})
	if err != nil {
		t.Fatalf("SaveHost failed: %v", err)
	}

	now := time.Now().UTC()
	sess := Session{
		ID:              "sess-100",
		HostID:          host.ID,
		HostAlias:       host.Alias,
		TokenHash:       "hash-abc",
		PolicyProfileID: DefaultProfileApprovalID,
		PolicyName:      "常规审批（推荐）",
		Status:          "active",
		CreatedAt:       now,
		ActivatedAt:     &now,
		ExpiresAt:       now.Add(30 * time.Minute),
	}
	if err := store.CreateSession(sess); err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	_, err = store.AppendCommandLog(CommandLog{
		SessionID:        "sess-100",
		Command:          "uptime",
		EffectiveCommand: "uptime",
		Reason:           "check load",
		MatchedRule:      "prefix:uptime",
		Decision:         "auto_allowed",
		ExitCode:         0,
		Stdout:           "13:00:00 up 10 days",
		DurationMs:       45,
	})
	if err != nil {
		t.Fatalf("AppendCommandLog failed: %v", err)
	}

	md, err := store.ExportSessionAudit("sess-100", "markdown")
	if err != nil {
		t.Fatalf("ExportSessionAudit markdown failed: %v", err)
	}
	if !strings.Contains(md, "# BzSSHMCP 会话审计报告") || !strings.Contains(md, "prod-api") || !strings.Contains(md, "uptime") {
		t.Fatalf("unexpected markdown export: %s", md)
	}

	js, err := store.ExportSessionAudit("sess-100", "json")
	if err != nil {
		t.Fatalf("ExportSessionAudit json failed: %v", err)
	}
	if !strings.Contains(js, `"host_alias": "prod-api"`) {
		t.Fatalf("unexpected json export: %s", js)
	}
}

func TestUpgradeV1DBAndLegacyMigration(t *testing.T) {
	tmp := t.TempDir()
	legacyPath := filepath.Join(tmp, "BastionMCP", "bastion.db")
	targetPath := filepath.Join(tmp, "BzSSHMCP", "bzssh.db")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir legacy dir: %v", err)
	}

	db, err := sql.Open("sqlite", legacyPath)
	if err != nil {
		t.Fatalf("open legacy sqlite: %v", err)
	}
	// Simulate legacy v1 schema without auto_allow_all and with only 2 profiles + 1 host.
	legacySQL := `
CREATE TABLE hosts (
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
CREATE TABLE policy_profiles (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	strict_readonly INTEGER NOT NULL DEFAULT 0,
	approval_timeout_sec INTEGER NOT NULL DEFAULT 120,
	created_at TEXT NOT NULL
);
INSERT INTO policy_profiles (id, name, strict_readonly, approval_timeout_sec, created_at)
VALUES ('profile-default-approval', '常规审批（推荐）', 0, 120, '2026-01-01T00:00:00Z'),
       ('profile-default-readonly', '生产严格只读', 1, 60, '2026-01-01T00:00:00Z');
INSERT INTO hosts (id, alias, group_name, host, port, username, auth_type, encrypted_secret, encrypted_passphrase, default_policy_id, created_at, updated_at)
VALUES ('host-1', 'legacy-srv', '生产环境', '10.0.0.1', 22, 'root', 'password', 'cipher', '', 'profile-default-approval', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
`
	if _, err := db.Exec(legacySQL); err != nil {
		_ = db.Close()
		t.Fatalf("seed legacy db: %v", err)
	}
	_ = db.Close()

	if err := migrateLegacyDB(legacyPath, targetPath); err != nil {
		t.Fatalf("migrateLegacyDB failed: %v", err)
	}

	store, err := Open(targetPath)
	if err != nil {
		t.Fatalf("Open migrated db failed: %v", err)
	}
	defer store.Close()

	hosts, err := store.ListHosts()
	if err != nil || len(hosts) != 1 || hosts[0].Alias != "legacy-srv" {
		t.Fatalf("expected migrated host legacy-srv, got hosts=%+v err=%v", hosts, err)
	}

	profiles, err := store.ListPolicyProfiles()
	if err != nil || len(profiles) != 3 {
		t.Fatalf("expected 3 profiles after v1 upgrade, got len=%d err=%v", len(profiles), err)
	}
	autoProf, err := store.GetPolicyProfile(DefaultProfileAutoAllowID)
	if err != nil || !autoProf.AutoAllowAll || autoProf.Name != "全部自动放行" {
		t.Fatalf("expected auto-allow profile after upgrade, got %+v err=%v", autoProf, err)
	}
}

func TestDefaultPathsAndAppConfig(t *testing.T) {
	dataDir, err := DefaultDataDir()
	if err != nil {
		t.Fatalf("DefaultDataDir failed: %v", err)
	}
	if filepath.Base(dataDir) != "data" {
		t.Fatalf("expected DefaultDataDir to end with 'data', got %q", dataDir)
	}

	dbPath, err := DefaultDBPath()
	if err != nil {
		t.Fatalf("DefaultDBPath failed: %v", err)
	}
	if !strings.HasSuffix(filepath.Clean(dbPath), filepath.Join("data", "bzssh.db")) {
		t.Fatalf("expected DefaultDBPath to end with data/bzssh.db, got %q", dbPath)
	}

	cfgPathDefault, err := DefaultConfigPath()
	if err != nil {
		t.Fatalf("DefaultConfigPath failed: %v", err)
	}
	if !strings.HasSuffix(filepath.Clean(cfgPathDefault), filepath.Join("data", "config.json")) {
		t.Fatalf("expected DefaultConfigPath to end with data/config.json, got %q", cfgPathDefault)
	}

	cfgPath := filepath.Join(t.TempDir(), "data", "config.json")
	cfg, err := LoadOrCreateConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreateConfig failed: %v", err)
	}
	if cfg.MCPPort != DefaultMCPPort {
		t.Fatalf("expected default port %d, got %d", DefaultMCPPort, cfg.MCPPort)
	}

	if err := SaveConfig(cfgPath, AppConfig{MCPPort: 38080}); err != nil {
		t.Fatalf("SaveConfig valid port failed: %v", err)
	}
	reloaded, err := LoadOrCreateConfig(cfgPath)
	if err != nil {
		t.Fatalf("reload config failed: %v", err)
	}
	if reloaded.MCPPort != 38080 {
		t.Fatalf("expected reloaded port 38080, got %d", reloaded.MCPPort)
	}

	for _, badPort := range []int{0, -1, 70000} {
		if err := SaveConfig(cfgPath, AppConfig{MCPPort: badPort}); err == nil {
			t.Fatalf("expected SaveConfig(%d) to fail", badPort)
		}
	}
}

func TestReconcileOrphanedAndExpiredSessions(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "reconcile.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	now := time.Now().UTC()
	fixtures := []Session{
		{
			ID:              "sess-live",
			HostID:          "host-1",
			HostAlias:       "srv-1",
			TokenHash:       "h1",
			PolicyProfileID: DefaultProfileApprovalID,
			PolicyName:      "常规审批（推荐）",
			Status:          "active",
			CreatedAt:       now.Add(-10 * time.Minute),
			ActivatedAt:     &now,
			ExpiresAt:       now.Add(30 * time.Minute),
		},
		{
			ID:              "sess-restarted",
			HostID:          "host-1",
			HostAlias:       "srv-1",
			TokenHash:       "h2",
			PolicyProfileID: DefaultProfileApprovalID,
			PolicyName:      "常规审批（推荐）",
			Status:          "active",
			CreatedAt:       now.Add(-10 * time.Minute),
			ActivatedAt:     &now,
			ExpiresAt:       now.Add(30 * time.Minute),
		},
		{
			ID:              "sess-expired",
			HostID:          "host-1",
			HostAlias:       "srv-1",
			TokenHash:       "h3",
			PolicyProfileID: DefaultProfileApprovalID,
			PolicyName:      "常规审批（推荐）",
			Status:          "active",
			CreatedAt:       now.Add(-40 * time.Minute),
			ActivatedAt:     &now,
			ExpiresAt:       now.Add(-5 * time.Minute),
		},
	}
	for _, s := range fixtures {
		if err := store.CreateSession(s); err != nil {
			t.Fatalf("CreateSession(%s) failed: %v", s.ID, err)
		}
	}

	if err := store.ReconcileSessions([]string{"sess-live"}, now); err != nil {
		t.Fatalf("ReconcileSessions failed: %v", err)
	}

	live, err := store.GetSession("sess-live")
	if err != nil || live.Status != "active" || live.EndedAt != nil {
		t.Fatalf("expected sess-live to stay active, got %+v err=%v", live, err)
	}

	restarted, err := store.GetSession("sess-restarted")
	if err != nil || restarted.Status != "closed" || restarted.EndedAt == nil {
		t.Fatalf("expected sess-restarted to become closed with EndedAt, got %+v err=%v", restarted, err)
	}

	expired, err := store.GetSession("sess-expired")
	if err != nil || expired.Status != "expired" || expired.EndedAt == nil {
		t.Fatalf("expected sess-expired to become expired with EndedAt, got %+v err=%v", expired, err)
	}
}
