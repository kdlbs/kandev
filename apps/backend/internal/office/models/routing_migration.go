package models

// RoutingMigrationWarning is one legacy routing setting that could not be
// represented losslessly during upgrade migration. It mirrors the persisted
// migration report shape for the Office read model.
type RoutingMigrationWarning struct {
	Code        string `json:"code"`
	WorkspaceID string `json:"workspace_id"`
	AgentID     string `json:"agent_id,omitempty"`
	AgentName   string `json:"agent_name,omitempty"`
	ProviderID  string `json:"provider_id,omitempty"`
	Tier        string `json:"tier,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Message     string `json:"message"`
}
