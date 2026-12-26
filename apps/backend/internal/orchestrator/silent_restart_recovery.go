package orchestrator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/kandev/kandev/internal/startup"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
)

const (
	silentRestoreCandidateLimit       = 100
	silentRestoreOperationLimit       = 2 * time.Minute
	silentRestoreCandidateLaunchLimit = 3
)

var errSilentRestoreCandidateDead = errors.New("silent restore candidate process is proven dead")

type silentRestoreRunningDeleter interface {
	DeleteExecutorRunningIfCurrent(context.Context, string, string, time.Time) error
}

func silentRestoreAttemptID(sessionID, incarnationID string, generation int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d", sessionID, incarnationID, generation)))
	return "silent-restore-" + hex.EncodeToString(sum[:])
}

func (s *Service) startSilentRestoreRecovery(parent context.Context) {
	if parent == nil {
		return
	}
	startup.AfterReady(parent, func() { s.startSilentRestoreRecoveryReady(parent) })
}

func (s *Service) startSilentRestoreRecoveryReady(parent context.Context) {
	store, ok := s.repo.(taskrepo.SilentRestoreRepository)
	if !ok || s.silentRestoreOwnerContext == nil || parent == nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.silentRestoreMu.Lock()
	if s.silentRestoreStopped || s.silentRestoreCancel != nil {
		if !s.silentRestoreStopped && s.silentRestoreWake != nil {
			select {
			case s.silentRestoreWake <- struct{}{}:
			default:
			}
		}
		s.silentRestoreMu.Unlock()
		cancel()
		return
	}
	s.silentRestoreCancel = cancel
	wake := make(chan struct{}, 1)
	s.silentRestoreWake = wake
	s.silentRestoreWorkers.Add(1)
	s.silentRestoreMu.Unlock()
	go func() {
		defer s.silentRestoreWorkers.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for ctx.Err() == nil {
			s.runSilentRestoreRecoveryPass(ctx, store)
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-ticker.C:
			}
		}
	}()
}

func (s *Service) stopSilentRestoreRecovery() {
	s.silentRestoreMu.Lock()
	s.silentRestoreStopped = true
	cancel := s.silentRestoreCancel
	s.silentRestoreCancel = nil
	s.silentRestoreWake = nil
	queue := s.silentRestoreQueue
	s.silentRestoreMu.Unlock()
	if queue != nil {
		queue.stop()
	}
	if cancel != nil {
		cancel()
		s.silentRestoreWorkers.Wait()
	}
}

func (s *Service) resetSilentRestoreRecovery() {
	s.silentRestoreMu.Lock()
	s.silentRestoreStopped = false
	s.silentRestoreQueue = nil
	s.silentRestoreMu.Unlock()
}

func (s *Service) runSilentRestoreRecoveryPass(ctx context.Context, store taskrepo.SilentRestoreRepository) {
	queue := s.restartRestoreScheduler(ctx)
	after := ""
	for ctx.Err() == nil {
		candidates, err := store.ListSilentRestoreCandidates(ctx, after, silentRestoreCandidateLimit)
		if err != nil {
			s.logger.Warn("could not list silent restart recovery candidates", zap.Error(err))
			break
		}
		jobs := make([]*restartRestoreJob, 0, len(candidates))
		for _, candidate := range candidates {
			jobs = append(jobs, queue.submit(candidate, func(opCtx context.Context, candidate models.SilentRestoreCandidate) error {
				err := s.restoreSilentRestartCandidate(opCtx, store, candidate)
				if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					s.logger.Debug("silent restart recovery candidate remains pending", zap.String("session_id", candidate.SessionID), zap.Error(err))
				}
				return err
			}))
			after = candidate.SessionID
		}
		// Drain this bounded metadata page before retaining another backlog page.
		for _, job := range jobs {
			select {
			case <-job.done:
			case <-ctx.Done():
				return
			}
		}
		if len(candidates) < silentRestoreCandidateLimit {
			break
		}
	}
}

