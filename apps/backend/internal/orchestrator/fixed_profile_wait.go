package orchestrator

import (
	"context"
	"errors"
	"strings"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const (
	fixedProfileWaitMetadataKey = "fixed_profile_resource_wait"
	// fixedProfileAttemptWaitKey keeps the wait a manual attempt closed, so a
	// restart that discards the permission can record it again.
	fixedProfileAttemptWaitKey = "fixed_profile_attempt_wait"
	// legacySuspensionErrorPrefix marks a wait stored as a session error, which
	// locks the composer until it is cleared.
	legacySuspensionErrorPrefix = "resource suspended: scope="

	waitIncarnationKey  = "incarnation_id"
	waitSinceKey        = "since"
	waitScopeKey        = "scope"
	waitCodeKey         = "code"
	waitProviderNameKey = "provider_name"
	waitResetAtKey      = "reset_at"
	waitNeverStartedKey = "never_started"
)

type sessionSnapshotUpdater interface {
	UpdateTaskSessionIfCurrentSnapshot(context.Context, *models.TaskSession, models.TaskSessionState, time.Time, map[string]interface{}) (bool, error)
}

// surfaceFixedProfileSuspension records the wait on the session so the existing
// session state transport shows why nothing was sent. A wait is not an error:
// the session stays usable. Failing to persist it does not admit the dispatch.
func (s *Service) surfaceFixedProfileSuspension(
	ctx context.Context,
	sessionID string,
	suspension dynamicruntime.Suspension,
) {
	if s.repo == nil || sessionID == "" {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		s.logger.Warn("failed to load suspended fixed-profile session",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if isTerminalSessionState(session.State) {
		return
	}
	updated := *session
	// Only a session that has not started a turn moves to waiting; a running
	// turn keeps its state and its output.
	if updated.State == models.TaskSessionStateCreated || updated.State == models.TaskSessionStateStarting {
		updated.State = models.TaskSessionStateWaitingForInput
	}
	clearLegacySuspensionError(&updated)
	existing := fixedProfileWaitOf(session)
	wait := s.fixedProfileWaitRecord(ctx, session, existing, suspension)
	if updated.State == session.State && updated.ErrorMessage == session.ErrorMessage && sameFixedProfileWait(existing, wait) {
		return
	}
	updated.Metadata = cloneSessionMetadata(session.Metadata)
	if updated.Metadata == nil {
		updated.Metadata = map[string]interface{}{}
	}
	updated.Metadata[fixedProfileWaitMetadataKey] = wait
	s.saveFixedProfileWaitSnapshot(ctx, session, &updated)
}

// fixedProfileWaitOf returns the wait recorded for this session incarnation.
func fixedProfileWaitOf(session *models.TaskSession) map[string]interface{} {
	wait, ok := session.Metadata[fixedProfileWaitMetadataKey].(map[string]interface{})
	if !ok || wait[waitIncarnationKey] != session.QueueIncarnationID {
		return nil
	}
	return wait
}

func (s *Service) fixedProfileWaitRecord(
	ctx context.Context,
	session *models.TaskSession,
	existing map[string]interface{},
	suspension dynamicruntime.Suspension,
) map[string]interface{} {
	wait := map[string]interface{}{
		waitIncarnationKey: session.QueueIncarnationID,
		waitSinceKey:       time.Now().UTC().Format(time.RFC3339Nano),
		waitScopeKey:       string(suspension.Scope),
		waitCodeKey:        string(suspension.Code),
	}
	if since, ok := existing[waitSinceKey]; ok {
		wait[waitSinceKey] = since
	}
	if name := s.profileExecutionResolver.FixedProfileAgentName(ctx, fixedSessionProfileID(session)); name != "" {
		wait[waitProviderNameKey] = name
	}
	if !suspension.Until.IsZero() {
		wait[waitResetAtKey] = suspension.Until.UTC().Format(time.RFC3339)
	}
	if existing[waitNeverStartedKey] == true || s.fixedProfileSessionUnlaunched(ctx, session) {
		wait[waitNeverStartedKey] = true
	}
	return wait
}

// fixedProfileSessionUnlaunched reports that no agent was ever launched. A
// workflow transition can move such a session out of CREATED before admission.
func (s *Service) fixedProfileSessionUnlaunched(ctx context.Context, session *models.TaskSession) bool {
	if session.State == models.TaskSessionStateCreated {
		return true
	}
	if session.AgentExecutionID != "" {
		return false
	}
	_, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	return errors.Is(err, models.ErrExecutorRunningNotFound)
}

func sameFixedProfileWait(existing, next map[string]interface{}) bool {
	if existing == nil {
		return false
	}
	for _, key := range []string{waitScopeKey, waitCodeKey, waitProviderNameKey, waitResetAtKey} {
		if existing[key] != next[key] {
			return false
		}
	}
	return true
}

func clearLegacySuspensionError(session *models.TaskSession) {
	if strings.HasPrefix(session.ErrorMessage, legacySuspensionErrorPrefix) {
		session.ErrorMessage = ""
	}
}

// saveFixedProfileWaitSnapshot writes state and metadata together, only over the
// observed session revision, and publishes the change.
func (s *Service) saveFixedProfileWaitSnapshot(ctx context.Context, observed, updated *models.TaskSession) bool {
	updater, ok := s.repo.(sessionSnapshotUpdater)
	if !ok {
		return false
	}
	changed, err := updater.UpdateTaskSessionIfCurrentSnapshot(ctx, updated, observed.State, observed.UpdatedAt, updated.Metadata)
	if err != nil {
		s.logger.Warn("could not persist fixed-profile wait", zap.String("session_id", observed.ID), zap.Error(err))
		return false
	}
	if changed {
		s.publishTaskSessionStateChanged(ctx, observed.TaskID, observed.ID, observed.State, updated.State,
			updated.ErrorMessage, &updated.UpdatedAt, updated)
	}
	return changed
}

// clearFixedProfileQueueWait clears only the observed wait and its legacy error.
// A newer session revision retains its state, metadata, and diagnostic. The
// cleared key stays as null because clients merge session metadata additively.
func (s *Service) clearFixedProfileQueueWait(ctx context.Context, session *models.TaskSession) bool {
	return s.closeFixedProfileWait(ctx, session, nil)
}

// clearFixedProfileWaitForAttempt closes the notice for a manual attempt while
// keeping the wait, because the permission does not survive a restart.
func (s *Service) clearFixedProfileWaitForAttempt(ctx context.Context, session *models.TaskSession) bool {
	return s.closeFixedProfileWait(ctx, session, fixedProfileWaitOf(session))
}

func (s *Service) closeFixedProfileWait(
	ctx context.Context, session *models.TaskSession, attemptWait map[string]interface{},
) bool {
	updated := *session
	updated.Metadata = cloneSessionMetadata(session.Metadata)
	if updated.Metadata == nil {
		updated.Metadata = map[string]interface{}{}
	}
	updated.Metadata[fixedProfileWaitMetadataKey] = nil
	if attemptWait != nil {
		updated.Metadata[fixedProfileAttemptWaitKey] = attemptWait
	} else if _, kept := updated.Metadata[fixedProfileAttemptWaitKey]; kept {
		updated.Metadata[fixedProfileAttemptWaitKey] = nil
	}
	clearLegacySuspensionError(&updated)
	// A session refused before its first launch returns to CREATED, which is the
	// state its queue knows how to start.
	if s.fixedProfileSessionNeverStarted(ctx, session) {
		updated.State = models.TaskSessionStateCreated
	}
	return s.saveFixedProfileWaitSnapshot(ctx, session, &updated)
}

// fixedProfileAttemptWaitOf returns the wait a manual attempt closed for this
// session incarnation.
func fixedProfileAttemptWaitOf(session *models.TaskSession) map[string]interface{} {
	wait, ok := session.Metadata[fixedProfileAttemptWaitKey].(map[string]interface{})
	if !ok || wait[waitIncarnationKey] != session.QueueIncarnationID {
		return nil
	}
	return wait
}

// restoreDiscardedFixedAttempt records the wait again once no permission holds
// it. A healthy resource needs that only to start a session that never ran.
func (s *Service) restoreDiscardedFixedAttempt(ctx context.Context, session *models.TaskSession) {
	if _, live := s.fixedAttempts.get(session.ID); live {
		return
	}
	wait := fixedProfileAttemptWaitOf(session)
	neverStarted := wait[waitNeverStartedKey] == true && session.State == models.TaskSessionStateCreated
	suspension, known := s.fixedProfileSuspensionForSession(ctx, session)
	updated := *session
	updated.Metadata = cloneSessionMetadata(session.Metadata)
	updated.Metadata[fixedProfileAttemptWaitKey] = nil
	if neverStarted || (known && suspension.Blocked()) {
		updated.Metadata[fixedProfileWaitMetadataKey] = wait
		if neverStarted {
			updated.State = models.TaskSessionStateWaitingForInput
		}
	}
	s.saveFixedProfileWaitSnapshot(ctx, session, &updated)
}

func (s *Service) fixedProfileSessionNeverStarted(ctx context.Context, session *models.TaskSession) bool {
	if session.State != models.TaskSessionStateWaitingForInput ||
		fixedProfileWaitOf(session)[waitNeverStartedKey] != true {
		return false
	}
	if s.executor != nil {
		if execution, ok := s.executor.GetExecutionBySession(session.ID); ok && execution != nil {
			return false
		}
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if errors.Is(err, models.ErrExecutorRunningNotFound) {
		return true
	}
	return err == nil && (running == nil || running.ResumeToken == "")
}
