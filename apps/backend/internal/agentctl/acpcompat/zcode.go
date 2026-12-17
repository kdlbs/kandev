package acpcompat

import "github.com/coder/acp-go-sdk"

// ZCodeCredentialCheckMethod selects only noninteractive readiness checks.
// ZCode can advertise a placeholder model even with no configured provider.
func ZCodeCredentialCheckMethod(agentID string, methods []acp.AuthMethod) acp.AuthMethodId {
	if agentID == "zcode-acp" {
		for _, method := range methods {
			if method.Agent != nil && method.Agent.Id == "zcode-credentials" {
				return method.Agent.Id
			}
		}
	}
	return ""
}

// IsZCodeStartupCatalog recognizes the bridge's single-choice BigModel
// fallback without interpreting opaque model IDs. Local providers can be
// usable even when the bridge has no account credentials.
func IsZCodeStartupCatalog(options []acp.SessionConfigOption) bool {
	for _, opt := range options {
		sel := opt.Select
		if sel == nil || sel.Id != "model" {
			continue
		}
		meta, _ := sel.Meta["zcode"].(map[string]any)
		return meta["currentProviderId"] == "builtin:bigmodel-coding-plan" &&
			sel.Options.Ungrouped != nil && len(*sel.Options.Ungrouped) == 1
	}
	return false
}
