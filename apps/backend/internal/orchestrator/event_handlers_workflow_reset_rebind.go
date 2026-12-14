package orchestrator

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

var (
	errResetNativeRebindRefused      = errors.New("context reset native rebind was refused")
	errResetNativeIdentityUnverified = errors.New("context reset native identity was not verified")
	errResetNativeIdentityChanged    = errors.New("context reset native identity changed")
)

type harnessNativeRebindStore interface {
	GetCurrentHarnessSessionGeneration(context.Context, string, string) (*models.HarnessSessionGeneration, error)
	RebindHarnessGenerationNativeSession(context.Context, models.HarnessNativeRebind) (bool, error)
}

// resetNativeIdentity pins the committed generation and the executor token
// that owned the session before the provider replaced its conversation. The
// two values can differ after a native resume reports a new identifier.
type resetNativeIdentity struct {
	Generation              int64
	IncarnationID           string
	PreviousNativeSessionID string
	ExpectedResumeToken     string
}

// pendingResetReconciliation keeps the provider replacement verified by one
// reset whose durable commit failed. A later explicit reset can retry only
// that verified commit before replacing the provider conversation again.
type pendingResetReconciliation struct {
	identity        *resetNativeIdentity
	taskID          string
	executionID     string
	nativeSessionID string
}

func (s *Service) rememberPendingResetReconciliation(
	sessionID, taskID, executionID, nativeSessionID string, identity *resetNativeIdentity,
) {
	if sessionID == "" || identity == nil || nativeSessionID == "" {
		return
	}
	s.pendingResetReconciliations.Store(sessionID, pendingResetReconciliation{
		identity: identity, taskID: taskID, executionID: executionID, nativeSessionID: nativeSessionID,
	})
}

func (s *Service) clearPendingResetReconciliation(sessionID string) {
	if sessionID != "" {
		s.pendingResetReconciliations.Delete(sessionID)
	}
}

// reconcilePendingResetReconciliation retries one verified replacement commit.
// A transient persistence error keeps the evidence for another explicit reset;
// guarded refusals discard it and let the normal preflight decide.
func (s *Service) reconcilePendingResetReconciliation(
	ctx context.Context, taskID string, session *models.TaskSession, executionID string,
) (bool, error) {
	value, ok := s.pendingResetReconciliations.Load(session.ID)
	if !ok {
		return false, nil
	}
	pending, ok := value.(pendingResetReconciliation)
	if !ok || pending.identity == nil {
		s.clearPendingResetReconciliation(session.ID)
		return false, nil
	}
	liveACPSessionID := s.currentACPSessionID(session.ID)
	if liveACPSessionID == "" || liveACPSessionID != pending.nativeSessionID ||
		pending.taskID != taskID || pending.executionID != executionID {
		s.clearPendingResetReconciliation(session.ID)
		return false, nil
	}
	err := s.commitResetNativeIdentity(ctx, taskID, session, executionID, liveACPSessionID, pending.identity)
	switch {
	case err == nil:
		s.clearPendingResetReconciliation(session.ID)
		return true, nil
	case errors.Is(err, errResetNativeRebindRefused), errors.Is(err, errResetNativeIdentityChanged):
		s.clearPendingResetReconciliation(session.ID)
		return false, nil
	default:
		return false, fmt.Errorf("retry pending context reset commit: %w", err)
	}
}

func resetSessionIncarnationID(session *models.TaskSession) string {
	if session.QueueIncarnationID != "" {
		return session.QueueIncarnationID
	}
	return session.ID
}

