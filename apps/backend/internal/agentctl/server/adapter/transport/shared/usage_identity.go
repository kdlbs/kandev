package shared

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

const (
	usageIdentityDomain = "kandev-usage-account-v1"
	usageEpochDomain    = "kandev-usage-epoch-v1"
)

// DeriveUsageIdentity returns an opaque, stable provider account scope and
// epoch from the host launch configuration. The scope binds the allowed
// workspace owner, provider family and non-secret provider connection locator
// material (credential home/config paths and provider auth environment
// values). Equal account/replay inputs map to the same values across process
// restart and sessions; different owners, workspaces or credential bindings
// map to distinct values. No raw credential or path reaches the result.
func DeriveUsageIdentity(installHome, workspaceID, agentType string, env []string) (string, string) {
	family := usageProviderFamily(agentType)
	if family == "" {
		return "", ""
	}
	entries := usageIdentityEntries(family, env)
	if len(entries) == 0 && strings.TrimSpace(installHome) == "" && strings.TrimSpace(workspaceID) == "" {
		return "", ""
	}
	sort.Strings(entries)
	envDigestInput := strings.Join(entries, "\n")
	envSum := sha256.Sum256([]byte(envDigestInput))
	envDigest := hex.EncodeToString(envSum[:])

	accountMaterial := strings.Join([]string{
		usageIdentityDomain,
		"family=" + family,
		"workspace=" + strings.TrimSpace(workspaceID),
		"install=" + strings.TrimSpace(installHome),
		"provider=" + envDigest,
	}, "\x00")
	accountSum := sha256.Sum256([]byte(accountMaterial))
	accountID := "acct-v1-" + hex.EncodeToString(accountSum[:16])

	epochMaterial := strings.Join([]string{
		usageEpochDomain,
		"family=" + family,
		"provider=" + envDigest,
	}, "\x00")
	epochSum := sha256.Sum256([]byte(epochMaterial))
	epoch := "epoch-v1-" + hex.EncodeToString(epochSum[:12])
	return accountID, epoch
}

func usageProviderFamily(agentType string) string {
	value := strings.ToLower(strings.TrimSpace(agentType))
	if value == "" {
		return ""
	}
	switch {
	case strings.Contains(value, "opencode"):
		return "opencode"
	case strings.Contains(value, "codex"):
		return "codex"
	default:
		return value
	}
}

func usageIdentityEntries(family string, env []string) []string {
	locators := map[string]bool{
		"HOME": true, "USERPROFILE": true, "XDG_DATA_HOME": true,
		"XDG_CONFIG_HOME": true, "XDG_STATE_HOME": true,
		"CODEX_HOME": true, "OPENCODE_CONFIG": true,
		"OPENCODE_CONFIG_DIR": true, "OPENCODE_DATA_DIR": true,
		"CLAUDE_CONFIG_DIR": true, "GEMINI_CONFIG_DIR": true,
	}
	prefixes := usageProviderPrefixes(family)
	entries := make([]string, 0, 8)
	for _, raw := range env {
		key, value, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		upper := strings.ToUpper(key)
		relevant := locators[upper]
		if !relevant {
			for _, prefix := range prefixes {
				if strings.HasPrefix(upper, prefix) {
					relevant = true
					break
				}
			}
		}
		if !relevant {
			continue
		}
		// Hash each value separately before canonical sorting so the raw
		// credential material never enters the account or epoch identity.
		sum := sha256.Sum256([]byte(key + "\x00" + value))
		entries = append(entries, key+"="+hex.EncodeToString(sum[:]))
	}
	return entries
}

func usageProviderPrefixes(family string) []string {
	switch family {
	case "opencode":
		return []string{"OPENCODE", "OPENAI", "ANTHROPIC", "GEMINI", "GOOGLE", "XAI", "GROQ", "OPENROUTER", "MISTRAL", "DEEPSEEK", "AZURE"}
	case "codex":
		return []string{"CODEX", "OPENAI", "CHATGPT", "AZURE"}
	default:
		prefix := strings.ToUpper(family)
		if prefix == "" {
			return []string{"API_KEY", "TOKEN", "AUTH"}
		}
		return []string{prefix, "API_KEY", "TOKEN", "AUTH"}
	}
}
