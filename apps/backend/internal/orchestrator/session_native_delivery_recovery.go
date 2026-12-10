package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type nativeResumeDeliveryAcknowledger interface {
	AcknowledgeNativeResumeDelivery(context.Context, string) error
}

type nativeResumeDeliverySubmissionReader interface {
	ListAgentDeliverySubmissions(context.Context, string) ([]*models.AgentDeliverySubmission, error)
}

type nativeResumeUnprovenCompletionVerifier interface {
	VerifyUnprovenNativeResumeCompletion(context.Context, string, string, models.NativeResumeSubmissionEvidence) (bool, error)
}

func (s *Service) checkNativeResumeDeliveryBlock(ctx context.Context, taskID, sessionID string) error {
	block, err := s.GetOpenSessionRecoveryBlock(ctx, sessionID)
	if err != nil {
		return requiredDeliveryRecoveryError(nil, block, err)
	}
	if block == nil || block.ConsumerReference != agentDeliveryConsumer {
		return nil
	}
	// Office recovery releases scheduler admission rather than resuming a
	// native conversation here, so its existing durable-work gate remains.
	isOfficeTask, err := s.lookupOfficeTask(ctx, taskID)
	if err != nil {
		return requiredDeliveryRecoveryError(nil, block, err)
	}
	if isOfficeTask {
		return &sessionRecoveryRequiredError{Block: block, DeliveryRefusalReason: agentruntime.DeliveryRecoveryRefusalOfficeOwned}
	}
	if _, canAcknowledge := s.agentManager.(nativeResumeDeliveryAcknowledger); !canAcknowledge {
		return &sessionRecoveryRequiredError{Block: block, DeliveryRefusalReason: agentruntime.DeliveryRecoveryRefusalExecutionUnavailable}
	}
	alive, err := s.nativeResumeRecordedOwnerAlive(ctx, sessionID)
	if err != nil {
		return &sessionRecoveryRequiredError{Block: block, DeliveryRefusalReason: agentruntime.DeliveryRecoveryRefusalUnclassified, internalCause: err}
	}
	if alive {
		return &sessionRecoveryRequiredError{Block: block, DeliveryRefusalReason: agentruntime.DeliveryRecoveryRefusalLiveWork}
	}
	// ACP-first settlement no longer requires a matching SQL row or a terminal
	// journal label before launch. Native load plus the idle-dispatcher gate
	// settle stale or missing bookkeeping without resending the prompt.
	return nil
}

// nativeResumeRecordedOwnerAlive refuses takeover before launch when the
// persisted recovery snapshot names a confirmed-live historical process.
func (s *Service) nativeResumeRecordedOwnerAlive(ctx context.Context, sessionID string) (bool, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false, err
	}
	var identities []processidentity.Identity
	if recovery, exists := models.LoadAgentDeliveryRecovery(session.Metadata); exists &&
		recovery.OriginalRuntime.Validate() == nil {
		identities = append(identities, recovery.OriginalRuntime)
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, models.ErrExecutorRunningNotFound) {
		return false, err
	}
	if running != nil {
		if binding, ok := models.LoadAgentDeliveryPromptTurnBinding(running.Metadata); ok &&
			binding.OriginalRuntime.Validate() == nil {
			identities = append(identities, binding.OriginalRuntime)
		}
	}
	for _, identity := range identities {
		alive, err := processidentity.OriginalOwnerConfirmedAlive(identity)
		if err != nil {
			return false, err
		}
		if alive {
			return true, nil
		}
	}
	return false, nil
}

// nativeResumeUnprovenCompletion gates explicit Resume before launch. The
// transactional native proof still owns the actual fence resolution.
func nativeResumeUnprovenCompletion(
	ctx context.Context,
	repository any,
	block *models.SessionRecoveryBlock,
	submission *models.AgentDeliverySubmission,
) bool {
	verifier, supported := repository.(nativeResumeUnprovenCompletionVerifier)
	if !supported {
		return false
	}
	verified, err := verifier.VerifyUnprovenNativeResumeCompletion(
		ctx, block.SessionID, block.IncarnationID,
		models.NativeResumeSubmissionEvidence{
			ID: submission.ID, HarnessGeneration: submission.HarnessGeneration,
			PayloadHash: submission.PayloadHash, State: submission.State,
			Outcome: submission.Outcome, StreamID: block.DeliveryStreamID,
		},
	)
	return err == nil && verified
}

func (s *Service) acknowledgeNativeResumeDelivery(ctx context.Context, sessionID string) error {
	manager, supported := s.agentManager.(nativeResumeDeliveryAcknowledger)
	if !supported {
		return nil
	}
	if err := manager.AcknowledgeNativeResumeDelivery(ctx, sessionID); err != nil {
		return fmt.Errorf("acknowledge resumed conversation delivery: %w", err)
	}
	return nil
}

func nativeResumeSubmissionMatchesBlock(submission *models.AgentDeliverySubmission, block *models.SessionRecoveryBlock) bool {
	return submission != nil && submission.IncarnationID == block.IncarnationID && submission.HarnessGeneration == block.ExpectedGeneration
}

type nativeResumeDeliveryEvidenceReader interface {
	GetNativeResumeDeliveryEvidence(context.Context, string) (*models.NativeResumeDeliveryEvidence, error)
}

type nativeResumeEvidenceBlockResolver interface {
	ResolveSessionRecoveryBlockWithNativeEvidence(context.Context, string, *models.NativeResumeDeliveryEvidence, time.Time) (bool, error)
}

