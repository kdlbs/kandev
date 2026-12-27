package adapter

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
)

// ProviderMCPReplacer proves that a native conversation can survive a provider
// process replacement without sending a prompt. Unsupported transports do not
// implement this interface.
type ProviderMCPReplacer interface {
	ProviderMCPReplacementSupported() bool
	ProviderMCPReplacementReady(context.Context) error
}

// ProviderMCPConfigResumer acknowledges the selected servers in the native
// session request. It cannot attest to the tools installed by the provider.
type ProviderMCPConfigResumer interface {
	ResumeWithMCPConfig(context.Context, string, []types.McpServer) error
}

// ProviderSettlementRecorder reports the start of the current provider
// generation. Replacement safety must cover every provider-owned process that
// could be stopped with that generation, independently of per-turn parking
// liveness evidence.
type ProviderSettlementRecorder interface {
	RecordedProviderSettlementStart(sessionID string) (time.Time, bool)
}

// ProviderMCPCatalogReader supports independent verification. A failed
// read never falls back to configuration-only acceptance.
type ProviderMCPCatalogReader interface {
	ProviderMCPCatalog(context.Context, string) (map[string][]string, error)
}
