package policy

import (
	"path/filepath"
	"testing"

	"bzsshmcp/internal/audit"
)

func loadTestFixtures(t *testing.T) (audit.PolicyProfile, audit.PolicyProfile, audit.PolicyProfile, []audit.PolicyRule, []audit.PolicyRule, []audit.PolicyRule) {
	t.Helper()
	store, err := audit.Open(filepath.Join(t.TempDir(), "policy.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	appProf, err := store.GetPolicyProfile(audit.DefaultProfileApprovalID)
	if err != nil {
		t.Fatalf("get approval profile: %v", err)
	}
	roProf, err := store.GetPolicyProfile(audit.DefaultProfileReadonlyID)
	if err != nil {
		t.Fatalf("get readonly profile: %v", err)
	}
	autoProf, err := store.GetPolicyProfile(audit.DefaultProfileAutoAllowID)
	if err != nil {
		t.Fatalf("get auto-allow profile: %v", err)
	}
	appRules, err := store.ListPolicyRules(appProf.ID)
	if err != nil {
		t.Fatalf("list approval rules: %v", err)
	}
	roRules, err := store.ListPolicyRules(roProf.ID)
	if err != nil {
		t.Fatalf("list readonly rules: %v", err)
	}
	autoRules, err := store.ListPolicyRules(autoProf.ID)
	if err != nil {
		t.Fatalf("list auto-allow rules: %v", err)
	}
	return appProf, roProf, autoProf, appRules, roRules, autoRules
}

func TestEvaluateDecisions(t *testing.T) {
	appProf, roProf, autoProf, appRules, roRules, autoRules := loadTestFixtures(t)
	customAutoBlock := []audit.PolicyRule{
		{
			ID:          "custom-block-1",
			ProfileID:   autoProf.ID,
			Level:       LevelBlock,
			MatchType:   "prefix",
			Pattern:     "reboot",
			Description: "自定义拦截重启",
			Enabled:     true,
		},
	}

	cases := []struct {
		name    string
		cmd     string
		profile audit.PolicyProfile
		rules   []audit.PolicyRule
		want    string
	}{
		{"simple allow", "ls -la /var/log", appProf, appRules, LevelAllow},
		{"piped readonly allow", "ps aux | grep nginx", appProf, appRules, LevelAllow},
		{"service restart requires approval", "systemctl restart nginx", appProf, appRules, LevelApprove},
		{"redirect forfeits allow", "cat /etc/hosts > /tmp/x", appProf, appRules, LevelApprove},
		{"subshell forfeits allow", "ls $(whoami)", appProf, appRules, LevelApprove},
		{"inline bash -c forfeits allow", `bash -c "ls"`, appProf, appRules, LevelApprove},
		{"prefix word boundary check", "lsof -i :80", appProf, appRules, LevelApprove},
		{"rm -rf blocked", "rm -rf /var/www", appProf, appRules, LevelBlock},
		{"chained block", "ls /tmp && mkfs.ext4 /dev/sdb", appProf, appRules, LevelBlock},
		{"shadow blocked", "cat /etc/shadow", appProf, appRules, LevelBlock},
		{"readonly blocks restart", "systemctl restart nginx", roProf, roRules, LevelBlock},
		{"readonly allows df", "df -h", roProf, roRules, LevelAllow},
		{"auto allow restart", "systemctl restart nginx", autoProf, autoRules, LevelAllow},
		{"auto allow redirect", "cat /etc/hosts > /tmp/x", autoProf, autoRules, LevelAllow},
		{"auto allow inline script and rm", `bash -c "docker ps -a && rm -rf /tmp/cache"`, autoProf, autoRules, LevelAllow},
		{"auto allow blocks empty", "", autoProf, autoRules, LevelBlock},
		{"auto allow respects custom block rule", "reboot", autoProf, customAutoBlock, LevelBlock},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Evaluate(tc.cmd, tc.profile, tc.rules)
			if res.Level != tc.want {
				t.Fatalf("Evaluate(%q) = %s (rule=%s, reason=%s), want %s",
					tc.cmd, res.Level, res.MatchedRule, res.Reason, tc.want)
			}
		})
	}
}
