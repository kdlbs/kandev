package types

// CopilotAppCredentialCapability advertises one-shot Copilot App token
// delivery at the authenticated start boundary.
const CopilotAppCredentialCapability = "copilot_app_credential_v1"

// StartOptions carries per-start secrets that must not enter the instance
// configuration, configure request, journals, or persisted metadata.
type StartOptions struct {
	CopilotAppToken string `json:"copilot_app_token,omitempty"`
}
