package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

type wakeupHoldMetadataCAS interface {
	SetSessionMetadataKeyIfJSONValue(context.Context, string, string, any, any) (bool, error)
}

func (s *Service) clearLegacyOpenCodeWakeupPause(
	ctx context.Context,
	sessionID, revision string,
) error {
	stopID, legacyRevision := strings.CutPrefix(revision, models.WakeupHoldLegacyRevisionPrefix)
	if !legacyRevision || stopID == "" {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("read legacy OpenCode wakeup pause: %w", err)
	}
	if session == nil {
		return errors.New("read legacy OpenCode wakeup pause: session is unavailable")
	}
	legacyRaw, exists := session.Metadata[models.OpenCodeWakeupMetadataKey]
	if !exists || legacyRaw == nil {
		return nil
	}
	legacy, ok := legacyRaw.(map[string]interface{})
	if !ok || legacy["stop"] != stopID {
		return nil
	}
	reader, ok := s.repo.(interface {
		LatestManualStop(context.Context, string) (string, error)
	})
	if !ok {
		return errors.New("read legacy OpenCode wakeup pause: latest manual stop is unavailable")
	}
	latestStopID, err := reader.LatestManualStop(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("read latest manual stop for legacy OpenCode wakeup pause: %w", err)
	}
	if latestStopID != stopID {
		return nil
	}
	cas, ok := s.repo.(wakeupHoldMetadataCAS)
	if !ok {
		return errors.New("clear legacy OpenCode wakeup pause: metadata compare-and-set is unavailable")
	}
	updated, err := cas.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.OpenCodeWakeupMetadataKey, legacyRaw, nil,
	)
	if err != nil {
		return fmt.Errorf("clear legacy OpenCode wakeup pause: %w", err)
	}
	if !updated {
		return errors.New("clear legacy OpenCode wakeup pause: metadata changed concurrently")
	}
	return nil
}

func (s *Service) beginWakeupHold(
	ctx context.Context,
	session *models.TaskSession,
	turnID string,
	stoppedPromptGeneration uint64,
) (*models.WakeupHold, error) {
	if session == nil || session.IsPassthrough {
		return nil, nil
	}
	startedAt := time.Now().UTC()
	if turnID != "" && s.turnService != nil {
		turn, err := s.turnService.GetTurn(ctx, turnID)
		if err != nil {
			return nil, fmt.Errorf("read stopped turn for wakeup hold: %w", err)
		}
		if turn != nil && !turn.StartedAt.IsZero() {
			startedAt = turn.StartedAt.UTC()
		}
	}
	hold := &models.WakeupHold{
		Revision:                uuid.NewString(),
		TurnID:                  turnID,
		StoppedPromptGeneration: stoppedPromptGeneration,
		TurnStartedAt:           startedAt,
		State:                   models.WakeupHoldStateArming,
	}
	if err := s.storeWakeupHold(ctx, session, nil, hold); err != nil {
		return nil, err
	}
	s.publishWakeupHold(session.ID, hold)
	return hold, nil
}

func (s *Service) storeWakeupHold(
	ctx context.Context,
	session *models.TaskSession,
	expected any,
	hold *models.WakeupHold,
) error {
	if session == nil {
		return errors.New("store wakeup hold: session is unavailable")
	}
	stored, err := s.storeWakeupHoldMetadata(ctx, session, expected, hold)
	if err != nil {
		return fmt.Errorf("store wakeup hold: %w", err)
	}
	if !stored {
		return errors.New("store wakeup hold: session metadata changed concurrently")
	}
	return nil
}

func (s *Service) storeWakeupHoldMetadata(
	ctx context.Context,
	session *models.TaskSession,
	expected any,
	hold *models.WakeupHold,
) (bool, error) {
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	if expected != nil {
		return s.compareAndStoreWakeupHold(ctx, session.ID, expected, hold)
	}
	if exists && raw != nil {
		return s.compareAndStoreWakeupHold(ctx, session.ID, raw, hold)
	}
	if exists {
		return s.compareAndStoreWakeupHold(ctx, session.ID, nil, hold)
	}
	return s.repo.SetSessionMetadataKeyIfAbsent(ctx, session.ID, models.SessionMetaKeyWakeupHold, hold)
}