func (s *Service) reserveSilentRestoreCapacity(
	ctx context.Context,
	taskID, sessionID string,
) (*sessionKeyedCeilingReservation, bool) {
	if s.sessionCeiling == nil {
		return nil, false
	}
	decision := s.sessionCeiling.admit(ctx, admissionRequest{
		taskID: taskID, sessionID: sessionID, origin: launchOriginAutomatic, seam: "resumeTaskSession",
	})
	if !decision.admitted {
		return nil, false
	}
	return &sessionKeyedCeilingReservation{
		controller: s.sessionCeiling, key: decision.reservationKey,
		manualOverride: decision.manualOverride, population: decision.population,
		populationKnown: decision.populationKnown, ceiling: decision.ceiling,
	}, true
}

func (s *Service) ensureSilentRestoreCandidate(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	checkpoint models.SilentRestoreCheckpoint,
	inputs *silentRestoreInputs,
) error {
	ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, checkpoint)
	if err != nil {
		return err
	}
	ctx = ownerCtx
	if checkpoint.CandidateExecutionID == "" {
		expected := checkpoint
		next := expected
		next.CandidateExecutionID = uuid.NewString()
		next.Stage = models.SilentRestoreStageCandidateAllocated
		changed, err := store.CompareAndSwapSilentRestoreCheckpoint(ctx, attemptID, expected, next)
		if err != nil {
			return err
		}
		if !changed {
			return errors.New("silent restore checkpoint changed before candidate allocation")
		}
		checkpoint = next
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, inputs.session.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, models.ErrExecutorRunningNotFound) {
		return err
	}
	return s.reconcileOrStartSilentRestoreCandidate(ctx, store, attemptID, checkpoint, inputs, running)
}

func (s *Service) reconcileOrStartSilentRestoreCandidate(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	checkpoint models.SilentRestoreCheckpoint,
	inputs *silentRestoreInputs,
	running *models.ExecutorRunning,
) error {
	var err error
	for {
		switch checkpoint.Stage {
		case models.SilentRestoreStageCandidateLaunching:
			err := s.finishLaunchedSilentRestoreCandidate(ctx, store, attemptID, checkpoint, inputs, running)
			if !errors.Is(err, errSilentRestoreCandidateDead) {
				return err
			}
		case models.SilentRestoreStageCandidateDead:
		case models.SilentRestoreStageCandidateAllocated:
		default:
			return nil
		}
		if inputs.launchAttempts >= silentRestoreCandidateLaunchLimit {
			return errors.New("silent restore candidate launch retry limit reached with dead candidate evidence retained")
		}
		if checkpoint.Stage == models.SilentRestoreStageCandidateLaunching ||
			checkpoint.Stage == models.SilentRestoreStageCandidateDead {
			checkpoint, err = s.rotateDeadSilentRestoreCandidate(ctx, store, attemptID, checkpoint, inputs)
			if err != nil {
				return err
			}
			running = nil
		}
		inputs.launchAttempts++
		err = s.startSilentRestoreCandidate(ctx, store, attemptID, checkpoint, inputs, running)
		if !errors.Is(err, errSilentRestoreCandidateDead) {
			return err
		}
		if inputs.launchAttempts >= silentRestoreCandidateLaunchLimit {
			return errors.New("silent restore candidate launch retry limit reached with dead candidate evidence retained")
		}
		checkpoint, err = s.rotateDeadSilentRestoreCandidate(ctx, store, attemptID, checkpoint, inputs)
		if err != nil {
			return err
		}
		running = nil
	}
}

