package lifecycle

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// AcknowledgeNativeResumeDelivery seals uncertain prior prompts after an
// explicitly authorized native resume. It never dispatches their payloads.
// When Kandev's delivery inventory is incomplete or inconsistent, the loaded
// native conversation and an idle runtime settle the remaining work instead.
func (m *Manager) AcknowledgeNativeResumeDelivery(ctx context.Context, sessionID string) error {
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists || execution == nil {
		return fmt.Errorf("native resume execution is unavailable")
	}
	if execution.IsPassthrough {
		return m.checkNativeResumeLegacyHistory(ctx, sessionID)
	}
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		release()
		return fmt.Errorf("native resume agentctl is unavailable")
	}
	owner := captureNativeResumeProofOwner(execution, client)
	release()
	return retryNativeResumeProjection(ctx, func(ctx context.Context) error {
		return m.acknowledgeNativeResumeOnOwner(ctx, owner)
	})
}

func (m *Manager) acknowledgeNativeResumeOnOwner(ctx context.Context, owner nativeResumeProofOwner) error {
	client, release := owner.execution.AcquireAgentCtlClient()
	defer release()
	if client != owner.client || !m.ownsNativeResumeProof(owner) {
		return ErrDurableAdoptionIdentityMismatch
	}
	strictErr := m.acknowledgeNativeResumeDeliveryStrict(ctx, owner.execution, client)
	if strictErr == nil || !acpFirstFallbackEligible(strictErr) {
		return strictErr
	}
	if !m.ownsNativeResumeProof(owner) {
		return ErrDurableAdoptionIdentityMismatch
	}
	return m.acknowledgeACPFirstNativeResume(ctx, owner.execution, client)
}

//nolint:cyclop // The strict settlement keeps journal and SQL validation in one ordered decision.
func (m *Manager) acknowledgeNativeResumeDeliveryStrict(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	sessionID := execution.SessionID
	if m.streamManager != nil {
		if repository := m.streamManager.deliveryRepository(); repository != nil {
			if err := m.abandonOrphanSuccessorStreams(ctx, execution, client, repository); err != nil {
				return err
			}
		}
	}
	status, err := m.nativeResumeDeliveryStatus(ctx, execution, client)
	if err != nil || status == nil {
		return err
	}
	submissions, err := client.ListDeliverySubmissions(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("list native resume delivery submissions: %w", err)
	}
	if m.streamManager == nil || m.streamManager.deliveryRepository() == nil {
		return fmt.Errorf("%w: %w: SQL submission repository is unavailable", ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable)
	}
	missingPeerRows, err := m.reconcileNativeResumeSQLDispatch(ctx, execution, status, submissions)
	if err != nil {
		return err
	}
	if _, err := authenticatedDeliveryReplayCursor(ctx, execution, m.streamManager.deliveryRepository(), status); err != nil {
		return err
	}
	missingPeerByID := make(map[string]journal.Submission, len(missingPeerRows))
	for _, row := range missingPeerRows {
		missingPeer := journal.Submission{
			ID: row.ID, StreamID: status.StreamID, SessionID: row.SessionID,
			IncarnationID: row.IncarnationID, HarnessGeneration: uint64(row.HarnessGeneration),
			Hash: row.PayloadHash, State: journal.SubmissionInterruptedUnknown,
		}
		missingPeerByID[row.ID] = missingPeer
		submissions = append(submissions, missingPeer)
	}
	// Dispatch reconciliation can change SQL state; pin one fresh inventory for validation and retirement selection.
	rows, unproven, err := nativeResumeSQLRows(ctx, execution, status, submissions, m.streamManager.deliveryRepository())
	if err != nil {
		return err
	}
	if err := validateNativeResumeSQLRows(execution, status, submissions, rows, unproven, false); err != nil {
		return err
	}
	ids, err := nativeResumeRetirementIDs(execution, status, submissions, rows, unproven)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if missingPeer, missing := missingPeerByID[id]; missing {
			err = m.deliveryJournalReleaser().retireMissingUnknown(ctx, client, missingPeer)
			if err != nil {
				return withDeliveryRecoveryRefusal(nativeResumeMissingPeerRefusalReason(err),
					fmt.Errorf("write native resume missing-peer retirement: %w", err))
			}
		} else {
			err = m.deliveryJournalReleaser().retire(ctx, client, id)
			if err != nil {
				return fmt.Errorf("acknowledge native resume delivery: %w", err)
			}
		}
	}
	status, err = client.GetDeliveryStatus(ctx, execution.DeliveryStreamID)
	if err != nil {
		return fmt.Errorf("confirm native resume delivery: %w", err)
	}
	if err := validateNativeResumeDeliveryOwner(execution, status); err != nil {
		return err
	}
	if status.Unresolved {
		return fmt.Errorf("native resume delivery remains unresolved")
	}
	submissions, err = client.ListDeliverySubmissions(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("confirm native resume retirement evidence: %w", err)
	}
	return m.validateNativeResumeSQLHistory(ctx, execution, status, submissions, true)
}