type nativeResumeEvidenceBlockVerifier interface {
	VerifyResolvedSessionRecoveryBlockWithNativeEvidence(context.Context, string, *models.NativeResumeDeliveryEvidence) (bool, error)
}

func (s *Service) resolveNativeDeliveryBlock(ctx context.Context, block *models.SessionRecoveryBlock, completedAt time.Time) (bool, bool, error) {
	reader, canRead := s.agentManager.(nativeResumeDeliveryEvidenceReader)
	resolver, canResolve := s.repo.(nativeResumeEvidenceBlockResolver)
	if !canRead || !canResolve || block.ConsumerReference != agentDeliveryConsumer {
		return false, false, nil
	}
	proof, err := reader.GetNativeResumeDeliveryEvidence(ctx, block.SessionID)
	if err != nil {
		return false, true, err
	}
	if proof == nil {
		return false, false, nil
	}
	changed, err := resolver.ResolveSessionRecoveryBlockWithNativeEvidence(ctx, block.ID, proof, completedAt)
	if err == nil && !changed {
		if verifier, canVerify := s.repo.(nativeResumeEvidenceBlockVerifier); canVerify {
			changed, err = verifier.VerifyResolvedSessionRecoveryBlockWithNativeEvidence(ctx, block.ID, proof)
		}
	}
	return changed, true, err
}

type loadedNativeDeliveryReconciler interface {
	ReconcileLoadedNativeDelivery(context.Context, string) (*models.NativeResumeDeliveryEvidence, error)
}

func (s *Service) finishLoadedNativeDeliveryBlock(ctx context.Context, block *models.SessionRecoveryBlock) (bool, error) {
	manager, supported := s.agentManager.(loadedNativeDeliveryReconciler)
	resolver, canResolve := s.repo.(nativeResumeEvidenceBlockResolver)
	if !supported || !canResolve || block == nil || block.ConsumerReference != agentDeliveryConsumer {
		return false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, block.SessionID)
	if err != nil || session == nil {
		return false, err
	}
	if s.automationOwnsRetrySession(ctx, session.TaskID, session.ID) {
		return false, nil
	}
	office, err := s.lookupOfficeTask(ctx, session.TaskID)
	if err != nil || office {
		return false, err
	}
	proof, err := manager.ReconcileLoadedNativeDelivery(ctx, block.SessionID)
	if err != nil || proof == nil {
		return false, err
	}
	changed, err := resolver.ResolveSessionRecoveryBlockWithNativeEvidence(ctx, block.ID, proof, time.Now().UTC())
	if err == nil && changed {
		s.publishAgentDeliveryRecoveryState(ctx, block.SessionID)
		if err := s.publishPendingRecoveryNotice(ctx, block.SessionID); err != nil {
			return changed, err
		}
	}
	return changed, err
}

// Empty delivery fences can outlive fully settled SQL history. Admission still
// waits for authenticated native evidence and the transactional inventory check.
func (s *Service) canProveSettledNativeDeliveryBlock(block *models.SessionRecoveryBlock) bool {
	_, canProve := s.agentManager.(nativeResumeDeliveryEvidenceReader)
	_, canResolve := s.repo.(nativeResumeEvidenceBlockResolver)
	return canProve && canResolve && block.ConsumerReference == agentDeliveryConsumer &&
		block.DeliverySubmissionID == "" && block.DeliveryStreamID == ""
}

// joinLiveNativeResume reuses a matching prompt-ready execution before capacity
// admission can create a second queued resume. A legacy replay can join, but it
// receives no new authority to acknowledge unresolved delivery history.
func (s *Service) joinLiveNativeResume(
	ctx context.Context, candidate *resumeSessionCandidate, taskID, sessionID string,
) (*executor.TaskExecution, bool, error) {
	claim, _ := ctx.Value(ceilingDispatchClaimContextKey{}).(*ceilingDeferredLaunchClaim)
	claimedResume := claim != nil && claim.svc == s && claim.held && claim.taskID == taskID &&
		claim.deferral.Kind == models.CeilingLaunchResume && stringField(claim.deferral.Payload, metaKeySessionID) == sessionID
	if !liveNativeResumeMayJoin(candidate, claimedResume) || !s.agentManager.IsAgentRunningForSession(ctx, sessionID) {
		return nil, false, nil
	}
	existing, found := s.executor.GetExecutionBySession(sessionID)
	if !found || existing == nil || existing.TaskID != taskID || existing.SessionID != sessionID {
		return nil, false, nil
	}
	if err := s.admitCeilingDispatch(ctx, taskID); err != nil {
		return nil, true, err
	}
	ready, err := s.waitForResumedSessionReady(ctx, sessionID)
	if err != nil {
		return nil, true, err
	}
	existing.SessionState = v1.TaskSessionState(ready.State)
	return existing, true, nil
}

func liveNativeResumeMayJoin(candidate *resumeSessionCandidate, claimedResume bool) bool {
	// A terminal session must launch a new attempt and enter STARTING.
	if candidate.session != nil && isTerminalSessionState(candidate.session.State) {
		return false
	}
	options := candidate.options
	return (options.RecoveryAction == recoveryActionResume || claimedResume) &&
		!options.RequireIdleSuspensionProvenance && !options.AllowBranchReplacement &&
		!options.RepairWorkspaceInventory && !options.ForceContextContinuation &&
		options.InitialPromptSubmission == nil && options.RequiredNativeConversationID == "" &&
		options.SettingsPolicy != executor.ResumeSettingsPolicyProviderRestored
}
