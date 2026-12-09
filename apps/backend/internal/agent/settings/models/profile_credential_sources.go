package models

// AgentProfileCredentialSources is the source snapshot validated before a
// full-profile write replaces its credential declarations.
type AgentProfileCredentialSources struct {
	EnvVars                       []ProfileEnvVar
	ProviderKind                  string
	ProviderBaseURL               string
	ProviderAPIKeySecretID        string
	ProviderAPIKeyWorkspaceSlotID string
}

func (p *AgentProfile) CredentialSources() AgentProfileCredentialSources {
	return AgentProfileCredentialSources{EnvVars: append([]ProfileEnvVar(nil), p.EnvVars...), ProviderKind: p.ProviderKind, ProviderBaseURL: p.ProviderBaseURL, ProviderAPIKeySecretID: p.ProviderAPIKeySecretID, ProviderAPIKeyWorkspaceSlotID: p.ProviderAPIKeyWorkspaceSlotID}
}

// CaptureCredentialSources records the source provenance of a native read or
// successful write, including when the returned profile is reused for updates.
func (p *AgentProfile) CaptureCredentialSources() {
	sources := p.CredentialSources()
	p.ExpectedCredentialSources = &sources
}