func nativeResumeMissingPeerRefusalReason(err error) string {
	switch {
	case errors.Is(err, journal.ErrOwnerMismatch):
		return DeliveryRecoveryRefusalNativeIdentityMismatch
	case errors.Is(err, journal.ErrSubmissionState):
		return DeliveryRecoveryRefusalLiveWork
	case errors.Is(err, journal.ErrSubmissionConflict):
		return DeliveryRecoveryRefusalPeerRecordMismatch
	}
	var response *agentctl.DeliveryHTTPError
	if errors.As(err, &response) {
		var body struct {
			Code string `json:"code"`
		}
		if json.Unmarshal([]byte(response.Body), &body) == nil {
			switch body.Code {
			case "OWNER_MISMATCH":
				return DeliveryRecoveryRefusalNativeIdentityMismatch
			case "SUBMISSION_STATE":
				return DeliveryRecoveryRefusalLiveWork
			case "SUBMISSION_CONFLICT":
				return DeliveryRecoveryRefusalPeerRecordMismatch
			}
		}
	}
	return DeliveryRecoveryRefusalPeerRecordMissing
}

func validateNativeResumeDeliveryOwner(execution *AgentExecution, status *agentctl.DeliveryStatus) error {
	if !execution.isSessionInitialized() || execution.ACPSessionID() == "" {
		return fmt.Errorf("native conversation has not resumed")
	}
	if status == nil || !status.Durable || !journal.SupportsDeliveryVersion(status.Version) {
		return fmt.Errorf("native resume durable storage is unavailable")
	}
	if status.SessionID != execution.SessionID || status.IncarnationID != execution.DeliveryIncarnationID ||
		status.HarnessGeneration != execution.DeliveryHarnessGeneration || status.StreamID != execution.DeliveryStreamID {
		return journal.ErrOwnerMismatch
	}
	return nil
}

func nativeResumeRetirementIDs(execution *AgentExecution, status *agentctl.DeliveryStatus, submissions []journal.Submission, rows []*models.AgentDeliverySubmission, unproven map[string]*models.AgentDeliveryCursor) ([]string, error) {
	var ids []string
	backend := make(map[string]*models.AgentDeliverySubmission, len(rows))
	for _, row := range rows {
		backend[row.ID] = row
	}
	for _, submission := range submissions {
		if submission.Retired {
			continue
		}
		retire, err := nativeResumeRetirementCandidate(execution, status, submission, backend, unproven)
		if err != nil {
			return nil, err
		}
		if retire {
			ids = append(ids, submission.ID)
		}
	}
	return ids, nil
}