func (s *Service) startSilentRestoreCandidate(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	checkpoint models.SilentRestoreCheckpoint,
	inputs *silentRestoreInputs,
	running *models.ExecutorRunning,
) error {
	ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, checkpoint)
	if err != nil {
		return err
	}
	inputs.ownerCtx = ownerCtx
	if err := s.removeProvenDeadSourceExecution(ownerCtx, inputs, checkpoint, running); err != nil {
		return err
	}
	ownerCtx, err = s.revalidateSilentRestoreInputs(ownerCtx, inputs, checkpoint)
	if err != nil {
		return err
	}
	inputs.ownerCtx = ownerCtx
	reservation, admitted := s.reserveSilentRestoreCapacity(ownerCtx, inputs.task.ID, inputs.session.ID)
	if !admitted {
		return nil
	}
	defer reservation.releaseIfNotConsumed()
	_, err = s.pauseSilentRestoreQueue(ownerCtx, inputs.task.ID, inputs.session.ID, inputs.block.ID)
	if err != nil {
		return err
	}
	callback := func(callbackCtx context.Context, executionID string) error {
		return s.markSilentRestoreCandidateLaunching(callbackCtx, store, attemptID, checkpoint, executionID, inputs)
	}
	options := executor.ResumeOptions{
		RequiredNativeConversationID:   checkpoint.SourceGeneration.NativeSessionID,
		InterruptedSubmissionID:        inputs.recovery.SubmissionID,
		InterruptedStreamID:            inputs.recovery.StreamID,
		InterruptedHarnessGeneration:   uint64(inputs.recovery.HarnessGeneration),
		NoInitialPrompt:                true,
		SuppressInitialMessageBackfill: true,
		StartAgentSynchronously:        true, Origin: string(launchOriginAutomatic),
		CandidateExecutionID: checkpoint.CandidateExecutionID,
		OnExecutionAllocated: callback,
	}
	commitWhenReady := func(readyCtx context.Context, startup *resumeAttempt, execution *executor.TaskExecution) error {
		if execution == nil || execution.AgentExecutionID != checkpoint.CandidateExecutionID {
			return errors.New("silent restart recovery resumed a different execution")
		}
		running, getErr := s.repo.GetExecutorRunningBySessionID(readyCtx, inputs.session.ID)
		if getErr != nil {
			return getErr
		}
		committed, err := s.finishLaunchedSilentRestoreCandidateLocked(
			readyCtx, store, attemptID, checkpoint, inputs, running,
		)
		if err != nil {
			return err
		}
		if !s.resumeAttemptStore().markPromptReady(startup) {
			return ErrResumeAttemptCancelled
		}
		if committed {
			s.resumeSilentRestoreQueueAfterCommit(readyCtx, inputs)
		}
		return nil
	}
	ownedResumeCtx := context.WithValue(ownerCtx, continuationOwnedContextKey{}, true)
	ownedResumeCtx = context.WithValue(ownedResumeCtx, silentRestoreStartupContextKey{}, true)
	execution, err := s.resumeTaskSessionWithContinuationAndReservation(
		ownedResumeCtx, inputs.task.ID, inputs.session.ID, options, commitWhenReady, reservation,
	)
	if err != nil {
		return errors.Join(fmt.Errorf("launch silent restart restore candidate: %w", err), s.settleFailedSilentRestoreCandidate(ctx, store, attemptID, checkpoint, inputs))
	}
	if execution == nil {
		return errors.New("silent restart restore was not admitted")
	}
	return nil
}

func (s *Service) readSilentRestoreCandidateExecution(
	ctx context.Context,
	sessionID, executionID string,
) (*models.ExecutorRunning, error) {
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, models.ErrExecutorRunningNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if running == nil {
		return nil, nil
	}
	if running.AgentExecutionID != executionID {
		return nil, errors.New("session execution changed while reconciling a dead silent restore candidate")
	}
	return running, nil
}

