package orchestrator

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	commonlogger "github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/common/processidentity"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type refusingLoadedNativeManager struct {
	*nativeResumeTestManager
	refusal error
}

type reasonedDeliveryRefusal struct {
	reason string
	cause  error
}

func (e reasonedDeliveryRefusal) Error() string { return e.cause.Error() }

func (e reasonedDeliveryRefusal) Unwrap() error { return e.cause }

func (e reasonedDeliveryRefusal) DeliveryRecoveryRefusalReason() string { return e.reason }

func (m *refusingLoadedNativeManager) ReconcileLoadedNativeDelivery(context.Context, string) (*models.NativeResumeDeliveryEvidence, error) {
	return nil, m.refusal
}

func (m *refusingLoadedNativeManager) DurableDeliveryCapabilityForExecution(context.Context, string) (agentruntime.DurableDeliveryCapability, bool) {
	return agentruntime.DurableDeliveryCapability{Version: journal.CurrentVersion, Durable: true, Unresolved: true}, true
}

func observeNativeResumeRefusalLogs(t *testing.T, service *Service) *observer.ObservedLogs {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := commonlogger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	service.logger = log
	return logs
}

func assertOneDeliveryRefusalWarning(t *testing.T, logs *observer.ObservedLogs, sessionID, blockID, reason string) {
	t.Helper()
	var warnings []observer.LoggedEntry
	for _, entry := range logs.All() {
		if entry.Level == zapcore.WarnLevel && entry.Message == "agent_delivery recovery remains required" {
			warnings = append(warnings, entry)
		}
	}
	require.Len(t, warnings, 1)
	fields := warnings[0].ContextMap()
	require.Equal(t, sessionID, fields["session_id"])
	require.Equal(t, blockID, fields["block_id"])
	require.Equal(t, reason, fields["reason"])
	for key := range fields {
		require.NotContains(t, key, "payload")
		require.NotContains(t, key, "token")
		require.NotContains(t, key, "path")
	}
}

func TestPrepareBootDeliveryReadinessLogsRefusalReason(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		reason string
	}{
		{name: "delivery blocked", err: agentruntime.ErrDeliveryRecoveryBlocked, reason: "journal_unresolved"},
		{name: "peer evidence unavailable sentinel", err: lifecycle.ErrDurableAdoptionEvidenceUnavailable, reason: "unclassified"},
		{name: "durable adoption blocked sentinel", err: lifecycle.ErrDurableAdoptionBlocked, reason: "unclassified"},
		{name: "execution unavailable", err: reasonedDeliveryRefusal{reason: agentruntime.DeliveryRecoveryRefusalExecutionUnavailable, cause: errors.New("execution unavailable")}, reason: "execution_unavailable"},
		{name: "evidence unavailable", err: reasonedDeliveryRefusal{reason: agentruntime.DeliveryRecoveryRefusalEvidenceUnavailable, cause: errors.New("evidence unavailable")}, reason: "evidence_unavailable"},
		{name: "office owned", err: reasonedDeliveryRefusal{reason: agentruntime.DeliveryRecoveryRefusalOfficeOwned, cause: errors.New("office owns recovery")}, reason: "office_owned"},
		{name: "unclassified", err: errors.New("proof unavailable"), reason: "unclassified"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, manager, block, _, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
			service.agentManager = &refusingLoadedNativeManager{nativeResumeTestManager: manager, refusal: tt.err}
			logs := observeNativeResumeRefusalLogs(t, service)

			require.False(t, service.prepareBootDeliveryReadiness(context.Background(), block.SessionID, "old-execution"))
			assertOneDeliveryRefusalWarning(t, logs, block.SessionID, block.ID, tt.reason)
		})
	}
}

func TestCheckSessionRecoveryBlockAndNativeResumeReadinessHideInternalCause(t *testing.T) {
	service, manager, block, _, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	cause := errors.New("internal SQL journal diagnostic")
	service.agentManager = &refusingLoadedNativeManager{nativeResumeTestManager: manager, refusal: cause}
	logs := observeNativeResumeRefusalLogs(t, service)

	checkErr := service.checkSessionRecoveryBlock(context.Background(), block.SessionID)
	require.EqualError(t, checkErr, "session recovery required: unresolved_durable_work")
	require.ErrorIs(t, checkErr, ErrSessionRecoveryRequired)
	require.NotContains(t, checkErr.Error(), cause.Error())
	assertOneDeliveryRefusalWarning(t, logs, block.SessionID, block.ID, "unclassified")
	entries := logs.FilterMessage("agent_delivery recovery remains required").All()
	require.Len(t, entries, 1)
	require.Equal(t, cause.Error(), entries[0].ContextMap()["cause"])

	_, readinessErr := service.reconcileUnresolvedDeliveryProtocol(context.Background(), block.SessionID, "old-execution")
	require.EqualError(t, readinessErr, "session recovery required: unresolved_durable_work")
	require.NotContains(t, readinessErr.Error(), cause.Error())
}