func nativeResumeRetirementCandidate(
	execution *AgentExecution,
	status *agentctl.DeliveryStatus,
	submission journal.Submission,
	backend map[string]*models.AgentDeliverySubmission,
	unproven map[string]*models.AgentDeliveryCursor,
) (bool, error) {
	switch submission.State {
	case journal.SubmissionPrepared, journal.SubmissionAccepted, journal.SubmissionDispatching:
		return false, fmt.Errorf("%w: native resume cannot acknowledge live delivery work", ErrDeliveryRecoveryBlocked)
	case journal.SubmissionInterruptedUnknown, journal.SubmissionCompleted, journal.SubmissionFailed, journal.SubmissionCancelled:
	default:
		return false, fmt.Errorf("%w: unsupported native resume submission state", ErrDurableAdoptionBlocked)
	}
	if !journal.HasUnprovenOutcome(submission) {
		return false, nil
	}
	sqlSubmission, found := backend[submission.ID]
	terminalMatch := found && peerMatchesTerminalHistory(execution, status, submission, sqlSubmission)
	unprovenMatch := found && unproven[submission.ID] != nil && peerMatchesUnprovenCompletion(execution, status, submission, sqlSubmission)
	if !found || (sqlSubmission.State != models.DeliverySubmissionInterruptedUnknown && !terminalMatch && !unprovenMatch) {
		return nativeResumeUncertainLabelAllowed(submission.State)
	}
	if !peerMatchesUnknownHistory(execution, status, submission, sqlSubmission) && !terminalMatch && !unprovenMatch {
		return false, fmt.Errorf("%w: native resume submission identity changed", ErrDurableAdoptionBlocked)
	}
	return true, nil
}

func nativeResumeUncertainLabelAllowed(state journal.SubmissionState) (bool, error) {
	if state == journal.SubmissionFailed || state == journal.SubmissionCancelled {
		return false, nil
	}
	return false, fmt.Errorf("%w: native resume requires uncertain SQL history", ErrDurableAdoptionBlocked)
}

func (m *Manager) checkNativeResumeLegacyHistory(ctx context.Context, sessionID string) error {
	if m.streamManager == nil || m.streamManager.deliveryRepository() == nil {
		return nil
	}
	active, err := activeBackendSubmissions(ctx, m.streamManager.deliveryRepository(), sessionID)
	if err != nil {
		return err
	}
	if len(active) != 0 {
		return fmt.Errorf("%w: legacy peer cannot acknowledge unresolved v1 history", ErrDurableAdoptionBlocked)
	}
	return nil
}

func (m *Manager) nativeResumeDeliveryStatus(ctx context.Context, execution *AgentExecution, client *agentctl.Client) (*agentctl.DeliveryStatus, error) {
	status, err := client.GetDeliveryStatus(ctx, execution.DeliveryStreamID)
	if err != nil {
		_, advertised := client.DurableDeliveryCapability()
		var httpError *agentctl.DeliveryHTTPError
		if !advertised && errors.As(err, &httpError) && httpError.StatusCode == http.StatusNotFound {
			return nil, m.checkNativeResumeLegacyHistory(ctx, execution.SessionID)
		}
		return nil, fmt.Errorf("read native resume delivery status: %w", err)
	}
	if !status.Durable && !status.Unresolved &&
		(status.Reason == durableDeliveryStorageNotDurable || status.Version == 0 && status.Reason == "") {
		return nil, m.checkNativeResumeLegacyHistory(ctx, execution.SessionID)
	}
	if err := validateNativeResumeDeliveryOwner(execution, status); err != nil {
		return nil, err
	}
	return status, nil
}

// acknowledgeACPFirstNativeResume retires every unsettled journal submission
// owned by the loaded execution. The runtime dispatcher lock inside agentctl
// proves no prompt is in flight; no payload is ever dispatched here.
func (m *Manager) acknowledgeACPFirstNativeResume(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	if err := validateACPFirstSettlementExecution(execution); err != nil {
		return err
	}
	if err := m.acpFirstHistoricalOwnerRefusal(ctx, execution); err != nil {
		return err
	}
	if err := m.acpFirstSettlementInventoryAllows(ctx, execution, client); err != nil {
		return err
	}
	submissions, err := client.ListDeliverySubmissions(ctx, execution.SessionID)
	if err != nil {
		if isLegacyDeliveryPeer(client, err) {
			return nil
		}
		return err
	}
	if err := m.retireACPFirstSubmissions(ctx, client, execution, submissions); err != nil {
		return err
	}
	remaining, err := client.ListDeliverySubmissions(ctx, execution.SessionID)
	if err != nil {
		return err
	}
	return acpFirstJournalRetired(remaining, execution)
}