func (s *Service) rotateDeadSilentRestoreCandidate(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	expected models.SilentRestoreCheckpoint,
	inputs *silentRestoreInputs,
) (models.SilentRestoreCheckpoint, error) {
	releaseRoute := s.acquireSessionRouteOperationLock(inputs.session.ID)
	defer releaseRoute()
	releaseLifecycle := s.acquireSessionLifecycleLock(inputs.session.ID)
	defer releaseLifecycle()
	attempt, err := store.GetRestoreAttempt(ctx, attemptID)
	if err != nil {
		return models.SilentRestoreCheckpoint{}, err
	}
	if attempt == nil || attempt.Checkpoint == nil ||
		!sameSilentRestorePinnedSource(*attempt.Checkpoint, expected) ||
		attempt.Checkpoint.CandidateExecutionID != expected.CandidateExecutionID {
		return models.SilentRestoreCheckpoint{}, errors.New("silent restore checkpoint changed while rotating a dead candidate")
	}
	checkpoint := *attempt.Checkpoint
	if checkpoint.Stage != models.SilentRestoreStageCandidateLaunching &&
		checkpoint.Stage != models.SilentRestoreStageCandidateDead {
		return models.SilentRestoreCheckpoint{}, errors.New("silent restore candidate is not durably marked as launched or dead")
	}
	running, err := s.readSilentRestoreCandidateExecution(ctx, inputs.session.ID, checkpoint.CandidateExecutionID)
	if err != nil {
		return models.SilentRestoreCheckpoint{}, err
	}
	if checkpoint.Stage == models.SilentRestoreStageCandidateLaunching && running == nil {
		return models.SilentRestoreCheckpoint{}, errors.New("launched candidate has unknown process liveness without durable execution evidence")
	}
	return s.rotateSilentRestoreCandidate(ctx, store, attemptID, checkpoint, running, inputs)
}

// pauseSilentRestoreQueue keeps queued work from racing recovery. The returned
// callback may restore only this recovery's pause after its durable commit.
func (s *Service) pauseSilentRestoreQueue(ctx context.Context, taskID, sessionID, ownerID string) (func(), error) {
	noop := func() {}
	if s.messageQueue == nil {
		return noop, nil
	}
	identity, err := s.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
	if err != nil {
		return noop, fmt.Errorf("resolve queue identity before silent restore: %w", err)
	}
	var paused bool
	if s.config.ResumeQueueAfterSilentRestore {
		paused, err = s.messageQueue.PauseAutoRunForRecovery(ctx, identity, ownerID)
	} else {
		paused, err = s.messageQueue.PauseAutoRunIfPendingForSession(ctx, identity)
	}
	if err != nil {
		return noop, fmt.Errorf("pause queued work before silent restore: %w", err)
	}
	if !paused {
		return noop, nil
	}
	s.publishTaskQueueStatusEvent(ctx, taskID, sessionID)
	if !s.config.ResumeQueueAfterSilentRestore {
		return noop, nil
	}
	return func() {
		s.resumeSilentRestoreQueue(context.WithoutCancel(ctx), identity, ownerID)
	}, nil
}

func (s *Service) removeProvenDeadSourceExecution(
	ctx context.Context,
	inputs *silentRestoreInputs,
	checkpoint models.SilentRestoreCheckpoint,
	initial *models.ExecutorRunning,
) error {
	running, err := s.loadSilentRestoreSourceExecution(ctx, inputs, checkpoint, initial)
	if err != nil {
		return err
	}
	if running == nil {
		return nil
	}
	if err := s.proveSilentRestoreSourceDead(running, inputs.recovery); err != nil {
		return err
	}
	ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, checkpoint)
	if err != nil {
		return err
	}
	return s.cleanupProvenDeadSilentRestoreExecution(ownerCtx, running)
}

