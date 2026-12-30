package lifecycle

import (
	"context"
	"errors"
	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
)

// EventTypeSessionCatalogReplacement updates provider availability after an
// in-process context reset without settling a saved-profile refresh notice.
const EventTypeSessionCatalogReplacement = "session_catalog_replacement"

type catalogDiscoveryStartupStore interface {
	BeginSessionCatalogDiscovery(context.Context, string, string, sessioncatalog.Owner, string) (*sessioncatalog.Launch, error)
}

func (sm *SessionManager) reserveSessionCatalogDiscovery(ctx context.Context, execution *AgentExecution, source uint64, attemptID string) error {
	if sm.catalogDiscoveryStore == nil || source == 0 || execution.SessionID == "" {
		return nil
	}
	profileID := execution.ExecutionProfileID
	if profileID == "" {
		profileID = execution.AgentProfileID
	}
	if profileID == "" {
		return nil
	}
	if execution.startupAttemptSnapshot() != source || execution.currentStartupAttemptID() != attemptID {
		return errors.New("catalog discovery startup owner changed")
	}
	owner := sessioncatalog.Owner{ExecutionID: execution.ID, AttemptID: attemptID, SourceGeneration: source}
	policy := sessioncatalog.PolicyStrict
	if execution.sessionSettingsStartupPolicy() == SessionSettingsPolicyProviderRestored {
		policy = sessioncatalog.PolicyProviderRestored
	}
	launch, err := sm.catalogDiscoveryStore.BeginSessionCatalogDiscovery(ctx, execution.SessionID, profileID, owner, policy)
	if err != nil {
		return err
	}
	if launch == nil || launch.Owner != owner || execution.startupAttemptSnapshot() != source || execution.currentStartupAttemptID() != attemptID {
		return errors.New("catalog discovery startup owner changed")
	}
	return nil
}

// finalSessionCatalogDiscovery reads the adapter's discovery after settings
// settle. observed is false when the adapter could not be read; that is not
// adapter evidence, and the handshake result may predate settings.
func (sm *SessionManager) finalSessionCatalogDiscovery(ctx context.Context, execution *AgentExecution, nativeID string) (discovery *sessioncatalog.Discovery, observed bool) {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return nil, false
	}
	observeCtx, cancel := context.WithTimeout(ctx, freshSessionModelStateWait)
	defer cancel()
	result, err := client.ReadSessionCatalogDiscovery(observeCtx, nativeID)
	if err != nil {
		return nil, false
	}
	return result, true
}

func (sm *SessionManager) publishSessionCatalogDiscovery(execution *AgentExecution, nativeID string, source uint64, attemptID, eventType string, discovery *sessioncatalog.Discovery) {
	if discovery == nil || sm.eventPublisher == nil {
		return
	}
	switch discovery.Outcome {
	case sessioncatalog.OutcomeComplete, sessioncatalog.OutcomeUnsupported, sessioncatalog.OutcomeFailed:
	default:
		return
	}
	execution.withStartupAttempt(source, func(currentAttempt string) {
		if currentAttempt != attemptID {
			return
		}
		_ = sm.eventPublisher.publishAgentStreamEventWithAttempt(execution, agentctl.AgentEvent{
			Type: eventType, SessionID: nativeID,
			SessionSettingsSourceGeneration: source, SessionSettingsGeneration: discovery.Generation, CatalogDiscovery: discovery,
		}, attemptID)
	})
}

// startupCatalogDiscovery carries one startup attempt's catalog owner from
// reservation to its single terminal publication.
type startupCatalogDiscovery struct {
	execution *AgentExecution
	source    uint64
	attemptID string
	nativeID  string
	initial   *sessioncatalog.Discovery
	settled   bool
}

func newStartupCatalogDiscovery(execution *AgentExecution) *startupCatalogDiscovery {
	return &startupCatalogDiscovery{
		execution: execution,
		source:    execution.startupAttemptSnapshot(),
		attemptID: execution.currentStartupAttemptID(),
		nativeID:  execution.ACPSessionID(),
	}
}

func (d *startupCatalogDiscovery) accept(result *InitializeResult) {
	d.nativeID = result.SessionID
	d.initial = result.CatalogDiscovery
}

// initializeCatalogOwnedACPConnection reserves the attempt's catalog owner
// before the handshake and records the handshake's discovery result.
func (sm *SessionManager) initializeCatalogOwnedACPConnection(
	ctx context.Context,
	execution *AgentExecution,
	catalog *startupCatalogDiscovery,
	agentConfig agents.Agent,
	mcpServers []agentctltypes.McpServer,
	attempt *deliveryStartupAttempt,
) (context.Context, *InitializeResult, error) {
	if err := sm.reserveSessionCatalogDiscovery(ctx, execution, catalog.source, catalog.attemptID); err != nil {
		return ctx, nil, err
	}
	ctx, result, err := sm.initializeACPConnection(ctx, execution, agentConfig, mcpServers, attempt)
	if err != nil {
		return ctx, nil, err
	}
	catalog.accept(result)
	return ctx, result, nil
}

// settleStartupCatalogDiscovery publishes the attempt's terminal result once.
// A startup that failed before the handshake reported discovery, or whose
// adapter cannot be observed, is failed. A live startup whose adapter cannot
// be observed publishes nothing.
func (sm *SessionManager) settleStartupCatalogDiscovery(ctx context.Context, d *startupCatalogDiscovery, succeeded bool) {
	if d.settled {
		return
	}
	d.settled = true
	terminal := &sessioncatalog.Discovery{Outcome: sessioncatalog.OutcomeFailed}
	if d.initial != nil {
		discovery, observed := sm.finalSessionCatalogDiscovery(ctx, d.execution, d.nativeID)
		if observed || succeeded {
			terminal = discovery
		}
	} else if succeeded {
		terminal = nil
	}
	sm.publishSessionCatalogDiscovery(d.execution, d.nativeID, d.source, d.attemptID, streams.EventTypeSessionCatalogDiscovery, terminal)
}