func (m *Manager) acpFirstHistoricalOwnerRefusal(ctx context.Context, execution *AgentExecution) error {
	alive, err := m.persistedHistoricalOwnerConfirmedAlive(ctx, execution)
	if err != nil {
		return err
	}
	if alive {
		return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalLiveWork, ErrDeliveryRecoveryBlocked)
	}
	return nil
}

func (m *Manager) retireACPFirstSubmissions(ctx context.Context, client *agentctl.Client, execution *AgentExecution, submissions []journal.Submission) error {
	for _, submission := range submissions {
		if submission.Retired || provenTerminalJournalSubmission(submission) ||
			submission.SessionID != execution.SessionID ||
			submission.HarnessGeneration > execution.DeliveryHarnessGeneration {
			continue
		}
		if submission.IncarnationID != "" && submission.IncarnationID != execution.DeliveryIncarnationID {
			return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalNativeIdentityMismatch,
				fmt.Errorf("%w: native resume journal owns a foreign incarnation", ErrDeliveryOwnerMismatch))
		}
		if err := m.deliveryJournalReleaser().retire(ctx, client, submission.ID); err != nil {
			if errors.Is(err, journal.ErrSubmissionState) {
				return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalLiveWork, err)
			}
			return fmt.Errorf("settle native resume journal work: %w", err)
		}
	}
	return nil
}

func acpFirstJournalRetired(submissions []journal.Submission, execution *AgentExecution) error {
	for _, submission := range submissions {
		if submission.Retired || provenTerminalJournalSubmission(submission) ||
			submission.SessionID != execution.SessionID ||
			submission.HarnessGeneration > execution.DeliveryHarnessGeneration {
			continue
		}
		return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalLiveWork,
			fmt.Errorf("%w: native resume journal changed during settlement", ErrDeliveryRecoveryBlocked))
	}
	return nil
}

func validateACPFirstSettlementExecution(execution *AgentExecution) error {
	if execution == nil || !execution.isSessionInitialized() || execution.ACPSessionID() == "" ||
		execution.DeliveryIncarnationID == "" || execution.DeliveryStreamID == "" ||
		execution.DeliveryHarnessGeneration == 0 {
		return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalExecutionUnavailable, ErrDurableAdoptionEvidenceUnavailable)
	}
	if execution.dispatchedPromptPending.Load() {
		return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalLiveWork, ErrDeliveryRecoveryBlocked)
	}
	return nil
}

func isLegacyDeliveryPeer(client *agentctl.Client, err error) bool {
	capability, advertised := client.DurableDeliveryCapability()
	if advertised && capability.Durable {
		return false
	}
	var response *agentctl.DeliveryHTTPError
	return errors.As(err, &response) && response.StatusCode == http.StatusNotFound
}

// persistedHistoricalOwnerConfirmedAlive reads the persisted prompt binding so
// an inactive replacement never takes over an owner that is still running.
func (m *Manager) persistedHistoricalOwnerConfirmedAlive(ctx context.Context, execution *AgentExecution) (bool, error) {
	if execution == nil || m.runningWriter == nil {
		return false, nil
	}
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		return false, nil
	}
	row, err := reader.GetExecutorRunningBySessionID(ctx, execution.SessionID)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, models.ErrExecutorRunningNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if row == nil || row.SessionID != execution.SessionID {
		return false, nil
	}
	encoded, err := json.Marshal(row.Metadata[deliveryPromptTurnBindingMetadataKey])
	if err != nil {
		return false, nil
	}
	var binding deliveryPromptTurnBinding
	if err := json.Unmarshal(encoded, &binding); err != nil ||
		binding.SessionID != execution.SessionID || binding.ExecutionID == execution.ID ||
		binding.OriginalRuntime.Validate() != nil {
		return false, nil
	}
	return processidentity.OriginalOwnerConfirmedAlive(binding.OriginalRuntime)
}

