package policy

import (
	"regexp"
	"strings"

	"bzsshmcp/internal/audit"
)

const (
	LevelAllow   = "allow"
	LevelApprove = "approve"
	LevelBlock   = "block"
)

// Result holds the evaluation decision for a command.
type Result struct {
	Level       string `json:"level"`
	MatchedRule string `json:"matched_rule"`
	Reason      string `json:"reason"`
}

var inlineInterpreterPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(ba|z|da|k|a)?sh\s+(-[a-zA-Z]*c\b|--command\b)`),
	regexp.MustCompile(`(?i)\bpython[23]?\s+(-[a-zA-Z]*c\b)`),
	regexp.MustCompile(`(?i)\b(perl|ruby|node)\s+(-[a-zA-Z]*e\b)`),
	regexp.MustCompile(`(?i)\beval\b`),
}

// Evaluate checks a shell command against a profile's rules using default-deny for auto-allow.
func Evaluate(command string, profile audit.PolicyProfile, rules []audit.PolicyRule) Result {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return Result{
			Level:       LevelBlock,
			MatchedRule: "builtin:empty",
			Reason:      "空命令已被拦截",
		}
	}

	segments := splitSegments(trimmed)
	if len(segments) == 0 {
		return Result{
			Level:       LevelBlock,
			MatchedRule: "builtin:empty",
			Reason:      "空命令已被拦截",
		}
	}

	// 1. Red list (hard block) takes highest priority against full command and each segment.
	for _, r := range rules {
		if !r.Enabled || r.Level != LevelBlock {
			continue
		}
		if matchesRule(trimmed, r) {
			return Result{
				Level:       LevelBlock,
				MatchedRule: formatRuleTag(r),
				Reason:      ruleReason(r, "命中高危拦截规则"),
			}
		}
		for _, seg := range segments {
			if matchesRule(seg, r) {
				return Result{
					Level:       LevelBlock,
					MatchedRule: formatRuleTag(r),
					Reason:      ruleReason(r, "命令子段命中高危拦截规则"),
				}
			}
		}
	}

	if profile.AutoAllowAll {
		return Result{
			Level:       LevelAllow,
			MatchedRule: "profile:auto_allow_all",
			Reason:      "当前会话处于【全部自动放行】模式，自动放行执行",
		}
	}

	// 2. Check unsafe shell constructs that forfeit auto-allow eligibility.
	unsafeReason := detectUnsafeConstruct(trimmed)
	if unsafeReason == "" {
		// 3. Green list: every segment must match an enabled allow rule.
		allAllowed := true
		var matchedTags []string
		for _, seg := range segments {
			matched := ""
			for _, r := range rules {
				if !r.Enabled || r.Level != LevelAllow {
					continue
				}
				if matchesRule(seg, r) {
					matched = formatRuleTag(r)
					break
				}
			}
			if matched == "" {
				allAllowed = false
				break
			}
			matchedTags = append(matchedTags, matched)
		}
		if allAllowed {
			return Result{
				Level:       LevelAllow,
				MatchedRule: strings.Join(matchedTags, " + "),
				Reason:      "全部命令子段均在只读白名单内，自动放行",
			}
		}
	}

	// 4. Fallback: strict readonly blocks; regular mode requires human approval.
	if profile.StrictReadonly {
		reason := "当前会话处于【生产严格只读】模式，未命中只读白名单的命令已被直接拒绝"
		if unsafeReason != "" {
			reason = "当前会话处于【生产严格只读】模式，" + unsafeReason
		}
		return Result{
			Level:       LevelBlock,
			MatchedRule: "profile:strict_readonly",
			Reason:      reason,
		}
	}

	reason := "命令未在自动放行白名单内，需人工弹窗确认"
	if unsafeReason != "" {
		reason = unsafeReason + "，已降级为人工弹窗审批"
	}
	return Result{
		Level:       LevelApprove,
		MatchedRule: "default:approval_required",
		Reason:      reason,
	}
}

func matchesRule(input string, r audit.PolicyRule) bool {
	s := strings.TrimSpace(input)
	switch r.MatchType {
	case "prefix":
		p := strings.TrimSpace(r.Pattern)
		if p == "" {
			return false
		}
		if s == p {
			return true
		}
		if strings.HasPrefix(s, p) {
			next := s[len(p)]
			return next == ' ' || next == '\t'
		}
		return false
	case "regex":
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return false
		}
		return re.MatchString(s)
	default:
		return false
	}
}

func formatRuleTag(r audit.PolicyRule) string {
	return r.MatchType + ":" + r.Pattern
}

func ruleReason(r audit.PolicyRule, fallback string) string {
	if strings.TrimSpace(r.Description) != "" {
		return r.Description
	}
	return fallback
}

// detectUnsafeConstruct checks for output redirection, command substitution, or inline interpreters.
func detectUnsafeConstruct(cmd string) string {
	inSingle := false
	inDouble := false
	escaped := false

	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && !inSingle {
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && ch == '`' {
			return "检测到反引号命令替换"
		}
		if !inSingle && ch == '$' && i+1 < len(cmd) && cmd[i+1] == '(' {
			return "检测到 $() 子命令替换"
		}
		if !inSingle && !inDouble && ch == '>' {
			return "检测到文件重定向写入 (>)"
		}
	}

	for _, re := range inlineInterpreterPatterns {
		if re.MatchString(cmd) {
			return "检测到内联脚本解释器调用"
		}
	}
	return ""
}

// splitSegments splits a shell command by |, &&, ||, and ; outside quotes.
func splitSegments(cmd string) []string {
	var segments []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	flush := func() {
		part := strings.TrimSpace(cur.String())
		if part != "" {
			segments = append(segments, part)
		}
		cur.Reset()
	}

	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && !inSingle {
			cur.WriteByte(ch)
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			cur.WriteByte(ch)
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			cur.WriteByte(ch)
			continue
		}
		if !inSingle && !inDouble {
			if ch == ';' {
				flush()
				continue
			}
			if ch == '|' {
				if i+1 < len(cmd) && cmd[i+1] == '|' {
					i++
				}
				flush()
				continue
			}
			if ch == '&' && i+1 < len(cmd) && cmd[i+1] == '&' {
				i++
				flush()
				continue
			}
		}
		cur.WriteByte(ch)
	}
	flush()
	return segments
}