func TestPrepareBootDeliveryReadinessLogsInternalCauseOnce(t *testing.T) {
	service, manager, block, _, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	cause := errors.New("internal SQL journal diagnostic")
	service.agentManager = &refusingLoadedNativeManager{nativeResumeTestManager: manager, refusal: cause}
	logs := observeNativeResumeRefusalLogs(t, service)

	require.False(t, service.prepareBootDeliveryReadiness(context.Background(), block.SessionID, "old-execution"))
	assertOneDeliveryRefusalWarning(t, logs, block.SessionID, block.ID, "unclassified")
	var warnings []observer.LoggedEntry
	for _, entry := range logs.FilterMessage("agent_delivery recovery remains required").All() {
		if entry.Level == zapcore.WarnLevel {
			warnings = append(warnings, entry)
		}
	}
	require.Len(t, warnings, 1)
	require.Equal(t, cause.Error(), warnings[0].ContextMap()["cause"])
}

func TestNativeResumeBlockRefusalReasonsAreSpecific(t *testing.T) {
	t.Run("office owned", func(t *testing.T) {
		service, _, block, _, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
		task, err := service.repo.GetTask(context.Background(), "task1")
		require.NoError(t, err)
		task.ProjectID = "project-office"
		require.NoError(t, service.repo.UpdateTask(context.Background(), task))
		require.Equal(t, agentruntime.DeliveryRecoveryRefusalOfficeOwned,
			deliveryRecoveryRefusalReason(service.checkNativeResumeDeliveryBlock(context.Background(), "task1", block.SessionID)))
	})

	t.Run("execution capability unavailable", func(t *testing.T) {
		service, manager, block, _, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
		service.agentManager = manager.sessionUpdatingAgentManager
		require.Equal(t, agentruntime.DeliveryRecoveryRefusalExecutionUnavailable,
			deliveryRecoveryRefusalReason(service.checkNativeResumeDeliveryBlock(context.Background(), "task1", block.SessionID)))
	})

	t.Run("confirmed live recorded owner blocks pre-launch", func(t *testing.T) {
		service, _, block, submission, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
		identity, err := processidentity.Capture(os.Getpid())
		require.NoError(t, err)
		session, err := service.repo.GetTaskSession(context.Background(), submission.SessionID)
		require.NoError(t, err)
		repo := service.repo.(*sqliterepo.Repository)
		require.NoError(t, repo.SetSessionMetadataKey(context.Background(), session.ID,
			models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
				Phase: models.AgentDeliveryRecoveryUncertain, Revision: 1, SessionID: session.ID,
				IncarnationID: session.QueueIncarnationID, HarnessGeneration: submission.HarnessGeneration,
				AgentExecutionID: submission.ID, SubmissionID: submission.ID, StreamID: block.DeliveryStreamID,
				OriginalRuntime: identity,
			}))
		alive, aliveErr := service.nativeResumeRecordedOwnerAlive(context.Background(), submission.SessionID)
		require.NoError(t, aliveErr)
		require.True(t, alive, "captured test process must be confirmed alive")
		require.Equal(t, agentruntime.DeliveryRecoveryRefusalLiveWork,
			deliveryRecoveryRefusalReason(service.checkNativeResumeDeliveryBlock(context.Background(), "task1", block.SessionID)))
	})

	t.Run("missing SQL reader no longer blocks pre-launch", func(t *testing.T) {
		service, _, block, _, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
		service.repo = repositoryWithoutNativeResumeSubmissionReader{
			sessionExecutorStore:      service.repo,
			sessionRecoveryBlockStore: service.repo.(sessionRecoveryBlockStore),
			sessionContinuityStore:    service.repo.(sessionContinuityStore),
		}
		require.NoError(t, service.checkNativeResumeDeliveryBlock(context.Background(), "task1", block.SessionID))
	})
}

type repositoryWithoutNativeResumeSubmissionReader struct {
	sessionExecutorStore
	sessionRecoveryBlockStore
	sessionContinuityStore
}

type refusingNativeResumeEvidenceRepository struct {
	*sqliterepo.Repository
}

