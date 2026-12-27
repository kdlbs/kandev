package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"math"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
)

// settledRemoteHistoricalVerifier is implemented by the backend repository.
// When unavailable the historical omission path stays closed.
type settledRemoteHistoricalVerifier interface {
	VerifySettledRemoteHistoricalOwner(context.Context, models.RemoteSettledOwnerRequest) (bool, error)
}

func (m *Manager) settledRemoteOmissionAllowed(
	ctx context.Context,
	snapshot *RemoteRecoverySnapshot,
	status *agentctl.DeliveryStatus,
	instance *ExecutorInstance,
) error {
	if err := validateSettledHistoricalProof(snapshot, status, instance); err != nil {
		return err
	}
	if m == nil || m.streamManager == nil {
		return errors.New("historical delivery evidence repository is unavailable")
	}
	verifier, ok := m.streamManager.deliveryRepository().(settledRemoteHistoricalVerifier)
	if !ok {
		return errors.New("repository cannot verify historical settled delivery evidence")
	}
	request := models.RemoteSettledOwnerRequest{
		TaskID:            snapshot.TaskID,
		SessionID:         snapshot.SessionID,
		ExecutionID:       snapshot.RecoveryExecutionID,
		IncarnationID:     snapshot.RecoveryIncarnationID,
		HarnessGeneration: snapshot.RecoveryHarnessGeneration,
		SubmissionID:      snapshot.RecoverySubmissionID,
		StreamID:          snapshot.RecoveryStreamID,
		RecoveryRevision:  snapshot.RecoveryRevision,
		StreamHighWater:   int64(status.Stream.HighWater),
	}
	valid, err := verifier.VerifySettledRemoteHistoricalOwner(ctx, request)
	if err != nil {
		return fmt.Errorf("verify historical settled delivery owner: %w", err)
	}
	if !valid {
		return errors.New("historical settled delivery evidence no longer matches the retained owner")
	}
	return nil
}

func validateSettledHistoricalProof(snapshot *RemoteRecoverySnapshot, status *agentctl.DeliveryStatus, instance *ExecutorInstance) error {
	if snapshot == nil || status == nil || snapshot.RecoveryPhase != models.AgentDeliveryRecoverySettled {
		return errors.New("authenticated remote delivery descriptor omits the pinned interrupted submission")
	}
	if instance == nil || instance.agentSessionAssociation == nil ||
		instance.agentSessionAssociation.AgentStatus != agentProcessStatusRunning {
		return errors.New("historical delivery omission is unavailable for a stopped owner")
	}
	if status.SubmissionsTruncated || len(status.Submissions) > 0 {
		return errors.New("authenticated remote descriptor retains another unresolved submission")
	}
	if err := validateRecoveredStream(status); err != nil {
		return err
	}
	if status.Stream == nil || status.Stream.HighWater == 0 || status.Stream.HighWater > math.MaxInt64 {
		return errors.New("authenticated remote descriptor has no bounded high-water")
	}
	return nil
}