// captureResetNativeIdentity reads both identities while the reset guard still
// owns event admission and before the provider call is allowed to run.
func (s *Service) captureResetNativeIdentity(
	ctx context.Context, taskID string, session *models.TaskSession, executionID, liveACPSessionID string,
) (*resetNativeIdentity, error) {
	store, ok := s.repo.(harnessNativeRebindStore)
	if !ok || executionID == "" {
		return nil, nil
	}
	incarnationID := resetSessionIncarnationID(session)
	current, err := s.currentResetGeneration(ctx, store, session.ID, incarnationID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, nil
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if err != nil {
		return nil, fmt.Errorf("read executor identity before context reset: %w", err)
	}
	if running == nil || running.TaskID != taskID || running.AgentExecutionID != executionID {
		return nil, fmt.Errorf("%w: the execution does not own the session before reset", errResetNativeIdentityUnverified)
	}
	expectedResumeToken, err := verifiedResetResumeToken(
		current.NativeSessionID, liveACPSessionID, running.ResumeToken,
	)
	if err != nil {
		return nil, err
	}
	return &resetNativeIdentity{
		Generation:              current.Generation,
		IncarnationID:           incarnationID,
		PreviousNativeSessionID: current.NativeSessionID,
		ExpectedResumeToken:     expectedResumeToken,
	}, nil
}

// verifiedResetResumeToken accepts the committed generation identity or the
// nonempty live identity that a resume already reported. Any other token is
// stale evidence that cannot authorize a replacement.
func verifiedResetResumeToken(committed, live, stored string) (string, error) {
	switch {
	case stored == "":
		return "", fmt.Errorf("%w: the executor resume token is missing", errResetNativeIdentityUnverified)
	case stored == committed:
		return stored, nil
	case live != "" && stored == live:
		return stored, nil
	default:
		return "", fmt.Errorf("%w: the executor resume token matches neither identity", errResetNativeIdentityUnverified)
	}
}

// replaceResetResumeToken moves the session to the native conversation that a
// provider reset created. With a committed harness generation, the token and
// generation move together or not at all. The legacy path uses the guarded
// token write and does not clear the old identity if a newer session takes over.
func (s *Service) replaceResetResumeToken(
	ctx context.Context, taskID string, session *models.TaskSession, executionID string,
	identity *resetNativeIdentity,
) error {
	currentACPSessionID := s.currentACPSessionID(session.ID)
	if currentACPSessionID == "" {
		if s.currentACPSessionID(session.ID) != "" {
			return fmt.Errorf("%w: the live native identity changed while reading it", errResetNativeIdentityChanged)
		}
		if err := s.clearResumeToken(ctx, session.ID); err != nil {
			return fmt.Errorf("clear resume token after context reset: %w", err)
		}
		return nil
	}
	if err := s.commitResetNativeIdentity(
		ctx, taskID, session, executionID, currentACPSessionID, identity,
	); err != nil {
		s.commitResetResumeTokenFailure(taskID, session, executionID, currentACPSessionID, identity)
		return err
	}
	return nil
}

// commitResetResumeTokenFailure retains the verified replacement for a later
// explicit reset retry when the provider already moved but the commit did not.
func (s *Service) commitResetResumeTokenFailure(
	taskID string, session *models.TaskSession, executionID, currentACPSessionID string, identity *resetNativeIdentity,
) {
	if identity == nil || currentACPSessionID == "" {
		return
	}
	s.rememberPendingResetReconciliation(session.ID, taskID, executionID, currentACPSessionID, identity)
}

// commitResetNativeIdentity commits one verified live conversation. It is used
// by the success path and by partial provider failure reconciliation.
func (s *Service) commitResetNativeIdentity(
	ctx context.Context, taskID string, session *models.TaskSession,
	executionID, currentACPSessionID string, identity *resetNativeIdentity,
) error {
	if !s.resetNativeSessionMatchesLive(session.ID, currentACPSessionID) {
		return fmt.Errorf("%w: the live native identity changed before commit", errResetNativeIdentityChanged)
	}
	if identity == nil {
		return s.commitLegacyResetResumeToken(ctx, taskID, session, executionID, currentACPSessionID)
	}
	return s.rebindResetNativeIdentity(ctx, taskID, session, executionID, currentACPSessionID, identity)
}

func (s *Service) rebindResetNativeIdentity(
	ctx context.Context, taskID string, session *models.TaskSession,
	executionID, currentACPSessionID string, identity *resetNativeIdentity,
) error {
	store, ok := s.repo.(harnessNativeRebindStore)
	if !ok {
		return fmt.Errorf("%w: the native rebind store is unavailable", errResetNativeRebindRefused)
	}
	rebound, err := store.RebindHarnessGenerationNativeSession(ctx, models.HarnessNativeRebind{
		SessionID:               session.ID,
		IncarnationID:           identity.IncarnationID,
		Generation:              identity.Generation,
		TaskID:                  taskID,
		ExecutionID:             executionID,
		PreviousNativeSessionID: identity.PreviousNativeSessionID,
		ExpectedResumeToken:     identity.ExpectedResumeToken,
		NativeSessionID:         currentACPSessionID,
	})
	if err != nil {
		return fmt.Errorf("rebind harness generation after context reset: %w", err)
	}
	if !rebound {
		return fmt.Errorf("%w: the committed generation or execution no longer owns the identity", errResetNativeRebindRefused)
	}
	s.persistACPSessionID(ctx, session.ID, currentACPSessionID)
	return nil
}

// commitLegacyResetResumeToken keeps the guarded token path for sessions that
// had no committed generation before the provider call.
func (s *Service) commitLegacyResetResumeToken(
	ctx context.Context, taskID string, session *models.TaskSession, executionID, currentACPSessionID string,
) error {
	if store, ok := s.repo.(harnessNativeRebindStore); ok {
		current, err := s.currentResetGeneration(ctx, store, session.ID, resetSessionIncarnationID(session))
		if err != nil {
			return err
		}
		if current != nil {
			return s.acceptAlignedResetGeneration(ctx, taskID, session, executionID, currentACPSessionID, current)
		}
	}
	if !s.storeResumeToken(ctx, taskID, session.ID, executionID, currentACPSessionID, "") {
		return fmt.Errorf("%w: the legacy resume token could not be stored", errResetNativeRebindRefused)
	}
	return nil
}

// acceptAlignedResetGeneration handles a generation that first appears during
// a legacy reset. Without a pre-reset snapshot, only a generation and executor
// already aligned with the live conversation can be accepted, and the locked
// rebind must verify that alignment in the same transaction.
func (s *Service) acceptAlignedResetGeneration(
	ctx context.Context, taskID string, session *models.TaskSession,
	executionID, currentACPSessionID string, current *models.HarnessSessionGeneration,
) error {
	if current.NativeSessionID != currentACPSessionID {
		return fmt.Errorf("%w: a harness generation appeared during a legacy context reset", errResetNativeRebindRefused)
	}
	return s.rebindResetNativeIdentity(ctx, taskID, session, executionID, currentACPSessionID, &resetNativeIdentity{
		Generation:              current.Generation,
		IncarnationID:           current.IncarnationID,
		PreviousNativeSessionID: current.NativeSessionID,
		ExpectedResumeToken:     current.NativeSessionID,
	})
}

func (s *Service) resetNativeSessionMatchesLive(sessionID, expectedACPSessionID string) bool {
	return expectedACPSessionID != "" && s.currentACPSessionID(sessionID) == expectedACPSessionID
}

func (s *Service) currentResetGeneration(
	ctx context.Context,
	store harnessNativeRebindStore,
	sessionID, incarnationID string,
) (*models.HarnessSessionGeneration, error) {
	current, err := store.GetCurrentHarnessSessionGeneration(ctx, sessionID, incarnationID)
	if errors.Is(err, models.ErrTaskSessionNotFound) || (err == nil && current == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read harness generation for context reset: %w", err)
	}
	if current.Generation <= 0 || current.NativeSessionID == "" {
		return nil, fmt.Errorf("current harness generation has incomplete native identity")
	}
	return current, nil
}