func (s *Service) loadSilentRestoreSourceExecution(
	ctx context.Context,
	inputs *silentRestoreInputs,
	checkpoint models.SilentRestoreCheckpoint,
	initial *models.ExecutorRunning,
) (*models.ExecutorRunning, error) {
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, inputs.session.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, models.ErrExecutorRunningNotFound) {
		return nil, err
	}
	if running == nil || errors.Is(err, sql.ErrNoRows) || errors.Is(err, models.ErrExecutorRunningNotFound) {
		if initial != nil && s.agentManager.IsAgentRunningForSession(ctx, inputs.session.ID) {
			return nil, errors.New("session has a live execution without its durable owner row")
		}
		return nil, nil
	}
	if running.SessionID != inputs.session.ID || running.TaskID != inputs.task.ID {
		return nil, errors.New("session execution owner changed during silent restart recovery")
	}
	if running.AgentExecutionID == checkpoint.CandidateExecutionID {
		return nil, errors.New("candidate execution row exists before its launch checkpoint")
	}
	if running.AgentExecutionID != inputs.recovery.AgentExecutionID {
		if inputs.recovery.AgentExecutionID == "" && running.Runtime == runtimekind.RuntimeStandalone {
			// A synthesized or reconstructed snapshot has no pinned execution.
			// The later source-death proof still refuses a confirmed-live owner.
			return running, nil
		}
		if inputs.recovery.HistoryGap != nil {
			if err := s.provePrunedDeliveryReplacementDead(running, inputs.recovery.SessionID); err != nil {
				return nil, err
			}
			return running, nil
		}
		return nil, errors.New("session execution does not match either pinned identity")
	}
	return running, nil
}

func (s *Service) proveSilentRestoreSourceDead(
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
) error {
	// Row selection cannot authorize retirement after replacement liveness changes.
	if recovery.HistoryGap != nil && running != nil && running.AgentExecutionID != recovery.AgentExecutionID {
		return s.provePrunedDeliveryReplacementDead(running, recovery.SessionID)
	}
	state := models.ProcessLivenessUnknown
	if prober, ok := s.agentManager.(rowLivenessProber); ok {
		state = prober.RowLiveness(running)
	}
	dead, err := silentRestoreSourceIsProvenDead(
		running, recovery, state,
		originalOwnerNotConfirmedAlive, processidentity.OwnedGroupTerminated,
	)
	if err != nil {
		return err
	}
	if !dead {
		return errors.New("predecessor execution liveness is not proven dead")
	}
	return nil
}

func silentRestoreSourceIsProvenDead(
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
	liveness models.ProcessLiveness,
	originalOwnerTerminated func(processidentity.Identity) (bool, error),
	agentGroupTerminated func(processidentity.Identity) (bool, error),
) (bool, error) {
	if err := validateSilentRestoreSourceIdentity(running, recovery); err != nil {
		return false, err
	}
	switch liveness {
	case models.ProcessLivenessDead:
		return true, nil
	case models.ProcessLivenessAlive:
		return proveLiveStandaloneSilentRestoreSource(running, recovery, agentGroupTerminated)
	case models.ProcessLivenessUnknown:
		return proveUnknownStandaloneSilentRestoreSource(running, recovery, originalOwnerTerminated)
	default:
		return false, errors.New("source execution liveness is not proven")
	}
}

func proveLiveStandaloneSilentRestoreSource(
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
	agentGroupTerminated func(processidentity.Identity) (bool, error),
) (bool, error) {
	if running.Runtime != runtimekind.RuntimeStandalone {
		return false, errors.New("live source execution cannot use local process-group proof")
	}
	identity := recovery.OriginalRuntime
	if identity.Validate() != nil || identity.GroupID != identity.PID || identity.SessionID != identity.PID ||
		identity.AgentGroupID <= 1 || identity.AgentBirthToken == "" || agentGroupTerminated == nil {
		return false, processidentity.ErrUnverifiableIdentity
	}
	group := processidentity.Identity{
		PID: identity.AgentGroupID, GroupID: identity.AgentGroupID, BirthToken: identity.AgentBirthToken,
	}
	terminated, err := agentGroupTerminated(group)
	if err != nil {
		return false, err
	}
	if !terminated {
		return false, errors.New("source agent process group is not terminated")
	}
	return true, nil
}

func validateSilentRestoreSourceIdentity(running *models.ExecutorRunning, recovery models.AgentDeliveryRecovery) error {
	if running == nil || running.SessionID != recovery.SessionID {
		return errors.New("source execution identity changed")
	}
	if recovery.AgentExecutionID != "" && running.AgentExecutionID != recovery.AgentExecutionID {
		return errors.New("source execution identity changed")
	}
	return nil
}