func (r *refusingNativeResumeEvidenceRepository) ResolveSessionRecoveryBlockWithNativeEvidence(context.Context, string, *models.NativeResumeDeliveryEvidence, time.Time) (bool, error) {
	return false, nil
}

func (r *refusingNativeResumeEvidenceRepository) VerifyResolvedSessionRecoveryBlockWithNativeEvidence(context.Context, string, *models.NativeResumeDeliveryEvidence) (bool, error) {
	return false, nil
}

func TestExplicitResumeClassifiesNativeSQLResolutionRefusal(t *testing.T) {
	service, manager, block, _, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	repo := service.repo.(*sqliterepo.Repository)
	service.repo = &refusingNativeResumeEvidenceRepository{Repository: repo}
	service.agentManager = &nativeProofTestManager{
		nativeResumeTestManager: manager,
		proof: func(context.Context, string) (*models.NativeResumeDeliveryEvidence, error) {
			return &models.NativeResumeDeliveryEvidence{}, nil
		},
	}

	err := service.resolveSessionRecoveryBlock(context.Background(), block.SessionID, recoveryActionResume)
	require.ErrorIs(t, err, ErrSessionRecoveryRequired)
	require.Equal(t, "session recovery required: unresolved_durable_work", err.Error())
	require.Equal(t, "sql_resolution_refused", deliveryRecoveryRefusalReason(err))
}

func TestBootDeliveryRefusalDoesNotDuplicateExplicitResumeWarning(t *testing.T) {
	service, manager, _, submission, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	repo := service.repo.(nativeResumeTestRepository)
	live := *submission
	live.ID = "prompt:live"
	live.State = models.DeliverySubmissionAccepted
	_, err := repo.PrepareAgentDeliverySubmission(context.Background(), &live)
	require.NoError(t, err)
	logs := observeNativeResumeRefusalLogs(t, service)

	attempt, owner := service.resumeAttemptStore().begin(context.Background(), "task1", submission.SessionID)
	require.True(t, owner)
	defer attempt.finish(service.resumeAttemptStore())
	service.agentManager = &refusingLoadedNativeManager{
		nativeResumeTestManager: manager,
		refusal:                 reasonedDeliveryRefusal{reason: agentruntime.DeliveryRecoveryRefusalLiveWork, cause: errors.New("live work")},
	}
	require.False(t, service.prepareBootDeliveryReadiness(context.Background(), submission.SessionID, "old-execution"))

	warnings := 0
	debugRefusal := false
	var debugFields map[string]interface{}
	for _, entry := range logs.All() {
		if entry.Message == "agent_delivery recovery remains required" {
			if entry.Level == zapcore.WarnLevel {
				warnings++
			}
			if entry.Level == zapcore.DebugLevel {
				debugRefusal = true
				debugFields = entry.ContextMap()
			}
		}
	}
	require.Zero(t, warnings, "an active resume attempt logs its boot refusal at debug level only")
	require.True(t, debugRefusal)
	require.Equal(t, "live_work", debugFields["reason"])
	require.Equal(t, "live work", debugFields["cause"])
}

func TestDeliveryRecoveryRefusalReasonSetIsClosed(t *testing.T) {
	reasons := []string{
		agentruntime.DeliveryRecoveryRefusalLiveWork,
		agentruntime.DeliveryRecoveryRefusalPeerRecordMissing,
		agentruntime.DeliveryRecoveryRefusalPeerRecordMismatch,
		agentruntime.DeliveryRecoveryRefusalGenerationSuperseded,
		agentruntime.DeliveryRecoveryRefusalNativeIdentityMismatch,
		agentruntime.DeliveryRecoveryRefusalJournalUnresolved,
		agentruntime.DeliveryRecoveryRefusalProjectionPending,
		agentruntime.DeliveryRecoveryRefusalExecutionUnavailable,
		agentruntime.DeliveryRecoveryRefusalEvidenceUnavailable,
		agentruntime.DeliveryRecoveryRefusalOfficeOwned,
		agentruntime.DeliveryRecoveryRefusalSQLResolutionRefused,
		agentruntime.DeliveryRecoveryRefusalUnclassified,
	}
	for _, reason := range reasons {
		require.True(t, agentruntime.IsDeliveryRecoveryRefusalReason(reason), reason)
	}
	require.False(t, agentruntime.IsDeliveryRecoveryRefusalReason("unknown_reason"))
}