// acpFirstNativeResumeProof pins the loaded native conversation after every
// owned journal submission was retired. SQL may then settle incomplete rows
// without requiring a complete journal inventory.
func (m *Manager) acpFirstNativeResumeProof(ctx context.Context, execution *AgentExecution, client *agentctl.Client) (*models.NativeResumeDeliveryEvidence, error) {
	if err := validateACPFirstSettlementExecution(execution); err != nil {
		return nil, err
	}
	if alive, err := m.persistedHistoricalOwnerConfirmedAlive(ctx, execution); err != nil {
		return nil, err
	} else if alive {
		return nil, withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalLiveWork, ErrDeliveryRecoveryBlocked)
	}
	if err := m.acpFirstSettlementInventoryAllows(ctx, execution, client); err != nil {
		return nil, err
	}
	if client != nil {
		submissions, err := client.ListDeliverySubmissions(ctx, execution.SessionID)
		if err != nil && !isLegacyDeliveryPeer(client, err) {
			return nil, err
		}
		for _, submission := range submissions {
			if submission.Retired || provenTerminalJournalSubmission(submission) ||
				submission.SessionID != execution.SessionID ||
				submission.HarnessGeneration > execution.DeliveryHarnessGeneration {
				continue
			}
			return nil, withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalLiveWork, ErrDeliveryRecoveryBlocked)
		}
	}
	return &models.NativeResumeDeliveryEvidence{
		SessionID: execution.SessionID, IncarnationID: execution.DeliveryIncarnationID,
		HarnessGeneration: int64(execution.DeliveryHarnessGeneration), StreamID: execution.DeliveryStreamID,
		ExecutionID: execution.ID, NativeSessionID: execution.ACPSessionID(), ACPFirst: true,
	}, nil
}

// acpFirstSettlementInventoryAllows keeps terminal labels on the strict proof
// path. ACP-first settlement may retire only non-terminal or already
// interrupted-unknown work; a completed, failed, or cancelled label needs its
// own terminal evidence before admission can release the fence.
func (m *Manager) acpFirstSettlementInventoryAllows(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	activeIDs, provenTerminalIDs, err := acpFirstJournalInventoryAllows(ctx, client, execution)
	if err != nil {
		return err
	}
	if err := m.acpFirstSQLInventoryAllows(ctx, execution, activeIDs, provenTerminalIDs); err != nil {
		return err
	}
	return m.acpFirstRequireProjectedOutput(ctx, execution, client)
}

//nolint:cyclop // One bounded inventory walk validates owner, generation, and settlement state together.
func acpFirstJournalInventoryAllows(ctx context.Context, client *agentctl.Client, execution *AgentExecution) (map[string]bool, map[string]bool, error) {
	activeIDs := map[string]bool{}
	provenTerminalIDs := map[string]bool{}
	if client == nil {
		return activeIDs, provenTerminalIDs, nil
	}
	submissions, err := client.ListDeliverySubmissions(ctx, execution.SessionID)
	if err != nil {
		if isLegacyDeliveryPeer(client, err) {
			return activeIDs, provenTerminalIDs, nil
		}
		return nil, nil, err
	}
	uncertain := 0
	for _, submission := range submissions {
		if submission.SessionID != execution.SessionID {
			continue
		}
		if submission.Retired {
			continue
		}
		if provenTerminalJournalSubmission(submission) {
			provenTerminalIDs[submission.ID] = true
			continue
		}
		if submission.HarnessGeneration > execution.DeliveryHarnessGeneration {
			return nil, nil, withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalGenerationSuperseded,
				fmt.Errorf("%w: native resume journal has newer work", ErrDeliveryRecoveryBlocked))
		}
		if submission.IncarnationID != "" && submission.IncarnationID != execution.DeliveryIncarnationID {
			return nil, nil, withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalNativeIdentityMismatch,
				fmt.Errorf("%w: native resume journal owns a foreign incarnation", ErrDeliveryOwnerMismatch))
		}
		activeIDs[submission.ID] = true
		switch submission.State {
		case journal.SubmissionDispatching, journal.SubmissionInterruptedUnknown:
			uncertain++
		case journal.SubmissionPrepared, journal.SubmissionAccepted:
		case journal.SubmissionCompleted, journal.SubmissionFailed, journal.SubmissionCancelled:
			uncertain++
		default:
			return nil, nil, withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalPeerRecordMismatch,
				fmt.Errorf("%w: native resume terminal history requires verification", ErrDurableAdoptionBlocked))
		}
	}
	if uncertain > 1 {
		return nil, nil, withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalPeerRecordMismatch,
			fmt.Errorf("%w: native resume retained history is ambiguous", ErrDurableAdoptionBlocked))
	}
	return activeIDs, provenTerminalIDs, nil
}

