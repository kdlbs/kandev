package lifecycle

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/common/processidentity"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// ReconcileAlreadyResumedDelivery keeps a loaded native successor while retiring
// only its proven-dead predecessor's matching unknown delivery history.
func (m *Manager) ReconcileAlreadyResumedDelivery(ctx context.Context, historical AgentDeliveryRecoveryIdentity, nativeID string) (bool, error) {
	execution, exists := m.GetExecutionBySessionID(historical.SessionID)
	if !exists || execution.ID == historical.ExecutionID {
		return false, nil
	}
	if !execution.promptMu.TryLock() {
		return false, ErrDeliveryRecoveryBlocked
	}
	defer execution.promptMu.Unlock()
	if !loadedRecoverySuccessorMatchesACPFirst(execution, historical) || nativeID == "" || execution.ACPSessionID != nativeID {
		return false, ErrDeliveryOwnerMismatch
	}
	if alive, err := historicalDeliveryOwnerConfirmedAlive(historical); err != nil {
		return false, fmt.Errorf("%w: %w", ErrDeliveryRecoveryBlocked, err)
	} else if alive {
		return false, fmt.Errorf("%w: historical delivery owner is still alive", ErrDeliveryRecoveryBlocked)
	}
	if err := m.AcknowledgeNativeResumeDelivery(ctx, historical.SessionID); err != nil {
		return false, err
	}
	return true, nil
}

func loadedRecoverySuccessorMatches(execution *AgentExecution, historical AgentDeliveryRecoveryIdentity) bool {
	return completeAgentDeliveryRecoveryIdentity(historical) && loadedRecoverySuccessorMatchesACPFirst(execution, historical) &&
		execution.DeliveryIncarnationID == historical.IncarnationID &&
		execution.DeliveryHarnessGeneration == historical.HarnessGeneration
}

// loadedRecoverySuccessorMatchesACPFirst matches the execution identity that is
// actually required for native settlement. Missing historical submission,
// stream, prompt-generation, or runtime evidence does not block a resumable
// conversation when every known owner field agrees.
func loadedRecoverySuccessorMatchesACPFirst(execution *AgentExecution, historical AgentDeliveryRecoveryIdentity) bool {
	return execution != nil && execution.TaskID == historical.TaskID && execution.SessionID == historical.SessionID &&
		execution.DeliveryMode == DurableDeliveryV1 &&
		(historical.IncarnationID == "" || execution.DeliveryIncarnationID == historical.IncarnationID) &&
		(historical.HarnessGeneration == 0 || execution.DeliveryHarnessGeneration == historical.HarnessGeneration) &&
		execution.Status == v1.AgentStatusReady && !execution.dispatchedPromptPending.Load() &&
		execution.isSessionInitialized() && execution.ACPSessionID != ""
}

// historicalDeliveryOwnerConfirmedAlive refuses takeover only when evidence
// proves the recorded owner still runs. Incomplete or legacy identities that
// cannot be verified are recoverable rather than permanently stranded.
func historicalDeliveryOwnerConfirmedAlive(historical AgentDeliveryRecoveryIdentity) (bool, error) {
	return processidentity.OriginalOwnerConfirmedAlive(historical.OriginalRuntime)
}

func historicalOwnerConfirmedAlive(historical AgentDeliveryRecoveryIdentity) bool {
	alive, err := historicalDeliveryOwnerConfirmedAlive(historical)
	return err != nil || alive
}

func (m *Manager) recoverLoadedSuccessorDelivery(ctx context.Context, execution *AgentExecution, historical AgentDeliveryRecoveryIdentity) DeliveryReconciliationResult {
	identity := deliveryReconciliationIdentity(historical)
	if !execution.promptMu.TryLock() {
		return deliveryRecoveryResult(identity, DeliveryReconciliationBlocked, "successor_prompt_active", ErrDeliveryRecoveryBlocked)
	}
	defer execution.promptMu.Unlock()
	if !loadedRecoverySuccessorMatches(execution, historical) ||
		historicalOwnerConfirmedAlive(historical) {
		return deliveryRecoveryResult(identity, DeliveryReconciliationOwnerMismatch, "execution_identity_changed", ErrDeliveryOwnerMismatch)
	}
	if m.runtimeOwner == nil {
		return deliveryRecoveryResult(identity, DeliveryReconciliationTransportUnavailable, "runtime_unavailable", ErrDeliveryTransportUnavailable)
	}
	lease, err := m.runtimeOwner.Acquire(ctx)
	if err != nil {
		return deliveryRecoveryResult(identity, DeliveryReconciliationTransportUnavailable, "runtime_unavailable", err)
	}
	defer lease.Close()
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil || client.RuntimeEpoch() != lease.Epoch() {
		return deliveryRecoveryResult(identity, DeliveryReconciliationOwnerMismatch, "runtime_owner_changed", ErrDeliveryOwnerMismatch)
	}
	return m.recoverRetainedInstance(ctx, lease, client, historical)
}