func TestExplicitResumeLogsRuntimeLiveDeliveryRefusal(t *testing.T) {
	service, manager, block, submission, launched, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	repo := service.repo.(nativeResumeTestRepository)
	live := *submission
	live.ID = "prompt:live"
	live.State = models.DeliverySubmissionAccepted
	_, err := repo.PrepareAgentDeliverySubmission(context.Background(), &live)
	require.NoError(t, err)
	manager.acknowledge = func(context.Context, string) error {
		return reasonedDeliveryRefusal{reason: agentruntime.DeliveryRecoveryRefusalLiveWork, cause: errors.New("dispatch in flight")}
	}
	logs := observeNativeResumeRefusalLogs(t, service)

	_, err = service.RecoverSession(context.Background(), "task1", submission.SessionID, "resume")
	require.Error(t, err)
	require.Equal(t, agentruntime.DeliveryRecoveryRefusalLiveWork, deliveryRecoveryRefusalReason(err))
	require.NotNil(t, *launched, "stale SQL work must not block the native load")
	assertOneDeliveryRefusalWarning(t, logs, submission.SessionID, block.ID, "live_work")
}

func TestExplicitResumeLogsLifecycleRefusalReason(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		reason string
	}{
		{name: "delivery blocked", err: agentruntime.ErrDeliveryRecoveryBlocked, reason: "journal_unresolved"},
		{name: "peer evidence unavailable", err: lifecycle.ErrDurableAdoptionEvidenceUnavailable, reason: "unclassified"},
		{name: "durable adoption blocked", err: lifecycle.ErrDurableAdoptionBlocked, reason: "unclassified"},
		{name: "unclassified", err: errors.New("journal acknowledgement failed"), reason: "unclassified"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, manager, block, submission, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
			manager.acknowledge = func(context.Context, string) error { return tt.err }
			logs := observeNativeResumeRefusalLogs(t, service)

			_, err := service.RecoverSession(context.Background(), "task1", submission.SessionID, "resume")
			require.ErrorIs(t, err, tt.err)
			assertOneDeliveryRefusalWarning(t, logs, submission.SessionID, block.ID, tt.reason)
		})
	}
}

func TestExplicitResumeLogsClassifiedLifecycleRefusalCause(t *testing.T) {
	service, manager, block, submission, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	cause := errors.New("peer journal retirement rejected")
	manager.acknowledge = func(context.Context, string) error {
		return reasonedDeliveryRefusal{reason: agentruntime.DeliveryRecoveryRefusalPeerRecordMissing, cause: cause}
	}
	logs := observeNativeResumeRefusalLogs(t, service)

	_, err := service.RecoverSession(context.Background(), "task1", submission.SessionID, "resume")
	require.ErrorIs(t, err, cause)
	assertOneDeliveryRefusalWarning(t, logs, submission.SessionID, block.ID, "peer_record_missing")
	entries := logs.FilterMessage("agent_delivery recovery remains required").All()
	require.Len(t, entries, 1)
	require.Contains(t, entries[0].ContextMap()["cause"], cause.Error())
}

func TestSuccessfulBootDeliveryReadinessDoesNotLogRefusal(t *testing.T) {
	service, _, submission := nativeReadinessFixture(t, false)
	logs := observeNativeResumeRefusalLogs(t, service)

	require.True(t, service.prepareBootDeliveryReadiness(context.Background(), submission.SessionID, "old-execution"))
	for _, entry := range logs.All() {
		require.NotEqual(t, zapcore.WarnLevel, entry.Level)
		require.NotEqual(t, "agent_delivery recovery remains required", entry.Message)
	}
}

func TestNativeResumeRecordedOwnerLivenessBlocksExplicitResume(t *testing.T) {
	ctx := context.Background()
	liveIdentity, err := processidentity.Capture(os.Getpid())
	require.NoError(t, err)

	t.Run("recovery snapshot", func(t *testing.T) {
		service, _, block, submission, _, _ := nativeResumeFixture(t, "unknown_prompt_outcome", false, false)
		repo := service.repo.(*sqliterepo.Repository)
		require.NoError(t, repo.SetSessionMetadataKey(ctx, submission.SessionID,
			models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
				Phase: models.AgentDeliveryRecoveryUncertain, Revision: 1, SessionID: submission.SessionID,
				IncarnationID: submission.IncarnationID, HarnessGeneration: submission.HarnessGeneration,
				AgentExecutionID: "old-execution", SubmissionID: submission.ID,
				StreamID: block.DeliveryStreamID, OriginalRuntime: liveIdentity,
			}))
		require.Equal(t, agentruntime.DeliveryRecoveryRefusalLiveWork,
			deliveryRecoveryRefusalReason(service.checkNativeResumeDeliveryBlock(ctx, "task1", block.SessionID)))
	})

	t.Run("persisted prompt binding", func(t *testing.T) {
		service, _, block, submission, _, _ := nativeResumeFixture(t, "unknown_prompt_outcome", false, false)
		repo := service.repo.(*sqliterepo.Repository)
		running, err := repo.GetExecutorRunningBySessionID(ctx, submission.SessionID)
		require.NoError(t, err)
		if running.Metadata == nil {
			running.Metadata = map[string]interface{}{}
		}
		running.Metadata[models.SessionMetaKeyDeliveryPromptTurnBinding] = models.AgentDeliveryPromptTurnBinding{
			OriginalRuntime: liveIdentity, PromptGeneration: 1, TaskID: running.TaskID,
			SessionID: running.SessionID, ExecutionID: "old-execution", IncarnationID: submission.IncarnationID,
			HarnessGeneration: uint64(submission.HarnessGeneration), StreamID: block.DeliveryStreamID,
			SubmissionID: submission.ID, TurnID: "turn-1",
		}
		require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
		require.Equal(t, agentruntime.DeliveryRecoveryRefusalLiveWork,
			deliveryRecoveryRefusalReason(service.checkNativeResumeDeliveryBlock(ctx, "task1", block.SessionID)))
	})
}