func provenTerminalJournalSubmission(submission journal.Submission) bool {
	switch submission.State {
	case journal.SubmissionCompleted, journal.SubmissionFailed, journal.SubmissionCancelled:
		return !journal.HasUnprovenOutcome(submission)
	default:
		return false
	}
}

func (m *Manager) acpFirstSQLInventoryAllows(ctx context.Context, execution *AgentExecution, activeIDs, provenTerminalIDs map[string]bool) error {
	if m.streamManager == nil || m.streamManager.deliveryRepository() == nil {
		return nil
	}
	lister, ok := m.streamManager.deliveryRepository().(agentDeliverySubmissionLister)
	if !ok {
		return nil
	}
	rows, err := lister.ListAgentDeliverySubmissions(ctx, execution.SessionID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.SessionID != execution.SessionID {
			continue
		}
		if row.HarnessGeneration > 0 && uint64(row.HarnessGeneration) > execution.DeliveryHarnessGeneration {
			return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalGenerationSuperseded,
				fmt.Errorf("%w: native resume SQL has newer work", ErrDeliveryRecoveryBlocked))
		}
		switch row.State {
		case models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted, models.DeliverySubmissionDispatching:
			if provenTerminalIDs[row.ID] {
				return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalPeerRecordMismatch,
					fmt.Errorf("%w: native resume terminal history requires verification", ErrDurableAdoptionBlocked))
			}
		case models.DeliverySubmissionCompleted, models.DeliverySubmissionFailed, models.DeliverySubmissionCancelled:
			if activeIDs[row.ID] || !provenSQLTerminal(row) {
				return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalPeerRecordMismatch,
					fmt.Errorf("%w: native resume terminal history requires verification", ErrDurableAdoptionBlocked))
			}
		}
	}
	return nil
}

func acpFirstFallbackEligible(err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, errNativeResumeProjectionLag) || errors.Is(err, errNativeResumeStreamProgress) ||
		errors.Is(err, ErrDurableAdoptionIdentityMismatch) || errors.Is(err, ErrDeliveryRecordEvidenceStale) {
		return false
	}
	return errors.Is(err, ErrDurableAdoptionBlocked) || errors.Is(err, ErrDurableAdoptionEvidenceUnavailable) ||
		errors.Is(err, ErrDeliveryRecoveryBlocked) || errors.Is(err, journal.ErrSubmissionNotFound) ||
		errors.Is(err, journal.ErrSubmissionState) || errors.Is(err, repoerrors.ErrAgentDeliverySubmissionNotFound)
}

func (m *Manager) acpFirstRequireProjectedOutput(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	if client == nil {
		return nil
	}
	status, err := m.nativeResumeDeliveryStatus(ctx, execution, client)
	if err != nil {
		return err
	}
	if status == nil || status.Stream == nil || status.Stream.HighWater <= status.Stream.Acknowledged {
		return nil
	}
	return withDeliveryRecoveryRefusal(DeliveryRecoveryRefusalPeerRecordMismatch,
		fmt.Errorf("%w: unresolved journal output requires projection", ErrDurableAdoptionBlocked))
}

func provenSQLTerminal(row *models.AgentDeliverySubmission) bool {
	return row != nil && (row.TerminalSequence > 0 || row.TerminalStreamID != "" || row.FullySettledAt != nil)
}