func proveUnknownStandaloneSilentRestoreSource(
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
	originalOwnerTerminated func(processidentity.Identity) (bool, error),
) (bool, error) {
	if running.Runtime != runtimekind.RuntimeStandalone {
		return false, errors.New("remote source execution cannot use local process proof")
	}
	if originalOwnerTerminated == nil {
		return false, processidentity.ErrUnverifiableIdentity
	}
	identity := recovery.OriginalRuntime
	if identity.Validate() != nil {
		binding, ok := models.LoadAgentDeliveryPromptTurnBinding(running.Metadata)
		if !ok || binding.OriginalRuntime.Validate() != nil {
			// No recorded owner identity is not evidence of a live owner. The
			// standalone row may be a stale inherited record after a crash.
			return true, nil
		}
		identity = binding.OriginalRuntime
	}
	terminated, err := originalOwnerTerminated(identity)
	if err != nil {
		return false, err
	}
	if !terminated {
		return false, errors.New("source process session is not fully terminated")
	}
	return true, nil
}

// originalOwnerNotConfirmedAlive reports whether a recorded owner is safe to
// replace. A legacy or unreadable identity is not proof of a live owner.
func originalOwnerNotConfirmedAlive(identity processidentity.Identity) (bool, error) {
	alive, err := processidentity.OriginalOwnerConfirmedAlive(identity)
	return !alive, err
}

func (s *Service) cleanupProvenDeadSilentRestoreExecution(
	ctx context.Context,
	running *models.ExecutorRunning,
) error {
	cleaner, ok := s.agentManager.(executionIdentityCleaner)
	if !ok {
		return errors.New("identity-scoped runtime cleanup capability is unavailable")
	}
	if err := cleaner.CleanupStaleExecutionBySessionIDIfCurrent(
		ctx, running.SessionID, running.AgentExecutionID, running.UpdatedAt,
	); err != nil {
		return err
	}
	deleter, ok := s.repo.(silentRestoreRunningDeleter)
	if !ok {
		return errors.New("executor cleanup capability is unavailable")
	}
	if err := deleter.DeleteExecutorRunningIfCurrent(ctx, running.SessionID, running.AgentExecutionID, running.UpdatedAt); err != nil &&
		!errors.Is(err, models.ErrExecutorRunningNotFound) {
		return err
	}
	return nil
}

func (s *Service) markSilentRestoreCandidateLaunching(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	checkpoint models.SilentRestoreCheckpoint,
	executionID string,
	inputs *silentRestoreInputs,
) error {
	if executionID != checkpoint.CandidateExecutionID {
		return errors.New("silent restore candidate identity or owner changed before launch")
	}
	ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, checkpoint)
	if err != nil {
		return err
	}
	next := checkpoint
	next.Stage = models.SilentRestoreStageCandidateLaunching
	changed, err := store.CompareAndSwapSilentRestoreCheckpoint(ownerCtx, attemptID, checkpoint, next)
	if err != nil {
		return err
	}
	if !changed {
		return errors.New("silent restore candidate checkpoint changed before launch")
	}
	return nil
}

func (s *Service) finishLaunchedSilentRestoreCandidate(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	checkpoint models.SilentRestoreCheckpoint,
	inputs *silentRestoreInputs,
	running *models.ExecutorRunning,
) error {
	releaseRoute := s.acquireSessionRouteOperationLock(inputs.session.ID)
	defer releaseRoute()
	releaseLifecycle := s.acquireSessionLifecycleLock(inputs.session.ID)
	defer releaseLifecycle()
	committed, err := s.finishLaunchedSilentRestoreCandidateLocked(ctx, store, attemptID, checkpoint, inputs, running)
	if err != nil {
		return err
	}
	if committed {
		s.resumeSilentRestoreQueueAfterCommit(ctx, inputs)
	}
	return nil
}