func (s *Service) compareAndStoreWakeupHold(
	ctx context.Context,
	sessionID string,
	expected, hold any,
) (bool, error) {
	cas, ok := s.repo.(wakeupHoldMetadataCAS)
	if !ok {
		return false, errors.New("metadata compare-and-set is unavailable")
	}
	return cas.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.SessionMetaKeyWakeupHold, expected, hold,
	)
}

func (s *Service) updateWakeupHold(
	ctx context.Context,
	sessionID string,
	expected, value any,
) error {
	cas, ok := s.repo.(wakeupHoldMetadataCAS)
	if !ok {
		return errors.New("update wakeup hold: metadata compare-and-set is unavailable")
	}
	updated, err := cas.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.SessionMetaKeyWakeupHold, expected, value,
	)
	if err != nil {
		return fmt.Errorf("update wakeup hold: %w", err)
	}
	if !updated {
		return errors.New("update wakeup hold: hold revision changed concurrently")
	}
	return nil
}

func (s *Service) updateWakeupHoldWithFreshContext(
	ctx context.Context,
	sessionID string,
	expected, value any,
) error {
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.updateWakeupHold(persistCtx, sessionID, expected, value)
}

func wakeupHoldRevision(session *models.TaskSession) string {
	if session == nil {
		return ""
	}
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	if !exists || raw == nil {
		return ""
	}
	hold, err := decodeWakeupHoldMetadata(raw)
	if err != nil {
		return ""
	}
	return hold.Revision
}

// A malformed persisted hold is still protective for automatic actions.
func sessionHasWakeupHold(session *models.TaskSession) bool {
	if session == nil {
		return false
	}
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	return exists && raw != nil
}

func decodeWakeupHoldMetadata(raw any) (*models.WakeupHold, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var hold models.WakeupHold
	if err := json.Unmarshal(encoded, &hold); err != nil {
		return nil, err
	}
	return &hold, nil
}

func (s *Service) releaseWakeupHoldAfterPromptAccepted(
	ctx context.Context,
	sessionID, expectedRevision string,
) {
	if expectedRevision == "" || s.repo == nil {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		s.logger.Warn("failed to read wakeup hold after accepted prompt",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	if !exists || raw == nil || wakeupHoldRevision(session) != expectedRevision {
		return
	}
	if err := s.clearLegacyOpenCodeWakeupPause(ctx, sessionID, expectedRevision); err != nil {
		s.logger.Warn("failed to clear legacy OpenCode wakeup pause after accepted prompt",
			zap.String("session_id", sessionID), zap.String("revision", expectedRevision), zap.Error(err))
		return
	}
	cas, ok := s.repo.(wakeupHoldMetadataCAS)
	if !ok {
		s.logger.Warn("cannot release wakeup hold after accepted prompt without metadata compare-and-set",
			zap.String("session_id", sessionID), zap.String("revision", expectedRevision))
		return
	}
	updated, err := cas.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.SessionMetaKeyWakeupHold, raw, nil,
	)
	if err != nil || !updated {
		s.logger.Warn("failed to release wakeup hold after accepted prompt",
			zap.String("session_id", sessionID), zap.String("revision", expectedRevision), zap.Error(err))
		return
	}
	s.publishWakeupHold(sessionID, nil)
	s.publishWakeupHoldSessionState(ctx, session.TaskID, sessionID)
}

func (s *Service) publishWakeupHold(sessionID string, hold *models.WakeupHold) {
	controller, ok := s.agentManager.(interface {
		SetWakeupHold(string, *models.WakeupHold)
	})
	if !ok {
		if s.logger != nil {
			s.logger.Warn("agent manager cannot project wakeup hold to the live execution",
				zap.String("session_id", sessionID))
		}
		return
	}
	controller.SetWakeupHold(sessionID, hold)
}
