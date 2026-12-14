package orchestrator

import (
	"context"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
)

func (s *Service) updateContinuationPhase(ctx context.Context, taskID, sessionID string, entry *transientRetryEntry, phase string) {
	state, release := s.acquireTransientRetryNoticeState(sessionID)
	state.mu.Lock()
	defer state.mu.Unlock()
	defer release()
	if current, ok := s.transientRetries.Load(sessionID); !ok || current != entry || ctx.Err() != nil {
		return
	}
	data := watcher.AgentEventData{TaskID: taskID, SessionID: sessionID, RecoveryMode: recoveryModeContinue, RecoveryPhase: phase}
	data.ProviderError = &streams.ProviderError{ProviderID: entry.providerID, ModelID: entry.modelID}
	code := routingerr.CodeAgentTransportLost
	if entry.continuationPolicy == continuationPolicyCapacityLive {
		code = routingerr.CodeModelCapacity
	}
	s.createTransientRetryStatusMessageLocked(state, ctx, data, &routingerr.Error{Code: code}, entry.attempt, 0, time.Now().UTC())
}