func TestReconcileSilentRestoreSourceRejectsIncompleteIdentityLiveOwner(t *testing.T) {
	ctx := context.Background()
	service, _, _, submission, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	repo := service.repo.(*sqliterepo.Repository)
	liveIdentity, err := processidentity.Capture(os.Getpid())
	require.NoError(t, err)
	require.NoError(t, repo.SetSessionMetadataKey(ctx, submission.SessionID,
		models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
			Phase: models.AgentDeliveryRecoveryUncertain, Revision: 1, SessionID: submission.SessionID,
			IncarnationID: submission.IncarnationID, HarnessGeneration: submission.HarnessGeneration,
			SubmissionID: submission.ID, StreamID: "stream", OriginalRuntime: liveIdentity,
		}))
	session, err := repo.GetTaskSession(ctx, submission.SessionID)
	require.NoError(t, err)
	task, err := repo.GetTask(ctx, session.TaskID)
	require.NoError(t, err)
	inputs := &silentRestoreInputs{
		session: session, task: task,
		recovery: models.AgentDeliveryRecovery{
			SessionID: session.ID, IncarnationID: session.QueueIncarnationID,
			HarnessGeneration: submission.HarnessGeneration, OriginalRuntime: liveIdentity,
		},
	}
	err = service.reconcileSilentRestoreSource(ctx, inputs)
	require.ErrorContains(t, err, "historical delivery owner is still alive")
}

func TestReconcileSilentRestoreSourceIncompleteIdentityChecksRunningBinding(t *testing.T) {
	ctx := context.Background()
	service, _, block, submission, _, _ := nativeResumeFixture(t, durableDeliveryUnresolvedReason, false, false)
	repo := service.repo.(*sqliterepo.Repository)
	session, err := repo.GetTaskSession(ctx, submission.SessionID)
	require.NoError(t, err)
	task, err := repo.GetTask(ctx, session.TaskID)
	require.NoError(t, err)
	inputs := &silentRestoreInputs{
		session: session, task: task,
		recovery: models.AgentDeliveryRecovery{
			SessionID: session.ID, IncarnationID: session.QueueIncarnationID,
			HarnessGeneration: submission.HarnessGeneration,
		},
	}
	running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
	require.NoError(t, err)
	if running.Metadata == nil {
		running.Metadata = map[string]interface{}{}
	}
	running.Metadata[models.SessionMetaKeyDeliveryPromptTurnBinding] = models.AgentDeliveryPromptTurnBinding{
		TaskID: session.TaskID, SessionID: session.ID, ExecutionID: "old-execution",
		IncarnationID: submission.IncarnationID, HarnessGeneration: uint64(submission.HarnessGeneration),
		StreamID: block.DeliveryStreamID, SubmissionID: submission.ID, TurnID: "turn-1", PromptGeneration: 1,
	}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
	require.NoError(t, service.reconcileSilentRestoreSource(ctx, inputs), "missing owner identity must not strand recovery")

	liveIdentity, err := processidentity.Capture(os.Getpid())
	require.NoError(t, err)
	binding, ok := models.LoadAgentDeliveryPromptTurnBinding(running.Metadata)
	require.True(t, ok)
	binding.OriginalRuntime = liveIdentity
	running.Metadata[models.SessionMetaKeyDeliveryPromptTurnBinding] = binding
	require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
	err = service.reconcileSilentRestoreSource(ctx, inputs)
	require.ErrorContains(t, err, "historical delivery owner is still alive")
}