func (s *Service) finishLaunchedSilentRestoreCandidateLocked(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	checkpoint models.SilentRestoreCheckpoint,
	inputs *silentRestoreInputs,
	running *models.ExecutorRunning,
) (bool, error) {
	ownerCtx, ready, err := s.silentRestoreCandidateReady(ctx, inputs, checkpoint, running)
	if err != nil {
		return false, err
	}
	if !ready {
		return false, nil
	}
	inputs.ownerCtx = ownerCtx
	attempt, err := store.GetRestoreAttempt(ctx, attemptID)
	if err != nil {
		return false, err
	}
	if attempt == nil || attempt.Checkpoint == nil ||
		attempt.Checkpoint.Stage != models.SilentRestoreStageCandidateLaunching ||
		attempt.Checkpoint.CandidateExecutionID != checkpoint.CandidateExecutionID {
		return false, nil
	}
	commitCheckpoint := *attempt.Checkpoint
	ownerCtx, err = s.validateSilentRestoreCommitInputs(ownerCtx, inputs, commitCheckpoint)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	next := checkpoint.SourceGeneration
	next.Generation++
	next.PredecessorGeneration = checkpoint.SourceGeneration.Generation
	next.CreationReason = silentRestartRestoredCreationReason
	next.CreatedAt, next.CommittedAt = now, now
	committed, err := store.CommitSilentRestore(ownerCtx, &models.SilentRestoreCommit{
		AttemptID: attemptID, Checkpoint: commitCheckpoint, Generation: next, CompletedAt: now,
	})
	if err == nil && !committed {
		return false, errors.New("silent restart recovery checkpoint changed before commit")
	}
	if err == nil {
		if session, readErr := s.repo.GetTaskSession(ownerCtx, inputs.session.ID); readErr == nil && session != nil {
			s.publishTaskSessionStateChanged(ownerCtx, session.TaskID, session.ID, session.State, session.State, session.ErrorMessage, &session.UpdatedAt, session)
		}
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) resumeSilentRestoreQueueAfterCommit(ctx context.Context, inputs *silentRestoreInputs) {
	s.resumeSilentRestoreQueue(ctx, messagequeue.QueueSessionIdentity{
		TaskID: inputs.task.ID, SessionID: inputs.session.ID,
		SessionIncarnationID: inputs.session.QueueIncarnationID,
	}, inputs.block.ID)
}

func (s *Service) silentRestoreCandidateReady(
	ctx context.Context,
	inputs *silentRestoreInputs,
	checkpoint models.SilentRestoreCheckpoint,
	running *models.ExecutorRunning,
) (context.Context, bool, error) {
	if running == nil || running.AgentExecutionID != checkpoint.CandidateExecutionID {
		return nil, false, nil
	}
	ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, checkpoint)
	if err != nil {
		return nil, false, err
	}
	prober, ok := s.agentManager.(rowLivenessProber)
	if !ok {
		return nil, false, nil
	}
	switch prober.RowLiveness(running) {
	case models.ProcessLivenessDead:
		return nil, false, errSilentRestoreCandidateDead
	case models.ProcessLivenessAlive:
	default:
		return nil, false, nil
	}
	nativeID := s.currentACPSessionID(inputs.session.ID)
	if nativeID == "" || nativeID != checkpoint.SourceGeneration.NativeSessionID {
		return nil, false, nil
	}
	if !s.agentManager.IsAgentReadyForPrompt(ownerCtx, inputs.session.ID) {
		recoverer, supported := s.agentManager.(silentRestoreStreamRecoverer)
		if !supported {
			return nil, false, nil
		}
		if err := recoverer.RecoverSilentRestoreCandidateStream(
			ownerCtx, inputs.session.ID, checkpoint.CandidateExecutionID, nativeID,
		); err != nil {
			return nil, false, err
		}
		if !s.agentManager.IsAgentReadyForPrompt(ownerCtx, inputs.session.ID) {
			return nil, false, nil
		}
	}
	return ownerCtx, true, nil
}

