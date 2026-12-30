package shared

import (
	"os"
	"strings"

	"github.com/Masterminds/semver/v3"
)

const nativeTaskTitleDisableEnv = "KANDEV_DISABLE_ACP_NATIVE_TASK_TITLE"

// QualifiedAgentVersion reports whether agentID has a qualified adapter at
// version or later. Unknown agents and unreadable versions are unqualified.
func QualifiedAgentVersion(minimums map[string]string, agentID, version string) bool {
	minimum, known := minimums[agentID]
	if !known {
		return false
	}
	parsed, err := semver.StrictNewVersion(strings.TrimPrefix(strings.TrimSpace(version), "v"))
	if err != nil {
		return false
	}
	threshold, err := semver.StrictNewVersion(minimum)
	return err == nil && !parsed.LessThan(threshold)
}

// FeatureDisabled reports an operator denial through name, which covers every
// agent, or name followed by the agent ID, such as NAME_CLAUDE_ACP.
func FeatureDisabled(name, agentID string) bool {
	suffix := strings.NewReplacer("-", "_", ".", "_", "/", "_").Replace(agentID)
	return envEnabled(name) || envEnabled(name+"_"+strings.ToUpper(suffix))
}

func envEnabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "", "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

// NativeTaskTitleQualified reports whether the agent's own session titles are
// good enough to name a task. Codex, Grok and Antigravity title sessions from
// the injected context, so they keep the title tool as their only source.
func NativeTaskTitleQualified(agentID, version string) bool {
	return QualifiedAgentVersion(map[string]string{
		"claude-acp":   "0.120.1",
		"opencode-acp": "2.6.7",
	}, agentID, version) && !FeatureDisabled(nativeTaskTitleDisableEnv, agentID)
}
