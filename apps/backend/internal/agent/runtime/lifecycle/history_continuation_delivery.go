package lifecycle

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// ReadHistoryContinuationDelivery inspects the authenticated journal for the
// exact saved replacement. A nil record requires an empty successor inventory.
func (m *Manager) ReadHistoryContinuationDelivery(
	ctx context.Context, executionID, nativeID, submissionID string, generation *models.HarnessSessionGeneration,
) (*journal.Submission, error) {
	if generation == nil || nativeID == "" || generation.NativeSessionID != nativeID {
		return nil, ErrDeliveryOwnerMismatch
	}
	execution, found := m.executionStore.Get(executionID)
	if !found {
		if err := m.attachSavedHistoryContinuation(ctx, executionID, nativeID, generation); err != nil {
			return nil, err
		}
		execution, _ = m.executionStore.Get(executionID)
	}
	if !matchesHistoryContinuationExecution(execution, generation) {
		return nil, ErrDeliveryOwnerMismatch
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return nil, ErrDurableAdoptionEvidenceUnavailable
	}
	status, err := client.GetDeliveryStatus(ctx, execution.DeliveryStreamID)
	if err != nil {
		return nil, err
	}
	if err := validateNativeResumeDeliveryOwner(execution, status); err != nil {
		return nil, err
	}
	submissions, err := client.ListDeliverySubmissions(ctx, execution.SessionID)
	if err != nil {
		return nil, err
	}
	after, err := client.GetDeliveryStatus(ctx, execution.DeliveryStreamID)
	if err != nil {
		return nil, err
	}
	current, ok := m.executionStore.GetBySessionID(execution.SessionID)
	if !ok || current != execution || !sameNativeResumeProofStatus(status, after) {
		return nil, ErrDeliveryRecordEvidenceStale
	}
	return selectHistoryContinuationSubmission(submissions, execution, submissionID)
}

func matchesHistoryContinuationExecution(execution *AgentExecution, generation *models.HarnessSessionGeneration) bool {
	return execution != nil && execution.ACPSessionID == generation.NativeSessionID &&
		execution.SessionID == generation.SessionID && execution.WorkspacePath == generation.CurrentWorkspace &&
		execution.DeliveryIncarnationID == generation.IncarnationID && execution.DeliveryStreamID != "" &&
		execution.DeliveryHarnessGeneration == uint64(generation.Generation)
}

func (m *Manager) attachSavedHistoryContinuation(
	ctx context.Context, executionID, nativeID string, generation *models.HarnessSessionGeneration,
) error {
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		return ErrDurableAdoptionEvidenceUnavailable
	}
	record, err := reader.GetExecutorRunningBySessionID(ctx, generation.SessionID)
	if err != nil {
		return err
	}
	if record == nil || record.Runtime != agentruntime.RuntimeSSH || record.AgentExecutionID != executionID ||
		record.ResumeToken != nativeID {
		return ErrDeliveryOwnerMismatch
	}
	attached, err := m.recoverSavedSSHDelivery(ctx, AgentDeliveryRecoveryIdentity{
		TaskID: record.TaskID, SessionID: generation.SessionID, ExecutionID: executionID,
	})
	if err != nil {
		return err
	}
	if !attached {
		return ErrDurableAdoptionEvidenceUnavailable
	}
	return nil
}

func selectHistoryContinuationSubmission(
	submissions []journal.Submission, execution *AgentExecution, submissionID string,
) (*journal.Submission, error) {
	var match *journal.Submission
	for _, row := range submissions {
		if row.HarnessGeneration != execution.DeliveryHarnessGeneration && row.ID != submissionID {
			continue
		}
		if match != nil || row.ID != submissionID || row.SessionID != execution.SessionID ||
			row.IncarnationID != execution.DeliveryIncarnationID || row.HarnessGeneration != execution.DeliveryHarnessGeneration ||
			row.StreamID != execution.DeliveryStreamID {
			return nil, ErrDeliveryRecordEvidenceConflict
		}
		match = &row
	}
	return match, nil
}