func (s *Service) validateSilentRestoreCommitInputs(
	ctx context.Context,
	inputs *silentRestoreInputs,
	checkpoint models.SilentRestoreCheckpoint,
) (context.Context, error) {
	return s.revalidateSilentRestoreInputs(ctx, inputs, checkpoint)
}

func (s *Service) rotateSilentRestoreCandidate(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	expected models.SilentRestoreCheckpoint,
	running *models.ExecutorRunning,
	inputs *silentRestoreInputs,
) (models.SilentRestoreCheckpoint, error) {
	dead := expected
	var err error
	if expected.Stage == models.SilentRestoreStageCandidateLaunching {
		dead, err = s.markSilentRestoreCandidateDead(ctx, store, attemptID, expected, running, inputs)
		if err != nil {
			return models.SilentRestoreCheckpoint{}, err
		}
	} else if expected.Stage != models.SilentRestoreStageCandidateDead {
		return models.SilentRestoreCheckpoint{}, errors.New("candidate is not durably marked as dead")
	}
	if running != nil {
		prober, ok := s.agentManager.(rowLivenessProber)
		if !ok || prober.RowLiveness(running) != models.ProcessLivenessDead {
			return models.SilentRestoreCheckpoint{}, errors.New("candidate execution liveness is not proven dead")
		}
		ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, dead)
		if err != nil {
			return models.SilentRestoreCheckpoint{}, err
		}
		if err := s.cleanupProvenDeadSilentRestoreExecution(ownerCtx, running); err != nil {
			return models.SilentRestoreCheckpoint{}, err
		}
	}
	ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, dead)
	if err != nil {
		return models.SilentRestoreCheckpoint{}, err
	}
	next := dead
	next.Stage = models.SilentRestoreStageCandidateAllocated
	next.CandidateExecutionID = uuid.NewString()
	changed, err := store.CompareAndSwapSilentRestoreCheckpoint(ownerCtx, attemptID, dead, next)
	if err != nil {
		return models.SilentRestoreCheckpoint{}, err
	}
	if !changed {
		return models.SilentRestoreCheckpoint{}, errors.New("silent restore checkpoint changed while rotating a dead candidate")
	}
	return next, nil
}

func (s *Service) markSilentRestoreCandidateDead(
	ctx context.Context,
	store taskrepo.SilentRestoreRepository,
	attemptID string,
	expected models.SilentRestoreCheckpoint,
	running *models.ExecutorRunning,
	inputs *silentRestoreInputs,
) (models.SilentRestoreCheckpoint, error) {
	if expected.Stage != models.SilentRestoreStageCandidateLaunching || running == nil ||
		running.AgentExecutionID != expected.CandidateExecutionID {
		return models.SilentRestoreCheckpoint{}, errors.New("candidate death has not been proven for the pinned execution")
	}
	prober, ok := s.agentManager.(rowLivenessProber)
	if !ok || prober.RowLiveness(running) != models.ProcessLivenessDead {
		return models.SilentRestoreCheckpoint{}, errors.New("candidate execution liveness is not proven dead")
	}
	return s.recordSilentRestoreCandidateDead(ctx, store, attemptID, expected, inputs)
}

func (s *Service) recordSilentRestoreCandidateDead(
	ctx context.Context, store taskrepo.SilentRestoreRepository, attemptID string,
	expected models.SilentRestoreCheckpoint, inputs *silentRestoreInputs,
) (models.SilentRestoreCheckpoint, error) {
	ownerCtx, err := s.revalidateSilentRestoreInputs(ctx, inputs, expected)
	if err != nil {
		return models.SilentRestoreCheckpoint{}, err
	}
	dead := expected
	dead.Stage = models.SilentRestoreStageCandidateDead
	changed, err := store.CompareAndSwapSilentRestoreCheckpoint(ownerCtx, attemptID, expected, dead)
	if err != nil {
		return models.SilentRestoreCheckpoint{}, err
	}
	if !changed {
		return models.SilentRestoreCheckpoint{}, errors.New("silent restore checkpoint changed before recording candidate death")
	}
	return dead, nil
}
